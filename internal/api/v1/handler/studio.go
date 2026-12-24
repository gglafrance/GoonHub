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

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type StudioHandler struct {
	Service         *core.StudioService
	StudioLogoDir   string
	MaxItemsPerPage int
}

func NewStudioHandler(service *core.StudioService, studioLogoDir string, maxItemsPerPage int) *StudioHandler {
	return &StudioHandler{
		Service:         service,
		StudioLogoDir:   studioLogoDir,
		MaxItemsPerPage: maxItemsPerPage,
	}
}

func (h *StudioHandler) ListStudios(c *gin.Context) {
	page, limit := pageQuery(c, h.MaxItemsPerPage)
	query := c.Query("q")
	sort := c.Query("sort")

	studios, total, err := h.Service.List(page, limit, query, sort)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list studios"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  toStudioListItems(studios, query),
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// byUUID returns the studio of the :uuid path parameter, or answers the error.
func (h *StudioHandler) byUUID(c *gin.Context) (*data.StudioWithCount, bool) {
	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid studio UUID"})
		return nil, false
	}

	studio, err := h.Service.GetByUUID(uuidStr)
	if err != nil {
		notFoundOrFailed(c, err, "Studio not found", "Failed to get studio")
		return nil, false
	}
	return studio, true
}

func (h *StudioHandler) GetStudioByUUID(c *gin.Context) {
	studio, ok := h.byUUID(c)
	if !ok {
		return
	}

	c.JSON(http.StatusOK, studio)
}

func (h *StudioHandler) GetStudioScenes(c *gin.Context) {
	studio, ok := h.byUUID(c)
	if !ok {
		return
	}
	page, limit := pageQuery(c, h.MaxItemsPerPage)

	scenes, total, err := h.Service.GetStudioScenes(studio.ID, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get studio scenes"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  response.ToSceneListItems(scenes, fileVisibility(c)),
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (h *StudioHandler) CreateStudio(c *gin.Context) {
	var req request.CreateStudioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name is required"})
		return
	}

	input := core.CreateStudioInput{
		Name:        req.Name,
		Aliases:     req.Aliases,
		Strict:      strictQuery(c),
		ShortName:   req.ShortName,
		URL:         req.URL,
		Description: req.Description,
		Rating:      req.Rating,
		Logo:        req.Logo,
		Favicon:     req.Favicon,
		Poster:      req.Poster,
		PornDBID:    req.PornDBID,
		ParentID:    req.ParentID,
		NetworkID:   req.NetworkID,
	}

	studio, err := h.Service.Create(input)
	if err != nil {
		if writeEntityConflict(c, err) {
			return
		}
		if apperrors.IsValidation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create studio"})
		return
	}

	c.JSON(http.StatusCreated, studio)
}

func (h *StudioHandler) UpdateStudio(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid studio ID")
	if !ok {
		return
	}

	var req request.UpdateStudioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	input := core.UpdateStudioInput{
		Name:        req.Name,
		Aliases:     req.Aliases,
		Strict:      strictQuery(c),
		ShortName:   req.ShortName,
		URL:         req.URL,
		Description: req.Description,
		Rating:      req.Rating,
		Logo:        req.Logo,
		Favicon:     req.Favicon,
		Poster:      req.Poster,
		PornDBID:    req.PornDBID,
		ParentID:    req.ParentID,
		NetworkID:   req.NetworkID,
	}

	studio, err := h.Service.Update(id, input)
	if err != nil {
		if writeEntityConflict(c, err) {
			return
		}
		if apperrors.IsNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Studio not found"})
			return
		}
		if apperrors.IsValidation(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update studio"})
		return
	}

	c.JSON(http.StatusOK, studio)
}

func (h *StudioHandler) DeleteStudio(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid studio ID")
	if !ok {
		return
	}

	if err := h.Service.Delete(id); err != nil {
		notFoundOrFailed(c, err, "Studio not found", "Failed to delete studio")
		return
	}

	c.JSON(http.StatusNoContent, nil)
}

func (h *StudioHandler) UploadStudioLogo(c *gin.Context) {
	id, ok := pathID(c, "id", "Invalid studio ID")
	if !ok {
		return
	}

	filename, ok := saveEntityImage(c, "logo", h.StudioLogoDir)
	if !ok {
		return
	}

	logoURL := "/studio-logos/" + filename
	studio, err := h.Service.UpdateLogoURL(id, logoURL)
	if err != nil {
		os.Remove(filepath.Join(h.StudioLogoDir, filename))
		notFoundOrFailed(c, err, "Studio not found", "Failed to update studio logo")
		return
	}

	c.JSON(http.StatusOK, studio)
}

func (h *StudioHandler) GetSceneStudio(c *gin.Context) {
	id, ok := pathSceneID(c)
	if !ok {
		return
	}

	studio, err := h.Service.GetSceneStudio(id)
	if err != nil {
		notFoundOrFailed(c, err, "Scene not found", "Failed to get scene studio")
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": studio})
}

func (h *StudioHandler) SetSceneStudio(c *gin.Context) {
	id, ok := pathSceneID(c)
	if !ok {
		return
	}

	var req request.SetSceneStudioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	studio, err := h.Service.SetSceneStudio(id, req.StudioID)
	if err != nil {
		notFoundOrFailed(c, err, err.Error(), "Failed to set scene studio")
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": studio})
}
