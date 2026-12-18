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

// The ops routes mount next to the foundation's (static segments beside /:id), the torrent
// ones answer 409 while the integration is off, and the settings need torrents:policies.
func TestTorrentOpsRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := &stubQBSettings{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}}
	ti := core.NewTorrentIntegration(settings, stubStoragePaths{}, nil, nil, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	ti.Start()
	defer ti.Stop()
	settingsSvc := core.NewTorrentSettingsService(settings, stubStoragePaths{}, ti, zap.NewNop())
	ops := NewTorrentOpsHandler(nil, nil, nil, nil, nil, nil)
	h := NewTorrentHandler(nil, nil, settingsSvc, nil, ti, []TorrentRouteModule{ops})

	var access *core.UserAccess
	r := gin.New()
	protected := r.Group("/api/v1", func(c *gin.Context) { middleware.SetAccess(c, access); c.Next() })
	h.RegisterTorrentRoutes(protected) // panics on a route conflict

	do := func(method, path string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Code
	}
	access = core.NewUserAccess(1, "custom", false, core.PermTorrentsView, core.PermTorrentsHealth, core.PermTorrentsManage)
	for _, rt := range [][2]string{
		{"GET", "/api/v1/torrents/health"}, {"GET", "/api/v1/torrents/health/items?kind=errored"},
		{"POST", "/api/v1/torrents/health/run"}, {"POST", "/api/v1/torrents/health/repair"},
		{"POST", "/api/v1/torrents/bulk"}, {"GET", "/api/v1/torrents/disk"}, {"GET", "/api/v1/torrents/notifications"},
	} {
		if code := do(rt[0], rt[1]); code != http.StatusConflict {
			t.Fatalf("%s %s while disabled: %d", rt[0], rt[1], code)
		}
	}
	if code := do("GET", "/api/v1/admin/torrents/ops-settings"); code != http.StatusForbidden {
		t.Fatalf("ops settings without torrents:policies: %d", code)
	}
	if code := do("PUT", "/api/v1/admin/torrents/ops-settings"); code != http.StatusForbidden {
		t.Fatalf("ops settings update without torrents:policies: %d", code)
	}
}
