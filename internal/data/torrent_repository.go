package data

import (
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QBittorrentSettingsRepository reads and writes the integration settings (one row).
type QBittorrentSettingsRepository interface {
	// Get returns the row (created by migration 125); nil when missing.
	Get() (*QBittorrentSettings, error)
	// Save writes every column of the row (id 1).
	Save(s *QBittorrentSettings) error
}

type QBittorrentSettingsRepositoryImpl struct {
	DB *gorm.DB
}

func NewQBittorrentSettingsRepository(db *gorm.DB) *QBittorrentSettingsRepositoryImpl {
	return &QBittorrentSettingsRepositoryImpl{DB: db}
}

func (r *QBittorrentSettingsRepositoryImpl) Get() (*QBittorrentSettings, error) {
	var row QBittorrentSettings
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the qBittorrent settings: %w", err)
	}
	return &row, nil
}

func (r *QBittorrentSettingsRepositoryImpl) Save(s *QBittorrentSettings) error {
	row := *s
	row.ID = 1
	row.UpdatedAt = time.Now()
	if row.PathMappings == nil {
		row.PathMappings = QBittorrentPathMappings{}
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"enabled", "base_url", "username", "password", "poll_interval_ms", "default_category",
			"default_storage_path_id", "path_mappings", "updated_by", "updated_at",
		}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("failed to save the qBittorrent settings: %w", err)
	}
	return nil
}

// TorrentRepository stores the torrents known to GoonHub and their files. Rows are never
// deleted by the integration: a torrent removed from qBittorrent keeps its row and archive
// (removed_from_client_at). Features add their own queries in their own repository files.
type TorrentRepository interface {
	// GetByID returns a torrent without its archive (gorm.ErrRecordNotFound when unknown).
	GetByID(id uint) (*Torrent, error)
	// GetByTorrentID returns a torrent by qBittorrent id, without its archive.
	GetByTorrentID(torrentID string) (*Torrent, error)
	// List returns every torrent (without archives), present ones only unless
	// includeRemoved.
	List(includeRemoved bool) ([]Torrent, error)
	// ListByTorrentIDs returns the torrents with the given qBittorrent ids (no archives).
	ListByTorrentIDs(torrentIDs []string) ([]Torrent, error)
	// UpsertSyncStates inserts unknown torrents and updates the live columns of the known
	// ones; clears removed_from_client_at. Returns the database ids by qBittorrent id.
	UpsertSyncStates(states []TorrentSyncState, syncedAt time.Time) (map[string]uint, error)
	// MarkRemoved sets removed_from_client_at on the given present torrents.
	MarkRemoved(torrentIDs []string, at time.Time) error
	// MarkRemovedExcept sets removed_from_client_at on every present torrent not in the list
	// (after a full update).
	MarkRemovedExcept(present []string, at time.Time) (int64, error)
	// SetAddedBy records the user who added a torrent (only when not set yet).
	SetAddedBy(torrentID string, userID uint) error
	// SaveMetainfo stores the archived .torrent and what it tells.
	SaveMetainfo(id uint, meta TorrentMetaInfo) error
	// GetMetainfo returns the archived .torrent (nil when not archived yet).
	GetMetainfo(id uint) ([]byte, error)
	// HasMetainfo reports whether the .torrent is archived (without reading it).
	HasMetainfo(id uint) (bool, error)
	// IDsWithoutMetainfo returns the present torrents without an archive yet.
	IDsWithoutMetainfo(limit int) ([]Torrent, error)

	// ListFiles returns the files of a torrent by index.
	ListFiles(torrentID uint) ([]TorrentFile, error)
	// UnavailableScenes returns, among the given scene IDs, the ones that cannot be opened:
	// SceneStateTrashed (in the trash) or SceneStateGone (deleted or missing). Live scenes
	// are absent from the map.
	UnavailableScenes(ids []uint) (map[uint]string, error)
	// UpsertFiles writes the structure and live state of files (by index); never touches the
	// link columns.
	UpsertFiles(torrentID uint, files []TorrentFile) error
	// UpdateFileStates updates priority and progress of existing files.
	UpdateFileStates(torrentID uint, states []TorrentFileState) error
	// FileStats counts files and linked files per torrent.
	FileStats() (map[uint]TorrentFileStats, error)
	// FileStatsOf counts the files and linked files of one torrent.
	FileStatsOf(torrentID uint) (TorrentFileStats, error)
	// ListStructuredFiles returns, by torrent id, the files of the torrents present in
	// qBittorrent whose structure is stored (archived .torrent and file rows): the sync
	// worker seeds its snapshot with them after a restart instead of reading them again.
	// Only the columns the snapshot needs are read (no link columns).
	ListStructuredFiles() (map[uint][]TorrentFile, error)
}

type TorrentRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentRepository(db *gorm.DB) *TorrentRepositoryImpl {
	return &TorrentRepositoryImpl{DB: db}
}

// torrentColumns are the columns read for a torrent, without the archive.
var torrentColumns = []string{
	"id", "torrent_id", "info_hash_v1", "info_hash_v2", "name", "comment", "created_by",
	"creation_date", "is_private", "piece_length", "total_size", "file_count", "tracker_host",
	"category", "tags", "save_path", "storage_path_id", "state", "progress", "ratio", "uploaded",
	"downloaded", "seeding_time", "completed_at", "added_at", "added_by_user_id",
	"last_synced_at", "removed_from_client_at", "created_at", "updated_at",
}

func (r *TorrentRepositoryImpl) GetByID(id uint) (*Torrent, error) {
	var t Torrent
	if err := r.DB.Select(torrentColumns).Where("id = ?", id).Take(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TorrentRepositoryImpl) GetByTorrentID(torrentID string) (*Torrent, error) {
	var t Torrent
	if err := r.DB.Select(torrentColumns).Where("torrent_id = ?", torrentID).Take(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TorrentRepositoryImpl) List(includeRemoved bool) ([]Torrent, error) {
	q := r.DB.Select(torrentColumns).Order("id")
	if !includeRemoved {
		q = q.Where("removed_from_client_at IS NULL")
	}
	var out []Torrent
	if err := q.Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list torrents: %w", err)
	}
	return out, nil
}

func (r *TorrentRepositoryImpl) ListByTorrentIDs(torrentIDs []string) ([]Torrent, error) {
	out := []Torrent{}
	if len(torrentIDs) == 0 {
		return out, nil
	}
	if err := r.DB.Select(torrentColumns).Where("torrent_id IN ?", torrentIDs).Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list torrents: %w", err)
	}
	return out, nil
}

// syncUpsertBatch bounds the rows of one upsert statement.
const syncUpsertBatch = 500

