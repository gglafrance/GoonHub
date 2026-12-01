package middleware

import (
	"regexp"
	"strings"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

// noGzipPrefixes are the paths whose responses are not compressed on the fly:
//   - files already compressed (WebP/JPEG/PNG/GIF images, MP4 clips): gzip only costs CPU, and
//     it drops Content-Length;
//   - files served with Range (http.ServeContent): a 206 answer must not get a Content-Encoding
//     (Firefox can't seek in the scene previews and marker clips then).
//
// The SSE stream stays compressed: its events repeat (jobs:status every 3 s), gzip sends them
// in a few bytes.
var noGzipPrefixes = []string{
	"/thumbnails/",
	"/sprites/",
	"/actor-images/",
	"/studio-logos/",
	"/marker-thumbnails/",
	"/scene-previews/",
	"/emotes/",
	"/api/v1/profiles/avatar/",
	"/api/v1/profiles/banner/",
	// Remote workers: media served with Range, uploads without a read deadline
	"/api/v1/workers/",
}

// noGzipPaths are the other paths not compressed on the fly (streamed or hijacked responses).
var noGzipPaths = regexp.MustCompile(strings.Join([]string{
	// Video streams: gzip sets Content-Encoding eagerly, which makes http.ServeContent skip
	// the Range handling (breaks seeking in Firefox)
	`^/api/v1/scenes/\d+/stream`,
	`^/api/v1/shares/[^/]+/stream`,
	// On-the-fly conversion: streamed and flushed chunk by chunk
	`^/api/v1/scenes/\d+/transcode`,
	`^/api/v1/shares/[^/]+/transcode`,
	// Goon2gether WebSocket: the connection is hijacked
	`^/api/v1/together/lobbies/[^/]+/ws`,
}, "|"))

// shouldGzip tells whether a response is compressed on the fly: the client accepts gzip, the
// request reached a route (the SPA files of NoRoute are served precompressed, see
// StaticFiles), and the path is not one of the excluded ones above.
func shouldGzip(c *gin.Context) bool {
	if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
		strings.Contains(c.GetHeader("Connection"), "Upgrade") {
		return false
	}
	if c.FullPath() == "" {
		return false
	}
	path := c.Request.URL.Path
	for _, prefix := range noGzipPrefixes {
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}
	return !noGzipPaths.MatchString(path)
}

// Gzip compresses the API responses (JSON, VTT...) on the fly, see shouldGzip.
func Gzip() gin.HandlerFunc {
	return gzip.Gzip(gzip.DefaultCompression, gzip.WithCustomShouldCompressFn(shouldGzip))
}
