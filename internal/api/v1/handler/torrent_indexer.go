package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TorrentIndexerHandler serves the tracker index (docs/TRACKER_INDEX.md): the search, details,
// files, pictures and .torrent of the linked tracker accounts (torrents:indexer), and their
// settings (torrents:indexer_manage).
type TorrentIndexerHandler struct {
	Service *core.TrackerIndexService
}

// NewTorrentIndexerHandler creates the handler and starts the crawl.
func NewTorrentIndexerHandler(service *core.TrackerIndexService) *TorrentIndexerHandler {
	service.Start()
	return &TorrentIndexerHandler{Service: service}
}

// RegisterTorrentRoutes implements TorrentRouteModule.
func (h *TorrentIndexerHandler) RegisterTorrentRoutes(r TorrentRoutes) {
	ix := r.Torrents.Group("/indexer", r.Perm(core.PermTorrentsIndexer))
	ix.GET("/search", h.Search)
	ix.GET("/facets", h.Facets)
	ix.GET("/status", h.Status)
	ix.GET("/image", h.Image)
	ix.GET("/torrents/:tracker/:eid", h.Details)
	ix.GET("/torrents/:tracker/:eid/files", h.Files)
	ix.POST("/torrents/:tracker/:eid/inspect", r.Perm(core.PermTorrentsAdd), h.Inspect)
	ix.GET("/wishlist", h.Wishlist)
	ix.POST("/wishlist", h.AddToWishlist)
	ix.PATCH("/wishlist/:id", h.UpdateWishlistItem)
	ix.DELETE("/wishlist/:id", h.RemoveFromWishlist)
	ix.GET("/saved-searches", h.SavedSearches)
	ix.POST("/saved-searches", h.CreateSavedSearch)
	ix.PUT("/saved-searches/:id", h.UpdateSavedSearch)
	ix.DELETE("/saved-searches/:id", h.DeleteSavedSearch)

	adm := r.Admin.Group("/indexer", r.Perm(core.PermTorrentsIndexerManage))
	adm.GET("/accounts", h.Accounts)
	adm.PUT("/accounts/:tracker", h.SaveAccount)
	adm.POST("/accounts/:tracker/test", h.TestAccount)
	adm.POST("/accounts/:tracker/crawl", h.Crawl)
	adm.GET("/proxies", h.Proxies)
	adm.POST("/proxies", h.CreateProxy)
	adm.POST("/proxies/test", h.TestProxy)
	adm.PUT("/proxies/:id", h.UpdateProxy)
	adm.DELETE("/proxies/:id", h.DeleteProxy)
	adm.GET("/exclusions", h.Exclusions)
	adm.POST("/exclusions", h.AddExclusion)
	adm.DELETE("/exclusions/:id", h.DeleteExclusion)
}

func splitParams(c *gin.Context, key string) []string {
	var out []string
	for _, v := range c.QueryArray(key) {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func parseDateParam(v string, endOfDay bool) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Second)
		}
		return &t
	}
	return nil
}

func boolParam(c *gin.Context, key string) bool {
	v := strings.ToLower(c.Query(key))
	return v == "1" || v == "true" || v == "yes"
}

