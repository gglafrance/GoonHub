package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// WatchLaterHandler serves the watch later queue of the signed-in user (docs/WATCH_LATER.md).
// Every route needs watch_later:use; reading and adding need scenes:view too (routes.go).
// Markers need watch_later:markers: without it, marker items are neither listed nor added.
type WatchLaterHandler struct {
	Service *core.WatchLaterService
}

func NewWatchLaterHandler(service *core.WatchLaterService) *WatchLaterHandler {
	return &WatchLaterHandler{Service: service}
}

// canQueueMarkers reports whether the user may queue (and see queued) markers.
func canQueueMarkers(c *gin.Context) bool {
	return middleware.HasPermission(c, core.PermWatchLaterMarkers)
}

// userID returns the signed-in user, answering 401 when there is none.
func watchLaterUser(c *gin.Context) (uint, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return 0, false
	}
	return access.UserID, true
}

// List is GET /watch-later: {items, count, max_items}, in queue order.
func (h *WatchLaterHandler) List(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	entries, err := h.Service.List(userID, canQueueMarkers(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewWatchLaterResponse(entries, h.Service.MaxItems(), fileVisibility(c)))
}

// IDs is GET /watch-later/ids: {scene_ids, marker_ids, count} of the visible items (the "in
// watch later" state of the cards and the nav badge).
func (h *WatchLaterHandler) IDs(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	refs, err := h.Service.Refs(userID, canQueueMarkers(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, refs)
}

// Add is POST /watch-later {scene_ids, marker_ids, position}: {changed, skipped}. Markers need
// watch_later:markers (403).
func (h *WatchLaterHandler) Add(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	var req request.WatchLaterAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if len(req.MarkerIDs) > 0 && !canQueueMarkers(c) {
		response.Error(c, apperrors.NewForbiddenError("adding markers to watch later is not allowed"))
		return
	}
	result, err := h.Service.Add(userID, req.SceneIDs, req.MarkerIDs, req.Position)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

// Remove is POST /watch-later/remove {scene_ids, marker_ids, item_ids}: {changed, skipped}.
func (h *WatchLaterHandler) Remove(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	var req request.WatchLaterRemoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	total := core.WatchLaterChange{}
	if len(req.ItemIDs) > 0 {
		result, err := h.Service.RemoveItems(userID, req.ItemIDs)
		if err != nil {
			response.Error(c, err)
			return
		}
		total.Changed += result.Changed
		total.Skipped += result.Skipped
	}
	if len(req.SceneIDs) > 0 || len(req.MarkerIDs) > 0 || len(req.ItemIDs) == 0 {
		result, err := h.Service.Remove(userID, req.SceneIDs, req.MarkerIDs)
		if err != nil {
			response.Error(c, err)
			return
		}
		total.Changed += result.Changed
		total.Skipped += result.Skipped
	}
	response.OK(c, total)
}

// Reorder is PUT /watch-later/order {item_ids}: the items in their new order (204).
func (h *WatchLaterHandler) Reorder(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	var req request.WatchLaterReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.Reorder(userID, req.ItemIDs); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// Clear is DELETE /watch-later (?watched_only=true: only the items marked watched):
// {removed}.
func (h *WatchLaterHandler) Clear(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	watchedOnly, _ := strconv.ParseBool(c.Query("watched_only"))
	removed, err := h.Service.Clear(userID, watchedOnly)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"removed": removed})
}

// MarkerWatched is POST /watch-later/markers/:markerId/watched: the player reached the end of
// a queued marker; the item leaves the queue or is marked watched (user setting). 204, also
// when the marker is not queued.
func (h *WatchLaterHandler) MarkerWatched(c *gin.Context) {
	userID, ok := watchLaterUser(c)
	if !ok {
		return
	}
	markerID, err := strconv.ParseUint(c.Param("markerId"), 10, 32)
	if err != nil || markerID == 0 {
		response.Error(c, apperrors.NewValidationError("invalid marker ID"))
		return
	}
	if err := h.Service.MarkerCompleted(userID, uint(markerID)); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}
