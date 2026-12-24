package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// maxWhatsNewBodyBytes caps the bodies of the What's new routes (an announcement is at most
// 5000 characters).
const maxWhatsNewBodyBytes = 64 << 10

// GetWhatsNew answers the releases and announcements the user may see, with what is unread
// (GET /whats-new, docs/WHATS_NEW.md).
func (h *SettingsHandler) GetWhatsNew(c *gin.Context) {
	view, err := h.WhatsNew.Get(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// GetWhatsNewStatus answers the unread count and whether the window opens on its own
// (GET /whats-new/status).
func (h *SettingsHandler) GetWhatsNewStatus(c *gin.Context) {
	status, err := h.WhatsNew.Status(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, status)
}

// MarkWhatsNewRead marks items read (POST /whats-new/read, body {keys} or {all: true}) and
// answers the new status.
func (h *SettingsHandler) MarkWhatsNewRead(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWhatsNewBodyBytes)
	var req request.MarkWhatsNewReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	status, err := h.WhatsNew.MarkRead(c.Request.Context(), middleware.GetAccess(c), req.Keys, req.All)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, status)
}

// ListAnnouncements lists the announcements for Settings (GET /announcements).
func (h *SettingsHandler) ListAnnouncements(c *gin.Context) {
	list, err := h.WhatsNew.ListAnnouncements(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"announcements": list})
}

// CreateAnnouncement publishes an announcement (POST /announcements).
func (h *SettingsHandler) CreateAnnouncement(c *gin.Context) {
	in, ok := bindAnnouncement(c)
	if !ok {
		return
	}
	view, err := h.WhatsNew.CreateAnnouncement(c.Request.Context(), middleware.GetAccess(c), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, view)
}

// UpdateAnnouncement edits an announcement (PUT /announcements/:id).
func (h *SettingsHandler) UpdateAnnouncement(c *gin.Context) {
	id, ok := parseIDParam(c, "announcement")
	if !ok {
		return
	}
	in, ok := bindAnnouncement(c)
	if !ok {
		return
	}
	view, err := h.WhatsNew.UpdateAnnouncement(c.Request.Context(), middleware.GetAccess(c), id, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// DeleteAnnouncement deletes an announcement (DELETE /announcements/:id).
func (h *SettingsHandler) DeleteAnnouncement(c *gin.Context) {
	id, ok := parseIDParam(c, "announcement")
	if !ok {
		return
	}
	if err := h.WhatsNew.DeleteAnnouncement(c.Request.Context(), middleware.GetAccess(c), id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func bindAnnouncement(c *gin.Context) (core.AnnouncementInput, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWhatsNewBodyBytes)
	var req request.AnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return core.AnnouncementInput{}, false
	}
	return core.AnnouncementInput{Title: req.Title, Body: req.Body}, true
}
