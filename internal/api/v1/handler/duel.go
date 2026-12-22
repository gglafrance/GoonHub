package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// DuelHandler serves the duels of the signed-in user (docs/DUELS.md) and the instance settings
// of the duels and tier lists.
type DuelHandler struct {
	Service *core.DuelService
}

func NewDuelHandler(service *core.DuelService) *DuelHandler { return &DuelHandler{Service: service} }

// RegisterDuelRoutes adds the routes: scenes:view and duels:use, settings:manage for the
// settings. The configuration only needs a signed-in user (it says what is turned on).
func (h *DuelHandler) RegisterDuelRoutes(protected *gin.RouterGroup) {
	perm := middleware.RequirePermission
	protected.GET("/duels/config", h.Config)
	g := protected.Group("/duels", perm(core.PermScenesView), perm(core.PermDuelsUse))
	{
		g.POST("/pool-preview", h.PoolPreview)
		g.GET("/sessions", h.Sessions)
		g.POST("/sessions", h.Start)
		g.GET("/sessions/:uuid", h.Session)
		g.DELETE("/sessions/:uuid", h.DeleteSession)
		g.POST("/sessions/:uuid/next", h.Next)
		g.POST("/sessions/:uuid/results", h.Result)
		g.POST("/sessions/:uuid/undo", h.Undo)
		g.GET("/ranking/:type", h.Ranking)
		g.GET("/ranking/:type/ratings", h.PreviewRatings)
		g.POST("/ranking/:type/ratings", h.ApplyRatings)
		g.GET("/rank/:type/:id", h.Rank)
		g.GET("/hidden/:type", h.Hidden)
		g.DELETE("/hidden/:type/:id", h.Unhide)
	}
	settings := protected.Group("/admin/duel-settings", perm(core.PermSettingsManage))
	settings.GET("", h.GetSettings)
	settings.PUT("", h.UpdateSettings)
}

func signedIn(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return nil, false
	}
	return access, true
}

// bindBody reads the JSON body (400 when invalid).
func bindBody(c *gin.Context, out any) bool {
	if err := c.ShouldBindJSON(out); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return false
	}
	return true
}

func paramID(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationErrorWithField(name, "invalid id"))
		return 0, false
	}
	return uint(id), true
}

// Config is GET /duels/config: what is turned on, and the limits.
func (h *DuelHandler) Config(c *gin.Context) {
	s, err := h.Service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{
		"duels_enabled": s.DuelsEnabled, "tier_lists_enabled": s.TierListsEnabled, "max_pool_items": s.MaxPoolItems,
		"reliable_min_duels": s.ReliableMinDuels, "max_items_per_list": s.MaxItemsPerList,
		"bracket_sizes": core.DuelBracketSizes, "default_tiers": core.DefaultTiers(), "max_tiers": core.TierListMaxTiers,
	})
}

// PoolPreview is POST /duels/pool-preview {item_type, pool}: {label, items, total}.
func (h *DuelHandler) PoolPreview(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelPoolRequest
	if !bindBody(c, &req) {
		return
	}
	pool, err := h.Service.PreviewPool(viewer, req.ItemType, req.Pool)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"label": pool.Label, "items": len(pool.Items), "total": pool.Total})
}

// Sessions is GET /duels/sessions: {sessions}, most recently used first.
func (h *DuelHandler) Sessions(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	views, err := h.Service.Sessions(viewer)
	if err != nil {
		response.Error(c, err)
		return
	}
	out := make([]response.DuelSessionResponse, len(views))
	for i, v := range views {
		out[i] = response.NewDuelSession(v)
	}
	response.OK(c, gin.H{"sessions": out})
}

// Start is POST /duels/sessions {item_type, mode, pool, size, seeded}: 201 with the session.
func (h *DuelHandler) Start(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelStartRequest
	if !bindBody(c, &req) {
		return
	}
	view, err := h.Service.Start(viewer, core.DuelSessionInput{ItemType: req.ItemType, Mode: req.Mode, Pool: req.Pool, Size: req.Size, Seeded: req.Seeded})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewDuelSession(*view))
}

