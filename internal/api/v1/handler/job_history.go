package handler

import (
	"context"
	"fmt"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/api/v1/validators"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// JobHandler handles job-related requests
type JobHandler struct {
	jobHistoryService *core.JobHistoryService
	processingService *core.SceneProcessingService
	jobQueueFeeder    *core.JobQueueFeeder
	failures          *core.SceneFailureService
}

// NewJobHandler creates a new JobHandler
func NewJobHandler(
	jobHistoryService *core.JobHistoryService,
	processingService *core.SceneProcessingService,
	jobQueueFeeder *core.JobQueueFeeder,
	failures *core.SceneFailureService,
) *JobHandler {
	return &JobHandler{
		jobHistoryService: jobHistoryService,
		processingService: processingService,
		jobQueueFeeder:    jobQueueFeeder,
		failures:          failures,
	}
}

// ListJobs returns paginated job history with queue status
func (h *JobHandler) ListJobs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	jobs, total, err := h.jobHistoryService.ListJobs(page, limit, status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list jobs"})
		return
	}

	activeJobs, err := h.jobHistoryService.ListActiveJobs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list active jobs"})
		return
	}

	// Filter active jobs to only those actually in a worker pool.
	// DB marks jobs as 'running' when claimed, but they may have completed
	// before the result handler updates the DB status.
	var verifiedActive []data.JobHistory
	for _, job := range activeJobs {
		// Jobs leased to remote workers run outside the pools: their row is the truth.
		if _, inPool := h.processingService.GetExecutingJob(job.JobID); inPool || job.WorkerID != nil {
			verifiedActive = append(verifiedActive, job)
		}
	}

	poolConfig := h.processingService.GetPoolConfig()
	queueStatus := h.processingService.GetQueueStatus()

	// Use worker pool atomic active counters for accurate running numbers.
	// This matches the same data source used by JobStatusService for the SSE header,
	// avoiding the race-prone (DB count - channel size) calculation.
	pendingByPhase, _ := h.jobHistoryService.CountPendingByPhase()

	c.JSON(http.StatusOK, gin.H{
		"data":         jobs,
		"total":        total,
		"page":         page,
		"limit":        limit,
		"active_count": len(verifiedActive),
		"active_jobs":  verifiedActive,
		"retention":    h.jobHistoryService.GetRetention(),
		"pool_config":  poolConfig,
		"queue_status": gin.H{
			"metadata_queued":             queueStatus.MetadataQueued,
			"thumbnail_queued":            queueStatus.ThumbnailQueued,
			"sprites_queued":              queueStatus.SpritesQueued,
			"animated_thumbnails_queued":  queueStatus.AnimatedThumbnailsQueued,
			"fingerprint_queued":          queueStatus.FingerprintQueued,
			"integrity_queued":            queueStatus.IntegrityQueued,
			"metadata_running":            queueStatus.MetadataActive,
			"thumbnail_running":           queueStatus.ThumbnailActive,
			"sprites_running":             queueStatus.SpritesActive,
			"animated_thumbnails_running": queueStatus.AnimatedThumbnailsActive,
			"fingerprint_running":         queueStatus.FingerprintActive,
			"integrity_running":           queueStatus.IntegrityActive,
			"metadata_pending":            pendingByPhase["metadata"],
			"thumbnail_pending":           pendingByPhase["thumbnail"],
			"sprites_pending":             pendingByPhase["sprites"],
			"animated_thumbnails_pending": pendingByPhase["animated_thumbnails"],
			"fingerprint_pending":         pendingByPhase["fingerprint"],
			"integrity_pending":           pendingByPhase["integrity"],
		},
	})
}

// validateForceTarget checks the force_target of a phase: what to regenerate for
// animated_thumbnails, the mode (quick, full) for integrity; no other phase takes one.
func validateForceTarget(phase, forceTarget string) error {
	if forceTarget == "" {
		return nil
	}
	switch phase {
	case "animated_thumbnails":
		return validators.ValidateForceTarget(forceTarget)
	case "integrity":
		return validators.ValidateIntegrityMode(forceTarget)
	}
	return fmt.Errorf("force_target is only supported for the animated_thumbnails and integrity phases")
}

// TriggerPhase manually triggers a processing phase for a scene
func (h *JobHandler) TriggerPhase(c *gin.Context) {
	idStr := c.Param("id")
	sceneID, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return
	}

	phase := c.Param("phase")
	if err := validators.ValidatePhase(phase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	forceTarget := c.Query("force_target")
	if err := validateForceTarget(phase, forceTarget); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.processingService.SubmitPhaseWithForce(uint(sceneID), phase, 1, forceTarget); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Phase %s triggered for scene %d", phase, sceneID)})
}

