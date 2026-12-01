package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentLinkHandler serves the link feature of the qBittorrent integration (docs/TORRENTS.md,
// "Linking, adoption and import"): the Library tab, linking jobs, adoption, the scene Source
// tab and the link settings.
type TorrentLinkHandler struct {
	Service *core.TorrentLinkService
}

// NewTorrentLinkHandler creates the handler.
func NewTorrentLinkHandler(service *core.TorrentLinkService) *TorrentLinkHandler {
	return &TorrentLinkHandler{Service: service}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentLinkHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	r.Torrents.GET("/:id/library", r.Perm(core.PermTorrentsView), h.Library)
	r.Torrents.POST("/:id/link/run", r.Perm(core.PermTorrentsLink), h.RunLink)
	r.Torrents.POST("/:id/files/verify", r.Perm(core.PermTorrentsLink), h.Verify)
	r.Torrents.POST("/:id/files/link", r.Perm(core.PermTorrentsLink), h.LinkFile)
	r.Torrents.POST("/:id/files/unlink", r.Perm(core.PermTorrentsLink), h.Unlink)
	r.Torrents.POST("/:id/adopt", r.Perm(core.PermTorrentsLink), h.Adopt)
	r.Torrents.GET("/link/backfill", r.Perm(core.PermTorrentsLink), h.BackfillStatus)
	r.Torrents.POST("/link/backfill", r.Perm(core.PermTorrentsLink), h.StartBackfill)
	r.Torrents.POST("/link/backfill/cancel", r.Perm(core.PermTorrentsLink), h.CancelBackfill)
	r.Torrents.GET("/scenes/:id/source", r.Perm(core.PermTorrentsView), h.SceneSource)
	r.Admin.GET("/link-settings", r.Perm(core.PermTorrentsLink), h.GetSettings)
	r.Admin.PUT("/link-settings", r.Perm(core.PermTorrentsLink), h.SaveSettings)
}

// Library answers the per-file link state of a torrent.
func (h *TorrentLinkHandler) Library(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Library(middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// RunLink queues a link pass: {deep, recheck}.
func (h *TorrentLinkHandler) RunLink(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req struct {
		Deep    bool `json:"deep"`
		Recheck bool `json:"recheck"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, apperrors.NewValidationError("invalid request body"))
			return
		}
	}
	task, err := h.Service.RunLink(id, req.Deep, req.Recheck)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"task": task})
}

// Verify queues a piece verification: {indexes, level}.
func (h *TorrentLinkHandler) Verify(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req struct {
		Indexes []int  `json:"indexes"`
		Level   string `json:"level"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body: indexes and level are required"))
		return
	}
	task, err := h.Service.Verify(id, req.Indexes, req.Level)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"task": task})
}

// LinkFile links a file to a scene by hand: {index, scene_id}.
func (h *TorrentLinkHandler) LinkFile(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req struct {
		Index   *int `json:"index"`
		SceneID uint `json:"scene_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Index == nil || req.SceneID == 0 {
		response.Error(c, apperrors.NewValidationError("invalid request body: index and scene_id are required"))
		return
	}
	file, err := h.Service.LinkManual(middleware.GetAccess(c), id, *req.Index, req.SceneID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"file": file})
}

// Unlink removes links: {indexes}.
func (h *TorrentLinkHandler) Unlink(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req struct {
		Indexes []int `json:"indexes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body: indexes are required"))
		return
	}
	n, err := h.Service.Unlink(id, req.Indexes)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"unlinked": n})
}

// Adopt plans (dry_run) or applies the adoption of library files by a torrent.
func (h *TorrentLinkHandler) Adopt(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req core.TorrentAdoptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	plan, err := h.Service.Adopt(c.Request.Context(), middleware.GetAccess(c), id, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, plan)
}

// BackfillStatus answers the state of the backfill.
func (h *TorrentLinkHandler) BackfillStatus(c *gin.Context) {
	response.OK(c, h.Service.BackfillStatus())
}

// StartBackfill starts the backfill: {deep, recheck}.
func (h *TorrentLinkHandler) StartBackfill(c *gin.Context) {
	var req struct {
		Deep    bool `json:"deep"`
		Recheck bool `json:"recheck"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, apperrors.NewValidationError("invalid request body"))
			return
		}
	}
	st, err := h.Service.StartBackfill(req.Deep, req.Recheck)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, st)
}

// CancelBackfill stops the backfill.
func (h *TorrentLinkHandler) CancelBackfill(c *gin.Context) {
	response.OK(c, h.Service.CancelBackfill())
}

// SceneSource answers the torrents holding the files of a scene.
func (h *TorrentLinkHandler) SceneSource(c *gin.Context) {
	sceneID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || sceneID == 0 {
		response.Error(c, apperrors.NewValidationError("invalid scene ID"))
		return
	}
	items, err := h.Service.SceneSource(c.Request.Context(), middleware.GetAccess(c), uint(sceneID))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"torrents": items})
}

// GetSettings answers the link settings.
func (h *TorrentLinkHandler) GetSettings(c *gin.Context) {
	out, err := h.Service.GetSettings()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// SaveSettings saves the link settings.
func (h *TorrentLinkHandler) SaveSettings(c *gin.Context) {
	var req core.TorrentLinkSettingsView
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	access := middleware.GetAccess(c)
	userID := uint(0)
	if access != nil {
		userID = access.UserID
	}
	out, err := h.Service.SaveSettings(userID, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}
