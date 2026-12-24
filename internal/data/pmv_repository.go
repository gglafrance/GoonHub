package data

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Errors of the PMV repository.
var (
	// ErrPMVProjectLimit: the user already has as many projects as allowed
	ErrPMVProjectLimit = errors.New("too many PMV projects")
	// ErrPMVStorageLimit: the track does not fit in the user's storage
	ErrPMVStorageLimit = errors.New("PMV storage full")
	// ErrPMVTrackInUse: a project uses the track
	ErrPMVTrackInUse = errors.New("PMV track used by a project")
)

// PMVProjectScope selects the projects of a listing.
type PMVProjectScope struct {
	ViewerID uint
	// Shared lists the projects of the others the viewer is in the audience of, else their own
	Shared        bool
	Limit, Offset int
}

// PMVRepository stores the PMV projects and their music (docs/PMV.md). Not found is
// gorm.ErrRecordNotFound.
type PMVRepository interface {
	GetSettings() (*PMVSettings, error)
	UpdateSettings(s *PMVSettings) error

	// ListTracks returns the user's tracks, newest first.
	ListTracks(userID uint) ([]PMVTrackSummary, error)
	// GetTrack returns a track of the user.
	GetTrack(userID uint, id uuid.UUID) (*PMVTrack, error)
	// GetTrackByID returns a track whoever owns it (the music of a project).
	GetTrackByID(id uint) (*PMVTrack, error)
	// TrackStorage is the total size of the user's tracks.
	TrackStorage(userID uint) (int64, error)
	// CreateTrack inserts the track, unless the user's tracks would exceed maxBytes (0 = no
	// limit): ErrPMVStorageLimit. Concurrent uploads of a user are serialized.
	CreateTrack(t *PMVTrack, maxBytes int64) error
	// UpdateTrack saves the name and the rhythm.
	UpdateTrack(t *PMVTrack) error
	// DeleteTrack removes a track no project uses (ErrPMVTrackInUse) and returns its file.
	DeleteTrack(userID uint, id uuid.UUID) (string, error)
	// TrackFiles returns the files of every track.
	TrackFiles() (map[string]bool, error)

	// ListProjects returns a page of projects, last changed first, and their total.
	ListProjects(scope PMVProjectScope) ([]PMVProjectSummary, int64, error)
	CountProjects(userID uint) (int64, error)
	// GetProject returns a project whoever owns it: check ProjectVisible.
	GetProject(id uuid.UUID) (*PMVProject, error)
	// ProjectVisible reports whether the viewer is in the audience of another user's project.
	ProjectVisible(viewerID, projectID uint) (bool, error)
	// CreateProject inserts the project (version 1), at most maxPerUser per user (0 = no limit).
	CreateProject(p *PMVProject, maxPerUser int) error
	// MutateProject locks the user's project, passes it to fn and saves it with a new version.
	// An error of fn is returned as is and saves nothing.
	MutateProject(userID uint, id uuid.UUID, fn func(p *PMVProject) error) (*PMVProject, error)
	// SetVisibility changes the audience, without a new version.
	SetVisibility(projectID uint, visibility string) error
	DeleteProject(userID uint, id uuid.UUID) (bool, error)
	// UserNames returns the username of the users.
	UserNames(ids []uint) (map[uint]string, error)

	// Scenes returns the given scenes that are live, by id.
	Scenes(ids []uint) (map[uint]PMVScene, error)
	// Markers returns the given markers the user sees, on live scenes, by id.
	Markers(userID uint, ids []uint) (map[uint]PMVMarker, error)
	// SceneMarkers returns the markers the user sees on the given scenes.
	SceneMarkers(userID uint, sceneIDs []uint, limit int) ([]PMVMarker, error)
	// FilterMarkers returns a seeded sample of the markers the user sees matching the filter,
	// on live scenes.
	FilterMarkers(userID uint, opts MarkerListOptions, limit int) ([]PMVMarker, error)
	// SampleSceneIDs returns a seeded sample of the live scenes of an actor or with a tag.
	SampleSceneIDs(actorID, tagID uint, seed int64, limit int) ([]uint, error)
	// Signals returns what the user did with the scenes (absent: nothing).
	Signals(userID uint, sceneIDs []uint) (map[uint]PMVSignals, error)
}

