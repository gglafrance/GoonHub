package processing

import (
	"fmt"
	"goonhub/internal/data"
	"goonhub/internal/jobs"

	"go.uber.org/zap"
)

// MatchingService handles fingerprint matching and indexing (used by the fingerprint commit,
// jobs.FingerprintCommitter).
type MatchingService = jobs.FingerprintMatcher

// MatchResult represents a fingerprint match between two scenes
type MatchResult = jobs.MatchResult

// ResultHandler processes job results from worker pools
type ResultHandler struct {
	repo           data.SceneRepository
	markerThumbGen jobs.MarkerThumbnailGenerator
	eventBus       EventPublisher
	jobHistory     JobHistoryRecorder
	phaseTracker   *PhaseTracker
	poolManager      *PoolManager
	indexer          SceneIndexer
	logger           *zap.Logger

	// onPhaseComplete is called when a phase completes to submit follow-up phases
	onPhaseComplete func(sceneID uint, phase string) error

	// router routes the phases between the local pools and the remote workers (optional)
	router PhaseRouter
}

// SetPhaseRouter sets the phase routing: after metadata, sprites are submitted straight to
// the local pool only when remote workers may not take them; otherwise they go through the
// job queue like the other phases, where local pools and workers compete.
func (rh *ResultHandler) SetPhaseRouter(r PhaseRouter) {
	rh.router = r
}

// spritesThroughQueue reports whether the sprites triggered after metadata must go through
// the job queue (remote workers may take them) rather than straight to the local pool.
func (rh *ResultHandler) spritesThroughQueue() bool {
	return rh.router != nil && rh.router.RemoteAllowed("sprites")
}

// NewResultHandler creates a new ResultHandler
func NewResultHandler(
	repo data.SceneRepository,
	markerThumbGen jobs.MarkerThumbnailGenerator,
	eventBus EventPublisher,
	jobHistory JobHistoryRecorder,
	phaseTracker *PhaseTracker,
	poolManager *PoolManager,
	logger *zap.Logger,
) *ResultHandler {
	return &ResultHandler{
		repo:           repo,
		markerThumbGen: markerThumbGen,
		eventBus:       eventBus,
		jobHistory:     jobHistory,
		phaseTracker:   phaseTracker,
		poolManager:    poolManager,
		logger:         logger,
	}
}

// SetIndexer sets the scene indexer for search index updates
func (rh *ResultHandler) SetIndexer(indexer SceneIndexer) {
	rh.indexer = indexer
}

// SetMatchingService sets the matcher of the fingerprint commit step.
func (rh *ResultHandler) SetMatchingService(ms MatchingService) {
	if c := rh.poolManager.FingerprintCommitter(); c != nil {
		c.SetMatcher(ms)
	}
}

// SetOnPhaseComplete sets the callback for phase completion
func (rh *ResultHandler) SetOnPhaseComplete(fn func(sceneID uint, phase string) error) {
	rh.onPhaseComplete = fn
}

// ProcessPoolResults processes results from a worker pool
func (rh *ResultHandler) ProcessPoolResults(pool *jobs.WorkerPool) {
	for result := range pool.Results() {
		rh.HandleResult(result)
	}
}

// HandleResult runs the post-processing of one finished job: job history, events, phase
// tracking and the phases triggered after it. The phase's commit has already happened (in the
// job, or in the remote complete handler). For a remote job, result.Data may carry the
// committed result directly: *jobs.SpritesResult for sprites, *jobs.FingerprintResult for
// fingerprint (the local jobs pass themselves).
func (rh *ResultHandler) HandleResult(result jobs.JobResult) {
	switch result.Status {
	case jobs.JobStatusCompleted:
		rh.handleCompleted(result)
	case jobs.JobStatusFailed:
		rh.handleFailed(result)
	case jobs.JobStatusCancelled:
		rh.handleCancelled(result)
	case jobs.JobStatusTimedOut:
		rh.handleTimedOut(result)
	}
}

func (rh *ResultHandler) handleCompleted(result jobs.JobResult) {
	rh.logger.Info("Job phase completed",
		zap.String("job_id", result.JobID),
		zap.String("phase", result.Phase),
		zap.Uint("scene_id", result.SceneID),
	)

	if rh.jobHistory != nil {
		rh.jobHistory.RecordJobComplete(result.JobID, result.SceneID, result.Phase)
	}

	switch result.Phase {
	case "metadata":
		rh.onMetadataComplete(result)
	case "thumbnail":
		rh.onThumbnailComplete(result)
	case "sprites":
		rh.onSpritesComplete(result)
	case "animated_thumbnails":
		rh.onAnimatedThumbnailsComplete(result)
	case "fingerprint":
		rh.onFingerprintComplete(result)
	case "integrity":
		rh.onIntegrityComplete(result)
	}
}