// Search is GET /torrents/indexer/search (docs/TRACKER_INDEX.md, "Search").
func (h *TorrentIndexerHandler) Search(c *gin.Context) {
	req := core.TrackerSearchRequest{
		UserID: middleware.GetAccess(c).UserID,
		Query:  c.Query("q"), Mode: c.Query("mode"), Trackers: splitParams(c, "trackers"), Source: c.Query("source"),
		Categories: splitParams(c, "categories"), TagsAll: splitParams(c, "tags"), TagsNone: splitParams(c, "exclude_tags"),
		AddedAfter: parseDateParam(c.Query("added_after"), false), AddedBefore: parseDateParam(c.Query("added_before"), true),
		Freeleech: boolParam(c, "freeleech"), HideDead: boolParam(c, "hide_dead"), ShowExcluded: boolParam(c, "show_excluded"),
		Sort: c.Query("sort"), Desc: c.DefaultQuery("order", "desc") != "asc", LiveCursors: c.QueryMap("cursor"),
	}
	req.SizeMin, _ = strconv.ParseInt(c.Query("size_min"), 10, 64)
	req.SizeMax, _ = strconv.ParseInt(c.Query("size_max"), 10, 64)
	req.MinSeeders, _ = strconv.Atoi(c.Query("min_seeders"))
	req.Page, _ = strconv.Atoi(c.Query("page"))
	req.PerPage, _ = strconv.Atoi(c.Query("per_page"))
	out, err := h.Service.Search(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Facets is GET /torrents/indexer/facets: categories of the trackers, most used tags.
func (h *TorrentIndexerHandler) Facets(c *gin.Context) {
	out, err := h.Service.Facets(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Status is GET /torrents/indexer/status: the accounts and the progress of their index
// (without the account settings unless torrents:indexer_manage).
func (h *TorrentIndexerHandler) Status(c *gin.Context) {
	accounts, err := h.Service.Accounts(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	if !middleware.GetAccess(c).Has(core.PermTorrentsIndexerManage) {
		for i := range accounts {
			accounts[i].UserAgent, accounts[i].ProxyID = "", nil
			accounts[i].AccountName, accounts[i].LastError = "", ""
		}
	}
	response.OK(c, gin.H{"accounts": accounts})
}

// Image is GET /torrents/indexer/image?tr=&u=&s= (a signed tracker picture, proxied).
func (h *TorrentIndexerHandler) Image(c *gin.Context) {
	body, ct, err := h.Service.Image(c.Request.Context(), c.Query("tr"), c.Query("u"), c.Query("s"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=604800, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, ct, body)
}

// Details is GET /torrents/indexer/torrents/:tracker/:eid (?refresh=true reads the tracker).
func (h *TorrentIndexerHandler) Details(c *gin.Context) {
	out, err := h.Service.Details(c.Request.Context(), c.Param("tracker"), c.Param("eid"), boolParam(c, "refresh"))
	if err != nil {
		response.Error(c, err)
		return
	}
	h.Service.MarkWishlistedDetail(middleware.GetAccess(c).UserID, out)
	response.OK(c, out)
}

// Files is GET /torrents/indexer/torrents/:tracker/:eid/files.
func (h *TorrentIndexerHandler) Files(c *gin.Context) {
	files, err := h.Service.Files(c.Request.Context(), c.Param("tracker"), c.Param("eid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"files": files})
}

// Inspect is POST /torrents/indexer/torrents/:tracker/:eid/inspect: downloads the .torrent
// (counted by the tracker) and answers the Add dialog items.
func (h *TorrentIndexerHandler) Inspect(c *gin.Context) {
	items, err := h.Service.Inspect(c.Request.Context(), middleware.GetAccess(c), c.Param("tracker"), c.Param("eid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// --- wishlist (personal) ---

// Wishlist is GET /torrents/indexer/wishlist.
func (h *TorrentIndexerHandler) Wishlist(c *gin.Context) {
	out, err := h.Service.Wishlist(c.Request.Context(), middleware.GetAccess(c).UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": out})
}

// AddToWishlist is POST /torrents/indexer/wishlist {tracker, external_id, note}.
func (h *TorrentIndexerHandler) AddToWishlist(c *gin.Context) {
	var in core.TrackerWishlistInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.AddToWishlist(c.Request.Context(), middleware.GetAccess(c).UserID, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// UpdateWishlistItem is PATCH /torrents/indexer/wishlist/:id {note}.
func (h *TorrentIndexerHandler) UpdateWishlistItem(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid wishlist item id"))
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.Service.UpdateWishlistNote(c.Request.Context(), middleware.GetAccess(c).UserID, uint(id), req.Note); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// RemoveFromWishlist is DELETE /torrents/indexer/wishlist/:id.
func (h *TorrentIndexerHandler) RemoveFromWishlist(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid wishlist item id"))
		return
	}
	if err := h.Service.RemoveFromWishlist(c.Request.Context(), middleware.GetAccess(c).UserID, uint(id)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// --- saved searches (personal) ---

// SavedSearches is GET /torrents/indexer/saved-searches.
func (h *TorrentIndexerHandler) SavedSearches(c *gin.Context) {
	out, err := h.Service.SavedSearches(c.Request.Context(), middleware.GetAccess(c).UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"searches": out})
}

func (h *TorrentIndexerHandler) saveSearch(c *gin.Context, id uint) {
	var in core.TrackerSavedSearchInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.SaveSearch(c.Request.Context(), middleware.GetAccess(c).UserID, id, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// CreateSavedSearch is POST /torrents/indexer/saved-searches {name, params, is_default}.
func (h *TorrentIndexerHandler) CreateSavedSearch(c *gin.Context) { h.saveSearch(c, 0) }

// UpdateSavedSearch is PUT /torrents/indexer/saved-searches/:id.
func (h *TorrentIndexerHandler) UpdateSavedSearch(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid saved search id"))
		return
	}
	h.saveSearch(c, uint(id))
}

// DeleteSavedSearch is DELETE /torrents/indexer/saved-searches/:id.
func (h *TorrentIndexerHandler) DeleteSavedSearch(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid saved search id"))
		return
	}
	if err := h.Service.DeleteSearch(c.Request.Context(), middleware.GetAccess(c).UserID, uint(id)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// --- settings ---

// Accounts is GET /admin/torrents/indexer/accounts.
func (h *TorrentIndexerHandler) Accounts(c *gin.Context) {
	out, err := h.Service.Accounts(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"accounts": out})
}

// SaveAccount is PUT /admin/torrents/indexer/accounts/:tracker.
func (h *TorrentIndexerHandler) SaveAccount(c *gin.Context) {
	var in core.TrackerAccountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.SaveAccount(c.Request.Context(), middleware.GetAccess(c).UserID, c.Param("tracker"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// TestAccount is POST /admin/torrents/indexer/accounts/:tracker/test (the body overrides the
// stored settings, nothing is saved).
func (h *TorrentIndexerHandler) TestAccount(c *gin.Context) {
	var in core.TrackerAccountInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.TestAccount(c.Request.Context(), c.Param("tracker"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Crawl is POST /admin/torrents/indexer/accounts/:tracker/crawl {action, confirm}.
func (h *TorrentIndexerHandler) Crawl(c *gin.Context) {
	var req struct {
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.ControlCrawl(c.Request.Context(), c.Param("tracker"), core.CrawlAction(req.Action), req.Confirm)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Proxies is GET /admin/torrents/indexer/proxies.
func (h *TorrentIndexerHandler) Proxies(c *gin.Context) {
	out, err := h.Service.Proxies(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"proxies": out})
}

func (h *TorrentIndexerHandler) saveProxy(c *gin.Context, id uint) {
	var in core.TrackerProxyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.SaveProxy(c.Request.Context(), id, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// CreateProxy is POST /admin/torrents/indexer/proxies.
func (h *TorrentIndexerHandler) CreateProxy(c *gin.Context) { h.saveProxy(c, 0) }

// UpdateProxy is PUT /admin/torrents/indexer/proxies/:id.
func (h *TorrentIndexerHandler) UpdateProxy(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid proxy id"))
		return
	}
	h.saveProxy(c, uint(id))
}

// DeleteProxy is DELETE /admin/torrents/indexer/proxies/:id.
func (h *TorrentIndexerHandler) DeleteProxy(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid proxy id"))
		return
	}
	if err := h.Service.DeleteProxy(c.Request.Context(), uint(id)); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// TestProxy is POST /admin/torrents/indexer/proxies/test {id?, scheme, host, port, username,
// password?}.
func (h *TorrentIndexerHandler) TestProxy(c *gin.Context) {
	var req struct {
		ID uint `json:"id"`
		core.TrackerProxyInput
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	var in *core.TrackerProxyInput
	if req.Host != "" {
		in = &req.TrackerProxyInput
	}
	out, err := h.Service.TestProxy(c.Request.Context(), req.ID, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Exclusions is GET /admin/torrents/indexer/exclusions.
func (h *TorrentIndexerHandler) Exclusions(c *gin.Context) {
	out, err := h.Service.Exclusions(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"exclusions": out})
}

// AddExclusion is POST /admin/torrents/indexer/exclusions {tracker, field, value, scope, dry_run}.
func (h *TorrentIndexerHandler) AddExclusion(c *gin.Context) {
	var in core.TrackerExclusionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Service.AddExclusion(c.Request.Context(), middleware.GetAccess(c).UserID, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// DeleteExclusion is DELETE /admin/torrents/indexer/exclusions/:id.
func (h *TorrentIndexerHandler) DeleteExclusion(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid rule id"))
		return
	}
	revived, err := h.Service.DeleteExclusion(c.Request.Context(), uint(id))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true, "revived": revived})
}
