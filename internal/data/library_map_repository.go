package data

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Library map (docs/LIBRARY_MAP.md): the live scenes grouped into zones (tags, actors, studios,
// folders, source sites, years, lengths), counted for the whole library or among a set of scenes
// (the ones a user watched). Zones of tags and actors overlap: a scene counts in each of its own.

// LibraryMapGrouping is what the zones of the map are.
type LibraryMapGrouping string

const (
	LibraryMapByTag    LibraryMapGrouping = "tags"
	LibraryMapByActor  LibraryMapGrouping = "actors"
	LibraryMapByStudio LibraryMapGrouping = "studios"
	LibraryMapByFolder LibraryMapGrouping = "folders"
	LibraryMapBySite   LibraryMapGrouping = "sites"
	LibraryMapByYear   LibraryMapGrouping = "years"
	LibraryMapByLength LibraryMapGrouping = "lengths"
)

// LibraryMapLengthBounds are the upper bounds (seconds, excluded) of the zones by length; the
// last zone has none.
var LibraryMapLengthBounds = []int{60, 300, 600, 1200, 2400, 3600}

// LibraryMapFilter keeps the scenes of one zone. None is the zone of the scenes without a value
// (no tag, no actor...); otherwise the field of the grouping applies.
type LibraryMapFilter struct {
	By   LibraryMapGrouping
	None bool
	// ID: tag, actor, studio or storage path
	ID uint
	// Hosts: the hosts of a source site, as LibraryMapRepository.Zones returns them
	Hosts []string
	// Year, or index of the zone by length
	Number int
	// FolderPrefix is the absolute path of a folder, with its trailing separator ("" = the
	// whole storage path ID); Direct keeps the files directly in it.
	FolderPrefix string
	Direct       bool
}

// LibraryMapScope is the zones the map is zoomed into (every filter applies).
type LibraryMapScope []LibraryMapFilter

// folder is the innermost folder of the scope (nil: none).
func (s LibraryMapScope) folder() *LibraryMapFilter {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i].By == LibraryMapByFolder && !s[i].None {
			return &s[i]
		}
	}
	return nil
}

// LibraryMapCount is a number of scenes and their total duration in seconds.
type LibraryMapCount struct {
	Scenes   int64
	Duration int64
}

// LibraryMapZoneCount is the count of a zone. Key is the tag, actor, studio or storage path id,
// the raw host, the year, the length index or the folder name; "" is the zone without a value
// (in a folder: the files directly in it).
type LibraryMapZoneCount struct {
	Key      string
	Scenes   int64
	Duration int64
}

// LibraryMapWatchRule tells when a scene counts as watched: the seconds watched, all sessions
// together, reach MinSeconds or MinPercent of the scene, whichever is lower (MinSeconds when the
// duration is unknown).
type LibraryMapWatchRule struct {
	MinSeconds int
	MinPercent int
	// CountUntimed also counts the views without a watched time (imported history: the player
	// always reports one)
	CountUntimed bool
}

// LibraryMapWatch is a scene a user watched, with their first session on it.
type LibraryMapWatch struct {
	SceneID        uint
	FirstWatchedAt time.Time
}

// LibraryMapZoneInfo is the name of a zone.
type LibraryMapZoneInfo struct {
	Name string
	// Color of a tag, UUID of an actor or studio
	Color string
	UUID  string
}

// LibraryMapSettings is the settings row (core.LibraryMapConfig as JSON).
type LibraryMapSettings struct {
	Settings  []byte
	UpdatedAt time.Time
}

