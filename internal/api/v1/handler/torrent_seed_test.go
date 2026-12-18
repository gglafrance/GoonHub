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

// stubSeedRepo serves the default settings and policy.
type stubSeedRepo struct{ data.TorrentSeedRepository }

func (stubSeedRepo) GetSettings() (*data.TorrentSeedingSettings, error) {
	s := data.DefaultTorrentSeedingSettings()
	return &s, nil
}

func (stubSeedRepo) ListPolicies() ([]data.TorrentSeedingPolicy, error) {
	return []data.TorrentSeedingPolicy{core.DefaultTorrentSeedingPolicy()}, nil
}

type stubTorrentRepo struct{ data.TorrentRepository }

func (stubTorrentRepo) List(bool) ([]data.Torrent, error) { return nil, nil }

// The seed and RSS modules mount next to the foundation routes (no gin conflict with ":id"),
// answer 409 while the integration is off, and check their permissions.
func TestTorrentSeedAndRSSRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := &stubQBSettings{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}}
	ti := core.NewTorrentIntegration(settings, stubStoragePaths{}, nil, nil, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	seed := core.NewTorrentSeedService(ti, stubTorrentRepo{}, stubSeedRepo{}, zap.NewNop())
	rss := core.NewTorrentRSSService(ti, nil, nil, nil, stubStoragePaths{}, zap.NewNop())
	ti.Start()
	defer ti.Stop()
	h := NewTorrentHandler(nil, nil, nil, nil, ti, []TorrentRouteModule{NewTorrentSeedHandler(seed), NewTorrentRSSHandler(rss)})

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

	access = core.NewUserAccess(1, "viewer", false, core.PermTorrentsView)
	for _, path := range []string{"/api/v1/torrents/trackers", "/api/v1/torrents/5/seeding", "/api/v1/torrents/seeding/log"} {
		if code, body := do("GET", path); code != http.StatusConflict || !strings.Contains(body, "TORRENTS_DISABLED") {
			t.Fatalf("%s while disabled: %d %s", path, code, body)
		}
	}
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/torrents/seeding"},
		{"PUT", "/api/v1/admin/torrents/seeding"},
		{"DELETE", "/api/v1/admin/torrents/seeding/policies/3"},
	} {
		if code, _ := do(c.method, c.path); code != http.StatusForbidden {
			t.Fatalf("%s %s without torrents:policies: %d", c.method, c.path, code)
		}
	}

	access = core.NewUserAccess(2, "seeder", false, core.PermTorrentsView, core.PermTorrentsPolicies)
	code, body := do("GET", "/api/v1/admin/torrents/seeding")
	if code != 200 || !strings.Contains(body, `"managed_tag":"goonhub:seeding"`) || !strings.Contains(body, `"criteria"`) {
		t.Fatalf("seeding settings: %d %s", code, body)
	}
	if code, _ := do("PUT", "/api/v1/admin/torrents/seeding"); code != http.StatusBadRequest {
		t.Fatalf("invalid settings: %d", code)
	}

	// RSS: the enabled check of /torrents runs first
	access = core.NewUserAccess(3, "viewer", false, core.PermTorrentsView)
	if code, _ := do("GET", "/api/v1/torrents/rss"); code != http.StatusConflict {
		t.Fatalf("rss while disabled: %d", code)
	}
}
