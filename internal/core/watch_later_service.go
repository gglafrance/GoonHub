package core

import (
	"errors"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Watch later (docs/WATCH_LATER.md): a personal ordered queue of scenes and markers, lighter
// than a playlist and independent of the playlist code.
//   - Only the owner reads and changes their queue (no admin access, no sharing).
//   - Items are shown only while playable: a trashed or deleted scene, or a marker the user no
//     longer sees (its owner stopped sharing), is left out of every output (list, IDs, widget)
//     but kept, so it comes back when the scene is restored or the marker shared again.
//   - Markers need watch_later:markers: without it, marker items are neither added nor shown.
//   - Watching a scene to the end (POST /scenes/:id/watch with completed) removes its item when
//     the user's watch_later_auto_remove setting is on, else marks it watched; a marker item is
//     reported watched by the player at the end of its range.
//   - Every change is published to the user's tabs and devices (WatchLaterChangedEvent).

// WatchLaterChangedEvent tells the tabs of the user that their queue changed (personal,
// PublishToUser, no data: the clients read GET /watch-later/ids).
const WatchLaterChangedEvent = "watch_later:changed"

// Kinds of watch later items.
const (
	WatchLaterKindScene  = "scene"
	WatchLaterKindMarker = "marker"
)

// watchLaterMaxPerRequest bounds the scenes and markers of one add or remove request.
const watchLaterMaxPerRequest = 1000

// watchLaterMaxReorder bounds a reorder request when the queues have no size limit.
const watchLaterMaxReorder = 100000

// WatchLaterMarker is the marker of a marker item.
type WatchLaterMarker struct {
	ID           uint   `json:"id"`
	UserID       uint   `json:"user_id"`
	Timestamp    int    `json:"timestamp"`
	EndTimestamp *int   `json:"end_timestamp"`
	Label        string `json:"label"`
	Color        string `json:"color"`
	HasThumbnail bool   `json:"has_thumbnail"`
	// ThumbnailVersion versions the thumbnail URL (data.MarkerThumbnailVersion)
	ThumbnailVersion int64 `json:"thumbnail_version"`
}

// WatchLaterEntry is a visible item of the queue: its scene (the marker's scene for a
// marker) and, for a marker item, the marker.
type WatchLaterEntry struct {
	ID        uint
	Kind      string
	Position  int
	AddedAt   time.Time
	WatchedAt *time.Time
	Scene     data.Scene
	Marker    *WatchLaterMarker
}

// WatchLaterRefs are the scenes and markers of the visible items, in queue order.
type WatchLaterRefs struct {
	SceneIDs  []uint `json:"scene_ids"`
	MarkerIDs []uint `json:"marker_ids"`
	Count     int    `json:"count"`
}

// WatchLaterChange is the result of an add or a removal.
type WatchLaterChange struct {
	// Added items (add) or removed items (removals)
	Changed int `json:"changed"`
	// Skipped: already in the queue (add) or not in it (removals)
	Skipped int `json:"skipped"`
}

// WatchLaterService manages the watch later queues.
type WatchLaterService struct {
	repo         data.WatchLaterRepository
	sceneRepo    data.SceneRepository
	settingsRepo data.UserSettingsRepository
	eventBus     *EventBus
	maxItems     int
	logger       *zap.Logger
}

// NewWatchLaterService creates the service; maxItems bounds each queue (0 = no limit).
func NewWatchLaterService(repo data.WatchLaterRepository, sceneRepo data.SceneRepository, settingsRepo data.UserSettingsRepository, eventBus *EventBus, maxItems int, logger *zap.Logger) *WatchLaterService {
	if maxItems < 0 {
		maxItems = 0
	}
	return &WatchLaterService{
		repo:         repo,
		sceneRepo:    sceneRepo,
		settingsRepo: settingsRepo,
		eventBus:     eventBus,
		maxItems:     maxItems,
		logger:       logger,
	}
}

// MaxItems is the size limit of a queue (0 = no limit).
func (s *WatchLaterService) MaxItems() int { return s.maxItems }

// List returns the visible items of the user's queue, in queue order. Marker items are left
// out when withMarkers is false (no watch_later:markers).
func (s *WatchLaterService) List(userID uint, withMarkers bool) ([]WatchLaterEntry, error) {
	rows, err := s.repo.List(userID, withMarkers)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the watch later queue", err)
	}
	if len(rows) == 0 {
		return []WatchLaterEntry{}, nil
	}
	sceneIDs := make([]uint, 0, len(rows))
	for _, row := range rows {
		sceneIDs = append(sceneIDs, row.SceneID)
	}
	scenes, err := s.sceneRepo.GetByIDs(uniqueWatchLaterIDs(sceneIDs))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to load the watch later scenes", err)
	}
	byID := make(map[uint]data.Scene, len(scenes))
	for _, scene := range scenes {
		byID[scene.ID] = scene
	}
	entries := make([]WatchLaterEntry, 0, len(rows))
	for _, row := range rows {
		scene, ok := byID[row.SceneID]
		if !ok {
			// Trashed between the two reads
			continue
		}
		entry := WatchLaterEntry{
			ID:        row.ID,
			Kind:      WatchLaterKindScene,
			Position:  row.Position,
			AddedAt:   row.AddedAt,
			WatchedAt: row.WatchedAt,
			Scene:     scene,
		}
		if row.MarkerID != nil {
			entry.Kind = WatchLaterKindMarker
			entry.Marker = watchLaterMarkerOf(row)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func watchLaterMarkerOf(row data.WatchLaterRow) *WatchLaterMarker {
	m := &WatchLaterMarker{
		ID:           *row.MarkerID,
		EndTimestamp: row.EndTimestamp,
		Label:        row.Label,
		Color:        row.Color,
		HasThumbnail: row.ThumbnailPath != "",
	}
	if row.MarkerUserID != nil {
		m.UserID = *row.MarkerUserID
	}
	if row.Timestamp != nil {
		m.Timestamp = *row.Timestamp
	}
	if row.MarkerUpdatedAt != nil {
		m.ThumbnailVersion = data.MarkerThumbnailVersion(*row.MarkerUpdatedAt)
	}
	return m
}

func uniqueWatchLaterIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Refs returns the scenes and markers of the visible items (the "in watch later" state of
// the cards and the count of the nav badge).
func (s *WatchLaterService) Refs(userID uint, withMarkers bool) (*WatchLaterRefs, error) {
	scenes, markers, err := s.repo.Refs(userID, withMarkers)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the watch later queue", err)
	}
	return &WatchLaterRefs{SceneIDs: scenes, MarkerIDs: markers, Count: len(scenes) + len(markers)}, nil
}

// addPositionTop resolves where new items go: "top" or "bottom", else the user's setting.
func (s *WatchLaterService) addPositionTop(userID uint, position string) (bool, error) {
	switch position {
	case WatchLaterAddTop:
		return true, nil
	case WatchLaterAddBottom:
		return false, nil
	case "":
	default:
		return false, apperrors.NewValidationErrorWithField("position", "position must be top or bottom")
	}
	settings, err := s.settingsRepo.GetByUserID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, apperrors.NewInternalError("failed to read the settings", err)
	}
	return settings.WatchLaterAddPosition == WatchLaterAddTop, nil
}

// Add queues scenes and markers (markers only with withMarkers, checked by the caller). Every
// scene must exist and be live, every marker must be one the user sees: otherwise nothing is
// added (404). position is "top", "bottom" or "" (the user's setting). Already queued items
// are skipped.
func (s *WatchLaterService) Add(userID uint, sceneIDs, markerIDs []uint, position string) (*WatchLaterChange, error) {
	scenes := uniqueWatchLaterIDs(sceneIDs)
	markers := uniqueWatchLaterIDs(markerIDs)
	if len(scenes)+len(markers) == 0 {
		return nil, apperrors.ErrWatchLaterEmptyRequest
	}
	if len(scenes)+len(markers) > watchLaterMaxPerRequest {
		return nil, apperrors.ErrWatchLaterTooMany
	}
	top, err := s.addPositionTop(userID, position)
	if err != nil {
		return nil, err
	}
	if len(scenes) > 0 {
		live, err := s.repo.FilterLiveSceneIDs(scenes)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to check the scenes", err)
		}
		if len(live) != len(scenes) {
			return nil, apperrors.ErrWatchLaterSceneNotFound
		}
	}
	if len(markers) > 0 {
		visible, err := s.repo.FilterVisibleMarkerIDs(userID, markers)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to check the markers", err)
		}
		if len(visible) != len(markers) {
			return nil, apperrors.ErrWatchLaterMarkerNotFound
		}
	}
	refs := make([]data.WatchLaterRef, 0, len(scenes)+len(markers))
	for _, id := range scenes {
		refs = append(refs, data.WatchLaterRef{SceneID: id})
	}
	for _, id := range markers {
		refs = append(refs, data.WatchLaterRef{MarkerID: id})
	}
	added, err := s.repo.Add(userID, refs, top, s.maxItems)
	if err != nil {
		if errors.Is(err, data.ErrWatchLaterFull) {
			return nil, apperrors.ErrWatchLaterFull
		}
		return nil, apperrors.NewInternalError("failed to add to the watch later queue", err)
	}
	// Re-adding a watched item marks it unwatched again: publish even when nothing was added
	s.publish(userID)
	return &WatchLaterChange{Changed: added, Skipped: len(refs) - added}, nil
}

