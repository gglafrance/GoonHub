package data

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Watch later (docs/WATCH_LATER.md): the personal ordered queue of a user, scenes and markers
// (table watch_later_items, migration 116). An item is shown only when it is playable for its
// owner: its scene (the marker's scene for a marker) is neither trashed nor deleted, and a
// marker is still one the user sees (their own or a shared one, VisibleMarkersSQL). Hidden
// items are kept: they come back if the scene is restored or the marker shared again.

// WatchLaterItem is a row of watch_later_items: a scene or a marker (exactly one of them).
type WatchLaterItem struct {
	ID        uint       `gorm:"primarykey"`
	UserID    uint       `gorm:"not null"`
	SceneID   *uint      `gorm:"column:scene_id"`
	MarkerID  *uint      `gorm:"column:marker_id"`
	Position  int        `gorm:"not null"`
	AddedAt   time.Time  `gorm:"not null"`
	WatchedAt *time.Time `gorm:"column:watched_at"`
}

func (WatchLaterItem) TableName() string { return "watch_later_items" }

// WatchLaterRef names a scene (SceneID) or a marker (MarkerID) of the queue; the other is 0.
type WatchLaterRef struct {
	SceneID  uint
	MarkerID uint
}

// WatchLaterRow is a visible item of the queue, with what playing a marker needs.
type WatchLaterRow struct {
	ID        uint
	Position  int
	AddedAt   time.Time
	WatchedAt *time.Time
	// SceneID is the scene played: the item's scene, or the marker's scene
	SceneID uint
	// Marker items only
	MarkerID        *uint
	MarkerUserID    *uint
	Timestamp       *int
	EndTimestamp    *int
	Label           string
	Color           string
	ThumbnailPath   string
	MarkerUpdatedAt *time.Time
}

// WatchLaterRepository stores the watch later queues.
type WatchLaterRepository interface {
	// List returns the visible items of the user's queue in queue order (markers left out
	// when withMarkers is false).
	List(userID uint, withMarkers bool) ([]WatchLaterRow, error)
	// Refs returns the scenes and markers of the visible items, in queue order.
	Refs(userID uint, withMarkers bool) (sceneIDs []uint, markerIDs []uint, err error)
	// Add puts the refs not already queued at the top or the bottom of the queue, in the
	// given order, and returns how many were added. A queued ref that was watched is marked
	// unwatched again (not moved). Fails with ErrWatchLaterFull when the queue would hold more
	// than maxItems rows (0 = no limit).
	Add(userID uint, refs []WatchLaterRef, top bool, maxItems int) (int, error)
	// Remove deletes the items of these scenes and markers.
	Remove(userID uint, refs []WatchLaterRef) (int64, error)
	// RemoveItems deletes items by ID.
	RemoveItems(userID uint, itemIDs []uint) (int64, error)
	// Reorder gives the listed items (IDs of the user's items) their index as position; the
	// items not listed (e.g. hidden ones) keep their relative order after them.
	Reorder(userID uint, itemIDs []uint) error
	// Clear deletes every item of the user (hidden ones too).
	Clear(userID uint) (int64, error)
	// ClearWatched deletes the items marked watched.
	ClearWatched(userID uint) (int64, error)
	// MarkWatched marks the item of a scene or a marker watched (if not already).
	MarkWatched(userID uint, ref WatchLaterRef, at time.Time) (int64, error)
	// FilterLiveSceneIDs keeps the IDs of scenes neither trashed nor deleted (deduplicated,
	// given order).
	FilterLiveSceneIDs(ids []uint) ([]uint, error)
	// FilterVisibleMarkerIDs keeps the markers the user sees whose scene is neither trashed
	// nor deleted (deduplicated, given order).
	FilterVisibleMarkerIDs(userID uint, ids []uint) ([]uint, error)
}

// ErrWatchLaterFull is returned by Add when the queue would exceed its size limit.
var ErrWatchLaterFull = errors.New("watch later queue is full")

// watchLaterLockClass is the high half of the advisory lock key taken while adding to a queue
// (the low half is the user ID): concurrent adds see each other's rows, so the limit and the
// positions hold.
const watchLaterLockClass int64 = 0x574c

// watchLaterVisibleSQL keeps the items (alias w, marker joined as m) that are playable for
// their owner. Its two arguments are the user ID (items of the user, markers they see).
var watchLaterVisibleSQL = `w.user_id = ? AND (w.marker_id IS NULL OR ` + VisibleMarkersSQL("m") + `)
	AND ` + liveSceneRefSQL("COALESCE(w.scene_id, m.scene_id)")

type WatchLaterRepositoryImpl struct {
	DB *gorm.DB
}

func NewWatchLaterRepository(db *gorm.DB) *WatchLaterRepositoryImpl {
	return &WatchLaterRepositoryImpl{DB: db}
}

