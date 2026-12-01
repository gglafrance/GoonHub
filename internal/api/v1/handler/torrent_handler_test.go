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

// stubQBSettings is a settings repository holding a disabled integration.
type stubQBSettings struct{ row data.QBittorrentSettings }

func (s *stubQBSettings) Get() (*data.QBittorrentSettings, error) { cp := s.row; return &cp, nil }
func (s *stubQBSettings) Save(r *data.QBittorrentSettings) error  { s.row = *r; return nil }

type stubStoragePaths struct{ data.StoragePathRepository }

func (stubStoragePaths) List() ([]data.StoragePath, error) { return nil, nil }

type recordingModule struct{ registered bool }

func (m *recordingModule) RegisterTorrentRoutes(r TorrentRoutes) {
	m.registered = true
	r.Torrents.GET("/health", r.Perm(core.PermTorrentsHealth), func(c *gin.Context) { c.String(http.StatusOK, "health") })
}

// The torrent routes answer 409 TORRENTS_DISABLED while the integration is off (except the
// status and the settings), check their permissions, and mount the feature modules.
func TestTorrentRoutesDisabledAndPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := &stubQBSettings{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}}
	ti := core.NewTorrentIntegration(settings, stubStoragePaths{}, nil, nil, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	ti.Start()
	defer ti.Stop()
	settingsSvc := core.NewTorrentSettingsService(settings, stubStoragePaths{}, ti, zap.NewNop())
	module := &recordingModule{}
	h := NewTorrentHandler(nil, nil, settingsSvc, nil, ti, []TorrentRouteModule{module})

	var access *core.UserAccess
	r := gin.New()
	protected := r.Group("/api/v1", func(c *gin.Context) { middleware.SetAccess(c, access); c.Next() })
	h.RegisterTorrentRoutes(protected)
	if !module.registered {
		t.Fatal("module routes not registered")
	}

	do := func(method, path string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	access = core.NewUserAccess(1, "viewer", false, core.PermTorrentsView, core.PermTorrentsHealth)
	if code, body := do("GET", "/api/v1/torrents/status"); code != 200 || !strings.Contains(body, `"enabled":false`) {
		t.Fatalf("status: %d %s", code, body)
	}
	for _, path := range []string{"/api/v1/torrents", "/api/v1/torrents/5", "/api/v1/torrents/health"} {
		if code, body := do("GET", path); code != http.StatusConflict || !strings.Contains(body, "TORRENTS_DISABLED") {
			t.Fatalf("%s while disabled: %d %s", path, code, body)
		}
	}
	if code, _ := do("GET", "/api/v1/admin/torrents/settings"); code != http.StatusForbidden {
		t.Fatalf("settings without torrents:integration: %d", code)
	}

	access = core.NewUserAccess(2, "nobody", false)
	if code, _ := do("GET", "/api/v1/torrents/status"); code != http.StatusForbidden {
		t.Fatalf("status without torrents:view: %d", code)
	}

	access = core.NewUserAccess(3, "admin", true)
	code, body := do("GET", "/api/v1/admin/torrents/settings")
	if code != 200 || !strings.Contains(body, `"has_password":false`) || strings.Contains(body, `"password":`) {
		t.Fatalf("settings: %d %s", code, body)
	}
	if code, body := do("GET", "/api/v1/admin/torrents/preferences"); code != http.StatusConflict {
		t.Fatalf("preferences while disabled: %d %s", code, body)
	}
	if code, _ := do("PUT", "/api/v1/admin/torrents/settings"); code != 200 {
		t.Fatalf("saving the (empty) settings: %d", code)
	}
}

func TestSSETorrentEvents(t *testing.T) {
	viewer := core.NewUserAccess(1, "viewer", false, core.PermTorrentsView)
	sized := core.NewUserAccess(2, "sized", false, core.PermTorrentsView, core.PermFilesViewSize)
	nobody := core.NewUserAccess(3, "nobody", false, core.PermScenesView)

	updated := core.SceneEvent{Type: core.TorrentUpdatedEvent, Data: map[string]any{"torrents": []any{}, "sizes": map[string]any{}, "save_path": "/x"}}
	if _, ok := eventForUser(updated, nobody); ok {
		t.Fatal("torrent events need torrents:view")
	}
	ev, ok := eventForUser(updated, viewer)
	d := ev.Data.(map[string]any)
	if !ok || d["torrents"] == nil || d["sizes"] != nil || d["save_path"] != nil {
		t.Fatalf("viewer data %+v", d)
	}
	ev, _ = eventForUser(updated, sized)
	if ev.Data.(map[string]any)["sizes"] == nil {
		t.Fatal("files:view_size sees the sizes")
	}
	future := core.SceneEvent{Type: "torrent:feature_thing", Data: map[string]any{"path": "/media/x"}}
	ev, ok = eventForUser(future, viewer)
	if !ok || ev.Data != nil {
		t.Fatalf("unlisted torrent event: %v %+v", ok, ev.Data)
	}
	if _, ok := eventForUser(future, nobody); ok {
		t.Fatal("unlisted torrent events still need torrents:view")
	}
}
