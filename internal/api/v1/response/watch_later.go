package response

import (
	"time"

	"goonhub/internal/core"
)

// WatchLaterItemResponse is an item of the watch later queue (docs/WATCH_LATER.md): its scene
// (the marker's scene for a marker item, redacted like every scene payload) and, for a marker
// item, the marker.
type WatchLaterItemResponse struct {
	ID        uint                   `json:"id"`
	Kind      string                 `json:"kind"`
	Position  int                    `json:"position"`
	AddedAt   time.Time              `json:"added_at"`
	WatchedAt *time.Time             `json:"watched_at"`
	Scene     SceneListItem          `json:"scene"`
	Marker    *core.WatchLaterMarker `json:"marker"`
}

// WatchLaterResponse is GET /watch-later: the visible items in queue order.
type WatchLaterResponse struct {
	Items []WatchLaterItemResponse `json:"items"`
	Count int                      `json:"count"`
	// MaxItems is the size limit of the queue (0 = no limit)
	MaxItems int `json:"max_items"`
}

// NewWatchLaterResponse converts the queue items, scenes redacted with vis.
func NewWatchLaterResponse(entries []core.WatchLaterEntry, maxItems int, vis FileVisibility) WatchLaterResponse {
	items := make([]WatchLaterItemResponse, len(entries))
	for i, entry := range entries {
		items[i] = WatchLaterItemResponse{
			ID:        entry.ID,
			Kind:      entry.Kind,
			Position:  entry.Position,
			AddedAt:   entry.AddedAt,
			WatchedAt: entry.WatchedAt,
			Scene:     ToSceneListItemWithFields(entry.Scene, SceneModelFields, vis),
			Marker:    entry.Marker,
		}
	}
	return WatchLaterResponse{Items: items, Count: len(items), MaxItems: maxItems}
}