func (rh *ResultHandler) onMetadataComplete(result jobs.JobResult) {
	metadataJob, ok := result.Data.(*jobs.MetadataJob)
	if !ok {
		rh.logger.Error("Invalid metadata job result data", zap.Uint("scene_id", result.SceneID))
		return
	}

	meta := metadataJob.GetResult()
	if meta == nil {
		rh.logger.Error("Metadata result is nil", zap.Uint("scene_id", result.SceneID))
		return
	}

	// Re-index scene after metadata extraction (duration/resolution now available)
	if rh.indexer != nil {
		if scene, err := rh.repo.GetByID(result.SceneID); err == nil {
			if err := rh.indexer.UpdateSceneIndex(scene); err != nil {
				rh.logger.Warn("Failed to update scene in search index after metadata",
					zap.Uint("scene_id", result.SceneID),
					zap.Error(err),
				)
			}
		}
	}

	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:metadata_complete",
		SceneID: result.SceneID,
		Data: map[string]any{
			"duration": meta.Duration,
			"width":    meta.Width,
			"height":   meta.Height,
		},
	})

	// Determine which phases should be triggered after metadata
	phasesToTrigger := rh.phaseTracker.GetPhasesTriggeredAfter("metadata")

	// If no triggers configured, nothing follows metadata automatically
	if len(phasesToTrigger) == 0 {
		rh.logger.Info("No phases configured to trigger after metadata",
			zap.Uint("scene_id", result.SceneID),
		)
		rh.checkAndMarkComplete(result.SceneID, "metadata")
		return
	}

	// Initialize phase tracking for this scene
	rh.phaseTracker.InitPhaseState(result.SceneID)

	// Retrieve the scene path from the metadata job
	scenePath := metadataJob.GetScenePath()

	// Read runtime quality config
	qualityConfig := rh.poolManager.GetQualityConfig()
	cfg := rh.poolManager.GetConfig()

	submitThumbnail := false
	submitSprites := false
	var otherPhases []string
	for _, phase := range phasesToTrigger {
		switch phase {
		case "thumbnail":
			submitThumbnail = true
		case "sprites":
			if rh.spritesThroughQueue() {
				otherPhases = append(otherPhases, phase)
			} else {
				submitSprites = true
			}
		default:
			otherPhases = append(otherPhases, phase)
		}
	}

	var thumbnailJob *jobs.ThumbnailJob
	var spritesJob *jobs.SpritesJob

	if submitThumbnail {
		rh.logger.Info("Creating thumbnail job from metadata result",
			zap.Uint("result_scene_id", result.SceneID),
			zap.Uint("metadata_job_scene_id", metadataJob.GetSceneID()),
			zap.String("scene_path", scenePath),
		)
		thumbnailJob = jobs.NewThumbnailJob(
			result.SceneID,
			scenePath,
			cfg.ThumbnailDir,
			meta.TileWidth,
			meta.TileHeight,
			meta.TileWidthLarge,
			meta.TileHeightLarge,
			meta.Duration,
			qualityConfig.FrameQualitySm,
			qualityConfig.FrameQualityLg,
			rh.repo,
			rh.logger,
			rh.markerThumbGen,
		)

		thumbnailErr := rh.poolManager.SubmitToThumbnailPool(thumbnailJob)
		if thumbnailErr != nil {
			if jobs.IsDuplicateJobError(thumbnailErr) {
				rh.logger.Info("Duplicate thumbnail job skipped",
					zap.Uint("scene_id", result.SceneID),
				)
				thumbnailJob = nil
			} else {
				rh.logger.Error("Failed to submit thumbnail job",
					zap.Uint("scene_id", result.SceneID),
					zap.Error(thumbnailErr),
				)
				rh.repo.UpdateProcessingStatus(result.SceneID, "failed", "failed to submit thumbnail job")
				return
			}
		}
	}

	if submitSprites {
		spritesJob = jobs.NewSpritesJob(
			result.SceneID,
			scenePath,
			cfg.SpriteDir,
			cfg.VttDir,
			meta.TileWidth,
			meta.TileHeight,
			meta.Duration,
			cfg.FrameInterval,
			qualityConfig.FrameQualitySprites,
			cfg.GridCols,
			cfg.GridRows,
			qualityConfig.SpritesConcurrency,
			rh.repo,
			rh.logger,
		)
		spritesJob.SetStagingRoot(jobs.StagingRoot(cfg.StagingDir, cfg.SpriteDir))
		if rh.jobHistory != nil {
			jh := rh.jobHistory
			spritesJob.SetProgressCallback(func(jobID string, progress int) {
				jh.UpdateProgress(jobID, progress)
			})
		}

		spritesErr := rh.poolManager.SubmitToSpritesPool(spritesJob)
		if spritesErr != nil {
			if jobs.IsDuplicateJobError(spritesErr) {
				rh.logger.Info("Duplicate sprites job skipped",
					zap.Uint("scene_id", result.SceneID),
				)
				spritesJob = nil
			} else {
				rh.logger.Error("Failed to submit sprites job",
					zap.Uint("scene_id", result.SceneID),
					zap.Error(spritesErr),
				)
				rh.repo.UpdateProcessingStatus(result.SceneID, "failed", "failed to submit sprites job")
				return
			}
		}
	}

	if rh.jobHistory != nil {
		sceneTitle := ""
		if s, err := rh.repo.GetByID(result.SceneID); err == nil {
			sceneTitle = s.Title
		}
		if thumbnailJob != nil {
			rh.jobHistory.RecordJobStart(thumbnailJob.GetID(), result.SceneID, sceneTitle, "thumbnail")
		}
		if spritesJob != nil {
			rh.jobHistory.RecordJobStart(spritesJob.GetID(), result.SceneID, sceneTitle, "sprites")
		}
	}

	// Dispatch any other triggered phases (e.g. fingerprint, animated_thumbnails) via the generic callback
	for _, phase := range otherPhases {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after metadata",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.logger.Info("Submitted trigger-based jobs after metadata",
		zap.Uint("scene_id", result.SceneID),
		zap.Bool("thumbnail", submitThumbnail),
		zap.Bool("sprites", submitSprites),
		zap.Strings("other_phases", otherPhases),
	)
}