// Remove takes scenes and markers out of the queue.
func (s *WatchLaterService) Remove(userID uint, sceneIDs, markerIDs []uint) (*WatchLaterChange, error) {
	scenes := uniqueWatchLaterIDs(sceneIDs)
	markers := uniqueWatchLaterIDs(markerIDs)
	if len(scenes)+len(markers) == 0 {
		return nil, apperrors.ErrWatchLaterEmptyRequest
	}
	if len(scenes)+len(markers) > watchLaterMaxPerRequest {
		return nil, apperrors.ErrWatchLaterTooMany
	}
	refs := make([]data.WatchLaterRef, 0, len(scenes)+len(markers))
	for _, id := range scenes {
		refs = append(refs, data.WatchLaterRef{SceneID: id})
	}
	for _, id := range markers {
		refs = append(refs, data.WatchLaterRef{MarkerID: id})
	}
	removed, err := s.repo.Remove(userID, refs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to remove from the watch later queue", err)
	}
	if removed > 0 {
		s.publish(userID)
	}
	return &WatchLaterChange{Changed: int(removed), Skipped: len(refs) - int(removed)}, nil
}

// RemoveItems takes items out of the queue by item ID (IDs of other users are ignored).
func (s *WatchLaterService) RemoveItems(userID uint, itemIDs []uint) (*WatchLaterChange, error) {
	ids := uniqueWatchLaterIDs(itemIDs)
	if len(ids) == 0 {
		return nil, apperrors.ErrWatchLaterEmptyRequest
	}
	if len(ids) > watchLaterMaxPerRequest {
		return nil, apperrors.ErrWatchLaterTooMany
	}
	removed, err := s.repo.RemoveItems(userID, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to remove from the watch later queue", err)
	}
	if removed > 0 {
		s.publish(userID)
	}
	return &WatchLaterChange{Changed: int(removed), Skipped: len(ids) - int(removed)}, nil
}

