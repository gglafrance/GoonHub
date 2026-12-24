package handler

import (
	"net/http"
	"strconv"

	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// strictQuery tells whether a create/update request asks for the duplicate checks
// (?strict=true): a name or alias already used by another entity answers 409.
func strictQuery(c *gin.Context) bool {
	strict, _ := strconv.ParseBool(c.Query("strict"))
	return strict
}

// writeEntityConflict answers 409 with the entity a name or alias collides with, and tells
// whether err was such a conflict.
func writeEntityConflict(c *gin.Context, err error) bool {
	conflict, ok := apperrors.AsEntityConflict(err)
	if !ok {
		return false
	}
	c.JSON(http.StatusConflict, gin.H{
		"error":    conflict.Error(),
		"code":     conflict.Code(),
		"field":    conflict.Field,
		"value":    conflict.Value,
		"existing": conflict.Existing,
	})
	return true
}

// resolveResponse is the answer of GET /actors/resolve and GET /studios/resolve.
func resolveResponse(entity any, matchedAlias string, candidates int) gin.H {
	matched := "name"
	if matchedAlias != "" {
		matched = "alias"
	}
	return gin.H{
		"data":          entity,
		"matched":       matched,
		"matched_alias": matchedAlias,
		"candidates":    candidates,
	}
}

// writeEntityNotFoundOr answers an error on the entities of a kind ("actor", "studio").
func writeEntityNotFoundOr(c *gin.Context, kind string, err error) {
	if apperrors.IsNotFound(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": capitalized(kind) + " not found"})
		return
	}
	response.Error(c, err)
}

// mergeEntityIDs reads the target (:uuid path parameter) and source entities of a merge
// request, or answers the error. find returns the ID of an entity.
func mergeEntityIDs(c *gin.Context, kind, sourceUUID string, find func(uuid string) (uint, error)) (targetID, sourceID uint, ok bool) {
	targetUUID := c.Param("uuid")
	if _, err := uuid.Parse(targetUUID); err != nil {
		response.BadRequest(c, "Invalid "+kind+" UUID")
		return 0, 0, false
	}
	if _, err := uuid.Parse(sourceUUID); err != nil {
		response.BadRequest(c, "Invalid source "+kind+" UUID")
		return 0, 0, false
	}
	targetID, err := find(targetUUID)
	if err != nil {
		writeEntityNotFoundOr(c, kind, err)
		return 0, 0, false
	}
	sourceID, err = find(sourceUUID)
	if err != nil {
		writeEntityNotFoundOr(c, kind, err)
		return 0, 0, false
	}
	return targetID, sourceID, true
}

// ResolveActor returns the actor whose name or alias is exactly ?name= (case-insensitive).
func (h *ActorHandler) ResolveActor(c *gin.Context) {
	res, err := h.Service.Resolve(c.Query("name"))
	if err != nil {
		writeEntityNotFoundOr(c, "actor", err)
		return
	}
	c.JSON(http.StatusOK, resolveResponse(res.Actor, res.MatchedAlias, res.Candidates))
}

// mergeActorIDs reads the target (URL) and source actors of a merge request.
func (h *ActorHandler) mergeActorIDs(c *gin.Context, sourceUUID string) (targetID, sourceID uint, ok bool) {
	return mergeEntityIDs(c, "actor", sourceUUID, func(uuid string) (uint, error) {
		actor, err := h.Service.GetByUUID(uuid)
		if err != nil {
			return 0, err
		}
		return actor.ID, nil
	})
}

func actorMergeResponse(res *core.ActorMergeResult) gin.H {
	return gin.H{
		"target":            res.Target,
		"source":            res.Source,
		"scenes":            res.Scenes,
		"shared_scenes":     res.SharedScenes,
		"ratings":           res.Ratings,
		"likes":             res.Likes,
		"aliases_added":     nonNilStrings(res.AliasesAdded),
		"image_from_source": res.ImageFromSource,
	}
}

// MergeActorPreview describes what merging ?source_uuid= into the actor of the URL would move.
func (h *ActorHandler) MergeActorPreview(c *gin.Context) {
	targetID, sourceID, ok := h.mergeActorIDs(c, c.Query("source_uuid"))
	if !ok {
		return
	}
	res, err := h.Service.MergePreview(targetID, sourceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, actorMergeResponse(res))
}

// MergeActor merges the actor source_uuid (deleted) into the actor of the URL (kept).
func (h *ActorHandler) MergeActor(c *gin.Context) {
	var req request.MergeActorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source_uuid is required"})
		return
	}
	targetID, sourceID, ok := h.mergeActorIDs(c, req.SourceUUID)
	if !ok {
		return
	}
	res, err := h.Service.Merge(targetID, sourceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, actorMergeResponse(res))
}

