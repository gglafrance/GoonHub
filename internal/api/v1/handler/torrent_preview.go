package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentPreviewHandler serves the previews of the torrents (docs/TORRENTS.md, "Previews"):
// images first, gallery, resized images, video peeks, settings.
type TorrentPreviewHandler struct {
	Service *core.TorrentPreviewService
}

// NewTorrentPreviewHandler creates the handler.
func NewTorrentPreviewHandler(service *core.TorrentPreviewService) *TorrentPreviewHandler {
	return &TorrentPreviewHandler{Service: service}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentPreviewHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	preview := r.Perm(core.PermTorrentsPreview)
	r.Torrents.GET("/preview-summary", preview, h.Summary)
	r.Torrents.GET("/:id/preview", preview, h.View)
	r.Torrents.POST("/:id/preview/start", preview, h.Start)
	r.Torrents.POST("/:id/preview/done", preview, h.Done)
	r.Torrents.GET("/:id/preview/images/:index", preview, h.Image)
	r.Torrents.GET("/:id/preview/peeks", preview, h.Peeks)
	r.Torrents.POST("/:id/preview/peeks/:index", preview, h.Peek)
	r.Torrents.DELETE("/:id/preview/peeks/:index", preview, h.CancelPeek)
	r.Torrents.GET("/:id/preview/peeks/:index/frames/:n", preview, h.Frame)
	r.Torrents.POST("/:id/preview/peeks/:index/discard", preview, h.Discard)

	r.Admin.GET("/preview-settings", r.AnyPerm(core.PermTorrentsIntegration, core.PermTorrentsPreview), h.GetSettings)
	r.Admin.PUT("/preview-settings", r.Perm(core.PermTorrentsIntegration), h.UpdateSettings)
}

// parsePreviewIndexParam reads a non-negative integer path parameter.
func parsePreviewIndexParam(c *gin.Context, name string) (int, bool) {
	v, err := strconv.Atoi(c.Param(name))
	if err != nil || v < 0 {
		response.Error(c, apperrors.NewValidationError("invalid "+name))
		return 0, false
	}
	return v, true
}

// Summary answers the image counts of the torrents (list icon).
func (h *TorrentPreviewHandler) Summary(c *gin.Context) {
	out, err := h.Service.ImageCounts()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// View answers the gallery of a torrent.
func (h *TorrentPreviewHandler) View(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.View(c.Request.Context(), middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Start raises the images of a torrent ("Fetch previews").
func (h *TorrentPreviewHandler) Start(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.StartImages(c.Request.Context(), middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Done ends the images session: {selected?}.
func (h *TorrentPreviewHandler) Done(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req core.TorrentPreviewDoneRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, apperrors.NewValidationError("invalid request body"))
			return
		}
	}
	out, err := h.Service.Done(c.Request.Context(), middleware.GetAccess(c), id, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Image serves the resized image of an image file of the torrent (?size=thumb|large).
func (h *TorrentPreviewHandler) Image(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	index, ok := parsePreviewIndexParam(c, "index")
	if !ok {
		return
	}
	path, err := h.Service.ImageFile(c.Request.Context(), id, index, c.Query("size"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Type", "image/webp")
	c.Header("Cache-Control", "private, max-age=86400")
	c.File(path)
}

// Peeks answers the peeks of a torrent by file index.
func (h *TorrentPreviewHandler) Peeks(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Peeks(id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Peek queues the peek of a video file.
func (h *TorrentPreviewHandler) Peek(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	index, ok := parsePreviewIndexParam(c, "index")
	if !ok {
		return
	}
	out, err := h.Service.RequestPeek(c.Request.Context(), middleware.GetAccess(c), id, index)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// CancelPeek cancels or forgets a peek (the data on disk is kept).
func (h *TorrentPreviewHandler) CancelPeek(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	index, ok := parsePreviewIndexParam(c, "index")
	if !ok {
		return
	}
	if err := h.Service.CancelPeek(c.Request.Context(), id, index); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Frame serves a frame of a ready peek.
func (h *TorrentPreviewHandler) Frame(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	index, ok := parsePreviewIndexParam(c, "index")
	if !ok {
		return
	}
	n, ok := parsePreviewIndexParam(c, "n")
	if !ok {
		return
	}
	path, err := h.Service.PeekFrame(id, index, n)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Type", "image/webp")
	c.Header("Cache-Control", "private, no-cache")
	c.File(path)
}

// Discard deletes the partial file of a peek: {confirm: true}.
func (h *TorrentPreviewHandler) Discard(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	index, ok := parsePreviewIndexParam(c, "index")
	if !ok {
		return
	}
	var req core.TorrentPeekDiscardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.DiscardPeek(c.Request.Context(), middleware.GetAccess(c), id, index, req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// GetSettings answers the preview settings and the cache usage.
func (h *TorrentPreviewHandler) GetSettings(c *gin.Context) {
	response.OK(c, h.Service.SettingsView())
}

// UpdateSettings stores the preview settings.
func (h *TorrentPreviewHandler) UpdateSettings(c *gin.Context) {
	var req core.TorrentPreviewSettingsUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.UpdateSettings(middleware.GetAccess(c).UserID, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}
