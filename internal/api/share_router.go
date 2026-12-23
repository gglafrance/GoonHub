package api

import (
	"fmt"
	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/handler"
	"goonhub/internal/config"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/scenethumb"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// NewShareRouter creates a minimal Gin engine that serves only share-related routes.
// This is used for the dedicated share server that can be exposed on a separate public domain.
func NewShareRouter(cfg *config.Config, shareHandler *handler.ShareHandler, ogMiddleware *middleware.OGMiddleware, logger *logging.Logger) *gin.Engine {
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// Trust no proxies by default (same as main router)
	if len(cfg.Server.TrustedProxies) > 0 {
		if err := r.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
			logger.Error(fmt.Sprintf("Share router: failed to set trusted proxies: %v", err))
		}
	} else {
		r.SetTrustedProxies(nil)
	}

	// Middleware
	r.Use(gin.Recovery())

	r.Use(middleware.Gzip())

	r.Use(middleware.SecurityHeaders(cfg.Environment))
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger(logger))

	// CORS: allow the share BaseURL origin with read-only methods
	shareOrigins := []string{}
	if cfg.Sharing.BaseURL != "" {
		shareOrigins = append(shareOrigins, cfg.Sharing.BaseURL)
	}
	// Also allow the main app origins so the frontend can reach share API during dev
	shareOrigins = append(shareOrigins, cfg.Server.AllowedOrigins...)

	r.Use(cors.New(cors.Config{
		AllowOrigins:     shareOrigins,
		AllowMethods:     []string{"GET", "HEAD", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Length", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "server": "share"})
	})

	// Thumbnails (needed for poster images and OG tags)
	r.GET("/thumbnails/:id", func(c *gin.Context) {
		id := c.Param("id")
		size := c.DefaultQuery("size", "sm")
		if size != "sm" && size != "lg" {
			size = "sm"
		}
		c.Header("Content-Type", "image/webp")
		c.Header("Cache-Control", "public, max-age=31536000")
		scenethumb.ServeFile(c.Writer, c.Request, cfg.Processing.ThumbnailDir, id, size)
	})

	// Share API routes
	shares := r.Group("/api/v1/shares")
	{
		shares.GET("/:token", shareHandler.ResolveShareLink)
		shares.GET("/:token/stream", shareHandler.StreamShareLink)
		shares.GET("/:token/transcode", shareHandler.TranscodeShareLink)
		shares.HEAD("/:token/transcode", shareHandler.TranscodeShareLink)
	}

	// SPA fallback for /share/* paths only
	// Prepared once (bytes, gzip, ETag): see spa.go
	spa, err := embeddedSPA()
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to load the embedded SPA: %v", err))
	}
	serveFile := func(c *gin.Context, filePath string) bool {
		return spa.serve(c, filePath)
	}

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path

		// OG middleware for crawlers hitting /share/:token
		if ogMiddleware.ServeIfCrawler(c) {
			return
		}

		// Serve static assets (_nuxt/*, favicon, etc.) needed by the SPA
		clean := strings.TrimPrefix(path, "/")
		if clean != "" && (strings.HasPrefix(clean, "_nuxt/") || filepath.Ext(clean) != "") {
			if serveFile(c, clean) {
				return
			}
		}

		// Only serve SPA fallback for /share/* paths
		if strings.HasPrefix(path, "/share/") || path == "/share" {
			if !serveFile(c, spaFallback) {
				serveFile(c, "index.html")
			}
			return
		}

		// Everything else is 404
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	})

	return r
}
