package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// Bulk O (docs/MOSAIC.md, "O all"): one O on each of a few scenes in one transaction, and its
// undo. Same rules as the single O (the signed-in user's own counts), plus scenes:view on the
// routes and only live scenes changed.

type jizzBulkCount struct {
	SceneID uint `json:"scene_id"`
	Count   int  `json:"count"`
}

type jizzBulkResponse struct {
	// JizzedAt names the O for the undo (RFC 3339, microseconds)
	JizzedAt string          `json:"jizzed_at"`
	Counts   []jizzBulkCount `json:"counts"`
	Applied  []uint          `json:"applied"`
	Skipped  []uint          `json:"skipped"`
}

func newJizzBulkResponse(r *core.JizzBulkResult) jizzBulkResponse {
	counts := make([]jizzBulkCount, 0, len(r.Applied))
	for _, id := range r.Applied {
		counts = append(counts, jizzBulkCount{SceneID: id, Count: r.Counts[id]})
	}
	return jizzBulkResponse{
		JizzedAt: r.JizzedAt.UTC().Format(time.RFC3339Nano),
		Counts:   counts,
		Applied:  r.Applied,
		Skipped:  r.Skipped,
	}
}

func jizzUser(c *gin.Context) (uint, bool) {
	payload, err := middleware.GetUserFromContext(c)
	if err != nil || payload == nil {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return 0, false
	}
	return payload.UserID, true
}

// JizzBulk is POST /scenes/jizzed/bulk {scene_ids}: {jizzed_at, counts: [{scene_id, count}],
// applied, skipped} (skipped: scenes gone or trashed).
func (h *InteractionHandler) JizzBulk(c *gin.Context) {
	userID, ok := jizzUser(c)
	if !ok {
		return
	}
	var req request.JizzBulkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	result, err := h.Service.IncrementJizzedBulk(userID, req.SceneIDs)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, newJizzBulkResponse(result))
}

// UndoJizzBulk is POST /scenes/jizzed/bulk/undo {scene_ids, jizzed_at}: removes exactly the O
// of that bulk O; same answer (counts after the undo, skipped: nothing to undo).
func (h *InteractionHandler) UndoJizzBulk(c *gin.Context) {
	userID, ok := jizzUser(c)
	if !ok {
		return
	}
	var req request.JizzBulkUndoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	result, err := h.Service.UndoJizzedBulk(userID, req.SceneIDs, req.JizzedAt)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, newJizzBulkResponse(result))
}