// ResolveStudio returns the studio whose name or alias is exactly ?name= (case-insensitive).
func (h *StudioHandler) ResolveStudio(c *gin.Context) {
	res, err := h.Service.Resolve(c.Query("name"))
	if err != nil {
		writeEntityNotFoundOr(c, "studio", err)
		return
	}
	c.JSON(http.StatusOK, resolveResponse(res.Studio, res.MatchedAlias, res.Candidates))
}

// mergeStudioIDs reads the target (URL) and source studios of a merge request.
func (h *StudioHandler) mergeStudioIDs(c *gin.Context, sourceUUID string) (targetID, sourceID uint, ok bool) {
	return mergeEntityIDs(c, "studio", sourceUUID, func(uuid string) (uint, error) {
		studio, err := h.Service.GetByUUID(uuid)
		if err != nil {
			return 0, err
		}
		return studio.ID, nil
	})
}

func studioMergeResponse(res *core.StudioMergeResult) gin.H {
	return gin.H{
		"target":           res.Target,
		"source":           res.Source,
		"scenes":           res.Scenes,
		"child_studios":    res.ChildStudios,
		"ratings":          res.Ratings,
		"likes":            res.Likes,
		"aliases_added":    nonNilStrings(res.AliasesAdded),
		"logo_from_source": res.LogoFromSource,
	}
}

// MergeStudioPreview describes what merging ?source_uuid= into the studio of the URL would move.
func (h *StudioHandler) MergeStudioPreview(c *gin.Context) {
	targetID, sourceID, ok := h.mergeStudioIDs(c, c.Query("source_uuid"))
	if !ok {
		return
	}
	res, err := h.Service.MergePreview(targetID, sourceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, studioMergeResponse(res))
}

// MergeStudio merges the studio source_uuid (deleted) into the studio of the URL (kept).
func (h *StudioHandler) MergeStudio(c *gin.Context) {
	var req request.MergeStudioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source_uuid is required"})
		return
	}
	targetID, sourceID, ok := h.mergeStudioIDs(c, req.SourceUUID)
	if !ok {
		return
	}
	res, err := h.Service.Merge(targetID, sourceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, studioMergeResponse(res))
}

func toStudioListItems(studios []data.StudioWithCount, query string) []response.StudioListItem {
	items := make([]response.StudioListItem, len(studios))
	for i, s := range studios {
		aliases := nonNilStrings(s.Aliases)
		items[i] = response.StudioListItem{
			ID:           s.ID,
			UUID:         s.UUID,
			Name:         s.Name,
			Aliases:      aliases,
			ShortName:    s.ShortName,
			Logo:         s.Logo,
			SceneCount:   s.SceneCount,
			MatchedAlias: core.MatchedAlias(s.Name, aliases, query),
		}
	}
	return items
}

func toActorListItems(actors []data.ActorWithCount, query string) []response.ActorListItem {
	items := make([]response.ActorListItem, len(actors))
	for i, a := range actors {
		aliases := nonNilStrings(a.Aliases)
		items[i] = response.ActorListItem{
			ID:           a.ID,
			UUID:         a.UUID,
			Name:         a.Name,
			Aliases:      aliases,
			ImageURL:     a.ImageURL,
			Gender:       a.Gender,
			SceneCount:   a.SceneCount,
			MatchedAlias: core.MatchedAlias(a.Name, aliases, query),
		}
	}
	return items
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
