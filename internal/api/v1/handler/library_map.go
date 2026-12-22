package handler

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/together"
)

// LibraryMapHandler serves the library map (docs/LIBRARY_MAP.md). Every route needs
// library_map:use and scenes:view (routes.go); grouping by folder, or zooming into one, also
// needs files:view_paths and explorer:access, since it shows paths.
type LibraryMapHandler struct {
	Service     *core.LibraryMapService
	Permissions core.UserPermissionChecker
	// Lobbies creates the rooms of the shared explorations (nil: Goon2gether is off)
	Lobbies LibraryMapLobbies
}

// LibraryMapLobbies creates watch lobbies (*together.Hub).
type LibraryMapLobbies interface {
	CreateLobby(a together.Actor, in together.CreateInput) (*together.Summary, error)
}

func NewLibraryMapHandler(service *core.LibraryMapService, permissions core.UserPermissionChecker) *LibraryMapHandler {
	return &LibraryMapHandler{Service: service, Permissions: permissions}
}

func libraryMapUser(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return nil, false
	}
	return access, true
}

func checkLibraryMapFolders(access *core.UserAccess, by data.LibraryMapGrouping, in []string) error {
	if core.LibraryMapUsesFolders(by, in) && (!access.Has(core.PermFilesViewPaths) || !access.Has(core.PermExplorerAccess)) {
		return apperrors.NewForbiddenError("the folders of the map need the files:view_paths and explorer:access permissions")
	}
	return nil
}

// libraryMapQuery reads by, in (repeated), size, limit and offset, and checks the folders.
func libraryMapQuery(c *gin.Context, access *core.UserAccess) (core.LibraryMapQuery, error) {
	q := core.LibraryMapQuery{By: data.LibraryMapGrouping(c.DefaultQuery("by", string(data.LibraryMapByTag))), In: c.QueryArray("in")}
	switch c.DefaultQuery("size", "scenes") {
	case "scenes":
	case "duration":
		q.ByDuration = true
	default:
		return q, apperrors.NewValidationErrorWithField("size", "size must be scenes or duration")
	}
	q.Limit, _ = strconv.Atoi(c.Query("limit"))
	q.Offset, _ = strconv.Atoi(c.Query("offset"))
	return q, checkLibraryMapFolders(access, q.By, q.In)
}

// Status is GET /library-map/status: whether the map is on, and its limits.
func (h *LibraryMapHandler) Status(c *gin.Context) {
	response.OK(c, response.NewLibraryMapStatusResponse(h.Service.Config()))
}

// Map is GET /library-map: a level of the map.
func (h *LibraryMapHandler) Map(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	q, err := libraryMapQuery(c, access)
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.Service.Map(c.Request.Context(), access.UserID, q)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewLibraryMapResponse(view))
}

// Scenes is GET /library-map/scenes: the scenes of a zone, show=dark|explored to filter.
func (h *LibraryMapHandler) Scenes(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	in := c.QueryArray("in")
	if err := checkLibraryMapFolders(access, "", in); err != nil {
		response.Error(c, err)
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "48"))
	out, err := h.Service.Scenes(c.Request.Context(), access.UserID, in, core.LibraryMapSceneFilter(c.Query("show")), page, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewLibraryMapScenesResponse(out, fileVisibility(c)))
}

// Discoveries is GET /library-map/discoveries: the scenes discovered last.
func (h *LibraryMapHandler) Discoveries(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "12"))
	scenes, err := h.Service.Discoveries(c.Request.Context(), access.UserID, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"scenes": response.NewLibraryMapScenes(scenes, fileVisibility(c))})
}

// Expedition is GET /library-map/expedition: count scenes never watched, drawn in the zone (in),
// or with pick=<grouping> in a dark zone of that level. A GET: nothing is stored.
func (h *LibraryMapHandler) Expedition(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	in, pick := c.QueryArray("in"), data.LibraryMapGrouping(c.Query("pick"))
	if err := checkLibraryMapFolders(access, pick, in); err != nil {
		response.Error(c, err)
		return
	}
	count, _ := strconv.Atoi(c.Query("count"))
	draw, err := h.Service.Expedition(c.Request.Context(), access.UserID, in, pick, count)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewLibraryMapExpeditionResponse(draw, fileVisibility(c)))
}

