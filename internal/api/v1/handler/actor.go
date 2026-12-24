package handler

import (
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ActorHandler struct {
	Service         *core.ActorService
	ActorImageDir   string
	MaxItemsPerPage int
}

func NewActorHandler(service *core.ActorService, actorImageDir string, maxItemsPerPage int) *ActorHandler {
	return &ActorHandler{
		Service:         service,
		ActorImageDir:   actorImageDir,
		MaxItemsPerPage: maxItemsPerPage,
	}
}

func (h *ActorHandler) ListActors(c *gin.Context) {
	page, limit := pageQuery(c, h.MaxItemsPerPage)
	query := c.Query("q")
	sort := c.Query("sort")
	var genders []string
	if g := c.Query("gender"); g != "" {
		genders = strings.Split(g, ",")
	}

	actors, total, err := h.Service.List(page, limit, query, sort, genders)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list actors"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  toActorListItems(actors, query),
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// byUUID returns the actor of the :uuid path parameter, or answers the error.
func (h *ActorHandler) byUUID(c *gin.Context) (*data.ActorWithCount, bool) {
	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid actor UUID"})
		return nil, false
	}

	actor, err := h.Service.GetByUUID(uuidStr)
	if err != nil {
		notFoundOrFailed(c, err, "Actor not found", "Failed to get actor")
		return nil, false
	}
	return actor, true
}

func (h *ActorHandler) GetActorByUUID(c *gin.Context) {
	actor, ok := h.byUUID(c)
	if !ok {
		return
	}

	c.JSON(http.StatusOK, actor)
}

func (h *ActorHandler) GetActorScenes(c *gin.Context) {
	actor, ok := h.byUUID(c)
	if !ok {
		return
	}
	page, limit := pageQuery(c, h.MaxItemsPerPage)

	scenes, total, err := h.Service.GetActorScenes(actor.ID, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get actor scenes"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  response.ToSceneListItems(scenes, fileVisibility(c)),
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (h *ActorHandler) CreateActor(c *gin.Context) {
	var req request.CreateActorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name is required"})
		return
	}

	input := core.CreateActorInput{
		Name:            req.Name,
		Aliases:         req.Aliases,
		ImageURL:        req.ImageURL,
		Gender:          req.Gender,
		Birthday:        optionalDate(req.Birthday),
		DateOfDeath:     optionalDate(req.DateOfDeath),
		Astrology:       req.Astrology,
		Birthplace:      req.Birthplace,
		Ethnicity:       req.Ethnicity,
		Nationality:     req.Nationality,
		CareerStartYear: req.CareerStartYear,
		CareerEndYear:   req.CareerEndYear,
		HeightCm:        req.HeightCm,
		WeightKg:        req.WeightKg,
		Measurements:    req.Measurements,
		Cupsize:         req.Cupsize,
		HairColor:       req.HairColor,
		EyeColor:        req.EyeColor,
		Tattoos:         req.Tattoos,
		Piercings:       req.Piercings,
		FakeBoobs:       req.FakeBoobs,
		SameSexOnly:     req.SameSexOnly,
		Strict:          strictQuery(c),
	}

	actor, err := h.Service.Create(input)
	if err != nil {
		if writeEntityConflict(c, err) {
			return
		}
		if apperrors.IsValidation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create actor"})
		return
	}

	c.JSON(http.StatusCreated, actor)
}

func (h *ActorHandler) UpdateActor(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid actor ID")
	if !ok {
		return
	}

	var req request.UpdateActorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	input := core.UpdateActorInput{
		Name:            req.Name,
		Aliases:         req.Aliases,
		ImageURL:        req.ImageURL,
		Gender:          req.Gender,
		Birthday:        optionalDate(req.Birthday),
		DateOfDeath:     optionalDate(req.DateOfDeath),
		Astrology:       req.Astrology,
		Birthplace:      req.Birthplace,
		Ethnicity:       req.Ethnicity,
		Nationality:     req.Nationality,
		CareerStartYear: req.CareerStartYear,
		CareerEndYear:   req.CareerEndYear,
		HeightCm:        req.HeightCm,
		WeightKg:        req.WeightKg,
		Measurements:    req.Measurements,
		Cupsize:         req.Cupsize,
		HairColor:       req.HairColor,
		EyeColor:        req.EyeColor,
		Tattoos:         req.Tattoos,
		Piercings:       req.Piercings,
		FakeBoobs:       req.FakeBoobs,
		SameSexOnly:     req.SameSexOnly,
		Strict:          strictQuery(c),
	}

	actor, err := h.Service.Update(id, input)
	if err != nil {
		if writeEntityConflict(c, err) {
			return
		}
		if apperrors.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Actor not found"})
			return
		}
		if apperrors.IsValidation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update actor"})
		return
	}

	c.JSON(http.StatusOK, actor)
}

func (h *ActorHandler) DeleteActor(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid actor ID")
	if !ok {
		return
	}

	if err := h.Service.Delete(id); err != nil {
		notFoundOrFailed(c, err, "Actor not found", "Failed to delete actor")
		return
	}

	c.JSON(http.StatusNoContent, nil)
}

func (h *ActorHandler) UploadActorImage(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid actor ID")
	if !ok {
		return
	}

	filename, ok := saveEntityImage(c, "image", h.ActorImageDir)
	if !ok {
		return
	}

	imageURL := "/actor-images/" + filename
	actor, err := h.Service.UpdateImageURL(id, imageURL)
	if err != nil {
		os.Remove(filepath.Join(h.ActorImageDir, filename))
		notFoundOrFailed(c, err, "Actor not found", "Failed to update actor image")
		return
	}

	c.JSON(http.StatusOK, actor)
}

func (h *ActorHandler) GetSceneActors(c *gin.Context) {
	id, ok := pathSceneID(c)
	if !ok {
		return
	}

	actors, err := h.Service.GetSceneActors(id)
	if err != nil {
		notFoundOrFailed(c, err, "Scene not found", "Failed to get scene actors")
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": actors})
}

func (h *ActorHandler) SetSceneActors(c *gin.Context) {
	id, ok := pathSceneID(c)
	if !ok {
		return
	}

	var req request.SetSceneActorsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	actors, err := h.Service.SetSceneActors(id, req.ActorIDs)
	if err != nil {
		notFoundOrFailed(c, err, "Scene not found", "Failed to set scene actors")
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": actors})
}
