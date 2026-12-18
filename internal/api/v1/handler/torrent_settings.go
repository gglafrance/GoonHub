package handler

import (
	"encoding/json"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// GetSettings answers the integration settings (no password).
func (h *TorrentHandler) GetSettings(c *gin.Context) {
	out, err := h.Settings.Get()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"settings": out, "status": h.Integration.Status()})
}

// UpdateSettings stores and applies the integration settings.
func (h *TorrentHandler) UpdateSettings(c *gin.Context) {
	var req core.TorrentSettingsUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Settings.Update(middleware.GetAccess(c).UserID, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"settings": out, "status": h.Integration.Status()})
}

// TestSettings checks a connection with the form values.
func (h *TorrentHandler) TestSettings(c *gin.Context) {
	var req core.TorrentConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	out, err := h.Settings.Test(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// GetPreferences answers the qBittorrent preferences (secrets removed).
func (h *TorrentHandler) GetPreferences(c *gin.Context) {
	out, err := h.ClientSettings.Preferences(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// SetPreferences changes qBittorrent preferences: {preferences: {key: value}}.
func (h *TorrentHandler) SetPreferences(c *gin.Context) {
	var req struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.SetPreferences(c.Request.Context(), middleware.GetAccess(c).UserID, req.Preferences); err != nil {
		response.Error(c, err)
		return
	}
	out, err := h.ClientSettings.Preferences(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// ListCategories answers the qBittorrent categories.
func (h *TorrentHandler) ListCategories(c *gin.Context) {
	out, err := h.ClientSettings.Categories(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"categories": out})
}

type torrentCategoryRequest struct {
	Name     string `json:"name"`
	SavePath string `json:"save_path"`
}

// CreateCategory creates a category: {name, save_path}.
func (h *TorrentHandler) CreateCategory(c *gin.Context) {
	var req torrentCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.CreateCategory(c.Request.Context(), req.Name, req.SavePath); err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"ok": true})
}

// EditCategory changes the save path of a category: {name, save_path}.
func (h *TorrentHandler) EditCategory(c *gin.Context) {
	var req torrentCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.EditCategory(c.Request.Context(), req.Name, req.SavePath); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// RemoveCategories removes categories: {names}.
func (h *TorrentHandler) RemoveCategories(c *gin.Context) {
	var req struct {
		Names []string `json:"names"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.RemoveCategories(c.Request.Context(), req.Names); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}

// ListTags answers the qBittorrent tags.
func (h *TorrentHandler) ListTags(c *gin.Context) {
	out, err := h.ClientSettings.Tags(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"tags": out})
}

// CreateTags creates tags: {tags}.
func (h *TorrentHandler) CreateTags(c *gin.Context) {
	var req struct {
		Tags []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.CreateTags(c.Request.Context(), req.Tags); err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"ok": true})
}

// DeleteTags deletes tags: {tags}.
func (h *TorrentHandler) DeleteTags(c *gin.Context) {
	var req struct {
		Tags []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	if err := h.ClientSettings.DeleteTags(c.Request.Context(), req.Tags); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true})
}
