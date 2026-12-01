package handler

import (
	"fmt"
	"net/http"
	"net/url"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentHandler serves the qBittorrent integration (docs/TORRENTS.md): the torrent pages,
// the Add dialog, the integration settings and the qBittorrent preferences. Features add
// their routes through TorrentRouteModule (torrent_routes.go).
type TorrentHandler struct {
	Service        *core.TorrentService
	AddService     *core.TorrentAddService
	Settings       *core.TorrentSettingsService
	ClientSettings *core.TorrentClientSettingsService
	Integration    *core.TorrentIntegration
	Modules        []TorrentRouteModule
}

// NewTorrentHandler creates the handler.
func NewTorrentHandler(service *core.TorrentService, add *core.TorrentAddService, settings *core.TorrentSettingsService, clientSettings *core.TorrentClientSettingsService, integration *core.TorrentIntegration, modules []TorrentRouteModule) *TorrentHandler {
	return &TorrentHandler{Service: service, AddService: add, Settings: settings, ClientSettings: clientSettings, Integration: integration, Modules: modules}
}

// RequireEnabled answers 409 TORRENTS_DISABLED when the integration is off.
func (h *TorrentHandler) RequireEnabled() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.Integration.Enabled() {
			response.Error(c, apperrors.ErrTorrentsDisabled())
			c.Abort()
			return
		}
		c.Next()
	}
}

// torrentIDs is the body of the bulk actions.
type torrentIDs struct {
	IDs []uint `json:"ids"`
}

// Status answers the integration state (also when disabled: the header hides the Torrents
// entry with it).
func (h *TorrentHandler) Status(c *gin.Context) {
	response.OK(c, h.Integration.Status())
}

// List lists the torrents (?include_removed=true adds those gone from qBittorrent).
func (h *TorrentHandler) List(c *gin.Context) {
	out, err := h.Service.List(middleware.GetAccess(c), c.Query("include_removed") == "true")
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Get answers the details of a torrent.
func (h *TorrentHandler) Get(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Get(c.Request.Context(), middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Files answers the files of a torrent.
func (h *TorrentHandler) Files(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Files(c.Request.Context(), middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Trackers answers the trackers of a torrent (URLs with torrents:trackers, hosts otherwise).
func (h *TorrentHandler) Trackers(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Trackers(c.Request.Context(), middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"trackers": out})
}

// Pieces answers the piece states of a torrent.
func (h *TorrentHandler) Pieces(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.Pieces(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Metainfo downloads the archived .torrent (torrents:trackers).
func (h *TorrentHandler) Metainfo(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	raw, name, err := h.Service.Metainfo(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(name)))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/x-bittorrent", raw)
}

// action returns the handler of a simple bulk action ({ids}).
func (h *TorrentHandler) action(action core.TorrentAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req torrentIDs
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, apperrors.NewValidationError("invalid request body"))
			return
		}
		access := middleware.GetAccess(c)
		if err := h.Service.Act(c.Request.Context(), access.UserID, action, req.IDs); err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"ok": true})
	}
}

// SetFilePriority sets the priority of files: {indexes, priority}.
func (h *TorrentHandler) SetFilePriority(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req struct {
		Indexes  []int `json:"indexes"`
		Priority *int  `json:"priority"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Priority == nil {
		response.Error(c, apperrors.NewValidationError("invalid request body: indexes and priority are required"))
		return
	}
	if err := h.Service.SetFilePriority(c.Request.Context(), id, req.Indexes, *req.Priority); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// SetCategory sets the category of torrents: {ids, category}.
func (h *TorrentHandler) SetCategory(c *gin.Context) {
	var req struct {
		IDs      []uint `json:"ids"`
		Category string `json:"category"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.SetCategory(c.Request.Context(), req.IDs, req.Category); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// ChangeTags adds and removes tags on torrents: {ids, add, remove}.
func (h *TorrentHandler) ChangeTags(c *gin.Context) {
	var req struct {
		IDs    []uint   `json:"ids"`
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.ChangeTags(c.Request.Context(), req.IDs, req.Add, req.Remove); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// SetShareLimits sets the share limits of torrents.
func (h *TorrentHandler) SetShareLimits(c *gin.Context) {
	var req struct {
		IDs []uint `json:"ids"`
		core.TorrentShareLimits
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.SetShareLimits(c.Request.Context(), req.IDs, req.TorrentShareLimits); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Delete removes torrents from qBittorrent: {ids, delete_files, confirm}. Files are kept
// unless delete_files (torrents:delete_files and confirm).
func (h *TorrentHandler) Delete(c *gin.Context) {
	var req core.TorrentDeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.Delete(c.Request.Context(), middleware.GetAccess(c), req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}
