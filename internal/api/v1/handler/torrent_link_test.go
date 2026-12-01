package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// The link routes mount next to the foundation routes without a gin conflict, answer
// TORRENTS_DISABLED while the integration is off and check their permissions.
func TestTorrentLinkRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := &stubQBSettings{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}}
	ti := core.NewTorrentIntegration(settings, stubStoragePaths{}, nil, nil, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	ti.Start()
	defer ti.Stop()
	settingsSvc := core.NewTorrentSettingsService(settings, stubStoragePaths{}, ti, zap.NewNop())
	h := NewTorrentHandler(nil, nil, settingsSvc, nil, ti, []TorrentRouteModule{NewTorrentLinkHandler(nil)})

	var access *core.UserAccess
	r := gin.New()
	protected := r.Group("/api/v1", func(c *gin.Context) { middleware.SetAccess(c, access); c.Next() })
	h.RegisterTorrentRoutes(protected)

	do := func(method, path string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	access = core.NewUserAccess(1, "linker", false, core.PermTorrentsView, core.PermTorrentsLink)
	for _, rt := range [][2]string{
		{"GET", "/api/v1/torrents/5/library"}, {"POST", "/api/v1/torrents/5/link/run"}, {"POST", "/api/v1/torrents/5/files/verify"},
		{"POST", "/api/v1/torrents/5/files/link"}, {"POST", "/api/v1/torrents/5/files/unlink"}, {"POST", "/api/v1/torrents/5/adopt"},
		{"GET", "/api/v1/torrents/link/backfill"}, {"POST", "/api/v1/torrents/link/backfill"}, {"POST", "/api/v1/torrents/link/backfill/cancel"},
		{"GET", "/api/v1/torrents/scenes/3/source"},
	} {
		if code, body := do(rt[0], rt[1]); code != http.StatusConflict || !strings.Contains(body, "TORRENTS_DISABLED") {
			t.Fatalf("%s %s while disabled: %d %s", rt[0], rt[1], code, body)
		}
	}
	access = core.NewUserAccess(2, "viewer", false, core.PermTorrentsView)
	if code, _ := do("GET", "/api/v1/admin/torrents/link-settings"); code != http.StatusForbidden {
		t.Fatalf("link settings without torrents:link: %d", code)
	}
	if code, _ := do("PUT", "/api/v1/admin/torrents/link-settings"); code != http.StatusForbidden {
		t.Fatalf("link settings save without torrents:link: %d", code)
	}
}