func (rh *ResultHandler) onThumbnailComplete(result jobs.JobResult) {
	thumbnailJob, ok := result.Data.(*jobs.ThumbnailJob)
	if ok {
		thumbResult := thumbnailJob.GetResult()
		if thumbResult != nil {
			rh.eventBus.Publish(SceneEvent{
				Type:    "scene:thumbnail_complete",
				SceneID: result.SceneID,
				Data: map[string]any{
					"thumbnail_path": thumbResult.ThumbnailPath,
				},
			})
		}
	}

	// Trigger any phases configured to run after thumbnail
	for _, phase := range rh.phaseTracker.GetPhasesTriggeredAfter("thumbnail") {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after thumbnail",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.phaseTracker.MarkPhaseComplete(result.SceneID, "thumbnail")
	rh.checkAndMarkComplete(result.SceneID, "thumbnail")
}

func (rh *ResultHandler) onSpritesComplete(result jobs.JobResult) {
	var spritesResult *jobs.SpritesResult
	switch d := result.Data.(type) {
	case *jobs.SpritesJob:
		spritesResult = d.GetResult()
	case *jobs.SpritesResult:
		spritesResult = d
	}
	if spritesResult != nil {
		rh.eventBus.Publish(SceneEvent{
			Type:    "scene:sprites_complete",
			SceneID: result.SceneID,
			Data: map[string]any{
				"vtt_path":          spritesResult.VttPath,
				"sprite_sheet_path": spritesResult.SpriteSheetPath,
			},
		})
	}

	// Trigger any phases configured to run after sprites
	for _, phase := range rh.phaseTracker.GetPhasesTriggeredAfter("sprites") {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after sprites",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.phaseTracker.MarkPhaseComplete(result.SceneID, "sprites")
	rh.checkAndMarkComplete(result.SceneID, "sprites")
}

func (rh *ResultHandler) onAnimatedThumbnailsComplete(result jobs.JobResult) {
	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:animated_thumbnails_complete",
		SceneID: result.SceneID,
	})

	// Trigger any phases configured to run after animated_thumbnails
	for _, phase := range rh.phaseTracker.GetPhasesTriggeredAfter("animated_thumbnails") {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after animated_thumbnails",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.phaseTracker.MarkPhaseComplete(result.SceneID, "animated_thumbnails")
	rh.checkAndMarkComplete(result.SceneID, "animated_thumbnails")
}

func (rh *ResultHandler) onFingerprintComplete(result jobs.JobResult) {
	// The fingerprint was saved and matched by the commit step (jobs.FingerprintCommitter)
	var fpResult *jobs.FingerprintResult
	switch d := result.Data.(type) {
	case *jobs.FingerprintJob:
		fpResult = d.GetResult()
	case *jobs.FingerprintResult:
		fpResult = d
	default:
		rh.logger.Error("Invalid fingerprint job result data", zap.Uint("scene_id", result.SceneID))
		return
	}
	if fpResult == nil {
		rh.logger.Error("Fingerprint result is nil", zap.Uint("scene_id", result.SceneID))
		return
	}

	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:fingerprint_complete",
		SceneID: result.SceneID,
		Data: map[string]any{
			"fingerprint_type": fpResult.FingerprintTypeLabel(),
		},
	})

	// Trigger any phases configured to run after fingerprint
	for _, phase := range rh.phaseTracker.GetPhasesTriggeredAfter("fingerprint") {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after fingerprint",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.phaseTracker.MarkPhaseComplete(result.SceneID, "fingerprint")
	rh.checkAndMarkComplete(result.SceneID, "fingerprint")
}