// Classes (high half) of the advisory lock keys, the low half being the user.
const (
	pmvTrackLockClass   int64 = 0x504d
	pmvProjectLockClass int64 = 0x504e
)

type PMVRepositoryImpl struct {
	DB *gorm.DB
}

func NewPMVRepository(db *gorm.DB) *PMVRepositoryImpl {
	return &PMVRepositoryImpl{DB: db}
}

func (r *PMVRepositoryImpl) GetSettings() (*PMVSettings, error) {
	var s PMVSettings
	if err := r.DB.First(&s, 1).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *PMVRepositoryImpl) UpdateSettings(s *PMVSettings) error {
	s.ID, s.UpdatedAt = 1, time.Now()
	return r.DB.Save(s).Error
}

func (r *PMVRepositoryImpl) ListTracks(userID uint) ([]PMVTrackSummary, error) {
	out := []PMVTrackSummary{}
	err := r.DB.Raw(`SELECT t.uuid, t.name, t.size_bytes, t.duration, t.created_at,
			COALESCE((t.rhythm->>'bpm')::float8, 0) AS bpm,
			(SELECT COUNT(*) FROM pmv_projects p WHERE p.track_id = t.id) AS projects
		FROM pmv_tracks t WHERE t.user_id = ? ORDER BY t.created_at DESC, t.id DESC`, userID).Scan(&out).Error
	return out, err
}

func (r *PMVRepositoryImpl) GetTrack(userID uint, id uuid.UUID) (*PMVTrack, error) {
	var t PMVTrack
	if err := r.DB.Where("user_id = ? AND uuid = ?", userID, id).First(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PMVRepositoryImpl) GetTrackByID(id uint) (*PMVTrack, error) {
	var t PMVTrack
	if err := r.DB.First(&t, id).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PMVRepositoryImpl) TrackStorage(userID uint) (int64, error) {
	return pmvTrackStorage(r.DB, userID)
}

func pmvTrackStorage(db *gorm.DB, userID uint) (int64, error) {
	var total int64
	err := db.Raw(`SELECT COALESCE(SUM(size_bytes), 0) FROM pmv_tracks WHERE user_id = ?`, userID).Scan(&total).Error
	return total, err
}

func pmvLock(tx *gorm.DB, class int64, userID uint) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(?::bigint)", class<<32|int64(userID)).Error
}

func (r *PMVRepositoryImpl) CreateTrack(t *PMVTrack, maxBytes int64) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := pmvLock(tx, pmvTrackLockClass, t.UserID); err != nil {
			return err
		}
		if maxBytes > 0 {
			used, err := pmvTrackStorage(tx, t.UserID)
			if err != nil {
				return err
			}
			if used+t.SizeBytes > maxBytes {
				return ErrPMVStorageLimit
			}
		}
		return tx.Create(t).Error
	})
}

func (r *PMVRepositoryImpl) UpdateTrack(t *PMVTrack) error {
	t.UpdatedAt = time.Now()
	res := r.DB.Model(&PMVTrack{}).Where("id = ?", t.ID).Updates(map[string]any{
		"name": t.Name, "rhythm": t.Rhythm, "updated_at": t.UpdatedAt,
	})
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (r *PMVRepositoryImpl) DeleteTrack(userID uint, id uuid.UUID) (string, error) {
	var filename string
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var t PMVTrack
		// The lock keeps a project from being created on it meanwhile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "filename").
			Where("user_id = ? AND uuid = ?", userID, id).First(&t).Error; err != nil {
			return err
		}
		var used int64
		if err := tx.Model(&PMVProject{}).Where("track_id = ?", t.ID).Count(&used).Error; err != nil {
			return err
		}
		if used > 0 {
			return ErrPMVTrackInUse
		}
		filename = t.Filename
		return tx.Delete(&PMVTrack{}, t.ID).Error
	})
	return filename, err
}

func (r *PMVRepositoryImpl) TrackFiles() (map[string]bool, error) {
	var names []string
	if err := r.DB.Model(&PMVTrack{}).Pluck("filename", &names).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out, nil
}