func (r *TorrentRepositoryImpl) UpsertSyncStates(states []TorrentSyncState, syncedAt time.Time) (map[string]uint, error) {
	ids := make(map[string]uint, len(states))
	if len(states) == 0 {
		return ids, nil
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(states); start += syncUpsertBatch {
			end := min(start+syncUpsertBatch, len(states))
			rows := make([]Torrent, 0, end-start)
			for _, s := range states[start:end] {
				tags := s.Tags
				if tags == nil {
					tags = []string{}
				}
				synced := syncedAt
				rows = append(rows, Torrent{
					TorrentID: s.TorrentID, InfoHashV1: s.InfoHashV1, InfoHashV2: s.InfoHashV2,
					Name: s.Name, Category: s.Category, Tags: pq.StringArray(tags), SavePath: s.SavePath,
					StoragePathID: s.StoragePathID, State: s.State, Progress: clampProgress(s.Progress),
					Ratio: s.Ratio, Uploaded: s.Uploaded, Downloaded: s.Downloaded,
					SeedingTime: s.SeedingTime, TotalSize: s.TotalSize, IsPrivate: s.IsPrivate,
					TrackerHost: s.TrackerHost, Comment: s.Comment, CompletedAt: s.CompletedAt,
					AddedAt: s.AddedAt, LastSyncedAt: &synced, CreatedAt: syncedAt, UpdatedAt: syncedAt,
				})
			}
			err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "torrent_id"}},
				DoUpdates: clause.Assignments(map[string]any{
					"info_hash_v1":           gorm.Expr("CASE WHEN EXCLUDED.info_hash_v1 <> '' THEN EXCLUDED.info_hash_v1 ELSE torrents.info_hash_v1 END"),
					"info_hash_v2":           gorm.Expr("CASE WHEN EXCLUDED.info_hash_v2 <> '' THEN EXCLUDED.info_hash_v2 ELSE torrents.info_hash_v2 END"),
					"name":                   gorm.Expr("EXCLUDED.name"),
					"category":               gorm.Expr("EXCLUDED.category"),
					"tags":                   gorm.Expr("EXCLUDED.tags"),
					"save_path":              gorm.Expr("EXCLUDED.save_path"),
					"storage_path_id":        gorm.Expr("EXCLUDED.storage_path_id"),
					"state":                  gorm.Expr("EXCLUDED.state"),
					"progress":               gorm.Expr("EXCLUDED.progress"),
					"ratio":                  gorm.Expr("EXCLUDED.ratio"),
					"uploaded":               gorm.Expr("EXCLUDED.uploaded"),
					"downloaded":             gorm.Expr("EXCLUDED.downloaded"),
					"seeding_time":           gorm.Expr("EXCLUDED.seeding_time"),
					"total_size":             gorm.Expr("CASE WHEN EXCLUDED.total_size > 0 THEN EXCLUDED.total_size ELSE torrents.total_size END"),
					"is_private":             gorm.Expr("EXCLUDED.is_private OR torrents.is_private"),
					"tracker_host":           gorm.Expr("CASE WHEN EXCLUDED.tracker_host <> '' THEN EXCLUDED.tracker_host ELSE torrents.tracker_host END"),
					"comment":                gorm.Expr("CASE WHEN EXCLUDED.comment <> '' THEN EXCLUDED.comment ELSE torrents.comment END"),
					"completed_at":           gorm.Expr("EXCLUDED.completed_at"),
					"added_at":               gorm.Expr("COALESCE(EXCLUDED.added_at, torrents.added_at)"),
					"last_synced_at":         gorm.Expr("EXCLUDED.last_synced_at"),
					"removed_from_client_at": nil,
					"updated_at":             gorm.Expr("EXCLUDED.updated_at"),
				}),
			}).Omit("Metainfo", "AddedByUserID", "ID").Create(&rows).Error
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.ID != 0 { // RETURNING gives the id of the updated rows too
					ids[row.TorrentID] = row.ID
				}
			}
		}
		if len(ids) == len(states) {
			return nil
		}
		torrentIDs := make([]string, len(states))
		for i, s := range states {
			torrentIDs[i] = s.TorrentID
		}
		var found []struct {
			ID        uint
			TorrentID string
		}
		if err := tx.Table("torrents").Select("id, torrent_id").Where("torrent_id IN ?", torrentIDs).Scan(&found).Error; err != nil {
			return err
		}
		for _, f := range found {
			ids[f.TorrentID] = f.ID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upsert torrent states: %w", err)
	}
	return ids, nil
}

