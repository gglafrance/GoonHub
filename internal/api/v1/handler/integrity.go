package handler

import (
	"net/http"
	"strconv"

	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

// IntegrityHandler serves the integrity check of the media files (docs/INTEGRITY_CHECK.md):
// results (integrity:view) and launching checks (integrity:run). The checks only read files.
type IntegrityHandler struct {
	service *core.IntegrityService
}

// NewIntegrityHandler creates an integrity handler.
func NewIntegrityHandler(service *core.IntegrityService) *IntegrityHandler {
	return &IntegrityHandler{service: service}
}

// GetSummary returns the counts per status.
// GET /api/v1/admin/integrity
func (h *IntegrityHandler) GetSummary(c *gin.Context) {
	summary, err := h.service.Summary()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, summary)
}

// ListScenes lists the scenes of a status or filter.
// GET /api/v1/admin/integrity/scenes?status=corrupt&q=&page=1&limit=20
func (h *IntegrityHandler) ListScenes(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	list, err := h.service.List(data.IntegrityListFilter{Status: c.Query("status"), Query: c.Query("q")}, page, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	items := response.ToIntegrityItems(list.Items, fileVisibility(c))
	response.OK(c, response.NewPaginatedResponse(items, list.Page, list.Limit, list.Total))
}

// GetScene returns the integrity of one scene (the watch page).
// GET /api/v1/scenes/:id/integrity
func (h *IntegrityHandler) GetScene(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return
	}
	item, err := h.service.GetForScene(uint(id))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.ToIntegrityItem(*item, fileVisibility(c)))
}

// CheckScene queues a check of one scene.
// POST /api/v1/admin/integrity/scenes/:id/check {"mode": "quick"|"full"}
func (h *IntegrityHandler) CheckScene(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
			return
		}
	}
	mode, err := h.service.CheckScene(uint(id), req.Mode)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"scene_id": id, "mode": mode, "queued": true})
}

// Run queues the checks of a scope, on a selection or the library.
// POST /api/v1/admin/integrity/check {"mode": "quick", "scope": "missing", "scene_ids": [..]}
func (h *IntegrityHandler) Run(c *gin.Context) {
	var req core.IntegrityRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	res, err := h.service.Run(req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}