// Reorder sets the queue order: itemIDs are the user's items in their new order (the items
// not listed, like hidden ones, follow). IDs of other users are ignored.
func (s *WatchLaterService) Reorder(userID uint, itemIDs []uint) error {
	ids := uniqueWatchLaterIDs(itemIDs)
	if len(ids) == 0 {
		return apperrors.ErrWatchLaterEmptyRequest
	}
	// The whole queue is sent: up to its limit (an unlimited queue: watchLaterMaxReorder)
	limit := watchLaterMaxReorder
	if s.maxItems > 0 {
		limit = max(s.maxItems, watchLaterMaxPerRequest)
	}
	if len(ids) > limit {
		return apperrors.ErrWatchLaterTooMany
	}
	if err := s.repo.Reorder(userID, ids); err != nil {
		return apperrors.NewInternalError("failed to reorder the watch later queue", err)
	}
	s.publish(userID)
	return nil
}

// Clear empties the queue (watchedOnly: only the items marked watched). Returns the number of
// items removed.
func (s *WatchLaterService) Clear(userID uint, watchedOnly bool) (int64, error) {
	var removed int64
	var err error
	if watchedOnly {
		removed, err = s.repo.ClearWatched(userID)
	} else {
		removed, err = s.repo.Clear(userID)
	}
	if err != nil {
		return 0, apperrors.NewInternalError("failed to clear the watch later queue", err)
	}
	if removed > 0 {
		s.publish(userID)
	}
	return removed, nil
}

// autoRemove reports whether the user's items leave the queue once watched (on by default).
func (s *WatchLaterService) autoRemove(userID uint) (bool, error) {
	settings, err := s.settingsRepo.GetByUserID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return true, nil
		}
		return false, err
	}
	return settings.WatchLaterAutoRemove, nil
}

// SceneCompleted handles a scene watched to the end: its item leaves the queue, or is marked
// watched when the user keeps watched items. Nothing happens when the scene is not queued.
func (s *WatchLaterService) SceneCompleted(userID, sceneID uint) error {
	return s.completed(userID, data.WatchLaterRef{SceneID: sceneID})
}

// OnSceneCompleted is SceneCompleted for the watch recording: a failure is logged, never
// returned (the watch itself was recorded).
func (s *WatchLaterService) OnSceneCompleted(userID, sceneID uint) {
	if err := s.SceneCompleted(userID, sceneID); err != nil {
		s.logger.Warn("Failed to update the watch later queue after a completed watch",
			zap.Uint("user_id", userID),
			zap.Uint("scene_id", sceneID),
			zap.Error(err),
		)
	}
}

// MarkerCompleted handles a marker item played to the end of its range, like SceneCompleted.
func (s *WatchLaterService) MarkerCompleted(userID, markerID uint) error {
	return s.completed(userID, data.WatchLaterRef{MarkerID: markerID})
}

func (s *WatchLaterService) completed(userID uint, ref data.WatchLaterRef) error {
	remove, err := s.autoRemove(userID)
	if err != nil {
		return apperrors.NewInternalError("failed to read the settings", err)
	}
	var changed int64
	if remove {
		changed, err = s.repo.Remove(userID, []data.WatchLaterRef{ref})
	} else {
		changed, err = s.repo.MarkWatched(userID, ref, time.Now())
	}
	if err != nil {
		return apperrors.NewInternalError("failed to update the watch later queue", err)
	}
	if changed > 0 {
		s.publish(userID)
	}
	return nil
}

func (s *WatchLaterService) publish(userID uint) {
	if s.eventBus != nil {
		s.eventBus.PublishToUser(userID, SceneEvent{Type: WatchLaterChangedEvent})
	}
}