func clampProgress(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func (r *TorrentRepositoryImpl) MarkRemoved(torrentIDs []string, at time.Time) error {
	if len(torrentIDs) == 0 {
		return nil
	}
	err := r.DB.Model(&Torrent{}).
		Where("torrent_id IN ? AND removed_from_client_at IS NULL", torrentIDs).
		Updates(map[string]any{"removed_from_client_at": at, "updated_at": at}).Error
	if err != nil {
		return fmt.Errorf("failed to mark torrents removed: %w", err)
	}
	return nil
}

func (r *TorrentRepositoryImpl) MarkRemovedExcept(present []string, at time.Time) (int64, error) {
	q := r.DB.Model(&Torrent{}).Where("removed_from_client_at IS NULL")
	if len(present) > 0 {
		q = q.Where("NOT (torrent_id = ANY(?))", pq.StringArray(present))
	}
	res := q.Updates(map[string]any{"removed_from_client_at": at, "updated_at": at})
	if res.Error != nil {
		return 0, fmt.Errorf("failed to mark torrents removed: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *TorrentRepositoryImpl) SetAddedBy(torrentID string, userID uint) error {
	err := r.DB.Model(&Torrent{}).
		Where("torrent_id = ? AND added_by_user_id IS NULL", torrentID).
		Update("added_by_user_id", userID).Error
	if err != nil {
		return fmt.Errorf("failed to record who added the torrent: %w", err)
	}
	return nil
}

func (r *TorrentRepositoryImpl) SaveMetainfo(id uint, meta TorrentMetaInfo) error {
	updates := map[string]any{
		"metainfo":      meta.Metainfo,
		"created_by":    meta.CreatedBy,
		"creation_date": meta.CreationDate,
		"is_private":    meta.IsPrivate,
		"piece_length":  meta.PieceLength,
		"file_count":    meta.FileCount,
		"updated_at":    time.Now(),
	}
	if meta.InfoHashV1 != "" {
		updates["info_hash_v1"] = meta.InfoHashV1
	}
	if meta.InfoHashV2 != "" {
		updates["info_hash_v2"] = meta.InfoHashV2
	}
	if meta.Comment != "" {
		updates["comment"] = meta.Comment
	}
	if meta.TotalSize > 0 {
		updates["total_size"] = meta.TotalSize
	}
	if meta.TrackerHost != "" {
		updates["tracker_host"] = meta.TrackerHost
	}
	if meta.Name != "" {
		updates["name"] = gorm.Expr("CASE WHEN name = '' THEN ? ELSE name END", meta.Name)
	}
	if err := r.DB.Model(&Torrent{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return fmt.Errorf("failed to archive the torrent: %w", err)
	}
	return nil
}

func (r *TorrentRepositoryImpl) GetMetainfo(id uint) ([]byte, error) {
	var row struct{ Metainfo []byte }
	if err := r.DB.Table("torrents").Select("metainfo").Where("id = ?", id).Take(&row).Error; err != nil {
		return nil, err
	}
	return row.Metainfo, nil
}

func (r *TorrentRepositoryImpl) HasMetainfo(id uint) (bool, error) {
	var row struct{ Has bool }
	if err := r.DB.Table("torrents").Select("metainfo IS NOT NULL AS has").Where("id = ?", id).Take(&row).Error; err != nil {
		return false, err
	}
	return row.Has, nil
}

func (r *TorrentRepositoryImpl) IDsWithoutMetainfo(limit int) ([]Torrent, error) {
	var out []Torrent
	err := r.DB.Select("id", "torrent_id").
		Where("metainfo IS NULL AND removed_from_client_at IS NULL").
		Order("id").Limit(limit).Find(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list torrents to archive: %w", err)
	}
	return out, nil
}

func (r *TorrentRepositoryImpl) ListFiles(torrentID uint) ([]TorrentFile, error) {
	var out []TorrentFile
	if err := r.DB.Where("torrent_id = ?", torrentID).Order("file_index").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list torrent files: %w", err)
	}
	return out, nil
}

// States of a linked scene that cannot be opened (UnavailableScenes).
const (
	SceneStateTrashed = "trashed"
	SceneStateGone    = "gone"
)

func (r *TorrentRepositoryImpl) UnavailableScenes(ids []uint) (map[uint]string, error) {
	out := map[uint]string{}
	if len(ids) == 0 {
		return out, nil
	}
	arr := make(pq.Int64Array, len(ids))
	for i, id := range ids {
		arr[i] = int64(id)
	}
	var rows []struct {
		ID    uint
		State string
	}
	err := r.DB.Raw(`SELECT x.id,
			CASE WHEN s.id IS NULL OR s.deleted_at IS NOT NULL THEN ? ELSE ? END AS state
		FROM unnest(?::bigint[]) AS x(id)
		LEFT JOIN scenes s ON s.id = x.id
		WHERE s.id IS NULL OR s.deleted_at IS NOT NULL OR s.trashed_at IS NOT NULL`,
		SceneStateGone, SceneStateTrashed, arr).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to read the state of linked scenes: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.State
	}
	return out, nil
}

func (r *TorrentRepositoryImpl) UpsertFiles(torrentID uint, files []TorrentFile) error {
	if len(files) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]TorrentFile, len(files))
	for i, f := range files {
		f.ID = 0
		f.TorrentID = torrentID
		f.Progress = clampProgress(f.Progress)
		f.SceneID, f.LinkMethod, f.LinkedAt = nil, nil, nil
		f.CreatedAt, f.UpdatedAt = now, now
		rows[i] = f
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "torrent_id"}, {Name: "file_index"}},
		DoUpdates: clause.Assignments(map[string]any{
			"path":        gorm.Expr("EXCLUDED.path"),
			"size":        gorm.Expr("EXCLUDED.size"),
			"offset":      gorm.Expr("EXCLUDED.offset"),
			"first_piece": gorm.Expr("EXCLUDED.first_piece"),
			"last_piece":  gorm.Expr("EXCLUDED.last_piece"),
			"pieces_root": gorm.Expr("COALESCE(EXCLUDED.pieces_root, torrent_files.pieces_root)"),
			"priority":    gorm.Expr("EXCLUDED.priority"),
			"progress":    gorm.Expr("EXCLUDED.progress"),
			"updated_at":  gorm.Expr("EXCLUDED.updated_at"),
		}),
	}).Omit("SceneID", "LinkMethod", "LinkedAt").CreateInBatches(&rows, syncUpsertBatch).Error
	if err != nil {
		return fmt.Errorf("failed to save torrent files: %w", err)
	}
	return nil
}

