package handler

import (
	"net/http"
	"strconv"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// TracklistHandler serves the tracklists of the compilations and their analysis
// (docs/TRACKLISTS.md).
type TracklistHandler struct {
	analysisRuns
	service *core.SegmentService
}

func NewTracklistHandler(service *core.SegmentService) *TracklistHandler {
	return &TracklistHandler{analysisRuns: analysisRuns{runner: service.Runner()}, service: service}
}

// Get returns the tracklist of a scene and the compilations it appears in.
// GET /api/v1/scenes/:id/tracklist
func (h *TracklistHandler) Get(c *gin.Context) {
	id, ok := sceneIDParam(c)
	if !ok {
		return
	}
	list, err := h.service.GetTracklist(id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, list)
}

// CreateMarkers adds a marker of the user on each entry.
// POST /api/v1/scenes/:id/tracklist/markers
func (h *TracklistHandler) CreateMarkers(c *gin.Context) {
	id, ok := sceneIDParam(c)
	if !ok {
		return
	}
	res, err := h.service.CreateMarkers(middleware.GetAccess(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

// CreatePlaylist makes a private playlist of the scenes of the tracklist.
// POST /api/v1/scenes/:id/tracklist/playlist {"name": ""}
func (h *TracklistHandler) CreatePlaylist(c *gin.Context) {
	id, ok := sceneIDParam(c)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
			return
		}
	}
	playlist, err := h.service.CreatePlaylist(middleware.GetAccess(c), id, req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"uuid": playlist.UUID, "name": playlist.Name})
}

// SetCompilation tells whether the scene is a compilation, null to decide automatically.
// PUT /api/v1/scenes/:id/tracklist/compilation {"is_compilation": true}
func (h *TracklistHandler) SetCompilation(c *gin.Context) {
	id, ok := sceneIDParam(c)
	if !ok {
		return
	}
	var req struct {
		IsCompilation *bool `json:"is_compilation"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if err := h.service.SetCompilation(id, req.IsCompilation, middleware.GetAccess(c).UserID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// GetSettings returns the settings.
// GET /api/v1/admin/tracklists/settings
func (h *TracklistHandler) GetSettings(c *gin.Context) {
	cfg, err := h.service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, cfg)
}

// UpdateSettings changes the given settings, the others keep their value.
// PUT /api/v1/admin/tracklists/settings
func (h *TracklistHandler) UpdateSettings(c *gin.Context) {
	cfg, err := h.service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if cfg, err = h.service.UpdateSettings(cfg); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, cfg)
}

// GetStatus returns the progress of the analysis.
// GET /api/v1/admin/tracklists/status
func (h *TracklistHandler) GetStatus(c *gin.Context) {
	status, err := h.service.Status()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, status)
}

type hideSegmentsRequest struct {
	SegmentIDs []uint `json:"segment_ids"`
}

// Hide hides wrong passages for good; Restore shows them again.
// POST /api/v1/admin/tracklists/hidden {"segment_ids": [1, 2]}
func (h *TracklistHandler) Hide(c *gin.Context) { h.setHidden(c, true) }

// Restore shows hidden passages again.
// POST /api/v1/admin/tracklists/hidden/restore {"segment_ids": [1, 2]}
func (h *TracklistHandler) Restore(c *gin.Context) { h.setHidden(c, false) }

func (h *TracklistHandler) setHidden(c *gin.Context, hidden bool) {
	var req hideSegmentsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	n, err := h.service.Hide(req.SegmentIDs, hidden, middleware.GetAccess(c).UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"changed": n})
}

// hiddenSegmentItem is a hidden passage in the settings.
type hiddenSegmentItem struct {
	ID         uint               `json:"id"`
	A          hiddenSegmentScene `json:"a"`
	B          hiddenSegmentScene `json:"b"`
	MatchType  string             `json:"match_type"`
	Confidence float64            `json:"confidence"`
	HiddenAt   *time.Time         `json:"hidden_at"`
	HiddenBy   string             `json:"hidden_by"`
}

type hiddenSegmentScene struct {
	SceneID uint    `json:"scene_id"`
	Title   string  `json:"title"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
}

// ListHidden lists the hidden passages, last hidden first.
// GET /api/v1/admin/tracklists/hidden?page=1&limit=20
func (h *TracklistHandler) ListHidden(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = max(1, page), min(max(1, limit), 100)
	rows, total, err := h.service.ListHidden(page, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	items := make([]hiddenSegmentItem, len(rows))
	for i, r := range rows {
		items[i] = hiddenSegmentItem{ID: r.ID, MatchType: r.MatchType, Confidence: r.Confidence, HiddenAt: r.HiddenAt, HiddenBy: r.HiddenByName,
			A: hiddenSegmentScene{SceneID: r.SceneAID, Title: r.TitleA, Start: r.AStart, End: r.AEnd},
			B: hiddenSegmentScene{SceneID: r.SceneBID, Title: r.TitleB, Start: r.BStart, End: r.BEnd}}
	}
	response.OK(c, response.NewPaginatedResponse(items, page, limit, total))
}