// Session is GET /duels/sessions/:uuid.
func (h *DuelHandler) Session(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	view, err := h.Service.Session(viewer, c.Param("uuid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewDuelSession(*view))
}

// DeleteSession is DELETE /duels/sessions/:uuid: 204; the answers still count.
func (h *DuelHandler) DeleteSession(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	if err := h.Service.DeleteSession(viewer, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// Next is POST /duels/sessions/:uuid/next {count, exclude, allow_repeats}: {pairs, exhausted,
// session}.
func (h *DuelHandler) Next(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelNextRequest
	if !bindBody(c, &req) {
		return
	}
	next, err := h.Service.Next(viewer, c.Param("uuid"), core.DuelNextInput{Count: req.Count, Exclude: req.Exclude, AllowRepeats: req.AllowRepeats})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewDuelNext(next))
}

// Result is POST /duels/sessions/:uuid/results {client_id, left_id, right_id, result}.
func (h *DuelHandler) Result(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelResultRequest
	if !bindBody(c, &req) {
		return
	}
	out, err := h.Service.Answer(viewer, c.Param("uuid"), core.DuelAnswerInput{ClientID: req.ClientID, LeftID: req.LeftID, RightID: req.RightID, Result: req.Result})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewDuelResult(out))
}

// Undo is POST /duels/sessions/:uuid/undo {duel_id}: {result, pair, session}.
func (h *DuelHandler) Undo(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelUndoRequest
	if !bindBody(c, &req) {
		return
	}
	out, err := h.Service.Undo(viewer, c.Param("uuid"), req.DuelID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewDuelUndo(out))
}

// Ranking is GET /duels/ranking/:type?page=&limit=&reliable=true.
func (h *DuelHandler) Ranking(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	itemType := c.Param("type")
	out, err := h.Service.Ranking(viewer, itemType, c.Query("reliable") == "true", page, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewRanking(itemType, out))
}

// Rank is GET /duels/rank/:type/:id: the place of one item (duels 0 when never compared).
func (h *DuelHandler) Rank(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	row, err := h.Service.Rank(viewer, c.Param("type"), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewRank(row))
}

// Hidden is GET /duels/hidden/:type: the items never shown again.
func (h *DuelHandler) Hidden(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	cards, err := h.Service.Hidden(viewer, c.Param("type"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewHiddenItems(c.Param("type"), cards))
}

// Unhide is DELETE /duels/hidden/:type/:id: 204, the item can be shown again.
func (h *DuelHandler) Unhide(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	if err := h.Service.Unhide(viewer, c.Param("type"), id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// PreviewRatings is GET /duels/ranking/:type/ratings?min=&max=&overwrite=: the star ratings the
// ranking would give; nothing is written.
func (h *DuelHandler) PreviewRatings(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	low, errLow := strconv.ParseFloat(c.DefaultQuery("min", "0.5"), 64)
	high, errHigh := strconv.ParseFloat(c.DefaultQuery("max", "5"), 64)
	if errLow != nil || errHigh != nil {
		response.Error(c, apperrors.NewValidationErrorWithField("min", "the stars go from 0.5 to 5"))
		return
	}
	out, err := h.Service.PreviewRatings(viewer, c.Param("type"), core.RatingsInput{Min: low, Max: high, Overwrite: c.Query("overwrite") == "true"})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewRatingsPreview(c.Param("type"), out))
}

// ApplyRatings is POST /duels/ranking/:type/ratings {changes: [{id, current, rating}]}: {applied}.
// A rating that is not current anymore is left alone.
func (h *DuelHandler) ApplyRatings(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.DuelRatingsRequest
	if !bindBody(c, &req) {
		return
	}
	changes := make([]data.RatingChange, len(req.Changes))
	for i, ch := range req.Changes {
		changes[i] = data.RatingChange{ItemID: ch.ID, Rating: ch.Rating, Expected: ch.Current}
	}
	applied, err := h.Service.ApplyRatings(viewer, c.Param("type"), changes)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"applied": applied})
}

func (h *DuelHandler) settings(c *gin.Context, s *data.DuelSettingsRecord, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"settings": s, "defaults": data.DefaultDuelSettings(), "bounds": core.DuelSettingBounds})
}

// GetSettings is GET /admin/duel-settings: {settings, defaults, bounds}.
func (h *DuelHandler) GetSettings(c *gin.Context) {
	s, err := h.Service.Settings()
	h.settings(c, s, err)
}

// UpdateSettings is PUT /admin/duel-settings: the settings given are changed.
func (h *DuelHandler) UpdateSettings(c *gin.Context) {
	var req core.DuelSettingsUpdate
	if !bindBody(c, &req) {
		return
	}
	s, err := h.Service.UpdateSettings(req)
	h.settings(c, s, err)
}
