package middleware

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/gzip"
)

// gzipLevel is the level of the responses compressed on the fly: the size of level 6 of
// compress/gzip, in less than half of its CPU time.
const gzipLevel = 6

var gzipWriters = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzipLevel) // the level is valid
	return zw
}}

// gzipHandler compresses the response of the requests should accepts. The errors (4xx, 5xx) and
// the bodies a handler encoded itself are sent as they are.
func gzipHandler(should func(*gin.Context) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !should(c) {
			return
		}
		zw := gzipWriters.Get().(*gzip.Writer)
		zw.Reset(c.Writer)
		c.Header("Content-Encoding", "gzip")
		c.Writer.Header().Add("Vary", "Accept-Encoding")
		if etag := c.GetHeader("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
			c.Header("ETag", "W/"+etag)
		}
		gw := &gzipResponseWriter{ResponseWriter: c.Writer, zw: zw}
		c.Writer = gw
		defer func() {
			if gw.status >= http.StatusBadRequest {
				gw.dropGzipHeaders()
				zw.Reset(io.Discard)
			} else if gw.plain || c.Writer.Size() < 0 {
				// Nothing went through the gzip writer: no gzip footer either
				zw.Reset(io.Discard)
			}
			_ = zw.Close()
			if size := c.Writer.Size(); size > -1 {
				c.Header("Content-Length", strconv.Itoa(size))
			}
			gzipWriters.Put(zw)
		}()
		c.Next()
	}
}

// gzipResponseWriter sends the body through a gzip writer.
type gzipResponseWriter struct {
	gin.ResponseWriter
	zw            *gzip.Writer
	statusWritten bool
	status        int
	plain         bool // the handler encoded the body itself
}

func (g *gzipResponseWriter) WriteString(s string) (int, error) {
	return g.Write([]byte(s))
}

func (g *gzipResponseWriter) Write(data []byte) (int, error) {
	h := g.Header()
	h.Del("Content-Length")
	if !g.statusWritten {
		g.status = g.ResponseWriter.Status()
	}
	if g.status >= http.StatusBadRequest {
		g.dropGzipHeaders()
		return g.ResponseWriter.Write(data)
	}
	// Encoded by the handler: another encoding, or gzip data already
	enc := h.Get("Content-Encoding")
	if (enc != "" && enc != "gzip") || (enc == "gzip" && len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b) {
		g.plain = true
		g.dropGzipHeaders()
		return g.ResponseWriter.Write(data)
	}
	return g.zw.Write(data)
}

func (g *gzipResponseWriter) Status() int {
	if g.statusWritten {
		return g.status
	}
	return g.ResponseWriter.Status()
}

// WriteHeader records the status: Write checks it, a handler may set it several times.
func (g *gzipResponseWriter) WriteHeader(code int) {
	g.status = code
	g.statusWritten = true
	g.Header().Del("Content-Length")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Flush() {
	_ = g.zw.Flush()
	g.ResponseWriter.Flush()
}

func (g *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := g.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("the ResponseWriter doesn't support the Hijacker interface")
	}
	return hijacker.Hijack()
}

func (g *gzipResponseWriter) dropGzipHeaders() {
	h := g.Header()
	h.Del("Content-Encoding")
	h.Del("Vary")
	h.Del("ETag")
}
