package handler

import (
	"goonhub/internal/core"
	"goonhub/internal/data"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// DLQHandler handles dead letter queue requests
type DLQHandler struct {
	dlqService *core.DLQService
}

// NewDLQHandler creates a new DLQHandler
func NewDLQHandler(dlqService *core.DLQService) *DLQHandler {
	return &DLQHandler{
		dlqService: dlqService,
	}
}

// dlqListEntry is a DLQ entry in the list response: every field except original_error (the
// error of the first failure, a large text the UI never shows; last_error is the one shown).
type dlqListEntry struct {
	ID           uint       `json:"id"`
	JobID        string     `json:"job_id"`
	SceneID      uint       `json:"scene_id"`
	SceneTitle   string     `json:"scene_title"`
	Phase        string     `json:"phase"`
	FailureCount int        `json:"failure_count"`
	LastError    string     `json:"last_error"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	AbandonedAt  *time.Time `json:"abandoned_at,omitempty"`
}

func newDLQListEntry(e data.DLQEntry) dlqListEntry {
	return dlqListEntry{
		ID:           e.ID,
		JobID:        e.JobID,
		SceneID:      e.SceneID,
		SceneTitle:   e.SceneTitle,
		Phase:        e.Phase,
		FailureCount: e.FailureCount,
		LastError:    e.LastError,
		Status:       e.Status,
		CreatedAt:    e.CreatedAt,
		UpdatedAt:    e.UpdatedAt,
		AbandonedAt:  e.AbandonedAt,
	}
}

// ListDLQ returns paginated dead letter queue entries
func (h *DLQHandler) ListDLQ(c *gin.Context) {
	if h.dlqService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "DLQ service not available"})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	status := c.DefaultQuery("status", "")

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	var entries []data.DLQEntry
	var total int64
	var err error

	if status != "" {
		entries, total, err = h.dlqService.ListByStatus(status, page, limit)
	} else {
		entries, total, err = h.dlqService.ListAll(page, limit)
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list DLQ entries"})
		return
	}

	stats, _ := h.dlqService.GetStats()

	list := make([]dlqListEntry, len(entries))
	for i, e := range entries {
		list[i] = newDLQListEntry(e)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  list,
		"total": total,
		"page":  page,
		"limit": limit,
		"stats": stats,
	})
}

// RetryFromDLQ retries a job from the dead letter queue
func (h *DLQHandler) RetryFromDLQ(c *gin.Context) {
	if h.dlqService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "DLQ service not available"})
		return
	}

	jobID := c.Param("job_id")
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_id is required"})
		return
	}

	if err := h.dlqService.RetryFromDLQ(jobID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Job resubmitted from DLQ", "job_id": jobID})
}

// AbandonDLQ marks a DLQ entry as abandoned
func (h *DLQHandler) AbandonDLQ(c *gin.Context) {
	if h.dlqService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "DLQ service not available"})
		return
	}

	jobID := c.Param("job_id")
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_id is required"})
		return
	}

	if err := h.dlqService.Abandon(jobID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "DLQ entry abandoned", "job_id": jobID})
}