func (r *WatchLaterRepositoryImpl) List(userID uint, withMarkers bool) ([]WatchLaterRow, error) {
	query := `
		SELECT w.id, w.position, w.added_at, w.watched_at,
			COALESCE(w.scene_id, m.scene_id) AS scene_id,
			w.marker_id, m.user_id AS marker_user_id, m.timestamp, m.end_timestamp,
			COALESCE(m.label, '') AS label, COALESCE(m.color, '') AS color,
			COALESCE(m.thumbnail_path, '') AS thumbnail_path, m.updated_at AS marker_updated_at
		FROM watch_later_items w
		LEFT JOIN user_scene_markers m ON m.id = w.marker_id
		WHERE ` + watchLaterVisibleSQL
	if !withMarkers {
		query += ` AND w.marker_id IS NULL`
	}
	query += ` ORDER BY w.position ASC, w.id ASC`
	var rows []WatchLaterRow
	if err := r.DB.Raw(query, userID, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *WatchLaterRepositoryImpl) Refs(userID uint, withMarkers bool) ([]uint, []uint, error) {
	query := `
		SELECT w.scene_id, w.marker_id
		FROM watch_later_items w
		LEFT JOIN user_scene_markers m ON m.id = w.marker_id
		WHERE ` + watchLaterVisibleSQL
	if !withMarkers {
		query += ` AND w.marker_id IS NULL`
	}
	query += ` ORDER BY w.position ASC, w.id ASC`
	var rows []struct {
		SceneID  *uint
		MarkerID *uint
	}
	if err := r.DB.Raw(query, userID, userID).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}
	scenes := []uint{}
	markers := []uint{}
	for _, row := range rows {
		switch {
		case row.SceneID != nil:
			scenes = append(scenes, *row.SceneID)
		case row.MarkerID != nil:
			markers = append(markers, *row.MarkerID)
		}
	}
	return scenes, markers, nil
}

// splitWatchLaterRefs separates the scene and marker IDs of refs (deduplicated, given order).
func splitWatchLaterRefs(refs []WatchLaterRef) ([]uint, []uint) {
	var scenes, markers []uint
	for _, ref := range refs {
		switch {
		case ref.SceneID != 0:
			scenes = append(scenes, ref.SceneID)
		case ref.MarkerID != 0:
			markers = append(markers, ref.MarkerID)
		}
	}
	return uniqueUints(scenes), uniqueUints(markers)
}

// refsWhere is the condition matching the items of these scenes or markers.
func refsWhere(tx *gorm.DB, sceneIDs, markerIDs []uint) *gorm.DB {
	switch {
	case len(sceneIDs) > 0 && len(markerIDs) > 0:
		return tx.Where("scene_id IN ? OR marker_id IN ?", sceneIDs, markerIDs)
	case len(sceneIDs) > 0:
		return tx.Where("scene_id IN ?", sceneIDs)
	default:
		return tx.Where("marker_id IN ?", markerIDs)
	}
}