// TriggerBulkPhase triggers a processing phase for multiple scenes
func (h *JobHandler) TriggerBulkPhase(c *gin.Context) {
	var req struct {
		Phase          string `json:"phase"`
		Mode           string `json:"mode"`
		ForceTarget    string `json:"force_target"`
		SceneIDs       []uint `json:"scene_ids"`
		IncludeFailing bool   `json:"include_failing"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if err := validators.ValidateProcessingPhase(req.Phase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := validators.ValidateJobMode(req.Mode); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := validateForceTarget(req.Phase, req.ForceTarget); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.SceneIDs) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scene_ids must not exceed 1000 items"})
		return
	}

	result, err := h.processingService.SubmitBulkPhase(req.Phase, req.Mode, req.ForceTarget, req.SceneIDs, req.IncludeFailing)
	if err != nil {
		status := http.StatusInternalServerError
		if req.Phase == "fingerprint" && !h.processingService.IsDuplicationEnabled() {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":         fmt.Sprintf("Bulk %s phase triggered (%s mode)", req.Phase, req.Mode),
		"submitted":       result.Submitted,
		"skipped":         result.Skipped,
		"skipped_failing": result.SkippedFailing,
		"errors":          result.Errors,
	})
}

// CancelJob cancels a running job
func (h *JobHandler) CancelJob(c *gin.Context) {
	jobID := c.Param("id")
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job ID is required"})
		return
	}

	if err := h.processingService.CancelJob(jobID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Job cancelled", "job_id": jobID})
}

// RetryJob manually retries a failed job
func (h *JobHandler) RetryJob(c *gin.Context) {
	jobID := c.Param("id")
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job ID is required"})
		return
	}

	if err := h.jobHistoryService.RetryJob(jobID); err != nil {
		response.Error(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Job retried", "job_id": jobID})
}

// ListRecentFailed returns recently failed jobs
func (h *JobHandler) ListRecentFailed(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "5"))
	if limit < 1 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}

	jobs, err := h.jobHistoryService.ListRecentFailed(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list recent failed jobs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": jobs})
}

// RetryAllFailed retries all failed jobs
func (h *JobHandler) RetryAllFailed(c *gin.Context) {
	retried, err := h.jobHistoryService.RetryAllFailed()
	if err != nil {
		response.Error(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Retried %d failed jobs", retried),
		"retried": retried,
	})
}

// RetryBatch retries a batch of failed jobs by their IDs
func (h *JobHandler) RetryBatch(c *gin.Context) {
	var req struct {
		JobIDs []string `json:"job_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if len(req.JobIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_ids must not be empty"})
		return
	}
	if len(req.JobIDs) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_ids must not exceed 100 items"})
		return
	}

	retried, errors := h.jobHistoryService.RetryBatch(req.JobIDs)

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Retried %d jobs (%d errors)", retried, errors),
		"retried": retried,
		"errors":  errors,
	})
}

// ClearFailed deletes all failed jobs from history
func (h *JobHandler) ClearFailed(c *gin.Context) {
	deleted, err := h.jobHistoryService.ClearFailed()
	if err != nil {
		response.Error(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Cleared %d failed jobs", deleted),
		"deleted": deleted,
	})
}

// cancelBulkRequest is the body of POST /admin/jobs/cancel-bulk.
type cancelBulkRequest struct {
	Phase          string `json:"phase"`
	IncludeRunning bool   `json:"include_running"`
}

// CancelBulk cancels every pending and queued job of a phase ("all" for every phase), and its
// running jobs with include_running.
// POST /api/v1/admin/jobs/cancel-bulk
func (h *JobHandler) CancelBulk(c *gin.Context) {
	var req cancelBulkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if _, err := core.ResolveBulkCancelPhases(req.Phase); err != nil {
		response.Error(c, err)
		return
	}

	result, err := h.jobQueueFeeder.CancelBulk(req.Phase, req.IncludeRunning)
	if err != nil {
		response.Error(c, err)
		return
	}

	total := result.PendingCancelled + int64(result.QueuedSkipped) + int64(result.RunningCancelled)
	c.JSON(http.StatusOK, gin.H{
		"message":           fmt.Sprintf("Cancelled %d jobs", total),
		"phases":            result.Phases,
		"pending_cancelled": result.PendingCancelled,
		"queued_skipped":    result.QueuedSkipped,
		"running_cancelled": result.RunningCancelled,
		"include_running":   result.IncludeRunning,
	})
}

// GetHistoryPurge returns the job history purge settings, the number of rows a purge would
// delete now and the last purge run.
// GET /api/v1/admin/jobs/history-purge
func (h *JobHandler) GetHistoryPurge(c *gin.Context) {
	preview, err := h.jobHistoryService.PreviewPurge()
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"settings": h.jobHistoryService.GetPurgeSettings(),
		"preview":  preview,
		"last_run": h.jobHistoryService.LastPurge(),
	})
}

// PurgeHistory purges the old finished jobs now.
// POST /api/v1/admin/jobs/history-purge
func (h *JobHandler) PurgeHistory(c *gin.Context) {
	// Not tied to the request: a closed tab must not stop the purge halfway.
	result, err := h.jobHistoryService.PurgeHistory(context.Background(), core.HistoryPurgeManual)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": fmt.Sprintf("Purged %d job history records", result.Total),
		"result":  result,
	})
}