func (r *TorrentRepositoryImpl) UpdateFileStates(torrentID uint, states []TorrentFileState) error {
	if len(states) == 0 {
		return nil
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(states); start += syncUpsertBatch {
			end := min(start+syncUpsertBatch, len(states))
			indexes := make(pq.Int64Array, 0, end-start)
			prios := make(pq.Int64Array, 0, end-start)
			progress := make(pq.Float64Array, 0, end-start)
			for _, s := range states[start:end] {
				indexes = append(indexes, int64(s.FileIndex))
				prios = append(prios, int64(s.Priority))
				progress = append(progress, clampProgress(s.Progress))
			}
			err := tx.Exec(`UPDATE torrent_files f SET priority = v.priority, progress = v.progress, updated_at = NOW()
				FROM (SELECT * FROM unnest(?::int[], ?::smallint[], ?::double precision[]) AS t(file_index, priority, progress)) v
				WHERE f.torrent_id = ? AND f.file_index = v.file_index
				  AND (f.priority <> v.priority OR f.progress <> v.progress)`,
				indexes, prios, progress, torrentID).Error
			if err != nil {
				return fmt.Errorf("failed to update torrent file states: %w", err)
			}
		}
		return nil
	})
}

func (r *TorrentRepositoryImpl) FileStats() (map[uint]TorrentFileStats, error) {
	var rows []TorrentFileStats
	err := r.DB.Table("torrent_files").
		Select("torrent_id, COUNT(*) AS file_count, COUNT(scene_id) AS linked_count").
		Group("torrent_id").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count torrent files: %w", err)
	}
	out := make(map[uint]TorrentFileStats, len(rows))
	for _, r := range rows {
		out[r.TorrentID] = r
	}
	return out, nil
}

func (r *TorrentRepositoryImpl) FileStatsOf(torrentID uint) (TorrentFileStats, error) {
	out := TorrentFileStats{TorrentID: torrentID}
	err := r.DB.Table("torrent_files").
		Select("COUNT(*) AS file_count, COUNT(scene_id) AS linked_count").
		Where("torrent_id = ?", torrentID).Scan(&out).Error
	if err != nil {
		return out, fmt.Errorf("failed to count torrent files: %w", err)
	}
	out.TorrentID = torrentID
	return out, nil
}

func (r *TorrentRepositoryImpl) ListStructuredFiles() (map[uint][]TorrentFile, error) {
	rows, err := r.DB.Raw(`SELECT f.torrent_id, f.file_index, f.path, f.size, f.first_piece, f.last_piece, f.priority, f.progress
		FROM torrent_files f JOIN torrents t ON t.id = f.torrent_id
		WHERE t.metainfo IS NOT NULL AND t.removed_from_client_at IS NULL
		ORDER BY f.torrent_id, f.file_index`).Rows()
	if err != nil {
		return nil, fmt.Errorf("failed to list the stored torrent files: %w", err)
	}
	defer rows.Close()
	out := map[uint][]TorrentFile{}
	for rows.Next() {
		var f TorrentFile
		if err := rows.Scan(&f.TorrentID, &f.FileIndex, &f.Path, &f.Size, &f.FirstPiece, &f.LastPiece, &f.Priority, &f.Progress); err != nil {
			return nil, fmt.Errorf("failed to read a stored torrent file: %w", err)
		}
		out[f.TorrentID] = append(out[f.TorrentID], f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to list the stored torrent files: %w", err)
	}
	return out, nil
}