// pmvAudienceSQL is the condition "the viewer is in the audience of the project (alias p)" and
// its arguments: the same tiers as the playlists (playlist_visibility_sql.go).
func pmvAudienceSQL(viewerID uint) (string, []any) {
	v := viewerID
	return "(p.visibility = 'public'" +
		" OR (p.visibility IN ('friends', 'mutuals', 'followers') AND " + playlistFriendsSQL("p") + ")" +
		" OR (p.visibility = 'followers' AND " + playlistFollowsOwnerSQL("p") + ")" +
		" OR (p.visibility = 'mutuals' AND " + playlistFollowsOwnerSQL("p") + " AND " + playlistFollowedByOwnerSQL("p") + "))", []any{v, v, v, v, v}
}

func (r *PMVRepositoryImpl) ListProjects(scope PMVProjectScope) ([]PMVProjectSummary, int64, error) {
	where, args := "p.user_id = ?", []any{scope.ViewerID}
	if scope.Shared {
		audience, audienceArgs := pmvAudienceSQL(scope.ViewerID)
		where, args = "p.visibility <> 'private' AND p.user_id <> ? AND "+audience, append(args, audienceArgs...)
	}
	var total int64
	if err := r.DB.Raw("SELECT COUNT(*) FROM pmv_projects p WHERE "+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []PMVProjectSummary{}
	err := r.DB.Raw(`SELECT p.uuid, p.user_id, u.username AS owner_name, p.name, p.visibility, p.cut_count,
			t.name AS track_name, t.duration, p.created_at, p.updated_at,
			cardinality(p.scene_ids) - live.total AS broken_scenes, live.covers
		FROM (SELECT p.* FROM pmv_projects p WHERE `+where+` ORDER BY p.updated_at DESC, p.id DESC LIMIT ? OFFSET ?) p
		JOIN users u ON u.id = p.user_id
		JOIN pmv_tracks t ON t.id = p.track_id
		CROSS JOIN LATERAL (
			SELECT COUNT(*) AS total, COALESCE((array_agg(s.id ORDER BY x.n))[1:4], '{}') AS covers
			FROM unnest(p.scene_ids) WITH ORDINALITY AS x(id, n)
			JOIN scenes s ON s.id = x.id AND s.deleted_at IS NULL AND s.trashed_at IS NULL
		) live
		ORDER BY p.updated_at DESC, p.id DESC`, append(args, scope.Limit, scope.Offset)...).Scan(&out).Error
	return out, total, err
}

func (r *PMVRepositoryImpl) CountProjects(userID uint) (int64, error) {
	var n int64
	err := r.DB.Model(&PMVProject{}).Where("user_id = ?", userID).Count(&n).Error
	return n, err
}

func (r *PMVRepositoryImpl) GetProject(id uuid.UUID) (*PMVProject, error) {
	var p PMVProject
	if err := r.DB.Where("uuid = ?", id).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PMVRepositoryImpl) ProjectVisible(viewerID, projectID uint) (bool, error) {
	audience, args := pmvAudienceSQL(viewerID)
	var ok bool
	err := r.DB.Raw("SELECT EXISTS (SELECT 1 FROM pmv_projects p WHERE p.id = ? AND "+audience+")",
		append([]any{projectID}, args...)...).Scan(&ok).Error
	return ok, err
}

func (r *PMVRepositoryImpl) CreateProject(p *PMVProject, maxPerUser int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := pmvLock(tx, pmvProjectLockClass, p.UserID); err != nil {
			return err
		}
		if maxPerUser > 0 {
			var count int64
			if err := tx.Model(&PMVProject{}).Where("user_id = ?", p.UserID).Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(maxPerUser) {
				return ErrPMVProjectLimit
			}
		}
		p.Version = 1
		if p.Visibility == "" {
			p.Visibility = PlaylistVisibilityPrivate
		}
		if p.Sources.V == nil {
			p.Sources.V = []PMVSource{}
		}
		p.SetCuts(p.Cuts.V)
		return tx.Create(p).Error
	})
}

