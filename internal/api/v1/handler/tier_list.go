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

// TierListHandler serves the tier lists (docs/TIER_LISTS.md).
type TierListHandler struct {
	Service *core.TierListService
}

func NewTierListHandler(service *core.TierListService) *TierListHandler {
	return &TierListHandler{Service: service}
}

// RegisterTierListRoutes adds the routes: scenes:view and tier_lists:view, tier_lists:create to
// make and change one's own lists. The service checks who sees each list.
func (h *TierListHandler) RegisterTierListRoutes(protected *gin.RouterGroup) {
	perm := middleware.RequirePermission
	g := protected.Group("/tier-lists", perm(core.PermScenesView), perm(core.PermTierListsView))
	{
		create := perm(core.PermTierListsCreate)
		g.GET("", h.List)
		g.POST("", create, h.Create)
		g.GET("/:uuid", h.Get)
		g.PUT("/:uuid", create, h.Update)
		// Deleting one's own list needs nothing more than having made it
		g.DELETE("/:uuid", h.Delete)
		g.POST("/:uuid/items", create, h.AddItems)
		g.POST("/:uuid/items/remove", create, h.RemoveItems)
		g.POST("/:uuid/items/move", create, h.MoveItems)
		g.POST("/:uuid/items/unpin", create, h.UnpinItems)
		g.GET("/:uuid/refresh", create, h.PreviewRefresh)
		g.POST("/:uuid/refresh", create, h.Refresh)
		g.POST("/:uuid/duplicate", create, h.Duplicate)
		g.GET("/:uuid/compare/:other", h.Compare)
		g.POST("/:uuid/playlist", perm(core.PermPlaylistsCreate), h.MakePlaylist)
		g.POST("/:uuid/unpublish", perm(core.PermTierListsModerate), h.Unpublish)
	}
}

// List is GET /tier-lists?scope=mine|others&type=&user_id=&related=true&page=&limit=.
func (h *TierListHandler) List(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "24"))
	q := data.TierListQuery{Mine: c.DefaultQuery("scope", "mine") == "mine", ItemType: c.Query("type"), Related: c.Query("related") == "true", Limit: limit}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			response.Error(c, apperrors.NewValidationErrorWithField("user_id", "invalid id"))
			return
		}
		q.OwnerID = uint(id)
	}
	cards, total, err := h.Service.List(viewer, q, page)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTierLists(cards, total, h.Service.MaxPerUser()))
}

func (h *TierListHandler) view(c *gin.Context, v *core.TierListView, err error, created bool) {
	switch {
	case err != nil:
		response.Error(c, err)
	case created:
		response.Created(c, response.NewTierList(v))
	default:
		response.OK(c, response.NewTierList(v))
	}
}

// Get is GET /tier-lists/:uuid (404 for a list the user is not in the audience of).
func (h *TierListHandler) Get(c *gin.Context) {
	if viewer, ok := signedIn(c); ok {
		v, err := h.Service.Get(viewer, c.Param("uuid"))
		h.view(c, v, err, false)
	}
}

// Create is POST /tier-lists: 201 with the list.
func (h *TierListHandler) Create(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListCreateRequest
	if !bindBody(c, &req) {
		return
	}
	v, err := h.Service.Create(viewer, core.TierListInput{
		ItemType: req.ItemType, Name: req.Name, Description: req.Description, Visibility: req.Visibility, Tiers: req.Tiers,
		AutoBy: req.AutoBy, Pool: req.Pool, ItemIDs: req.ItemIDs, Fill: req.Fill,
	})
	h.view(c, v, err, true)
}

// Update is PUT /tier-lists/:uuid {expected_version, ...}: the list, or 409
// TIER_LIST_VERSION_CONFLICT.
func (h *TierListHandler) Update(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListUpdateRequest
	if !bindBody(c, &req) {
		return
	}
	v, err := h.Service.Update(viewer, c.Param("uuid"), core.TierListUpdate{
		ExpectedVersion: req.ExpectedVersion, Name: req.Name, Description: req.Description, Visibility: req.Visibility,
		Tiers: req.Tiers, AutoBy: req.AutoBy, Pool: req.Pool, ClearPool: req.ClearPool,
	})
	h.view(c, v, err, false)
}

