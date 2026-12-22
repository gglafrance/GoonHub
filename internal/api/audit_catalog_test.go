package api

import (
	"net/http"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/handler"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// registeredRoutes registers every route (nil handlers: never called) and returns the
// "METHOD /pattern" keys.
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	extras := RouterExtras{
		Audit:          core.NewAuditService(nil, config.AuditConfig{Enabled: true}, nil, zap.NewNop()),
		AuditConfig:    config.AuditConfig{Enabled: true},
		AuditHandler:   &handler.AuditHandler{},
		WebhookHandler: &handler.WebhookHandler{},
		// Tracklists (docs/TRACKLISTS.md)
		TracklistHandler: &handler.TracklistHandler{},
		// Integrity check (docs/INTEGRITY_CHECK.md)
		IntegrityHandler: &handler.IntegrityHandler{},
		// qBittorrent integration with every route module (docs/TORRENTS.md)
		TorrentHandler: &handler.TorrentHandler{Modules: []handler.TorrentRouteModule{
			&handler.TorrentLinkHandler{}, &handler.TorrentOpsHandler{}, &handler.TorrentSeedHandler{},
			&handler.TorrentRSSHandler{}, &handler.TorrentPreviewHandler{}, &handler.TorrentIndexerHandler{},
		}},
		// Friends activity feed (docs/ACTIVITY_FEED.md)
		FeedHandler: &handler.FeedHandler{},
		// Saved mosaics (docs/MOSAIC.md)
		MosaicHandler: &handler.MosaicHandler{},
		SwipeHandler:  &handler.SwipeHandler{},
		// PMV generator (docs/PMV.md)
		PMVHandler: &handler.PMVHandler{},
		// Library map (docs/LIBRARY_MAP.md)
		LibraryMapHandler: &handler.LibraryMapHandler{},
		// Duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md)
		DuelHandler:     &handler.DuelHandler{},
		TierListHandler: &handler.TierListHandler{},
		// TV channels (docs/TV_CHANNELS.md)
		TVHandler: &handler.TVHandler{},
	}
	// 32 handlers up to libraryHealthHandler, then the optional ones (non-nil: their routes
	// are registered)
	// auth and settings handlers with their optional parts (sessions, appearance) so their
	// routes are registered too
	authH := &handler.AuthHandler{Sessions: &handler.SessionHandler{}}
	settingsH := &handler.SettingsHandler{Appearance: &core.AppearanceService{}}
	RegisterRoutes(r,
		nil, authH, settingsH, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil,
		&handler.WorkerHandler{}, nil, nil, &handler.TogetherHandler{}, nil, &handler.MessageHandler{},
		&handler.WatchLaterHandler{}, &handler.InviteHandler{},
		nil, nil, &logging.Logger{Logger: zap.NewNop()}, middleware.NewIPRateLimiter(1, 1), extras)
	out := map[string]bool{}
	for _, ri := range r.Routes() {
		out[middleware.AuditRouteKey(ri.Method, ri.Path)] = true
	}
	return out
}

// Every catalog route and exclusion is a registered route (a renamed route would silently
// fall back to a generic entry), and every action is in the core action catalog.
func TestAuditRouteCatalogMatchesRoutes(t *testing.T) {
	routes := registeredRoutes(t)
	for key, spec := range auditRoutes {
		if !routes[key] {
			t.Errorf("audit catalog route %q is not registered", key)
		}
		if _, ok := core.LookupAuditAction(spec.Action); !ok {
			t.Errorf("audit catalog route %q: action %q missing from the core catalog", key, spec.Action)
		}
		if spec.IDParam != "" && spec.IDsField != "" {
			t.Errorf("audit catalog route %q: both IDParam and IDsField", key)
		}
	}
	for _, key := range auditExcludedRoutes {
		if !routes[key] {
			t.Errorf("excluded route %q is not registered", key)
		}
		if _, ok := auditRoutes[key]; ok {
			t.Errorf("route %q is both in the catalog and excluded", key)
		}
	}
	for _, key := range []string{"GET /api/v1/audit", "GET /api/v1/audit/facets", "GET /api/v1/audit/export", "GET /api/v1/audit/:id"} {
		if !routes[key] {
			t.Errorf("audit route %q not registered", key)
		}
	}
}

// Every mutating route of the qBittorrent integration (foundation and route modules) has a
// catalog line or an exclusion: no torrent action falls back to a generic entry.
func TestAuditCatalogCoversTorrentRoutes(t *testing.T) {
	excluded := map[string]bool{}
	for _, key := range auditExcludedRoutes {
		excluded[key] = true
	}
	n := 0
	for key := range registeredRoutes(t) {
		method, path, _ := strings.Cut(key, " ")
		if method == http.MethodGet || method == http.MethodHead {
			continue
		}
		if !strings.HasPrefix(path, v1+"/torrents") && !strings.HasPrefix(path, v1+"/admin/torrents") {
			continue
		}
		n++
		spec, ok := auditRoutes[key]
		if !ok && !excluded[key] {
			t.Errorf("torrent route %q has no audit catalog line", key)
			continue
		}
		if ok && !strings.HasPrefix(spec.Action, "torrent.") {
			t.Errorf("torrent route %q: action %q outside the torrent category", key, spec.Action)
		}
	}
	if n == 0 {
		t.Fatal("no torrent route registered")
	}
}

// The sensitive deletions of media files all have an explicit catalog entry.
func TestAuditCatalogCoversMediaDeletions(t *testing.T) {
	for _, key := range []string{
		http.MethodDelete + " " + v1 + "/admin/trash/:id",
		http.MethodPost + " " + v1 + "/admin/trash/delete-bulk",
		http.MethodDelete + " " + v1 + "/admin/trash",
		http.MethodDelete + " " + v1 + "/explorer/bulk/scenes",
		http.MethodPost + " " + v1 + "/admin/duplicates/copies/:id/delete-file",
		http.MethodPost + " " + v1 + "/admin/duplicates/copies/delete-files-bulk",
		http.MethodPost + " " + v1 + "/admin/duplicates/copies/scenes/:id/keep",
		http.MethodPost + " " + v1 + "/admin/duplicates/:id/resolve",
		http.MethodPost + " " + v1 + "/torrents/delete",
		http.MethodPost + " " + v1 + "/torrents/bulk",
		http.MethodPost + " " + v1 + "/torrents/:id/preview/peeks/:index/discard",
	} {
		spec, ok := auditRoutes[key]
		if !ok {
			t.Errorf("%s missing from the audit catalog", key)
			continue
		}
		a, _ := core.LookupAuditAction(spec.Action)
		if a.Severity != "critical" && a.Severity != "warning" {
			t.Errorf("%s: severity %s", key, a.Severity)
		}
	}
}
