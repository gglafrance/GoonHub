package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentRSSHandler serves the RSS feeds, auto-download rules and performer follows of
// qBittorrent (docs/TORRENTS.md, "Seeding policies, trackers and RSS"). Every route needs
// torrents:rss (feed URLs carry passkeys).
type TorrentRSSHandler struct {
	Service *core.TorrentRSSService
}

// NewTorrentRSSHandler creates the handler.
func NewTorrentRSSHandler(service *core.TorrentRSSService) *TorrentRSSHandler {
	return &TorrentRSSHandler{Service: service}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentRSSHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	rss := r.Torrents.Group("/rss", r.Perm(core.PermTorrentsRSS))
	rss.GET("", h.Overview)
	rss.GET("/articles", h.Articles)
	rss.POST("/feeds", h.AddFeed)
	rss.POST("/feeds/remove", h.RemoveFeed)
	rss.POST("/feeds/refresh", h.RefreshFeed)
	rss.POST("/articles/inspect", r.Perm(core.PermTorrentsAdd), h.InspectArticle)
	rss.POST("/articles/add", r.Perm(core.PermTorrentsAdd), h.AddArticle)
	rss.GET("/rules", h.Rules)
	rss.PUT("/rules", h.SetRule)
	rss.POST("/rules/remove", h.RemoveRule)
	rss.POST("/rules/preview", h.PreviewRule)
	rss.GET("/rules/matching", h.MatchingArticles)
	rss.GET("/follows", h.Follows)
	rss.POST("/follows", h.Follow)
	rss.POST("/follows/sync", h.SyncFollows)
	rss.DELETE("/follows/:id", h.Unfollow)
}

// Overview answers the feeds, rules and follows.
func (h *TorrentRSSHandler) Overview(c *gin.Context) {
	out, err := h.Service.Overview(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Articles answers the articles of a feed (?feed=<path>, all feeds when empty; ?limit=).
func (h *TorrentRSSHandler) Articles(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	out, err := h.Service.Articles(c.Request.Context(), c.Query("feed"), limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"feeds": out})
}

type rssPathRequest struct {
	Path string `json:"path"`
}

// AddFeed adds a feed: {url, path}.
func (h *TorrentRSSHandler) AddFeed(c *gin.Context) {
	var req struct {
		URL  string `json:"url"`
		Path string `json:"path"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.AddFeed(c.Request.Context(), middleware.GetAccess(c).UserID, req.URL, req.Path); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// RemoveFeed removes a feed: {path}.
func (h *TorrentRSSHandler) RemoveFeed(c *gin.Context) {
	var req rssPathRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.RemoveFeed(c.Request.Context(), middleware.GetAccess(c).UserID, req.Path); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// RefreshFeed refreshes a feed ({path}, every feed when empty).
func (h *TorrentRSSHandler) RefreshFeed(c *gin.Context) {
	var req rssPathRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.RefreshFeed(c.Request.Context(), req.Path); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

type rssArticleRequest struct {
	Feed      string `json:"feed"`
	ArticleID string `json:"article_id"`
}

// InspectArticle inspects an article's torrent for the Add dialog: {feed, article_id}.
func (h *TorrentRSSHandler) InspectArticle(c *gin.Context) {
	var req rssArticleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	items, err := h.Service.InspectArticle(c.Request.Context(), middleware.GetAccess(c), req.Feed, req.ArticleID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// AddArticle sends an article's torrent link to qBittorrent (added stopped).
func (h *TorrentRSSHandler) AddArticle(c *gin.Context) {
	var req core.TorrentRSSArticleAdd
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.AddArticle(c.Request.Context(), middleware.GetAccess(c).UserID, req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// Rules answers the auto-download rules.
func (h *TorrentRSSHandler) Rules(c *gin.Context) {
	out, err := h.Service.Rules(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"rules": out})
}

// SetRule creates or replaces a rule.
func (h *TorrentRSSHandler) SetRule(c *gin.Context) {
	var req core.TorrentRSSRuleInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.SetRule(c.Request.Context(), middleware.GetAccess(c), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// RemoveRule removes a rule: {name}.
func (h *TorrentRSSHandler) RemoveRule(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.RemoveRule(c.Request.Context(), middleware.GetAccess(c).UserID, req.Name); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// PreviewRule answers the articles matching an (unsaved) rule.
func (h *TorrentRSSHandler) PreviewRule(c *gin.Context) {
	var req core.TorrentRSSRuleInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.PreviewRule(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// MatchingArticles answers qBittorrent's matching articles of a saved rule (?name=).
func (h *TorrentRSSHandler) MatchingArticles(c *gin.Context) {
	out, err := h.Service.MatchingArticles(c.Request.Context(), c.Query("name"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"matches": out})
}

// Follows answers the follows (?actor_id= for the follow of one actor: {follow} or null).
func (h *TorrentRSSHandler) Follows(c *gin.Context) {
	if v := c.Query("actor_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			response.Error(c, apperrors.NewValidationError("invalid actor ID"))
			return
		}
		f, err := h.Service.FollowOfActor(uint(id))
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"follow": f})
		return
	}
	out, err := h.Service.ListFollows()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"follows": out})
}

// Follow creates or updates the follow of an actor.
func (h *TorrentRSSHandler) Follow(c *gin.Context) {
	var req core.TorrentRSSFollowInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.Follow(c.Request.Context(), middleware.GetAccess(c), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"follow": out})
}

// SyncFollows rebuilds every follow rule from its actor now.
func (h *TorrentRSSHandler) SyncFollows(c *gin.Context) {
	n := h.Service.SyncFollows(c.Request.Context(), true)
	out, err := h.Service.ListFollows()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"updated": n, "follows": out})
}

// Unfollow removes a follow (?keep_rule=true keeps its qBittorrent rule).
func (h *TorrentRSSHandler) Unfollow(c *gin.Context) {
	id, ok := parseIDParam(c, "follow")
	if !ok {
		return
	}
	if err := h.Service.Unfollow(c.Request.Context(), middleware.GetAccess(c).UserID, id, c.Query("keep_rule") != "true"); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}
