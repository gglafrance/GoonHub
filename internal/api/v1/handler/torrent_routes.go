package handler

import (
	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/infrastructure/qbittorrent"

	"github.com/gin-gonic/gin"
)

// TorrentRoutes are the route groups given to the torrent route modules.
type TorrentRoutes struct {
	// Torrents is /api/v1/torrents: signed in, integration enabled (409 TORRENTS_DISABLED
	// otherwise). Use the param name ":id" for a torrent id (gin refuses two param names at
	// the same place); static segments ("health", "rss", "scenes/:sceneId"...) are fine.
	Torrents *gin.RouterGroup
	// Admin is /api/v1/admin/torrents: signed in, works while the integration is disabled
	// (settings).
	Admin *gin.RouterGroup
	// Perm and AnyPerm are middleware.RequirePermission and RequireAnyPermission.
	Perm    func(permission string) gin.HandlerFunc
	AnyPerm func(permissions ...string) gin.HandlerFunc
}

// TorrentRouteModule is a feature of the integration adding its own routes (docs/TORRENTS.md,
// "Extension points"): implement it on the feature handler and add the handler to
// provideTorrentRouteModules in internal/wire/wire.go.
type TorrentRouteModule interface {
	RegisterTorrentRoutes(r TorrentRoutes)
}

// RegisterTorrentRoutes registers the torrent routes on the signed-in group, then those of
// the modules.
func (h *TorrentHandler) RegisterTorrentRoutes(protected *gin.RouterGroup) {
	perm := middleware.RequirePermission
	anyPerm := middleware.RequireAnyPermission

	// The state of the integration (the header hides the entry when disabled)
	protected.GET("/torrents/status", perm(core.PermTorrentsView), h.Status)

	t := protected.Group("/torrents", h.RequireEnabled(), InteractiveQBittorrent())
	{
		t.GET("", perm(core.PermTorrentsView), h.List)
		t.GET("/add-options", perm(core.PermTorrentsAdd), h.AddOptions)
		t.POST("/inspect", perm(core.PermTorrentsAdd), h.Inspect)
		t.POST("/add", perm(core.PermTorrentsAdd), h.Add)

		t.POST("/start", perm(core.PermTorrentsManage), h.action(core.TorrentActionStart))
		t.POST("/stop", perm(core.PermTorrentsManage), h.action(core.TorrentActionStop))
		t.POST("/recheck", perm(core.PermTorrentsManage), h.action(core.TorrentActionRecheck))
		t.POST("/reannounce", perm(core.PermTorrentsManage), h.action(core.TorrentActionReannounce))
		t.POST("/toggle-sequential", perm(core.PermTorrentsManage), h.action(core.TorrentActionSequential))
		t.POST("/toggle-first-last", perm(core.PermTorrentsManage), h.action(core.TorrentActionFirstLast))
		t.POST("/category", perm(core.PermTorrentsManage), h.SetCategory)
		t.POST("/tags", perm(core.PermTorrentsManage), h.ChangeTags)
		t.POST("/share-limits", perm(core.PermTorrentsManage), h.SetShareLimits)
		t.POST("/delete", perm(core.PermTorrentsDelete), h.Delete)

		t.GET("/category-list", perm(core.PermTorrentsView), h.ListCategories)
		t.POST("/category-list", perm(core.PermTorrentsManage), h.CreateCategory)
		t.PUT("/category-list", perm(core.PermTorrentsManage), h.EditCategory)
		t.POST("/category-list/delete", perm(core.PermTorrentsManage), h.RemoveCategories)
		t.GET("/tag-list", perm(core.PermTorrentsView), h.ListTags)
		t.POST("/tag-list", perm(core.PermTorrentsManage), h.CreateTags)
		t.POST("/tag-list/delete", perm(core.PermTorrentsManage), h.DeleteTags)

		t.GET("/:id", perm(core.PermTorrentsView), h.Get)
		t.GET("/:id/files", perm(core.PermTorrentsView), h.Files)
		t.PUT("/:id/files/priority", perm(core.PermTorrentsManage), h.SetFilePriority)
		t.GET("/:id/trackers", perm(core.PermTorrentsView), h.Trackers)
		t.GET("/:id/pieces", perm(core.PermTorrentsView), h.Pieces)
		t.GET("/:id/metainfo", perm(core.PermTorrentsTrackers), h.Metainfo)
	}

	admin := protected.Group("/admin/torrents", InteractiveQBittorrent())
	{
		admin.GET("/settings", perm(core.PermTorrentsIntegration), h.GetSettings)
		admin.PUT("/settings", perm(core.PermTorrentsIntegration), h.UpdateSettings)
		admin.POST("/settings/test", perm(core.PermTorrentsIntegration), h.TestSettings)
		admin.GET("/preferences", perm(core.PermTorrentsClientSettings), h.RequireEnabled(), h.GetPreferences)
		admin.PATCH("/preferences", perm(core.PermTorrentsClientSettings), h.RequireEnabled(), h.SetPreferences)
	}

	routes := TorrentRoutes{Torrents: t, Admin: admin, Perm: perm, AnyPerm: anyPerm}
	for _, m := range h.Modules {
		m.RegisterTorrentRoutes(routes)
	}
}

// InteractiveQBittorrent marks the requests to qBittorrent made while serving the request as
// user facing: the client's limiter serves them before the background work (docs/TORRENTS.md,
// "Load on qBittorrent").
func InteractiveQBittorrent() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(qbittorrent.Interactive(c.Request.Context()))
		c.Next()
	}
}