// LibraryMapRepository reads the library map.
type LibraryMapRepository interface {
	// Total counts the live scenes of the scope, among only when it is not nil.
	Total(ctx context.Context, scope LibraryMapScope, only []int64) (LibraryMapCount, error)
	// Zones counts the live scenes of the scope per zone, among only when it is not nil (zones
	// without a scene are left out). By folder: the storage paths, or the subfolders of the
	// innermost folder of the scope.
	Zones(ctx context.Context, by LibraryMapGrouping, scope LibraryMapScope, only []int64) ([]LibraryMapZoneCount, error)
	// Watched lists the live scenes the user watched, most recently discovered first.
	Watched(ctx context.Context, userID uint, rule LibraryMapWatchRule) ([]LibraryMapWatch, error)
	// Covers returns at most perZone scenes with a thumbnail for each zone key, among only.
	Covers(ctx context.Context, by LibraryMapGrouping, scope LibraryMapScope, keys []string, only []int64, perZone int) (map[string][]uint, error)
	// ZoneInfo names the zones of tags, actors, studios and storage paths; unknown or deleted
	// ones are left out.
	ZoneInfo(ctx context.Context, by LibraryMapGrouping, keys []string) (map[string]LibraryMapZoneInfo, error)
	// FolderPrefix is the absolute path of a folder of a storage path, with its trailing
	// separator (gorm.ErrRecordNotFound when the storage path does not exist).
	FolderPrefix(ctx context.Context, storagePathID uint, folder string) (string, error)
	// Draw picks random scenes of the scope that can be played, outside of exclude.
	Draw(ctx context.Context, scope LibraryMapScope, exclude []int64, limit int) ([]uint, error)
	// Scenes lists the live scenes of the scope, last added first; among and exclude restrict
	// them when they are not nil.
	Scenes(ctx context.Context, scope LibraryMapScope, among, exclude []int64, limit, offset int) ([]Scene, error)
	// LiveScenes returns the live scenes among ids, in the order of ids.
	LiveScenes(ctx context.Context, ids []uint) ([]Scene, error)

	// GetSettings returns the settings row, nil when missing.
	GetSettings() (*LibraryMapSettings, error)
	SaveSettings(settings []byte, updatedBy uint) error
}

type LibraryMapRepositoryImpl struct {
	DB *gorm.DB
}

func NewLibraryMapRepository(db *gorm.DB) *LibraryMapRepositoryImpl {
	return &LibraryMapRepositoryImpl{DB: db}
}

var _ LibraryMapRepository = (*LibraryMapRepositoryImpl)(nil)

const libraryMapLiveSQL = "s.deleted_at IS NULL AND s.trashed_at IS NULL"

// libraryMapHostSQL is the host of the source URL; its pattern is an argument because gorm takes
// every question mark of the SQL for a placeholder.
const (
	libraryMapHostSQL     = "LOWER(SUBSTRING(s.source_url FROM ?))"
	libraryMapHostPattern = `^[^:/?#]+://(?:[^/?#@]*@)?([^/?#:]+)`
)

var libraryMapLikeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// sqlPart is a piece of SQL with its arguments.
type sqlPart struct {
	sql  string
	args []any
}

// libraryMapRestSQL is the path of a scene inside a folder. SUBSTRING counts characters, not
// bytes.
func libraryMapRestSQL(prefix string) string {
	return "SUBSTRING(s.stored_path FROM " + strconv.Itoa(utf8.RuneCountInString(prefix)+1) + ")"
}

func (f LibraryMapFilter) where() (sqlPart, error) {
	switch f.By {
	case LibraryMapByTag:
		if f.None {
			return sqlPart{sql: "NOT EXISTS (SELECT 1 FROM scene_tags f WHERE f.scene_id = s.id)"}, nil
		}
		return sqlPart{"EXISTS (SELECT 1 FROM scene_tags f WHERE f.scene_id = s.id AND f.tag_id = ?)", []any{f.ID}}, nil
	case LibraryMapByActor:
		const live = "SELECT 1 FROM scene_actors f JOIN actors fa ON fa.id = f.actor_id AND fa.deleted_at IS NULL WHERE f.scene_id = s.id"
		if f.None {
			return sqlPart{sql: "NOT EXISTS (" + live + ")"}, nil
		}
		return sqlPart{"EXISTS (" + live + " AND f.actor_id = ?)", []any{f.ID}}, nil
	case LibraryMapByStudio:
		if f.None {
			return sqlPart{sql: "NOT EXISTS (SELECT 1 FROM studios f WHERE f.id = s.studio_id AND f.deleted_at IS NULL)"}, nil
		}
		return sqlPart{"s.studio_id = ?", []any{f.ID}}, nil
	case LibraryMapBySite:
		if f.None {
			return sqlPart{"COALESCE(" + libraryMapHostSQL + ", '') = ''", []any{libraryMapHostPattern}}, nil
		}
		return sqlPart{libraryMapHostSQL + " = ANY(?)", []any{libraryMapHostPattern, pq.StringArray(f.Hosts)}}, nil
	case LibraryMapByYear:
		if f.None {
			return sqlPart{sql: "s.release_date IS NULL"}, nil
		}
		return sqlPart{"s.release_date >= MAKE_DATE(?, 1, 1) AND s.release_date < MAKE_DATE(?, 1, 1)", []any{f.Number, f.Number + 1}}, nil
	case LibraryMapByLength:
		if f.None {
			return sqlPart{sql: "COALESCE(s.duration, 0) <= 0"}, nil
		}
		if f.Number < 0 || f.Number > len(LibraryMapLengthBounds) {
			return sqlPart{}, fmt.Errorf("unknown length zone %d", f.Number)
		}
		low := 0
		if f.Number > 0 {
			low = LibraryMapLengthBounds[f.Number-1]
		}
		if f.Number == len(LibraryMapLengthBounds) {
			return sqlPart{"s.duration >= ?", []any{low}}, nil
		}
		return sqlPart{"s.duration > 0 AND s.duration >= ? AND s.duration < ?", []any{low, LibraryMapLengthBounds[f.Number]}}, nil
	case LibraryMapByFolder:
		if f.None {
			return sqlPart{sql: "s.storage_path_id IS NULL"}, nil
		}
		part := sqlPart{"s.storage_path_id = ?", []any{f.ID}}
		if f.FolderPrefix != "" {
			part.sql += " AND s.stored_path LIKE ?"
			part.args = append(part.args, libraryMapLikeEscaper.Replace(f.FolderPrefix)+"%")
		}
		if f.Direct {
			part.sql += " AND POSITION('/' IN " + libraryMapRestSQL(f.FolderPrefix) + ") = 0"
		}
		return part, nil
	}
	return sqlPart{}, fmt.Errorf("unknown map grouping %q", f.By)
}