// Delete is DELETE /tier-lists/:uuid: 204.
func (h *TierListHandler) Delete(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	if err := h.Service.Delete(viewer, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// changeItems runs a change of the items of a list and answers their new places.
func (h *TierListHandler) changeItems(c *gin.Context, run func(viewer *core.UserAccess, req request.TierListItemsRequest) (*core.TierPlacements, error)) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListItemsRequest
	if !bindBody(c, &req) {
		return
	}
	out, err := run(viewer, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTierPlacements(out))
}

// AddItems is POST /tier-lists/:uuid/items {item_ids} or {pool}: into the tray.
func (h *TierListHandler) AddItems(c *gin.Context) {
	h.changeItems(c, func(viewer *core.UserAccess, req request.TierListItemsRequest) (*core.TierPlacements, error) {
		return h.Service.AddItems(viewer, c.Param("uuid"), req.ItemIDs, req.Pool)
	})
}

// RemoveItems is POST /tier-lists/:uuid/items/remove {item_ids}.
func (h *TierListHandler) RemoveItems(c *gin.Context) {
	h.changeItems(c, func(viewer *core.UserAccess, req request.TierListItemsRequest) (*core.TierPlacements, error) {
		return h.Service.RemoveItems(viewer, c.Param("uuid"), req.ItemIDs)
	})
}

// MoveItems is POST /tier-lists/:uuid/items/move {item_ids, tier, before_id}.
func (h *TierListHandler) MoveItems(c *gin.Context) {
	h.changeItems(c, func(viewer *core.UserAccess, req request.TierListItemsRequest) (*core.TierPlacements, error) {
		return h.Service.MoveItems(viewer, c.Param("uuid"), req.ItemIDs, req.Tier, req.BeforeID)
	})
}

// UnpinItems is POST /tier-lists/:uuid/items/unpin {item_ids} (none: all of them).
func (h *TierListHandler) UnpinItems(c *gin.Context) {
	h.changeItems(c, func(viewer *core.UserAccess, req request.TierListItemsRequest) (*core.TierPlacements, error) {
		return h.Service.UnpinItems(viewer, c.Param("uuid"), req.ItemIDs)
	})
}

// PreviewRefresh is GET /tier-lists/:uuid/refresh: what a refresh would change, and its hash.
func (h *TierListHandler) PreviewRefresh(c *gin.Context) {
	if viewer, ok := signedIn(c); ok {
		h.refresh(c, viewer, "")
	}
}

// Refresh is POST /tier-lists/:uuid/refresh {hash}: does what was previewed, or 409
// TIER_LIST_PLAN_CHANGED.
func (h *TierListHandler) Refresh(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListRefreshRequest
	if !bindBody(c, &req) {
		return
	}
	if req.Hash == "" {
		response.Error(c, apperrors.NewValidationErrorWithField("hash", "the hash of the preview is required"))
		return
	}
	h.refresh(c, viewer, req.Hash)
}

func (h *TierListHandler) refresh(c *gin.Context, viewer *core.UserAccess, hash string) {
	out, err := h.Service.Refresh(viewer, c.Param("uuid"), hash)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTierRefresh(out.ItemType, out))
}

// Duplicate is POST /tier-lists/:uuid/duplicate {name}: 201 with a private copy.
func (h *TierListHandler) Duplicate(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListNameRequest
	if !bindBody(c, &req) {
		return
	}
	v, err := h.Service.Duplicate(viewer, c.Param("uuid"), req.Name)
	h.view(c, v, err, true)
}

// Compare is GET /tier-lists/:uuid/compare/:other.
func (h *TierListHandler) Compare(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	out, err := h.Service.Compare(viewer, c.Param("uuid"), c.Param("other"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTierComparison(viewer.UserID, out))
}

// MakePlaylist is POST /tier-lists/:uuid/playlist {tiers, name}: 201 {uuid, name}.
func (h *TierListHandler) MakePlaylist(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	var req request.TierListNameRequest
	if !bindBody(c, &req) {
		return
	}
	p, err := h.Service.MakePlaylist(viewer, c.Param("uuid"), req.Tiers, req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"uuid": p.UUID.String(), "name": p.Name})
}

// Unpublish is POST /tier-lists/:uuid/unpublish: 204, a public list becomes private.
func (h *TierListHandler) Unpublish(c *gin.Context) {
	viewer, ok := signedIn(c)
	if !ok {
		return
	}
	if err := h.Service.Unpublish(viewer, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}
