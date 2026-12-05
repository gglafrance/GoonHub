package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentSeedHandler serves the seeding rotation, the per-torrent seeding tab and the tracker
// dashboard (docs/TORRENTS.md, "Seeding policies, trackers and RSS").
type TorrentSeedHandler struct {
	Service *core.TorrentSeedService
}

// NewTorrentSeedHandler creates the handler.
func NewTorrentSeedHandler(service *core.TorrentSeedService) *TorrentSeedHandler {
	return &TorrentSeedHandler{Service: service}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentSeedHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	r.Torrents.GET("/trackers", r.Perm(core.PermTorrentsView), h.Trackers)
	r.Torrents.GET("/seeding/preview", r.Perm(core.PermTorrentsPolicies), h.Preview)
	r.Torrents.POST("/seeding/run", r.Perm(core.PermTorrentsPolicies), h.Run)
	r.Torrents.GET("/seeding/log", r.Perm(core.PermTorrentsView), h.Log)
	r.Torrents.GET("/:id/seeding", r.Perm(core.PermTorrentsView), h.TorrentSeeding)
	r.Torrents.PUT("/:id/seeding", r.Perm(core.PermTorrentsPolicies), h.UpdateTorrentSeeding)

	r.Admin.GET("/seeding", r.Perm(core.PermTorrentsPolicies), h.GetSettings)
	r.Admin.PUT("/seeding", r.Perm(core.PermTorrentsPolicies), h.UpdateSettings)
	r.Admin.POST("/seeding/policies", r.Perm(core.PermTorrentsPolicies), h.CreatePolicy)
	r.Admin.PUT("/seeding/policies/:id", r.Perm(core.PermTorrentsPolicies), h.UpdatePolicy)
	r.Admin.DELETE("/seeding/policies/:id", r.Perm(core.PermTorrentsPolicies), h.DeletePolicy)
}

// Trackers answers the tracker dashboard (?days= of history, 90 by default).
func (h *TorrentSeedHandler) Trackers(c *gin.Context) {
	days, _ := strconv.Atoi(c.Query("days"))
	out, err := h.Service.Trackers(middleware.GetAccess(c), days)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Preview answers what the rotation would do now (nothing changes).
func (h *TorrentSeedHandler) Preview(c *gin.Context) {
	out, err := h.Service.Preview(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Run applies the rotation now (even while its switch is off: an explicit request).
func (h *TorrentSeedHandler) Run(c *gin.Context) {
	uid := middleware.GetAccess(c).UserID
	out, err := h.Service.Run(c.Request.Context(), &uid, false)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Log answers the activity log (?torrent_id=, limit, offset).
func (h *TorrentSeedHandler) Log(c *gin.Context) {
	var torrentID *uint
	if v := c.Query("torrent_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			response.Error(c, apperrors.NewValidationError("invalid torrent ID"))
			return
		}
		u := uint(id)
		torrentID = &u
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	out, err := h.Service.Log(torrentID, limit, offset)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// TorrentSeeding answers the seeding tab of a torrent.
func (h *TorrentSeedHandler) TorrentSeeding(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	out, err := h.Service.TorrentSeeding(id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// UpdateTorrentSeeding pins, excludes or re-enables a torrent.
func (h *TorrentSeedHandler) UpdateTorrentSeeding(c *gin.Context) {
	id, ok := parseIDParam(c, "torrent")
	if !ok {
		return
	}
	var req core.TorrentSeedingUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.UpdateTorrentSeeding(c.Request.Context(), middleware.GetAccess(c).UserID, id, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// GetSettings answers the rotation settings and the policies.
func (h *TorrentSeedHandler) GetSettings(c *gin.Context) {
	out, err := h.Service.SettingsView()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// UpdateSettings stores the rotation settings.
func (h *TorrentSeedHandler) UpdateSettings(c *gin.Context) {
	var req core.TorrentSeedSettingsUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if _, err := h.Service.UpdateSettings(middleware.GetAccess(c).UserID, req); err != nil {
		response.Error(c, err)
		return
	}
	h.GetSettings(c)
}

// CreatePolicy adds the policy of a tracker.
func (h *TorrentSeedHandler) CreatePolicy(c *gin.Context) {
	var req core.TorrentSeedPolicyInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.CreatePolicy(req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, out)
}

// UpdatePolicy changes a policy.
func (h *TorrentSeedHandler) UpdatePolicy(c *gin.Context) {
	id, ok := parseIDParam(c, "policy")
	if !ok {
		return
	}
	var req core.TorrentSeedPolicyInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.UpdatePolicy(id, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// DeletePolicy removes the policy of a tracker.
func (h *TorrentSeedHandler) DeletePolicy(c *gin.Context) {
	id, ok := parseIDParam(c, "policy")
	if !ok {
		return
	}
	if err := h.Service.DeletePolicy(id); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}
