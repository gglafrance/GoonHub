package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func newSPATestRouter(t *testing.T) (*gin.Engine, fstest.MapFS) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	files := fstest.MapFS{
		"index.html":          {Data: []byte("<html>" + strings.Repeat("index ", 300) + "</html>")},
		"200.html":            {Data: []byte("<html>" + strings.Repeat("shell ", 300) + "</html>")},
		"sw.js":               {Data: []byte(strings.Repeat("self.addEventListener('x', () => {});\n", 50))},
		"_nuxt/entry.abc.js":  {Data: []byte(strings.Repeat("console.log(1);\n", 200))},
		"settings/index.html": {Data: []byte("<html>" + strings.Repeat("settings ", 300) + "</html>")},
		"pwa-192x192.png":     {Data: []byte("\x89PNG not compressed")},
		"robots.txt":          {Data: []byte("User-agent: *")},
	}
	spa, err := loadStaticFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.NoRoute(func(c *gin.Context) {
		path := strings.TrimPrefix(c.Request.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if !spa.serve(c, path) {
			c.Status(http.StatusNotFound)
		}
	})
	return r, files
}

func spaGet(r *gin.Engine, path string, headers map[string]string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(w, req)
	return w
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSPAServesSameBytesPlainAndGzip(t *testing.T) {
	r, files := newSPATestRouter(t)
	for _, path := range []string{"index.html", "sw.js", "_nuxt/entry.abc.js", "settings/index.html"} {
		plain := spaGet(r, "/"+path, nil)
		if plain.Code != http.StatusOK || !bytes.Equal(plain.Body.Bytes(), files[path].Data) {
			t.Fatalf("%s: plain response differs (status %d)", path, plain.Code)
		}
		if plain.Header().Get("Content-Encoding") != "" {
			t.Fatalf("%s: gzip sent to a client that doesn't accept it", path)
		}
		gz := spaGet(r, "/"+path, map[string]string{"Accept-Encoding": "gzip, br"})
		if gz.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s: Content-Encoding = %q, want gzip", path, gz.Header().Get("Content-Encoding"))
		}
		if !bytes.Equal(gunzip(t, gz.Body.Bytes()), files[path].Data) {
			t.Fatalf("%s: gzip response differs from the file", path)
		}
		if gz.Header().Get("Content-Length") == "" || gz.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("%s: headers %v", path, gz.Header())
		}
		if gz.Header().Get("ETag") == "" || gz.Header().Get("ETag") != plain.Header().Get("ETag") {
			t.Fatalf("%s: ETag %q / %q", path, gz.Header().Get("ETag"), plain.Header().Get("ETag"))
		}
	}
}

func TestSPACacheHeadersAndTypes(t *testing.T) {
	r, _ := newSPATestRouter(t)
	cases := []struct{ path, cache, contentType string }{
		{"/index.html", "no-cache, must-revalidate", "text/html; charset=utf-8"},
		{"/200.html", "no-cache, must-revalidate", "text/html; charset=utf-8"},
		{"/sw.js", "no-cache, must-revalidate", "application/javascript"},
		{"/_nuxt/entry.abc.js", "public, max-age=31536000, immutable", "application/javascript"},
		{"/settings/index.html", "", "text/html; charset=utf-8"},
		{"/robots.txt", "", "text/plain; charset=utf-8"},
		{"/pwa-192x192.png", "", "image/png"},
	}
	for _, tc := range cases {
		w := spaGet(r, tc.path, map[string]string{"Accept-Encoding": "gzip"})
		if got := w.Header().Get("Cache-Control"); got != tc.cache {
			t.Errorf("%s: Cache-Control = %q, want %q", tc.path, got, tc.cache)
		}
		if got := w.Header().Get("Content-Type"); got != tc.contentType {
			t.Errorf("%s: Content-Type = %q, want %q", tc.path, got, tc.contentType)
		}
	}
	// Images are sent as they are
	if w := spaGet(r, "/pwa-192x192.png", map[string]string{"Accept-Encoding": "gzip"}); w.Header().Get("Content-Encoding") != "" {
		t.Errorf("png compressed")
	}
}

func TestSPAIfNoneMatch(t *testing.T) {
	r, _ := newSPATestRouter(t)
	first := spaGet(r, "/index.html", nil)
	etag := first.Header().Get("ETag")

	for _, header := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		w := spaGet(r, "/index.html", map[string]string{"If-None-Match": header, "Accept-Encoding": "gzip"})
		if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Fatalf("If-None-Match %q: status %d, %d bytes, want an empty 304", header, w.Code, w.Body.Len())
		}
		if w.Header().Get("Cache-Control") != "no-cache, must-revalidate" || w.Header().Get("ETag") != etag {
			t.Fatalf("304 headers: %v", w.Header())
		}
	}
	if w := spaGet(r, "/index.html", map[string]string{"If-None-Match": `"stale"`}); w.Code != http.StatusOK {
		t.Fatalf("stale ETag: status %d, want 200", w.Code)
	}
}

func TestSPAUnknownPaths(t *testing.T) {
	r, _ := newSPATestRouter(t)
	for _, path := range []string{"/missing.js", "/settings", "/settings/", "/_nuxt", "/../index.html"} {
		if w := spaGet(r, path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want not served", path, w.Code)
		}
	}
}
