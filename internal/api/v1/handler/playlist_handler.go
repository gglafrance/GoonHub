package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

type PlaylistHandler struct {
	Service         *core.PlaylistService
	MaxItemsPerPage int
	// Watched marks the scenes of a playlist the viewer watched to the end (nil: none marked)
	Watched WatchedSceneLookup
}

func NewPlaylistHandler(service *core.PlaylistService, maxItemsPerPage int) *PlaylistHandler {
	return &PlaylistHandler{Service: service, MaxItemsPerPage: maxItemsPerPage}
}

func (h *PlaylistHandler) getUserID(c *gin.Context) (uint, bool) {
	user, exists := c.Get("user")
	if !exists {
		return 0, false
	}
	userPayload, ok := user.(*core.UserPayload)
	if !ok {
		return 0, false
	}
	return userPayload.UserID, true
}

// viewer returns the signed-in user's access (with their permissions); it answers 400 when
// there is none.
func (h *PlaylistHandler) viewer(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil {
		if userID, ok := h.getUserID(c); ok {
			// Without a resolved access (tests, legacy callers): the user without permissions
			return core.NewUserAccess(userID, "", false), true
		}
		response.BadRequest(c, "User not authenticated")
		return nil, false
	}
	return access, true
}

func (h *PlaylistHandler) List(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = clampPagination(page, limit, 20, h.MaxItemsPerPage)

	// Parse tag_ids
	var tagIDs []uint
	if tagIDsStr := c.Query("tag_ids"); tagIDsStr != "" {
		for _, idStr := range strings.Split(tagIDsStr, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(idStr), 10, 64)
			if err == nil {
				tagIDs = append(tagIDs, uint(id))
			}
		}
	}

	params := data.PlaylistListParams{
		Owner:      c.DefaultQuery("owner", data.PlaylistScopeAll),
		Visibility: c.Query("visibility"),
		Kind:       c.Query("kind"),
		TagIDs:     tagIDs,
		Search:     c.Query("search"),
		Sort:       c.DefaultQuery("sort", "created_at_desc"),
		Page:       page,
		Limit:      limit,
	}

	// owner=user lists the playlists of user_id that the viewer can see
	if params.Owner == data.PlaylistScopeUser {
		if id, err := strconv.ParseUint(c.Query("user_id"), 10, 64); err == nil {
			params.OwnerID = uint(id)
		}
	}

	items, total, err := h.Service.List(viewer, params)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, response.NewPaginatedResponse(
		response.NewPlaylistListResponse(items),
		page, limit, total,
	))
}

func (h *PlaylistHandler) GetByUUID(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	detail, err := h.Service.GetByUUID(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}

	resp := response.NewPlaylistDetailResponse(detail, fileVisibility(c))
	resp.WatchedSceneIDs = watchedSceneIDs(h.Watched, viewer.UserID, detail)
	response.OK(c, resp)
}

func (h *PlaylistHandler) Create(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	var req request.CreatePlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Name is required")
		return
	}

	input := core.CreatePlaylistInput{
		Name:        req.Name,
		Description: req.Description,
		Visibility:  req.Visibility,
		Kind:        req.Kind,
		TagIDs:      req.TagIDs,
		SceneIDs:    req.SceneIDs,
		MarkerIDs:   req.MarkerIDs,
	}
	if req.Smart != nil {
		input.Smart = &core.SmartRulesInput{Filters: req.Smart.Filters, Limit: req.Smart.Limit}
	}

	playlist, err := h.Service.Create(viewer, input)
	if err != nil {
		response.Error(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"uuid": playlist.UUID.String(),
		"name": playlist.Name,
		"kind": playlist.Kind,
	})
}

func (h *PlaylistHandler) Update(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.UpdatePlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	input := core.UpdatePlaylistInput{
		Name:        req.Name,
		Description: req.Description,
		Visibility:  req.Visibility,
	}

	playlist, err := h.Service.Update(viewer, uuidStr, input)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{
		"uuid":       playlist.UUID.String(),
		"name":       playlist.Name,
		"visibility": playlist.Visibility,
	})
}