func (r *PMVRepositoryImpl) MutateProject(userID uint, id uuid.UUID, fn func(p *PMVProject) error) (*PMVProject, error) {
	var p PMVProject
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND uuid = ?", userID, id).First(&p).Error; err != nil {
			return err
		}
		if err := fn(&p); err != nil {
			return err
		}
		p.Version++
		p.UpdatedAt = time.Now()
		if p.Sources.V == nil {
			p.Sources.V = []PMVSource{}
		}
		p.SetCuts(p.Cuts.V)
		return tx.Model(&PMVProject{}).Where("id = ?", p.ID).Updates(map[string]any{
			"name": p.Name, "track_id": p.TrackID, "sources": p.Sources, "settings": p.Settings, "cuts": p.Cuts,
			"cut_count": p.CutCount, "scene_ids": p.SceneIDs, "version": p.Version, "updated_at": p.UpdatedAt,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PMVRepositoryImpl) SetVisibility(projectID uint, visibility string) error {
	return r.DB.Model(&PMVProject{}).Where("id = ?", projectID).UpdateColumn("visibility", visibility).Error
}

func (r *PMVRepositoryImpl) DeleteProject(userID uint, id uuid.UUID) (bool, error) {
	res := r.DB.Where("user_id = ? AND uuid = ?", userID, id).Delete(&PMVProject{})
	return res.RowsAffected > 0, res.Error
}

func (r *PMVRepositoryImpl) UserNames(ids []uint) (map[uint]string, error) {
	out := map[uint]string{}
	if ids = uniqueUints(ids); len(ids) == 0 {
		return out, nil
	}
	var rows []User
	if err := r.DB.Select("id", "username").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, u := range rows {
		out[u.ID] = u.Username
	}
	return out, nil
}

func (r *PMVRepositoryImpl) Scenes(ids []uint) (map[uint]PMVScene, error) {
	out := map[uint]PMVScene{}
	if ids = uniqueUints(ids); len(ids) == 0 {
		return out, nil
	}
	var rows []PMVScene
	if err := r.DB.Raw(`SELECT id, title, COALESCE(duration, 0) AS duration, COALESCE(width, 0) AS width,
			COALESCE(height, 0) AS height, stored_path, COALESCE(video_codec, '') AS video_codec,
			COALESCE(audio_codec, '') AS audio_codec, COALESCE(preview_video_path, '') <> '' AS has_preview, updated_at
		FROM scenes WHERE id IN ? AND deleted_at IS NULL AND trashed_at IS NULL`, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, s := range rows {
		out[s.ID] = s
	}
	return out, nil
}

const pmvMarkerColumns = `m.id, m.scene_id, m.timestamp, m.end_timestamp, COALESCE(m.label, '') AS label,
	COALESCE(m.animated_thumbnail_path, '') <> '' AS has_animated, m.updated_at`

func (r *PMVRepositoryImpl) Markers(userID uint, ids []uint) (map[uint]PMVMarker, error) {
	out := map[uint]PMVMarker{}
	if ids = uniqueUints(ids); len(ids) == 0 {
		return out, nil
	}
	var rows []PMVMarker
	if err := r.DB.Raw(`SELECT `+pmvMarkerColumns+` FROM user_scene_markers m`+playableMarkerJoinSQL+`
		WHERE m.id IN ? AND `+VisibleMarkersSQL("m"), ids, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, m := range rows {
		out[m.ID] = m
	}
	return out, nil
}

func (r *PMVRepositoryImpl) SceneMarkers(userID uint, sceneIDs []uint, limit int) ([]PMVMarker, error) {
	rows := []PMVMarker{}
	if sceneIDs = uniqueUints(sceneIDs); len(sceneIDs) == 0 {
		return rows, nil
	}
	err := r.DB.Raw(`SELECT `+pmvMarkerColumns+` FROM user_scene_markers m`+playableMarkerJoinSQL+`
		WHERE m.scene_id IN ? AND `+VisibleMarkersSQL("m")+` ORDER BY m.id LIMIT ?`, sceneIDs, userID, limit).Scan(&rows).Error
	return rows, err
}

func (r *PMVRepositoryImpl) FilterMarkers(userID uint, opts MarkerListOptions, limit int) ([]PMVMarker, error) {
	filter, filterArgs := markerFilterSQL(opts, "m", true)
	args := append([]any{userID}, filterArgs...)
	args = append(args, seedArg(opts.Seed), limit)
	rows := []PMVMarker{}
	err := r.DB.Raw(`SELECT `+pmvMarkerColumns+` FROM user_scene_markers m
		WHERE `+VisibleMarkersSQL("m")+filter+` AND `+liveSceneRefSQL("m.scene_id")+` ORDER BY `+randomOrderSQL("m.id")+`, m.id LIMIT ?`, args...).Scan(&rows).Error
	return rows, err
}

func (r *PMVRepositoryImpl) SampleSceneIDs(actorID, tagID uint, seed int64, limit int) ([]uint, error) {
	var from string
	var id uint
	switch {
	case actorID != 0:
		from, id = "scene_actors x WHERE x.actor_id = ?", actorID
	case tagID != 0:
		from, id = "scene_tags x WHERE x.tag_id = ?", tagID
	default:
		return nil, nil
	}
	var ids []uint
	err := r.DB.Raw(`SELECT s.id FROM scenes s WHERE s.id IN (SELECT x.scene_id FROM `+from+`)
		AND s.deleted_at IS NULL AND s.trashed_at IS NULL AND s.duration > 0
		ORDER BY `+randomOrderSQL("s.id")+`, s.id LIMIT ?`, id, seedArg(seed), limit).Scan(&ids).Error
	return ids, err
}

func (r *PMVRepositoryImpl) Signals(userID uint, sceneIDs []uint) (map[uint]PMVSignals, error) {
	out := map[uint]PMVSignals{}
	if sceneIDs = uniqueUints(sceneIDs); len(sceneIDs) == 0 {
		return out, nil
	}
	var heat []struct {
		SceneID uint
		Buckets pq.Int32Array `gorm:"type:integer[]"`
	}
	if err := r.DB.Raw(`SELECT scene_id, buckets FROM user_scene_heatmaps WHERE user_id = ? AND scene_id IN ?`,
		userID, sceneIDs).Scan(&heat).Error; err != nil {
		return nil, err
	}
	for _, h := range heat {
		s := out[h.SceneID]
		s.Heat = h.Buckets
		out[h.SceneID] = s
	}
	var counts []struct {
		SceneID uint
		Count   int
	}
	if err := r.DB.Raw(`SELECT scene_id, count FROM user_scene_jizzed WHERE user_id = ? AND scene_id IN ? AND count > 0`,
		userID, sceneIDs).Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, c := range counts {
		s := out[c.SceneID]
		s.Os = c.Count
		out[c.SceneID] = s
	}
	// An O has a date but no position: it is estimated from the watch session it happened in,
	// which knows where the player was (last_position) and when (updated_at).
	var climaxes []struct {
		SceneID  uint
		Position float64
	}
	if err := r.DB.Raw(`SELECT e.scene_id,
			w.last_position - GREATEST(0, EXTRACT(EPOCH FROM w.updated_at - e.jizzed_at)) AS position
		FROM user_scene_jizz_events e
		CROSS JOIN LATERAL (
			SELECT w.last_position, w.updated_at FROM user_scene_watches w
			WHERE w.user_id = e.user_id AND w.scene_id = e.scene_id AND w.watched_at <= e.jizzed_at
			ORDER BY w.watched_at DESC LIMIT 1
		) w
		WHERE e.user_id = ? AND e.scene_id IN ? AND w.last_position > 0
			AND e.jizzed_at <= w.updated_at + INTERVAL '10 minutes'
		ORDER BY e.scene_id, e.jizzed_at DESC`, userID, sceneIDs).Scan(&climaxes).Error; err != nil {
		return nil, err
	}
	for _, c := range climaxes {
		if s := out[c.SceneID]; c.Position > 0 && len(s.Climaxes) < 10 {
			s.Climaxes = append(s.Climaxes, c.Position)
			out[c.SceneID] = s
		}
	}
	return out, nil
}