// ExpeditionSummary is GET /library-map/expedition/summary?ids=1,2,3: what these scenes
// uncovered.
func (h *LibraryMapHandler) ExpeditionSummary(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	parts := strings.Split(c.Query("ids"), ",")
	if limit := h.Service.Config().ExpeditionMax; len(parts) > limit {
		response.Error(c, apperrors.NewValidationErrorWithField("ids", fmt.Sprintf("give 1 to %d scenes", limit)))
		return
	}
	ids := make([]uint, 0, len(parts))
	seen := map[uint]bool{}
	for _, part := range parts {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err != nil || id == 0 {
			response.Error(c, apperrors.NewValidationErrorWithField("ids", "ids must be a comma separated list of scene ids"))
			return
		}
		if !seen[uint(id)] {
			seen[uint(id)] = true
			ids = append(ids, uint(id))
		}
	}
	out, err := h.Service.ExpeditionSummary(c.Request.Context(), access.UserID, ids)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewLibraryMapSummaryResponse(out, fileVisibility(c)))
}

// People is GET /library-map/people: who shares their exploration with the user.
func (h *LibraryMapHandler) People(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	people, err := h.Service.People(c.Request.Context(), access.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"people": response.NewLibraryMapPeople(people)})
}

// Compare is GET /library-map/compare?user_id=: the levels of the user and a friend in the zones
// GET /library-map gives for the same query.
func (h *LibraryMapHandler) Compare(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	q, err := libraryMapQuery(c, access)
	if err != nil {
		response.Error(c, err)
		return
	}
	other, _ := strconv.ParseUint(c.Query("user_id"), 10, 32)
	out, err := h.Service.Compare(c.Request.Context(), access.UserID, uint(other), q)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewLibraryMapCompareResponse(out))
}

// Together is POST /library-map/together {user_id, in, count}: a private room filled with scenes
// neither the user nor the friend watched. Inviting the friend is a message, sent by the client.
func (h *LibraryMapHandler) Together(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	payload, err := middleware.GetUserFromContext(c)
	if err != nil {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return
	}
	var req struct {
		UserID uint     `json:"user_id"`
		In     []string `json:"in"`
		Count  int      `json:"count"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if h.Lobbies == nil {
		response.Error(c, apperrors.NewForbiddenErrorWithCode("Goon2gether is turned off", "GOON2GETHER_DISABLED"))
		return
	}
	if err := checkLibraryMapFolders(access, "", req.In); err != nil {
		response.Error(c, err)
		return
	}
	ids, err := h.Service.DrawTogether(c.Request.Context(), access.UserID, req.UserID, req.In, req.Count)
	if err != nil {
		response.Error(c, err)
		return
	}
	if h.Permissions == nil || !h.Permissions.UserHasPermission(req.UserID, core.PermTogetherUse) {
		response.Error(c, apperrors.NewForbiddenErrorWithCode("this user cannot join watch rooms", "FRIEND_CANNOT_JOIN"))
		return
	}
	if len(ids) == 0 {
		response.Error(c, apperrors.NewValidationErrorWithField("in", "nothing left to explore together here"))
		return
	}
	items := make([]together.ItemInput, len(ids))
	for i, id := range ids {
		items[i] = together.ItemInput{SceneID: id}
	}
	lobby, err := h.Lobbies.CreateLobby(together.Actor{ID: access.UserID, Username: payload.Username, Access: access},
		together.CreateInput{Name: "Exploring together", Visibility: data.LobbyVisibilityPrivate, Items: items})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"lobby": lobby})
}

// GetSettings is GET /admin/library-map/settings: {settings, defaults}.
func (h *LibraryMapHandler) GetSettings(c *gin.Context) {
	response.OK(c, gin.H{"settings": h.Service.Config(), "defaults": core.DefaultLibraryMapConfig()})
}

// UpdateSettings is PUT /admin/library-map/settings: the fields absent from the body keep their
// value.
func (h *LibraryMapHandler) UpdateSettings(c *gin.Context) {
	access, ok := libraryMapUser(c)
	if !ok {
		return
	}
	cfg := h.Service.Config()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	cfg, err := h.Service.UpdateConfig(cfg, access.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"settings": cfg, "defaults": core.DefaultLibraryMapConfig()})
}