// onIntegrityComplete publishes the result of an integrity check (saved by the job). A corrupt
// file completes the job like a clean one: the result is data, never a reason to trash.
func (rh *ResultHandler) onIntegrityComplete(result jobs.JobResult) {
	payload := map[string]any{"scene_id": result.SceneID}
	if job, ok := result.Data.(*jobs.IntegrityJob); ok {
		if rec := job.GetResult(); rec != nil {
			payload["status"] = rec.Status
			payload["mode"] = rec.Mode
			payload["error_count"] = rec.ErrorCount
		}
	}
	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:integrity_complete",
		SceneID: result.SceneID,
		Data:    payload,
	})

	// Trigger any phases configured to run after integrity
	for _, phase := range rh.phaseTracker.GetPhasesTriggeredAfter("integrity") {
		if rh.onPhaseComplete != nil {
			if err := rh.onPhaseComplete(result.SceneID, phase); err != nil {
				rh.logger.Error("Failed to submit phase after integrity",
					zap.Uint("scene_id", result.SceneID),
					zap.String("phase", phase),
					zap.Error(err),
				)
			}
		}
	}

	rh.phaseTracker.MarkPhaseComplete(result.SceneID, "integrity")
	rh.checkAndMarkComplete(result.SceneID, "integrity")
}

func (rh *ResultHandler) checkAndMarkComplete(sceneID uint, completedPhase string) {
	if rh.phaseTracker.CheckAllPhasesComplete(sceneID, completedPhase) {
		if err := rh.repo.UpdateProcessingStatus(sceneID, "completed", ""); err != nil {
			rh.logger.Error("Failed to update processing status to completed",
				zap.Uint("scene_id", sceneID),
				zap.Error(err),
			)
			return
		}

		rh.eventBus.Publish(SceneEvent{
			Type:    "scene:completed",
			SceneID: sceneID,
		})

		rh.logger.Info("All processing phases completed for scene",
			zap.Uint("scene_id", sceneID),
		)
	}
}

func (rh *ResultHandler) handleFailed(result jobs.JobResult) {
	rh.logger.Error("Job phase failed",
		zap.String("job_id", result.JobID),
		zap.String("phase", result.Phase),
		zap.Uint("scene_id", result.SceneID),
		zap.Error(result.Error),
	)

	if rh.jobHistory != nil && result.Error != nil {
		rh.jobHistory.RecordJobFailedWithRetry(result.JobID, result.SceneID, result.Phase, result.Error)
	}

	rh.phaseTracker.ClearPhaseState(result.SceneID)

	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:failed",
		SceneID: result.SceneID,
		Data: map[string]any{
			"error": result.Error.Error(),
			"phase": result.Phase,
		},
	})
}

func (rh *ResultHandler) handleCancelled(result jobs.JobResult) {
	rh.logger.Warn("Job cancelled",
		zap.String("job_id", result.JobID),
		zap.String("phase", result.Phase),
		zap.Uint("scene_id", result.SceneID),
	)

	if rh.jobHistory != nil {
		rh.jobHistory.RecordJobCancelled(result.JobID)
	}

	rh.phaseTracker.ClearPhaseState(result.SceneID)

	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:cancelled",
		SceneID: result.SceneID,
		Data: map[string]any{
			"phase": result.Phase,
		},
	})
}

func (rh *ResultHandler) handleTimedOut(result jobs.JobResult) {
	rh.logger.Error("Job timed out",
		zap.String("job_id", result.JobID),
		zap.String("phase", result.Phase),
		zap.Uint("scene_id", result.SceneID),
	)

	if rh.jobHistory != nil {
		timeoutErr := fmt.Errorf("job timed out")
		rh.jobHistory.RecordJobFailedWithRetry(result.JobID, result.SceneID, result.Phase, timeoutErr)
	}

	rh.phaseTracker.ClearPhaseState(result.SceneID)

	rh.eventBus.Publish(SceneEvent{
		Type:    "scene:timed_out",
		SceneID: result.SceneID,
		Data: map[string]any{
			"phase": result.Phase,
		},
	})
}