func (s LibraryMapScope) where() (sqlPart, error) {
	out := sqlPart{sql: libraryMapLiveSQL}
	for _, f := range s {
		part, err := f.where()
		if err != nil {
			return out, err
		}
		out.sql += " AND " + part.sql
		out.args = append(out.args, part.args...)
	}
	return out, nil
}

// among is the FROM clause: the live scenes, or the ones of a set.
func libraryMapFrom(only []int64) sqlPart {
	if only == nil {
		return sqlPart{sql: "scenes s"}
	}
	return sqlPart{"UNNEST(?::bigint[]) AS only_ids(id) JOIN scenes s ON s.id = only_ids.id", []any{pq.Int64Array(only)}}
}

// libraryMapKey gives the join and the zone key of a grouping. The key is NULL or ” for the
// scenes without a value: the joins are outer, so that they make their own zone.
func libraryMapKey(by LibraryMapGrouping, scope LibraryMapScope) (join string, key sqlPart, err error) {
	switch by {
	case LibraryMapByTag:
		return "LEFT JOIN scene_tags m ON m.scene_id = s.id", sqlPart{sql: "m.tag_id"}, nil
	case LibraryMapByActor:
		return "LEFT JOIN (scene_actors m JOIN actors a ON a.id = m.actor_id AND a.deleted_at IS NULL) ON m.scene_id = s.id",
			sqlPart{sql: "m.actor_id"}, nil
	case LibraryMapByStudio:
		return "LEFT JOIN studios z ON z.id = s.studio_id AND z.deleted_at IS NULL", sqlPart{sql: "z.id"}, nil
	case LibraryMapBySite:
		return "", sqlPart{libraryMapHostSQL, []any{libraryMapHostPattern}}, nil
	case LibraryMapByYear:
		return "", sqlPart{sql: "EXTRACT(YEAR FROM s.release_date)::int"}, nil
	case LibraryMapByLength:
		var b strings.Builder
		b.WriteString("CASE WHEN COALESCE(s.duration, 0) <= 0 THEN NULL")
		for i, bound := range LibraryMapLengthBounds {
			fmt.Fprintf(&b, " WHEN s.duration < %d THEN %d", bound, i)
		}
		fmt.Fprintf(&b, " ELSE %d END", len(LibraryMapLengthBounds))
		return "", sqlPart{sql: b.String()}, nil
	case LibraryMapByFolder:
		folder := scope.folder()
		if folder == nil {
			return "", sqlPart{sql: "s.storage_path_id"}, nil
		}
		// The path inside the folder is computed once per scene
		rest := "CROSS JOIN LATERAL (SELECT " + libraryMapRestSQL(folder.FolderPrefix) + " AS rest OFFSET 0) p"
		return rest, sqlPart{sql: "CASE WHEN POSITION('/' IN p.rest) > 0 THEN SPLIT_PART(p.rest, '/', 1) ELSE '' END"}, nil
	}
	return "", sqlPart{}, fmt.Errorf("unknown map grouping %q", by)
}

func (r *LibraryMapRepositoryImpl) Total(ctx context.Context, scope LibraryMapScope, only []int64) (LibraryMapCount, error) {
	var out LibraryMapCount
	where, err := scope.where()
	if err != nil {
		return out, err
	}
	from := libraryMapFrom(only)
	query := "SELECT COUNT(*) AS scenes, COALESCE(SUM(s.duration), 0) AS duration FROM " + from.sql + " WHERE " + where.sql
	if err := r.DB.WithContext(ctx).Raw(query, append(from.args, where.args...)...).Scan(&out).Error; err != nil {
		return out, fmt.Errorf("failed to count the scenes of the map: %w", err)
	}
	return out, nil
}

