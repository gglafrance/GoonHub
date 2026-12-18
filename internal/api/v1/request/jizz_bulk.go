package request

import "time"

// JizzBulkRequest is POST /scenes/jizzed/bulk: one O on each scene (the "O all" of a mosaic).
type JizzBulkRequest struct {
	SceneIDs []uint `json:"scene_ids"`
}

// JizzBulkUndoRequest is POST /scenes/jizzed/bulk/undo: the O of a bulk O, named by its time.
type JizzBulkUndoRequest struct {
	SceneIDs []uint    `json:"scene_ids"`
	JizzedAt time.Time `json:"jizzed_at"`
}
