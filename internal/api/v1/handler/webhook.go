package handler

import (
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// WebhookHandler serves the Discord webhooks (docs/WEBHOOKS.md): webhooks:view reads them
// (URLs masked) and their delivery log and previews messages, webhooks:manage edits and
// tests them.
type WebhookHandler struct {
	webhooks *core.WebhookService
}

func NewWebhookHandler(webhooks *core.WebhookService) *WebhookHandler {
	return &WebhookHandler{webhooks: webhooks}
}

type webhookCatalogResponse struct {
	Events          []core.WebhookEventType     `json:"events"`
	Categories      []core.WebhookEventCategory `json:"categories"`
	AuditActions    []core.AuditAction          `json:"audit_actions"`
	AuditCategories []core.AuditCategory        `json:"audit_categories"`
}

type webhookListResponse struct {
	Webhooks []core.WebhookView     `json:"webhooks"`
	Catalog  webhookCatalogResponse `json:"catalog"`
	// Enabled is webhooks.enabled (false: nothing is sent)
	Enabled bool `json:"enabled"`
	// LinksEnabled tells whether webhooks.public_base_url is set (links to GoonHub)
	LinksEnabled bool `json:"links_enabled"`
	// ImagesEnabled is webhooks.include_images (false: the image modes send no image)
	ImagesEnabled bool `json:"images_enabled"`
	CanManage     bool `json:"can_manage"`
	MaxWebhooks   int  `json:"max_webhooks"`
}

func webhookID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "Invalid webhook ID")
		return 0, false
	}
	return uint(id), true
}

// List answers GET /admin/webhooks: the webhooks, the event catalog and the audit actions
// (for the picker).
func (h *WebhookHandler) List(c *gin.Context) {
	list, err := h.webhooks.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	cfg := h.webhooks.Config()
	response.OK(c, webhookListResponse{
		Webhooks: list,
		Catalog: webhookCatalogResponse{
			Events:          core.WebhookEventTypes(),
			Categories:      core.WebhookEventCategories,
			AuditActions:    core.AuditActions(),
			AuditCategories: core.AuditCategories,
		},
		Enabled:       cfg.Enabled,
		LinksEnabled:  cfg.PublicBaseURL != "",
		ImagesEnabled: cfg.IncludeImages,
		CanManage:     middleware.HasPermission(c, core.PermWebhooksManage),
		MaxWebhooks:   cfg.MaxWebhooks,
	})
}

// Create answers POST /admin/webhooks.
func (h *WebhookHandler) Create(c *gin.Context) {
	var in core.WebhookInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	var actorID uint
	if u, err := middleware.GetUserFromContext(c); err == nil {
		actorID = u.UserID
	}
	w, err := h.webhooks.Create(c.Request.Context(), actorID, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, w)
}

// Update answers PUT /admin/webhooks/:id (an empty url keeps the current one).
func (h *WebhookHandler) Update(c *gin.Context) {
	id, ok := webhookID(c)
	if !ok {
		return
	}
	var in core.WebhookInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	w, err := h.webhooks.Update(c.Request.Context(), id, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, w)
}

// Delete answers DELETE /admin/webhooks/:id.
func (h *WebhookHandler) Delete(c *gin.Context) {
	id, ok := webhookID(c)
	if !ok {
		return
	}
	if err := h.webhooks.Delete(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// Deliveries answers GET /admin/webhooks/:id/deliveries: the last deliveries, newest first.
func (h *WebhookHandler) Deliveries(c *gin.Context) {
	id, ok := webhookID(c)
	if !ok {
		return
	}
	list, err := h.webhooks.Deliveries(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"deliveries": list})
}

// Test answers POST /admin/webhooks/:id/test: sends a test message now.
func (h *WebhookHandler) Test(c *gin.Context) {
	id, ok := webhookID(c)
	if !ok {
		return
	}
	res, err := h.webhooks.Test(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

// Preview answers POST /admin/webhooks/preview: the Discord message of a sample event.
func (h *WebhookHandler) Preview(c *gin.Context) {
	var in core.WebhookPreviewInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	payload, err := h.webhooks.Preview(in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, payload)
}