func (r *WatchLaterRepositoryImpl) Add(userID uint, refs []WatchLaterRef, top bool, maxItems int) (int, error) {
	sceneIDs, markerIDs := splitWatchLaterRefs(refs)
	if len(sceneIDs) == 0 && len(markerIDs) == 0 {
		return 0, nil
	}
	added := 0
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?::bigint)", watchLaterLockClass<<32|int64(userID)).Error; err != nil {
			return err
		}

		var existing []WatchLaterItem
		if err := refsWhere(tx.Where("user_id = ?", userID), sceneIDs, markerIDs).Find(&existing).Error; err != nil {
			return err
		}
		queuedScenes := map[uint]bool{}
		queuedMarkers := map[uint]bool{}
		var rewatched []uint
		for _, item := range existing {
			if item.SceneID != nil {
				queuedScenes[*item.SceneID] = true
			}
			if item.MarkerID != nil {
				queuedMarkers[*item.MarkerID] = true
			}
			if item.WatchedAt != nil {
				rewatched = append(rewatched, item.ID)
			}
		}
		if len(rewatched) > 0 {
			if err := tx.Model(&WatchLaterItem{}).Where("id IN ?", rewatched).Update("watched_at", nil).Error; err != nil {
				return err
			}
		}

		var fresh []WatchLaterItem
		for _, ref := range refs {
			switch {
			case ref.SceneID != 0 && !queuedScenes[ref.SceneID]:
				id := ref.SceneID
				queuedScenes[id] = true
				fresh = append(fresh, WatchLaterItem{UserID: userID, SceneID: &id})
			case ref.SceneID == 0 && ref.MarkerID != 0 && !queuedMarkers[ref.MarkerID]:
				id := ref.MarkerID
				queuedMarkers[id] = true
				fresh = append(fresh, WatchLaterItem{UserID: userID, MarkerID: &id})
			}
		}
		if len(fresh) == 0 {
			return nil
		}

		if maxItems > 0 {
			var count int64
			if err := tx.Model(&WatchLaterItem{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
				return err
			}
			if count+int64(len(fresh)) > int64(maxItems) {
				return ErrWatchLaterFull
			}
		}

		var bounds struct {
			MinPos int
			MaxPos int
		}
		if err := tx.Model(&WatchLaterItem{}).
			Where("user_id = ?", userID).
			Select("COALESCE(MIN(position), 0) AS min_pos, COALESCE(MAX(position), -1) AS max_pos").
			Scan(&bounds).Error; err != nil {
			return err
		}
		start := bounds.MaxPos + 1
		if top {
			start = bounds.MinPos - len(fresh)
		}
		now := time.Now()
		for i := range fresh {
			fresh[i].Position = start + i
			fresh[i].AddedAt = now
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&fresh)
		if result.Error != nil {
			return result.Error
		}
		added = int(result.RowsAffected)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

func (r *WatchLaterRepositoryImpl) Remove(userID uint, refs []WatchLaterRef) (int64, error) {
	sceneIDs, markerIDs := splitWatchLaterRefs(refs)
	if len(sceneIDs) == 0 && len(markerIDs) == 0 {
		return 0, nil
	}
	result := refsWhere(r.DB.Where("user_id = ?", userID), sceneIDs, markerIDs).Delete(&WatchLaterItem{})
	return result.RowsAffected, result.Error
}

func (r *WatchLaterRepositoryImpl) RemoveItems(userID uint, itemIDs []uint) (int64, error) {
	ids := uniqueUints(itemIDs)
	if len(ids) == 0 {
		return 0, nil
	}
	result := r.DB.Where("user_id = ? AND id IN ?", userID, ids).Delete(&WatchLaterItem{})
	return result.RowsAffected, result.Error
}

func (r *WatchLaterRepositoryImpl) Reorder(userID uint, itemIDs []uint) error {
	ids := uniqueUints(itemIDs)
	if len(ids) == 0 {
		return nil
	}
	// One statement: the listed items get their index, the others follow in their order
	return r.DB.Exec(`
		WITH listed AS (
			SELECT v.id, (v.ord - 1)::int AS pos
			FROM unnest(?::bigint[]) WITH ORDINALITY AS v(id, ord)
		), rest AS (
			SELECT w.id, (? + ROW_NUMBER() OVER (ORDER BY w.position, w.id) - 1)::int AS pos
			FROM watch_later_items w
			WHERE w.user_id = ? AND w.id NOT IN (SELECT id FROM listed)
		)
		UPDATE watch_later_items w SET position = x.pos
		FROM (SELECT id, pos FROM listed UNION ALL SELECT id, pos FROM rest) x
		WHERE w.id = x.id AND w.user_id = ?`,
		toInt64s(ids), len(ids), userID, userID).Error
}

func (r *WatchLaterRepositoryImpl) Clear(userID uint) (int64, error) {
	result := r.DB.Where("user_id = ?", userID).Delete(&WatchLaterItem{})
	return result.RowsAffected, result.Error
}

func (r *WatchLaterRepositoryImpl) ClearWatched(userID uint) (int64, error) {
	result := r.DB.Where("user_id = ? AND watched_at IS NOT NULL", userID).Delete(&WatchLaterItem{})
	return result.RowsAffected, result.Error
}

func (r *WatchLaterRepositoryImpl) MarkWatched(userID uint, ref WatchLaterRef, at time.Time) (int64, error) {
	tx := r.DB.Model(&WatchLaterItem{}).Where("user_id = ? AND watched_at IS NULL", userID)
	switch {
	case ref.SceneID != 0:
		tx = tx.Where("scene_id = ?", ref.SceneID)
	case ref.MarkerID != 0:
		tx = tx.Where("marker_id = ?", ref.MarkerID)
	default:
		return 0, nil
	}
	result := tx.Update("watched_at", at)
	return result.RowsAffected, result.Error
}

// keepOrder returns the IDs of ids found in found, in the order of ids.
func keepOrder(ids []uint, found []uint) []uint {
	present := make(map[uint]bool, len(found))
	for _, id := range found {
		present[id] = true
	}
	out := make([]uint, 0, len(found))
	for _, id := range ids {
		if present[id] {
			out = append(out, id)
		}
	}
	return out
}

func (r *WatchLaterRepositoryImpl) FilterLiveSceneIDs(ids []uint) ([]uint, error) {
	unique := uniqueUints(ids)
	if len(unique) == 0 {
		return []uint{}, nil
	}
	var found []uint
	if err := r.DB.Raw(`SELECT id FROM scenes WHERE id IN ? AND deleted_at IS NULL AND trashed_at IS NULL`, unique).
		Scan(&found).Error; err != nil {
		return nil, err
	}
	return keepOrder(unique, found), nil
}

func (r *WatchLaterRepositoryImpl) FilterVisibleMarkerIDs(userID uint, ids []uint) ([]uint, error) {
	unique := uniqueUints(ids)
	if len(unique) == 0 {
		return []uint{}, nil
	}
	var found []uint
	if err := r.DB.Raw(`
		SELECT m.id FROM user_scene_markers m
		WHERE m.id IN ? AND `+VisibleMarkersSQL("m")+` AND `+liveSceneRefSQL("m.scene_id"),
		unique, userID).Scan(&found).Error; err != nil {
		return nil, err
	}
	return keepOrder(unique, found), nil
}
