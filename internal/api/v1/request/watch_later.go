package request

// Watch later queue requests (docs/WATCH_LATER.md).

// WatchLaterAddRequest is POST /watch-later: scenes and/or markers to queue, at the top or the
// bottom ("" = the user's setting).
type WatchLaterAddRequest struct {
	SceneIDs  []uint `json:"scene_ids"`
	MarkerIDs []uint `json:"marker_ids"`
	Position  string `json:"position"`
}

// WatchLaterRemoveRequest is POST /watch-later/remove: scenes, markers and/or items (by item
// ID) to take out of the queue.
type WatchLaterRemoveRequest struct {
	SceneIDs  []uint `json:"scene_ids"`
	MarkerIDs []uint `json:"marker_ids"`
	ItemIDs   []uint `json:"item_ids"`
}

// WatchLaterReorderRequest is PUT /watch-later/order: the item IDs in their new order.
type WatchLaterReorderRequest struct {
	ItemIDs []uint `json:"item_ids" binding:"required"`
}
