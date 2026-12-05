package streaming

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// Through gin on a real connection the body is handed to the connection writer
// (sendfile path): the bytes, status and headers must be the same as with a buffered copy.
func TestServeVideoThroughGinServesExactBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	content := make([]byte, 3<<20+123)
	for i := range content {
		content[i] = byte(i * 7)
	}
	path := filepath.Join(t.TempDir(), "v.mp4")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	const maxRange = 1 << 20
	r := gin.New()
	r.GET("/v", func(c *gin.Context) {
		f, err := os.Open(path)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		c.Header("Content-Type", "video/mp4")
		ServeVideo(c.Writer, c.Request, "v.mp4", time.Time{}, f, make([]byte, 32<<10), maxRange)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	cases := []struct {
		rng        string
		status     int
		start, end int // expected body = content[start:end]
	}{
		{"", http.StatusOK, 0, len(content)},
		{"bytes=0-", http.StatusPartialContent, 0, maxRange},
		{"bytes=100-199", http.StatusPartialContent, 100, 200},
		{fmt.Sprintf("bytes=%d-", len(content)-50), http.StatusPartialContent, len(content) - 50, len(content)},
		{"bytes=-10", http.StatusPartialContent, len(content) - 10, len(content)},
	}
	for _, tc := range cases {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v", nil)
		if tc.rng != "" {
			req.Header.Set("Range", tc.rng)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%q: %v", tc.rng, err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("%q: read: %v", tc.rng, err)
		}
		if resp.StatusCode != tc.status {
			t.Fatalf("%q: status %d, want %d", tc.rng, resp.StatusCode, tc.status)
		}
		if !bytes.Equal(body, content[tc.start:tc.end]) {
			t.Fatalf("%q: body of %d bytes differs from content[%d:%d]", tc.rng, len(body), tc.start, tc.end)
		}
		if got := resp.Header.Get("Content-Type"); got != "video/mp4" {
			t.Fatalf("%q: content type %q", tc.rng, got)
		}
		if tc.status == http.StatusPartialContent {
			want := fmt.Sprintf("bytes %d-%d/%d", tc.start, tc.end-1, len(content))
			if got := resp.Header.Get("Content-Range"); got != want {
				t.Fatalf("%q: content range %q, want %q", tc.rng, got, want)
			}
		}
	}
}

func TestConnWriterUnwrapsGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// httptest.ResponseRecorder has no ReadFrom: the buffered copy is used.
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	if connWriter(c.Writer) != nil {
		t.Fatal("recorder should not offer a connection writer")
	}
}
