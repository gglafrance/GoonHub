package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// The preview routes mount next to the foundation's without conflict, need torrents:preview,
// answer 409 while the integration is off, and the settings are readable with
// torrents:preview but written with torrents:integration only.
func TestTorrentPreviewRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockTorrentPreviewRepository(ctrl)
	defaults := data.DefaultTorrentPreviewSettings()
	repo.EXPECT().GetSettings().Return(&defaults, nil).AnyTimes()

	settings := &stubQBSettings{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}}
	ti := core.NewTorrentIntegration(settings, stubStoragePaths{}, nil, nil, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	preview := core.NewTorrentPreviewService(ti, repo, nil, stubStoragePaths{}, t.TempDir(), zap.NewNop())
	ti.Start()
	defer ti.Stop()
	settingsSvc := core.NewTorrentSettingsService(settings, stubStoragePaths{}, ti, zap.NewNop())
	h := NewTorrentHandler(nil, nil, settingsSvc, nil, ti, []TorrentRouteModule{NewTorrentPreviewHandler(preview)})

	var access *core.UserAccess
	r := gin.New()
	protected := r.Group("/api/v1", func(c *gin.Context) { middleware.SetAccess(c, access); c.Next() })
	h.RegisterTorrentRoutes(protected) // panics on a route conflict

	do := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	paths := []struct{ method, path string }{
		{"GET", "/api/v1/torrents/preview-summary"},
		{"GET", "/api/v1/torrents/5/preview"},
		{"POST", "/api/v1/torrents/5/preview/start"},
		{"POST", "/api/v1/torrents/5/preview/done"},
		{"GET", "/api/v1/torrents/5/preview/images/3"},
		{"GET", "/api/v1/torrents/5/preview/peeks"},
		{"POST", "/api/v1/torrents/5/preview/peeks/3"},
		{"DELETE", "/api/v1/torrents/5/preview/peeks/3"},
		{"GET", "/api/v1/torrents/5/preview/peeks/3/frames/0"},
		{"POST", "/api/v1/torrents/5/preview/peeks/3/discard"},
	}
	access = core.NewUserAccess(1, "viewer", false, core.PermTorrentsView)
	for _, p := range paths {
		if code, _ := do(p.method, p.path, "{}"); code != http.StatusForbidden && code != http.StatusConflict {
			t.Fatalf("%s %s without torrents:preview: %d", p.method, p.path, code)
		}
	}
	access = core.NewUserAccess(2, "previewer", false, core.PermTorrentsView, core.PermTorrentsPreview)
	for _, p := range paths {
		if code, body := do(p.method, p.path, "{}"); code != http.StatusConflict || !strings.Contains(body, "TORRENTS_DISABLED") {
			t.Fatalf("%s %s while disabled: %d %s", p.method, p.path, code, body)
		}
	}
	if code, body := do("GET", "/api/v1/admin/torrents/preview-settings", ""); code != http.StatusOK || !strings.Contains(body, `"peek_head_mib":32`) {
		t.Fatalf("settings with torrents:preview: %d %s", code, body)
	}
	if code, _ := do("PUT", "/api/v1/admin/torrents/preview-settings", `{"peek_head_mib":8}`); code != http.StatusForbidden {
		t.Fatalf("settings written without torrents:integration: %d", code)
	}
	access = core.NewUserAccess(3, "admin", false, core.PermTorrentsIntegration)
	if code, _ := do("PUT", "/api/v1/admin/torrents/preview-settings", `{"peek_head_mib":0}`); code != http.StatusBadRequest {
		t.Fatalf("invalid settings: %d", code)
	}
}
