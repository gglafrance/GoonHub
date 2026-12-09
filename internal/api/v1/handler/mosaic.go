package handler

import (
	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// MosaicHandler serves the saved mosaics of the signed-in user (docs/MOSAIC.md). Every route
// needs mosaic:use and mosaic:save; all but the deletion need scenes:view too (routes.go).
// Only the owner's mosaics are ever read or changed.
type MosaicHandler struct {
	Service *core.MosaicService
}

func NewMosaicHandler(service *core.MosaicService) *MosaicHandler {
	return &MosaicHandler{Service: service}
}

func mosaicUser(c *gin.Context) (uint, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return 0, false
	}
	return access.UserID, true
}

// List is GET /mosaics: {mosaics, max_per_user, max_tiles}, most recently used first.
func (h *MosaicHandler) List(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	views, err := h.Service.List(userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewMosaicListResponse(views, h.Service.MaxPerUser()))
}

// Get is GET /mosaics/:uuid.
func (h *MosaicHandler) Get(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	view, err := h.Service.Get(userID, c.Param("uuid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewMosaicResponse(view))
}

// Create is POST /mosaics {name, tiles, master_volume, focus_index}: 201 with the mosaic.
func (h *MosaicHandler) Create(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	var req request.MosaicCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	view, err := h.Service.Create(userID, core.MosaicCreateInput{
		Name:         req.Name,
		Tiles:        req.Tiles,
		MasterVolume: req.MasterVolume,
		FocusIndex:   req.FocusIndex,
		Layout:       req.Layout,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewMosaicResponse(view))
}

// Update is PUT /mosaics/:uuid {expected_version, name, tiles, master_volume, focus_index}:
// the mosaic, or 409 MOSAIC_VERSION_CONFLICT when it changed since expected_version.
func (h *MosaicHandler) Update(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	var req request.MosaicUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	view, err := h.Service.Update(userID, c.Param("uuid"), core.MosaicUpdateInput{
		ExpectedVersion: req.ExpectedVersion,
		Name:            req.Name,
		Tiles:           req.Tiles,
		MasterVolume:    req.MasterVolume,
		FocusIndex:      req.FocusIndex,
		Layout:          req.Layout,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewMosaicResponse(view))
}

// AddTiles is POST /mosaics/:uuid/tiles {tiles}: {mosaic, added, skipped}; 400 MOSAIC_FULL
// when they don't fit (nothing added).
func (h *MosaicHandler) AddTiles(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	var req request.MosaicAddTilesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	result, err := h.Service.AddTiles(userID, c.Param("uuid"), req.Tiles)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.MosaicAddTilesResponse{
		Mosaic:  response.NewMosaicResponse(result.Mosaic),
		Added:   result.Added,
		Skipped: result.Skipped,
	})
}

// RemoveTiles is POST /mosaics/:uuid/tiles/remove {keys}: the mosaic.
func (h *MosaicHandler) RemoveTiles(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	var req request.MosaicRemoveTilesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	view, err := h.Service.RemoveTiles(userID, c.Param("uuid"), req.Keys)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewMosaicResponse(view))
}

// Duplicate is POST /mosaics/:uuid/duplicate {name}: 201 with the copy.
func (h *MosaicHandler) Duplicate(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	var req request.MosaicDuplicateRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, apperrors.NewValidationError("invalid request body"))
			return
		}
	}
	view, err := h.Service.Duplicate(userID, c.Param("uuid"), req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewMosaicResponse(view))
}

// Opened is POST /mosaics/:uuid/opened: the mosaic was opened (most recently used first).
func (h *MosaicHandler) Opened(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	if err := h.Service.Opened(userID, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// Delete is DELETE /mosaics/:uuid.
func (h *MosaicHandler) Delete(c *gin.Context) {
	userID, ok := mosaicUser(c)
	if !ok {
		return
	}
	if err := h.Service.Delete(userID, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}
