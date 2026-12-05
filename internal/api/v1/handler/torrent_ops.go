package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentOpsHandler serves the ops feature of the qBittorrent integration (docs/TORRENTS.md,
// "Health, bulk actions, disk guard, throttling, notifications"): the health page and its
// repairs, the bulk endpoint of the list, the free space of the mapped storage paths, the
// toast settings and Settings > Torrents > Operations.
type TorrentOpsHandler struct {
	Health   *core.TorrentHealthService
	Bulk     *core.TorrentBulkService
	Disk     *core.TorrentDiskService
	Throttle *core.TorrentThrottleService
	Notify   *core.TorrentNotifyService
	Settings *core.TorrentOpsSettingsService
}

// NewTorrentOpsHandler creates the handler.
func NewTorrentOpsHandler(health *core.TorrentHealthService, bulk *core.TorrentBulkService, disk *core.TorrentDiskService,
	throttle *core.TorrentThrottleService, notify *core.TorrentNotifyService, settings *core.TorrentOpsSettingsService) *TorrentOpsHandler {
	return &TorrentOpsHandler{Health: health, Bulk: bulk, Disk: disk, Throttle: throttle, Notify: notify, Settings: settings}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentOpsHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	r.Torrents.GET("/health", r.Perm(core.PermTorrentsHealth), h.HealthSummary)
	r.Torrents.GET("/health/items", r.Perm(core.PermTorrentsHealth), h.HealthItems)
	r.Torrents.POST("/health/run", r.Perm(core.PermTorrentsHealth), h.HealthRun)
	r.Torrents.POST("/health/repair", r.Perm(core.PermTorrentsHealth), h.HealthRepair)
	r.Torrents.POST("/bulk", r.AnyPerm(core.PermTorrentsManage, core.PermTorrentsDelete), h.BulkAction)
	r.Torrents.GET("/disk", r.AnyPerm(core.PermTorrentsAdd, core.PermTorrentsHealth, core.PermTorrentsPolicies), h.DiskStatus)
	r.Torrents.POST("/disk/release", r.Perm(core.PermTorrentsPolicies), h.DiskRelease)
	r.Torrents.GET("/notifications", r.Perm(core.PermTorrentsView), h.NotifySettings)

	r.Admin.GET("/ops-settings", r.Perm(core.PermTorrentsPolicies), h.GetSettings)
	r.Admin.PUT("/ops-settings", r.Perm(core.PermTorrentsPolicies), h.UpdateSettings)
}

// HealthSummary answers the counts of the last check, the orphan scan and the disk space.
func (h *TorrentOpsHandler) HealthSummary(c *gin.Context) {
	out, err := h.Health.Summary(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// HealthItems answers a page of the items of a kind (?kind=&q=&offset=&limit=).
func (h *TorrentOpsHandler) HealthItems(c *gin.Context) {
	offset, _ := strconv.Atoi(c.Query("offset"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	out, err := h.Health.Items(middleware.GetAccess(c), c.Query("kind"), c.Query("q"), offset, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// HealthRun queues a check ({orphans: true} also scans the orphan files).
func (h *TorrentOpsHandler) HealthRun(c *gin.Context) {
	var req struct {
		Orphans bool `json:"orphans"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := h.Health.RunNow(req.Orphans); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"queued": true})
}

// HealthRepair runs a repair action on health items.
func (h *TorrentOpsHandler) HealthRepair(c *gin.Context) {
	var req core.TorrentHealthRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Health.Repair(c.Request.Context(), middleware.GetAccess(c).UserID, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// BulkAction runs one action on many torrents, with per-torrent results.
func (h *TorrentOpsHandler) BulkAction(c *gin.Context) {
	var req core.TorrentBulkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Bulk.Run(c.Request.Context(), middleware.GetAccess(c), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// DiskStatus answers the free space of the mapped storage paths and the disk settings.
func (h *TorrentOpsHandler) DiskStatus(c *gin.Context) {
	out, err := h.Disk.Status(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// DiskRelease starts the torrents the disk guard stopped ({storage_path_id} or all).
func (h *TorrentOpsHandler) DiskRelease(c *gin.Context) {
	var req struct {
		StoragePathID *uint `json:"storage_path_id"`
	}
	_ = c.ShouldBindJSON(&req)
	n, err := h.Disk.Release(c.Request.Context(), req.StoragePathID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"started": n})
}

// NotifySettings answers which torrent toasts the app shows.
func (h *TorrentOpsHandler) NotifySettings(c *gin.Context) {
	response.OK(c, h.Notify.Settings())
}

// opsSettingsResponse is GET/PUT /admin/torrents/ops-settings.
type opsSettingsResponse struct {
	Settings core.TorrentOpsConfig      `json:"settings"`
	Defaults core.TorrentOpsConfig      `json:"defaults"`
	Throttle core.TorrentThrottleStatus `json:"throttle"`
	// Warning: saved, but the alternative limits could not be written to qBittorrent
	Warning string `json:"warning,omitempty"`
}

// GetSettings answers the ops settings and the throttling state.
func (h *TorrentOpsHandler) GetSettings(c *gin.Context) {
	response.OK(c, opsSettingsResponse{Settings: h.Settings.Config(), Defaults: core.DefaultTorrentOpsConfig(), Throttle: h.Throttle.Status(c.Request.Context())})
}

// UpdateSettings saves the ops settings; with the throttling on, the alternative speed
// limits are written to qBittorrent's preferences.
func (h *TorrentOpsHandler) UpdateSettings(c *gin.Context) {
	cfg := h.Settings.Config()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	saved, err := h.Settings.Update(cfg, middleware.GetAccess(c).UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	out := opsSettingsResponse{Settings: saved, Defaults: core.DefaultTorrentOpsConfig()}
	if saved.ThrottleEnabled {
		if err := h.Throttle.ApplyAltLimits(c.Request.Context(), saved); err != nil {
			out.Warning = "saved, but the alternative speed limits could not be written to qBittorrent: " + err.Error()
		}
	}
	out.Throttle = h.Throttle.Status(c.Request.Context())
	response.OK(c, out)
}