func (r *LibraryMapRepositoryImpl) Zones(ctx context.Context, by LibraryMapGrouping, scope LibraryMapScope, only []int64) ([]LibraryMapZoneCount, error) {
	where, err := scope.where()
	if err != nil {
		return nil, err
	}
	join, key, err := libraryMapKey(by, scope)
	if err != nil {
		return nil, err
	}
	from := libraryMapFrom(only)
	query := "SELECT COALESCE(k::text, '') AS key, scenes, duration FROM (SELECT " + key.sql + " AS k, COUNT(*) AS scenes, COALESCE(SUM(s.duration), 0) AS duration FROM " +
		from.sql + " " + join + " WHERE " + where.sql + " GROUP BY 1) zones"
	args := append(append(append([]any{}, key.args...), from.args...), where.args...)
	zones := []LibraryMapZoneCount{}
	if err := r.DB.WithContext(ctx).Raw(query, args...).Scan(&zones).Error; err != nil {
		return nil, fmt.Errorf("failed to count the zones of the map: %w", err)
	}
	return zones, nil
}

func (r *LibraryMapRepositoryImpl) Watched(ctx context.Context, userID uint, rule LibraryMapWatchRule) ([]LibraryMapWatch, error) {
	rows := []LibraryMapWatch{}
	err := r.DB.WithContext(ctx).Raw(`
		SELECT w.scene_id, MIN(w.watched_at) AS first_watched_at
		FROM user_scene_watches w
		JOIN scenes s ON s.id = w.scene_id AND `+libraryMapLiveSQL+`
		WHERE w.user_id = ?
		GROUP BY w.scene_id, s.duration
		HAVING SUM(w.watch_duration) >= CASE WHEN COALESCE(s.duration, 0) > 0
				THEN LEAST(?::int, CEIL(s.duration * ?::numeric / 100)) ELSE ?::int END
			OR (?::boolean AND BOOL_OR(w.watch_duration <= 0))
		ORDER BY first_watched_at DESC, w.scene_id DESC`,
		userID, rule.MinSeconds, rule.MinPercent, rule.MinSeconds, rule.CountUntimed).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the watched scenes of the map: %w", err)
	}
	return rows, nil
}

func (r *LibraryMapRepositoryImpl) Covers(ctx context.Context, by LibraryMapGrouping, scope LibraryMapScope, keys []string, only []int64, perZone int) (map[string][]uint, error) {
	out := make(map[string][]uint, len(keys))
	if len(keys) == 0 || len(only) == 0 || perZone <= 0 {
		return out, nil
	}
	where, err := scope.where()
	if err != nil {
		return nil, err
	}
	join, key, err := libraryMapKey(by, scope)
	if err != nil {
		return nil, err
	}
	from := libraryMapFrom(only)
	query := `SELECT key, scene_id FROM (
			SELECT key, scene_id, ROW_NUMBER() OVER (PARTITION BY key ORDER BY scene_id DESC) AS rn
			FROM (SELECT COALESCE((` + key.sql + `)::text, '') AS key, s.id AS scene_id
				FROM ` + from.sql + " " + join + " WHERE " + where.sql + ` AND s.thumbnail_path <> '') found
			WHERE key = ANY(?)
		) ranked WHERE rn <= ? ORDER BY key, rn`
	args := append(append(append([]any{}, key.args...), from.args...), where.args...)
	args = append(args, pq.StringArray(keys), perZone)
	var rows []struct {
		Key     string
		SceneID uint
	}
	if err := r.DB.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to pick the thumbnails of the map: %w", err)
	}
	for _, row := range rows {
		out[row.Key] = append(out[row.Key], row.SceneID)
	}
	return out, nil
}

