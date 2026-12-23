package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newGzipTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte(strings.Repeat("0123456789", 1000)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(Gzip())
	json := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"data": strings.Repeat("compressible ", 200)}) }
	file := func(c *gin.Context) { c.File(clip) }
	r.GET("/api/v1/scenes", json)
	r.GET("/vtt/:id", json)
	r.GET("/api/v1/events", json)
	for _, route := range []string{
		"/thumbnails/:id", "/sprites/:filename", "/actor-images/:filename", "/studio-logos/:filename",
		"/marker-thumbnails/:id", "/marker-thumbnails/:id/animated", "/scene-previews/:id", "/emotes/:filename",
		"/api/v1/profiles/avatar/:userId/:size", "/api/v1/profiles/banner/:userId/:size",
		"/api/v1/scenes/:id/stream", "/api/v1/shares/:token/stream", "/api/v1/workers/jobs/:id/source",
	} {
		r.GET(route, file)
	}
	r.NoRoute(json)
	return r
}

func gzipGet(r *gin.Engine, path, rangeHeader string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	r.ServeHTTP(w, req)
	return w
}

func TestGzipCompressesAPIResponses(t *testing.T) {
	r := newGzipTestRouter(t)
	for _, path := range []string{"/api/v1/scenes", "/vtt/12", "/api/v1/events"} {
		if w := gzipGet(r, path, ""); w.Header().Get("Content-Encoding") != "gzip" {
			t.Errorf("%s: Content-Encoding = %q, want gzip", path, w.Header().Get("Content-Encoding"))
		}
	}
}

func TestGzipSkipsMediaStreamsAndSPA(t *testing.T) {
	r := newGzipTestRouter(t)
	for _, path := range []string{
		"/thumbnails/12", "/sprites/12_sheet_001.webp", "/actor-images/a.jpg", "/studio-logos/s.png",
		"/marker-thumbnails/4", "/marker-thumbnails/4/animated", "/scene-previews/12", "/emotes/e.webp",
		"/api/v1/profiles/avatar/1/sm", "/api/v1/profiles/banner/1/lg",
		"/api/v1/scenes/12/stream", "/api/v1/shares/abc/stream", "/api/v1/workers/jobs/1/source",
		"/settings", // NoRoute: the SPA files are served precompressed
	} {
		w := gzipGet(r, path, "")
		if enc := w.Header().Get("Content-Encoding"); enc != "" {
			t.Errorf("%s: Content-Encoding = %q, want none", path, enc)
		}
	}
}

// A range of a media file (scene preview, marker clip) is a plain 206 with its length.
func TestGzipRangeOfMediaIsPartialContent(t *testing.T) {
	r := newGzipTestRouter(t)
	w := gzipGet(r, "/scene-previews/12", "bytes=100-199")
	if w.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", w.Code)
	}
	if enc := w.Header().Get("Content-Encoding"); enc != "" {
		t.Fatalf("Content-Encoding = %q on a 206", enc)
	}
	if got := w.Header().Get("Content-Length"); got != "100" {
		t.Fatalf("Content-Length = %q, want 100", got)
	}
	if w.Body.Len() != 100 {
		t.Fatalf("body = %d bytes, want 100", w.Body.Len())
	}
}

func TestGzipNotWithoutAcceptEncoding(t *testing.T) {
	r := newGzipTestRouter(t)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/scenes", nil))
	if enc := w.Header().Get("Content-Encoding"); enc != "" {
		t.Fatalf("Content-Encoding = %q without Accept-Encoding", enc)
	}
}

// The writers are reused from one response to the next: each body must decode to its own data.
func TestGzipBodiesDecode(t *testing.T) {
	r := gin.New()
	r.Use(Gzip())
	r.GET("/body/:n", func(c *gin.Context) {
		n, _ := strconv.Atoi(c.Param("n"))
		c.String(http.StatusOK, strings.Repeat(c.Param("n")+",", n))
	})
	r.GET("/events", func(c *gin.Context) {
		for range 3 {
			_, _ = c.Writer.WriteString("data: x\n\n")
			c.Writer.Flush()
		}
	})
	for _, n := range []int{1, 50000, 3, 700} {
		w := gzipGet(r, "/body/"+strconv.Itoa(n), "")
		if got, want := gunzip(t, w.Body), strings.Repeat(strconv.Itoa(n)+",", n); got != want {
			t.Fatalf("body %d: %d bytes decoded, want %d", n, len(got), len(want))
		}
		if vary := w.Header().Get("Vary"); vary != "Accept-Encoding" {
			t.Fatalf("Vary = %q", vary)
		}
	}
	if got := gunzip(t, gzipGet(r, "/events", "").Body); got != strings.Repeat("data: x\n\n", 3) {
		t.Fatalf("events = %q", got)
	}
}

// Errors, bodies already compressed and empty answers are sent as they are.
func TestGzipLeavesErrorsAndEncodedBodies(t *testing.T) {
	r := gin.New()
	r.Use(Gzip())
	r.GET("/error", func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}) })
	r.GET("/empty", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.GET("/encoded", func(c *gin.Context) {
		c.Header("Content-Encoding", "br")
		_, _ = c.Writer.Write([]byte("encoded"))
	})
	if w := gzipGet(r, "/error", ""); w.Code != http.StatusNotFound || w.Body.String() != `{"error":"not found"}` || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("error: %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Encoding"))
	}
	if w := gzipGet(r, "/empty", ""); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("empty: %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := gzipGet(r, "/encoded", ""); w.Body.String() != "encoded" {
		t.Fatalf("encoded: %q", w.Body.String())
	}
}

func gunzip(t *testing.T, r io.Reader) string {
	t.Helper()
	zr, err := gzip.NewReader(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
