package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"goonhub"
	"io/fs"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// spaFallback is the page generated for the paths without a page of their own (watch pages, details
// by id...): index.html without the links that preload the files of the homepage.
const spaFallback = "200.html"

// staticFile is one file of the embedded SPA, prepared once: its bytes, a strong ETag of the
// content and, on first use, their gzip version (nil when not worth it).
type staticFile struct {
	body         []byte
	contentType  string
	cacheControl string
	etag         string
	compressible bool

	gzOnce sync.Once
	gz     []byte
}

// gzipped returns the gzip version of the file, made on first use (about 170 ms for the whole
// SPA at the best level: not paid at startup), or nil when the file is not worth compressing.
func (f *staticFile) gzipped() []byte {
	if !f.compressible {
		return nil
	}
	f.gzOnce.Do(func() {
		// Writing to memory at a valid level can't fail; on an error the file is sent as it is
		var buf bytes.Buffer
		zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if err != nil {
			return
		}
		if _, err := zw.Write(f.body); err != nil {
			return
		}
		if err := zw.Close(); err != nil {
			return
		}
		if buf.Len() < len(f.body) {
			f.gz = buf.Bytes()
		}
	})
	return f.gz
}

// staticFiles serves the embedded SPA (web/dist) from memory: no read nor compression per
// request (each file is compressed once), and a request carrying the ETag of the current file
// gets a 304.
type staticFiles struct {
	files map[string]*staticFile
}

// embeddedSPA loads the embedded SPA once for the routers that serve it.
var embeddedSPA = sync.OnceValues(func() (*staticFiles, error) {
	fsys, err := fs.Sub(goonhub.WebDist, "web/dist")
	if err != nil {
		return &staticFiles{files: map[string]*staticFile{}}, fmt.Errorf("failed to open the embedded SPA: %w", err)
	}
	return loadStaticFiles(fsys)
})

// loadStaticFiles reads every file of fsys and prepares its response.
func loadStaticFiles(fsys fs.FS) (*staticFiles, error) {
	s := &staticFiles{files: map[string]*staticFile{}}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		body, err := fs.ReadFile(fsys, path)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", path, err)
		}
		s.files[path] = newStaticFile(path, body)
		return nil
	})
	if err != nil {
		return s, fmt.Errorf("failed to load the embedded SPA: %w", err)
	}
	return s, nil
}

func newStaticFile(path string, body []byte) *staticFile {
	sum := sha256.Sum256(body)
	file := &staticFile{
		body:        body,
		contentType: staticContentType(path),
		etag:        `"` + hex.EncodeToString(sum[:16]) + `"`,
	}

	// Cache hashed _nuxt/ assets immutably (filenames contain content hashes)
	if strings.HasPrefix(path, "_nuxt/") {
		file.cacheControl = "public, max-age=31536000, immutable"
	} else if path == "index.html" || path == spaFallback || path == "sw.js" {
		// HTML and service worker must always be revalidated
		file.cacheControl = "no-cache, must-revalidate"
	}

	file.compressible = compressible(path)
	return file
}

// compressible tells whether a file is worth gzipping (not an already compressed format).
func compressible(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".woff", ".woff2", ".mp4", ".webm", ".gz", ".br", ".zip":
		return false
	}
	return true
}

func staticContentType(path string) string {
	switch filepath.Ext(path) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".txt":
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// serve writes the file at path (relative to web/dist) and returns true, or returns false when
// there is no such file.
func (s *staticFiles) serve(c *gin.Context, path string) bool {
	file := s.files[path]
	if file == nil {
		return false
	}

	h := c.Writer.Header()
	if file.cacheControl != "" {
		h.Set("Cache-Control", file.cacheControl)
	}
	h.Set("ETag", file.etag)
	if file.compressible {
		h.Add("Vary", "Accept-Encoding")
	}

	method := c.Request.Method
	if (method == http.MethodGet || method == http.MethodHead) && etagMatches(c.GetHeader("If-None-Match"), file.etag) {
		c.Status(http.StatusNotModified)
		return true
	}

	body := file.body
	if acceptsGzip(c) {
		if gz := file.gzipped(); gz != nil {
			h.Set("Content-Encoding", "gzip")
			body = gz
		}
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	c.Data(http.StatusOK, file.contentType, body)
	return true
}

// acceptsGzip is the check of the gzip middleware (see middleware.Gzip).
func acceptsGzip(c *gin.Context) bool {
	return strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") &&
		!strings.Contains(c.GetHeader("Connection"), "Upgrade")
}

// etagMatches compares an If-None-Match header with an ETag (weak comparison, RFC 9110).
func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}