func (r *LibraryMapRepositoryImpl) ZoneInfo(ctx context.Context, by LibraryMapGrouping, keys []string) (map[string]LibraryMapZoneInfo, error) {
	var query string
	switch by {
	case LibraryMapByTag:
		query = "SELECT id, name, color, '' AS uuid FROM tags WHERE id = ANY(?)"
	case LibraryMapByActor:
		query = "SELECT id, name, '' AS color, uuid::text AS uuid FROM actors WHERE deleted_at IS NULL AND id = ANY(?)"
	case LibraryMapByStudio:
		query = "SELECT id, name, '' AS color, uuid::text AS uuid FROM studios WHERE deleted_at IS NULL AND id = ANY(?)"
	case LibraryMapByFolder:
		query = "SELECT id, name, '' AS color, '' AS uuid FROM storage_paths WHERE id = ANY(?)"
	default:
		return map[string]LibraryMapZoneInfo{}, nil
	}
	ids := make([]int64, 0, len(keys))
	for _, k := range keys {
		if id, err := strconv.ParseInt(k, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	out := make(map[string]LibraryMapZoneInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    uint
		Name  string
		Color string
		UUID  string
	}
	if err := r.DB.WithContext(ctx).Raw(query, pq.Int64Array(ids)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to name the zones of the map: %w", err)
	}
	for _, row := range rows {
		out[strconv.FormatUint(uint64(row.ID), 10)] = LibraryMapZoneInfo{Name: row.Name, Color: row.Color, UUID: row.UUID}
	}
	return out, nil
}

func (r *LibraryMapRepositoryImpl) FolderPrefix(ctx context.Context, storagePathID uint, folder string) (string, error) {
	var storagePath StoragePath
	if err := r.DB.WithContext(ctx).First(&storagePath, storagePathID).Error; err != nil {
		return "", err
	}
	prefix := buildFullPath(storagePath.Path, folder)
	// buildFullPath gives "//" for a storage path at the root of the disk
	sep := string(filepath.Separator)
	return strings.TrimRight(prefix, sep) + sep, nil
}

func (r *LibraryMapRepositoryImpl) Draw(ctx context.Context, scope LibraryMapScope, exclude []int64, limit int) ([]uint, error) {
	where, err := scope.where()
	if err != nil {
		return nil, err
	}
	// The conditions after the scope are the ones of idx_scenes_visible
	query := "SELECT s.id FROM scenes s WHERE " + where.sql + " AND s.is_corrupted = false AND s.thumbnail_path <> ''" +
		" AND NOT EXISTS (SELECT 1 FROM UNNEST(?::bigint[]) AS seen(id) WHERE seen.id = s.id) ORDER BY RANDOM() LIMIT ?"
	ids := []uint{}
	if err := r.DB.WithContext(ctx).Raw(query, append(where.args, pq.Int64Array(exclude), limit)...).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("failed to draw scenes of the map: %w", err)
	}
	return ids, nil
}

func (r *LibraryMapRepositoryImpl) Scenes(ctx context.Context, scope LibraryMapScope, among, exclude []int64, limit, offset int) ([]Scene, error) {
	where, err := scope.where()
	if err != nil {
		return nil, err
	}
	q := r.DB.WithContext(ctx).Table("scenes AS s").Select(SceneColumns(r.DB, "s")).Where(where.sql, where.args...)
	if among != nil {
		q = q.Where("s.id = ANY(?::bigint[])", pq.Int64Array(among))
	}
	if exclude != nil {
		q = q.Where("NOT EXISTS (SELECT 1 FROM UNNEST(?::bigint[]) AS seen(id) WHERE seen.id = s.id)", pq.Int64Array(exclude))
	}
	scenes := []Scene{}
	if err := q.Order("s.id DESC").Limit(limit).Offset(offset).Scan(&scenes).Error; err != nil {
		return nil, fmt.Errorf("failed to list the scenes of the map: %w", err)
	}
	return scenes, nil
}

func (r *LibraryMapRepositoryImpl) LiveScenes(ctx context.Context, ids []uint) ([]Scene, error) {
	out := make([]Scene, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []Scene
	if err := r.DB.WithContext(ctx).Where("id IN ? AND trashed_at IS NULL", ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to read the scenes of the map: %w", err)
	}
	byID := make(map[uint]Scene, len(rows))
	for _, s := range rows {
		byID[s.ID] = s
	}
	for _, id := range ids {
		if s, ok := byID[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *LibraryMapRepositoryImpl) GetSettings() (*LibraryMapSettings, error) {
	var row LibraryMapSettings
	res := r.DB.Raw("SELECT settings, updated_at FROM library_map_settings WHERE id = 1").Scan(&row)
	if res.Error != nil && !errors.Is(res.Error, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("failed to read the library map settings: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &row, nil
}

func (r *LibraryMapRepositoryImpl) SaveSettings(settings []byte, updatedBy uint) error {
	var by *uint
	if updatedBy != 0 {
		by = &updatedBy
	}
	err := r.DB.Exec(`INSERT INTO library_map_settings (id, settings, updated_by, updated_at) VALUES (1, ?::jsonb, ?, NOW())
		ON CONFLICT (id) DO UPDATE SET settings = EXCLUDED.settings, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		string(settings), by).Error
	if err != nil {
		return fmt.Errorf("failed to save the library map settings: %w", err)
	}
	return nil
}