func (h *PlaylistHandler) Delete(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	if err := h.Service.Delete(userID, uuidStr); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *PlaylistHandler) AddScenes(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.AddPlaylistScenesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "scene_ids is required")
		return
	}

	if err := h.Service.AddScenes(userID, uuidStr, req.SceneIDs); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *PlaylistHandler) RemoveScene(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	sceneIDStr := c.Param("sceneId")
	sceneID, err := strconv.ParseUint(sceneIDStr, 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid scene ID")
		return
	}

	if err := h.Service.RemoveScene(userID, uuidStr, uint(sceneID)); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *PlaylistHandler) RemoveScenes(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.RemovePlaylistScenesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "scene_ids is required")
		return
	}

	if err := h.Service.RemoveScenes(userID, uuidStr, req.SceneIDs); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *PlaylistHandler) ReorderScenes(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.ReorderPlaylistScenesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "scene_ids is required")
		return
	}

	if err := h.Service.ReorderScenes(userID, uuidStr, req.SceneIDs); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *PlaylistHandler) GetTags(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	tags, err := h.Service.GetTags(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"data": tags})
}

func (h *PlaylistHandler) SetTags(c *gin.Context) {
	userID, ok := h.getUserID(c)
	if !ok {
		response.BadRequest(c, "User not authenticated")
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.SetPlaylistTagsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	tags, err := h.Service.SetTags(userID, uuidStr, req.TagIDs)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"data": tags})
}

func (h *PlaylistHandler) ToggleLike(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	liked, err := h.Service.ToggleLike(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"liked": liked})
}

func (h *PlaylistHandler) GetLikeStatus(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	liked, count, err := h.Service.GetLikeStatus(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"liked": liked, "like_count": count})
}

func (h *PlaylistHandler) GetProgress(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	resume, err := h.Service.GetProgress(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resume)
}

func (h *PlaylistHandler) UpdateProgress(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}

	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return
	}

	var req request.UpdatePlaylistProgressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	if err := h.Service.UpdateProgress(viewer, uuidStr, req.SceneID, req.MarkerID, req.PositionS); err != nil {
		response.Error(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// parsePlaylistUUID reads the :uuid parameter (400 when invalid).
func parsePlaylistUUID(c *gin.Context) (string, bool) {
	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return "", false
	}
	return uuidStr, true
}

// Duplicate copies a playlist the user can see into a new private playlist of theirs.
// POST /playlists/:uuid/duplicate -> 201 {uuid, name, kind, skipped}
func (h *PlaylistHandler) Duplicate(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	result, err := h.Service.Duplicate(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"uuid":    result.Playlist.UUID.String(),
		"name":    result.Playlist.Name,
		"kind":    result.Playlist.Kind,
		"skipped": result.Skipped,
	})
}

// GetShares lists the friends the user's playlist is explicitly shared with.
// GET /playlists/:uuid/shares -> {data: [{id, username}]}
func (h *PlaylistHandler) GetShares(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	users, err := h.Service.GetShares(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"data": response.NewPlaylistShareUsers(users)})
}

// SetShares replaces the friends the user's playlist is explicitly shared with.
// PUT /playlists/:uuid/shares {user_ids} -> {data: [{id, username}]}
func (h *PlaylistHandler) SetShares(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	var req request.SetPlaylistSharesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "user_ids is required")
		return
	}
	users, err := h.Service.SetShares(viewer, uuidStr, req.UserIDs)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"data": response.NewPlaylistShareUsers(users)})
}

// Unpublish takes an instance-public playlist off the instance (it becomes private).
// POST /playlists/:uuid/unpublish -> {uuid, visibility}
func (h *PlaylistHandler) Unpublish(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	playlist, err := h.Service.Unpublish(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"uuid": playlist.UUID.String(), "visibility": playlist.Visibility})
}

// UpdateSmart replaces the rules of the user's smart playlist (docs/SMART_PLAYLISTS.md).
// PUT /playlists/:uuid/smart {filters, limit, reshuffle} -> {uuid, kind}
func (h *PlaylistHandler) UpdateSmart(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	var req request.UpdateSmartPlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	playlist, err := h.Service.UpdateSmart(viewer, uuidStr, core.SmartRulesInput{Filters: req.Filters, Limit: req.Limit}, req.Reshuffle)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"uuid": playlist.UUID.String(), "kind": playlist.Kind})
}

// PreviewSmart resolves rules being edited for the user: how many scenes the playlist would
// list and the first ones.
// POST /playlists/smart/preview {filters, limit, seed, count} -> {count, total_matches, scenes}
func (h *PlaylistHandler) PreviewSmart(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	var req request.PreviewSmartPlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	preview, err := h.Service.PreviewSmart(viewer, core.SmartRulesInput{Filters: req.Filters, Limit: req.Limit}, req.Seed, req.Count)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewSmartPreviewResponse(preview, fileVisibility(c)))
}
