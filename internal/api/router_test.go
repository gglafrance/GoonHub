package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/handler"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const yearCache = "public, max-age=31536000"

// routerConfig has every media directory under one parent holding files no route may serve.
func routerConfig(t *testing.T) *config.Config {
	t.Helper()
	root := t.TempDir()
	cfg := &config.Config{Environment: "test"}
	cfg.Server.AllowedOrigins = []string{"https://app.example.org"}
	for name, field := range map[string]*string{
		"thumbnails": &cfg.Processing.ThumbnailDir, "sprites": &cfg.Processing.SpriteDir, "vtt": &cfg.Processing.VttDir,
		"actors": &cfg.Processing.ActorImageDir, "studios": &cfg.Processing.StudioLogoDir,
		"markers": &cfg.Processing.MarkerThumbnailDir, "previews": &cfg.Processing.ScenePreviewDir,
	} {
		*field = filepath.Join(root, name)
		if err := os.Mkdir(*field, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		"secret.webp": "secret", "secret.jpg": "secret",
		"thumbnails/7_thumb_sm.webp": "small", "thumbnails/7_thumb_lg.webp": "large",
		"sprites/7_sheet_001.webp": "sheet", "vtt/7_thumbnails.vtt": "WEBVTT",
		"actors/a.jpg": "jpg", "actors/a.svg": "svg", "studios/s.png": "png",
		"markers/marker_3.webp": "still", "markers/marker_3.mp4": "clip", "previews/7_preview.mp4": "preview",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func testOG(t *testing.T) *middleware.OGMiddleware {
	t.Helper()
	settings := mocks.NewMockAppSettingsRepository(gomock.NewController(t))
	settings.EXPECT().Get().Return(&data.AppSettingsRecord{}, nil).AnyTimes()
	return middleware.NewOGMiddleware(nil, nil, nil, nil, nil, settings, &logging.Logger{Logger: zap.NewNop()})
}

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return NewRouter(&logging.Logger{Logger: zap.NewNop()}, routerConfig(t),
		nil, &handler.AuthHandler{}, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, middleware.NewIPRateLimiter(1, 1), testOG(t), RouterExtras{})
}

func get(r http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRouterGeneratedFiles(t *testing.T) {
	r := newTestRouter(t)
	for _, tc := range []struct{ url, contentType, cache, body string }{
		{"/thumbnails/7", "image/webp", yearCache, "small"},
		{"/thumbnails/7?size=lg", "image/webp", yearCache, "large"},
		{"/thumbnails/7?size=huge", "image/webp", yearCache, "small"},
		{"/sprites/7_sheet_001.webp", "image/webp", yearCache, "sheet"},
		{"/vtt/7", "text/vtt", yearCache, "WEBVTT"},
		{"/actor-images/a.jpg", "image/jpeg", yearCache, "jpg"},
		// Anything but the known image types is not rendered by the browser
		{"/actor-images/a.svg", "application/octet-stream", yearCache, "svg"},
		{"/studio-logos/s.png", "image/png", yearCache, "png"},
		{"/marker-thumbnails/3", "image/webp", "no-cache", "still"},
		{"/marker-thumbnails/3/animated?v=1", "video/mp4", yearCache + ", immutable", "clip"},
		{"/scene-previews/7", "video/mp4", yearCache, "preview"},
	} {
		w := get(r, tc.url)
		if w.Code != http.StatusOK || w.Body.String() != tc.body {
			t.Errorf("%s: %d %q", tc.url, w.Code, w.Body.String())
		}
		if ct, cache := w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"); ct != tc.contentType || cache != tc.cache {
			t.Errorf("%s: Content-Type %q, Cache-Control %q", tc.url, ct, cache)
		}
	}
}

func TestRouterNeverServesOutsideTheMediaDirectories(t *testing.T) {
	r := newTestRouter(t)
	for _, target := range []string{
		"/sprites/../secret.webp", "/sprites/..%2fsecret.webp", "/sprites/..%5csecret.webp",
		"/actor-images/..%2fsecret.jpg", "/studio-logos/..%2fsecret.jpg", "/thumbnails/..%2fsecret",
		"/marker-thumbnails/..%2fsecret", "/scene-previews/..%2fsecret",
	} {
		if w := get(r, target); strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s serves a file outside its directory: %d", target, w.Code)
		}
	}
	for target, body := range map[string]string{
		"/marker-thumbnails/abc":          `{"error":"invalid marker ID"}`,
		"/marker-thumbnails/abc/animated": `{"error":"invalid marker ID"}`,
		"/scene-previews/7_preview":       `{"error":"invalid scene ID"}`,
	} {
		if w := get(r, target); w.Code != http.StatusBadRequest || w.Body.String() != body {
			t.Errorf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
}

func TestRouterFallback(t *testing.T) {
	r := newTestRouter(t)
	if w := get(r, "/health"); w.Code != http.StatusOK || w.Body.String() != `{"env":"test","status":"ok"}` {
		t.Errorf("health: %d %s", w.Code, w.Body.String())
	}
	// An unknown API route is a JSON 404, never the page of the application
	w := get(r, "/api/v1/nothing-here")
	if w.Code != http.StatusNotFound || w.Body.String() != `{"error":"not found"}` {
		t.Errorf("unknown API route: %d %s", w.Code, w.Body.String())
	}
	for name, want := range map[string]string{"X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff"} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Error("no request ID")
	}
	// CORS: the origins of the configuration only
	if got := get(r, "/health", "Origin", "https://app.example.org").Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.org" {
		t.Errorf("allowed origin: %q", got)
	}
	if w := get(r, "/health", "Origin", "https://evil.example.org"); w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("another origin: %d %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
}

// The share server is exposed on a public domain: a route added to it by mistake is public.
func TestShareRouterServesOnlyTheShares(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := routerConfig(t)
	cfg.Sharing.BaseURL = "https://share.example.org"
	r := NewShareRouter(cfg, &handler.ShareHandler{}, testOG(t), &logging.Logger{Logger: zap.NewNop()})

	var routes []string
	for _, ri := range r.Routes() {
		routes = append(routes, ri.Method+" "+ri.Path)
	}
	slices.Sort(routes)
	want := []string{
		"GET /api/v1/shares/:token", "GET /api/v1/shares/:token/stream", "GET /api/v1/shares/:token/transcode",
		"GET /health", "GET /thumbnails/:id", "HEAD /api/v1/shares/:token/transcode",
	}
	if !slices.Equal(routes, want) {
		t.Errorf("routes = %q, want %q", routes, want)
	}

	if w := get(r, "/thumbnails/7?size=lg"); w.Code != http.StatusOK || w.Body.String() != "large" {
		t.Errorf("thumbnail: %d %q", w.Code, w.Body.String())
	}
	for _, target := range []string{"/", "/settings", "/watch/7", "/api/v1/scenes", "/api/v1/auth/login", "/sprites/7_sheet_001.webp"} {
		if w := get(r, target); w.Code != http.StatusNotFound || w.Body.String() != `{"error":"not found"}` {
			t.Errorf("%s: %d %.60s", target, w.Code, w.Body.String())
		}
	}
	if got := get(r, "/health", "Origin", "https://share.example.org").Header().Get("Access-Control-Allow-Origin"); got != "https://share.example.org" {
		t.Errorf("the share domain is refused: %q", got)
	}
}
