package streaming

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// ServeVideo serves video content with efficient range request handling using a
// provided buffer for io.CopyBuffer. It handles single byte-range requests directly
// (the 99%+ case for video streaming) and falls back to http.ServeContent for
// multipart ranges or other edge cases.
//
// maxRange caps the bytes sent for a single range (0 = no cap). Browsers ask a video for
// "bytes=N-" (to the end of the file) and keep that connection open as long as it plays; over
// HTTP/1.1 they allow 6 connections per server, so five playing videos left nothing for the
// rest of the app (pages, API, other videos, seeks). With a cap the answer is a shorter 206
// (valid for a range request: Content-Range tells what was sent) and the player asks for the
// next part when it needs it, releasing the connection in between.
func ServeVideo(w http.ResponseWriter, r *http.Request, name string, modtime time.Time, content io.ReadSeeker, buf []byte, maxRange int64) {
	// Determine content size
	size, err := content.Seek(0, io.SeekEnd)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	// Handle If-Modified-Since for 304 responses
	if !modtime.IsZero() {
		w.Header().Set("Last-Modified", modtime.UTC().Format(http.TimeFormat))
		if ims := r.Header.Get("If-Modified-Since"); ims != "" {
			if t, parseErr := http.ParseTime(ims); parseErr == nil {
				if modtime.Before(t.Add(1 * time.Second)) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
		}
	}

	w.Header().Set("Accept-Ranges", "bytes")

	rangeHeader := r.Header.Get("Range")
	if rangeHeader == "" {
		// No range requested — serve entire file
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			copyBody(w, content, size, buf)
		}
		return
	}

	// Try to parse as a single byte range (covers 99%+ of video requests)
	start, length, ok := parseSingleRange(rangeHeader, size)
	if !ok {
		// Multipart range or malformed — delegate to stdlib
		if _, err := content.Seek(0, io.SeekStart); err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, name, modtime, content)
		return
	}

	if maxRange > 0 && length > maxRange {
		length = maxRange
	}

	if _, err := content.Seek(start, io.SeekStart); err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, start+length-1, size))
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(http.StatusPartialContent)

	if r.Method != http.MethodHead {
		copyBody(w, content, length, buf)
	}
}

// copyBody writes n bytes of content (already positioned) to w. When content is a file and
// the connection-level writer can take it (net/http's response implements io.ReaderFrom and
// hands a file to sendfile on a plain TCP connection), the bytes go from the page cache to the
// socket without being copied through buf. Gin's writer does not implement io.ReaderFrom, so
// it is unwrapped after its pending status and headers are written; the router's middlewares
// do not count or rewrite stream bodies (gzip is excluded for these paths).
func copyBody(w http.ResponseWriter, content io.Reader, n int64, buf []byte) {
	if f, ok := content.(*os.File); ok {
		if rf := connWriter(w); rf != nil {
			rf.ReadFrom(io.LimitReader(f, n)) //nolint:errcheck
			return
		}
	}
	io.CopyBuffer(w, io.LimitReader(content, n), buf) //nolint:errcheck
}

// connWriter flushes the status line and headers of w, then returns the innermost writer
// implementing io.ReaderFrom, or nil when there is none.
func connWriter(w http.ResponseWriter) io.ReaderFrom {
	cur := w
	for {
		if rf, ok := cur.(io.ReaderFrom); ok {
			if cur != w {
				if hw, ok := w.(interface{ WriteHeaderNow() }); ok {
					hw.WriteHeaderNow()
				} else {
					return nil
				}
			}
			return rf
		}
		u, ok := cur.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		cur = u.Unwrap()
	}
}

// parseSingleRange parses a Range header containing exactly one byte range.
// Returns (start, length, true) on success, or (0, 0, false) for multipart
// ranges, invalid syntax, or unsatisfiable ranges.
//
// Supported formats:
//   - bytes=start-end
//   - bytes=start-      (from start to EOF)
//   - bytes=-suffix     (last N bytes)
func parseSingleRange(rangeHeader string, size int64) (start, length int64, ok bool) {
	if !strings.HasPrefix(rangeHeader, "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimPrefix(rangeHeader, "bytes=")

	// Reject multipart ranges
	if strings.Contains(spec, ",") {
		return 0, 0, false
	}

	spec = strings.TrimSpace(spec)
	dashIdx := strings.IndexByte(spec, '-')
	if dashIdx < 0 {
		return 0, 0, false
	}

	startStr := strings.TrimSpace(spec[:dashIdx])
	endStr := strings.TrimSpace(spec[dashIdx+1:])

	if startStr == "" {
		// Suffix range: bytes=-N (last N bytes)
		suffix, parseErr := strconv.ParseInt(endStr, 10, 64)
		if parseErr != nil || suffix <= 0 {
			return 0, 0, false
		}
		if suffix > size {
			suffix = size
		}
		return size - suffix, suffix, true
	}

	s, parseErr := strconv.ParseInt(startStr, 10, 64)
	if parseErr != nil || s < 0 || s >= size {
		return 0, 0, false
	}

	if endStr == "" {
		// Open range: bytes=N- (from N to EOF)
		return s, size - s, true
	}

	e, parseErr := strconv.ParseInt(endStr, 10, 64)
	if parseErr != nil || e < s {
		return 0, 0, false
	}
	if e >= size {
		e = size - 1
	}

	return s, e - s + 1, true
}
