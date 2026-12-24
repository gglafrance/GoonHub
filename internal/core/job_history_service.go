package core

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/core/processing"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

type JobHistoryService struct {
	repo              data.JobHistoryRepository
	purge             HistoryPurgeSettings
	logger            *zap.Logger
	cancel            context.CancelFunc
	retryScheduler    *RetryScheduler
	processingService *SceneProcessingService
	now               func() time.Time

	purgeMu   sync.Mutex // one purge at a time (ticker or "purge now")
	lastMu    sync.RWMutex
	lastPurge *HistoryPurgeResult

	// failures counts the consecutive failures per (scene, phase) (optional)
	failures PhaseFailureTracker
	// shuttingDown is set when the server shutdown starts: the jobs that fail or are cancelled
	// from then on are interrupted by the shutdown, not failures of the job.
	shuttingDown atomic.Bool

	// lastBulkCreatedAt is the creation time of the last job created by CreatePendingJobs: bulk
	// jobs get strictly increasing creation times (microseconds, the database precision), so
	// they keep their creation order in the queue as when they were created one by one.
	bulkMu            sync.Mutex
	lastBulkCreatedAt time.Time
}

// PhaseFailureTracker counts the consecutive failures of each (scene, phase) (implemented by
// SceneFailureService).
type PhaseFailureTracker interface {
	// RecordFailure adds a failure and tells whether the (scene, phase) is failing now.
	RecordFailure(sceneID uint, phase, errMsg string) bool
	// ClearFailure forgets the failures of the (scene, phase), after a success.
	ClearFailure(sceneID uint, phase string)
}

func NewJobHistoryService(repo data.JobHistoryRepository, cfg config.ProcessingConfig, logger *zap.Logger) *JobHistoryService {
	logger = logger.With(zap.String("component", "job_history"))
	return &JobHistoryService{
		repo:   repo,
		purge:  newHistoryPurgeSettings(cfg, logger),
		logger: logger,
		now:    time.Now,
	}
}

func (s *JobHistoryService) RecordJobStart(jobID string, sceneID uint, sceneTitle string, phase string) {
	now := time.Now()
	record := &data.JobHistory{
		JobID:      jobID,
		SceneID:    sceneID,
		SceneTitle: sceneTitle,
		Phase:      phase,
		Status:     data.JobStatusRunning,
		StartedAt:  now,
		CreatedAt:  now,
	}
	if err := s.repo.Create(record); err != nil {
		s.logger.Error("Failed to record job start",
			zap.String("job_id", jobID),
			zap.Uint("scene_id", sceneID),
			zap.Error(err),
		)
	}
}

// SetFailureTracker sets the tracker of the consecutive failures per (scene, phase).
// Must be called before jobs run.
func (s *JobHistoryService) SetFailureTracker(tracker PhaseFailureTracker) {
	s.failures = tracker
}

// BeginShutdown marks the start of the server shutdown: the jobs that fail or are cancelled from
// now on are recorded as interrupted by the shutdown (not counted as failures, not retried, put
// back to pending at the next startup).
func (s *JobHistoryService) BeginShutdown() {
	s.shuttingDown.Store(true)
}

// recordInterrupted records a job stopped by the server shutdown.
func (s *JobHistoryService) recordInterrupted(jobID string) {
	now := time.Now()
	errMsg := data.JobErrorInterruptedByShutdown
	if err := s.repo.UpdateStatus(jobID, data.JobStatusFailed, &errMsg, &now); err != nil {
		s.logger.Error("Failed to record job interrupted by shutdown",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
}

// RecordJobComplete records the success of a job and forgets the failures of its (scene, phase).
func (s *JobHistoryService) RecordJobComplete(jobID string, sceneID uint, phase string) {
	now := time.Now()
	if err := s.repo.UpdateStatus(jobID, data.JobStatusCompleted, nil, &now); err != nil {
		s.logger.Error("Failed to record job completion",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
	if s.failures != nil {
		s.failures.ClearFailure(sceneID, phase)
	}
}

func (s *JobHistoryService) RecordJobFailed(jobID string, jobErr error) {
	now := time.Now()
	errMsg := jobErr.Error()
	if err := s.repo.UpdateStatus(jobID, data.JobStatusFailed, &errMsg, &now); err != nil {
		s.logger.Error("Failed to record job failure",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
}

func (s *JobHistoryService) RecordJobCancelled(jobID string) {
	if s.shuttingDown.Load() {
		s.recordInterrupted(jobID)
		return
	}
	now := time.Now()
	errMsg := "job was cancelled"
	if err := s.repo.UpdateStatus(jobID, data.JobStatusCancelled, &errMsg, &now); err != nil {
		s.logger.Error("Failed to record job cancellation",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
}

func (s *JobHistoryService) RecordJobTimedOut(jobID string) {
	now := time.Now()
	errMsg := "job timed out"
	if err := s.repo.UpdateStatus(jobID, data.JobStatusTimedOut, &errMsg, &now); err != nil {
		s.logger.Error("Failed to record job timeout",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
}

func (s *JobHistoryService) ListJobs(page, limit int, status string) ([]data.JobHistory, int64, error) {
	return s.repo.ListAll(page, limit, status)
}

func (s *JobHistoryService) ListActiveJobs() ([]data.JobHistory, error) {
	return s.repo.ListActive()
}

// GetRetention returns the retention of completed and cancelled jobs, as configured (e.g. "30d").
func (s *JobHistoryService) GetRetention() string {
	return s.purge.CompletedRetention
}

// SetRetryScheduler sets the retry scheduler for handling failed jobs.
func (s *JobHistoryService) SetRetryScheduler(scheduler *RetryScheduler) {
	s.retryScheduler = scheduler
}

// SetProcessingService sets the processing service for manual job retries.
func (s *JobHistoryService) SetProcessingService(service *SceneProcessingService) {
	s.processingService = service
}

// ListRecentFailed returns recently failed jobs within the last hour.
func (s *JobHistoryService) ListRecentFailed(limit int) ([]data.JobHistory, error) {
	return s.repo.ListRecentFailed(limit, 1*time.Hour)
}

// RetryJob manually retries a failed job by resubmitting it with elevated priority.
func (s *JobHistoryService) RetryJob(jobID string) error {
	job, err := s.repo.GetByJobID(jobID)
	if err != nil {
		return apperrors.NewNotFoundError("job", jobID)
	}

	if job.Status != data.JobStatusFailed {
		return apperrors.NewValidationError("only failed jobs can be retried")
	}

	if s.processingService == nil {
		return apperrors.NewInternalError("processing service not configured", nil)
	}

	// Mark as not retryable to prevent RetryScheduler from double-processing
	if err := s.repo.MarkNotRetryable(jobID); err != nil {
		return apperrors.NewInternalError("failed to mark job as not retryable", err)
	}

	// Resubmit with elevated priority
	if err := s.processingService.SubmitPhaseWithPriority(job.SceneID, job.Phase, 1); err != nil {
		return apperrors.NewInternalError("failed to resubmit job", err)
	}

	s.logger.Info("Manually retried failed job",
		zap.String("job_id", jobID),
		zap.Uint("scene_id", job.SceneID),
		zap.String("phase", job.Phase),
	)

	return nil
}

// RecordJobStartWithRetry records a job start with retry configuration.
// retryCount is the current retry attempt (0 for first attempt, inherited from previous failed job).
func (s *JobHistoryService) RecordJobStartWithRetry(jobID string, sceneID uint, sceneTitle string, phase string, maxRetries int, retryCount int) {
	now := time.Now()
	record := &data.JobHistory{
		JobID:       jobID,
		SceneID:     sceneID,
		SceneTitle:  sceneTitle,
		Phase:       phase,
		Status:      data.JobStatusRunning,
		StartedAt:   now,
		CreatedAt:   now,
		MaxRetries:  maxRetries,
		RetryCount:  retryCount,
		IsRetryable: true,
	}
	if err := s.repo.Create(record); err != nil {
		s.logger.Error("Failed to record job start",
			zap.String("job_id", jobID),
			zap.Uint("scene_id", sceneID),
			zap.Int("retry_count", retryCount),
			zap.Error(err),
		)
	}
}

// UpdateProgress updates the progress of a running job.
func (s *JobHistoryService) UpdateProgress(jobID string, progress int) {
	if err := s.repo.UpdateProgress(jobID, progress); err != nil {
		s.logger.Error("Failed to update job progress",
			zap.String("job_id", jobID),
			zap.Int("progress", progress),
			zap.Error(err),
		)
	}
}

// UpdateStartedAt updates the started_at timestamp for a job.
// Called when a worker picks up a job for execution to reflect actual start time.
func (s *JobHistoryService) UpdateStartedAt(jobID string, startedAt time.Time) {
	if err := s.repo.UpdateStartedAt(jobID, startedAt); err != nil {
		s.logger.Error("Failed to update job started_at",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
	}
}

// RecordJobFailedWithRetry records a job failure, counts it against its (scene, phase) and
// schedules a retry if configured, unless the (scene, phase) is failing now. During the server
// shutdown the job is recorded as interrupted instead.
func (s *JobHistoryService) RecordJobFailedWithRetry(jobID string, sceneID uint, phase string, jobErr error) {
	if s.shuttingDown.Load() {
		s.recordInterrupted(jobID)
		return
	}
	now := time.Now()
	errMsg := jobErr.Error()

	// Get the current job to check retry count
	job, err := s.repo.GetByJobID(jobID)
	if err != nil {
		s.logger.Error("Failed to get job for retry handling",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
		// Fall back to basic failure recording
		if updateErr := s.repo.UpdateStatus(jobID, data.JobStatusFailed, &errMsg, &now); updateErr != nil {
			s.logger.Error("Failed to record job failure", zap.String("job_id", jobID), zap.Error(updateErr))
		}
		return
	}

	// Update status to failed
	if err := s.repo.UpdateStatus(jobID, data.JobStatusFailed, &errMsg, &now); err != nil {
		s.logger.Error("Failed to record job failure",
			zap.String("job_id", jobID),
			zap.Error(err),
		)
		return
	}

	// A (scene, phase) failing on an unchanged file is not retried automatically
	if s.failures != nil && s.failures.RecordFailure(sceneID, phase, errMsg) {
		if err := s.repo.MarkNotRetryable(jobID); err != nil {
			s.logger.Error("Failed to mark failing job as not retryable",
				zap.String("job_id", jobID),
				zap.Error(err),
			)
		}
		return
	}

	// If retry scheduler is configured and job is retryable, schedule retry
	if s.retryScheduler != nil && job.IsRetryable {
		if err := s.retryScheduler.ScheduleRetry(jobID, phase, sceneID, job.RetryCount, errMsg); err != nil {
			s.logger.Error("Failed to schedule retry",
				zap.String("job_id", jobID),
				zap.Error(err),
			)
		}
	}
}

// GetByJobID retrieves a job by its ID.
func (s *JobHistoryService) GetByJobID(jobID string) (*data.JobHistory, error) {
	return s.repo.GetByJobID(jobID)
}

// CreatePendingJob creates a job with status='pending' in the database.
// Used for DB-backed job queue where jobs are created pending and later claimed by the feeder.
func (s *JobHistoryService) CreatePendingJob(jobID string, sceneID uint, sceneTitle string, phase string, forceTarget string) error {
	return s.CreatePendingJobWithPriority(jobID, sceneID, sceneTitle, phase, 0, forceTarget)
}

// CreatePendingJobWithPriority creates a pending job with a specific priority.
// Higher priority values are claimed first by the feeder.
func (s *JobHistoryService) CreatePendingJobWithPriority(jobID string, sceneID uint, sceneTitle string, phase string, priority int, forceTarget string) error {
	now := time.Now()
	record := &data.JobHistory{
		JobID:       jobID,
		SceneID:     sceneID,
		SceneTitle:  sceneTitle,
		Phase:       phase,
		Status:      data.JobStatusPending,
		CreatedAt:   now,
		IsRetryable: true,
		Priority:    priority,
		ForceTarget: forceTarget,
	}
	if err := s.repo.CreatePending(record); err != nil {
		s.logger.Error("Failed to create pending job",
			zap.String("job_id", jobID),
			zap.Uint("scene_id", sceneID),
			zap.String("phase", phase),
			zap.Int("priority", priority),
			zap.Error(err),
		)
		return err
	}
	s.logger.Debug("Created pending job",
		zap.String("job_id", jobID),
		zap.Uint("scene_id", sceneID),
		zap.String("phase", phase),
		zap.Int("priority", priority),
	)
	return nil
}

// CreatePendingJobWithRetry creates a pending job with retry tracking information.
// Used when resubmitting a failed job so the new job inherits the retry state.
func (s *JobHistoryService) CreatePendingJobWithRetry(jobID string, sceneID uint, sceneTitle string, phase string, retryCount, maxRetries int, forceTarget string) error {
	now := time.Now()
	record := &data.JobHistory{
		JobID:       jobID,
		SceneID:     sceneID,
		SceneTitle:  sceneTitle,
		Phase:       phase,
		Status:      data.JobStatusPending,
		CreatedAt:   now,
		IsRetryable: true,
		RetryCount:  retryCount,
		MaxRetries:  maxRetries,
		ForceTarget: forceTarget,
	}
	if err := s.repo.CreatePending(record); err != nil {
		s.logger.Error("Failed to create pending job with retry info",
			zap.String("job_id", jobID),
			zap.Uint("scene_id", sceneID),
			zap.String("phase", phase),
			zap.Int("retry_count", retryCount),
			zap.Int("max_retries", maxRetries),
			zap.Error(err),
		)
		return err
	}
	s.logger.Debug("Created pending job with retry info",
		zap.String("job_id", jobID),
		zap.Uint("scene_id", sceneID),
		zap.String("phase", phase),
		zap.Int("retry_count", retryCount),
		zap.Int("max_retries", maxRetries),
	)
	return nil
}

// CreatePendingJobs creates pending jobs (priority 0, retryable) in one statement, skipping the
// jobs whose (scene, phase) already has a pending or running job: the batched form of
// ExistsPendingOrRunning then CreatePendingJob for each job.
func (s *JobHistoryService) CreatePendingJobs(jobs []processing.PendingJobSpec) error {
	if len(jobs) == 0 {
		return nil
	}
	s.bulkMu.Lock()
	defer s.bulkMu.Unlock()
	records := make([]*data.JobHistory, len(jobs))
	for i, j := range jobs {
		at := time.Now().Truncate(time.Microsecond)
		if !at.After(s.lastBulkCreatedAt) {
			at = s.lastBulkCreatedAt.Add(time.Microsecond)
		}
		s.lastBulkCreatedAt = at
		records[i] = &data.JobHistory{
			JobID:       j.JobID,
			SceneID:     j.SceneID,
			SceneTitle:  j.SceneTitle,
			Phase:       j.Phase,
			Status:      data.JobStatusPending,
			CreatedAt:   at,
			IsRetryable: true,
			ForceTarget: j.ForceTarget,
		}
	}
	if err := s.repo.CreatePendingIfNoActive(records); err != nil {
		s.logger.Error("Failed to create pending jobs", zap.Int("count", len(jobs)), zap.Error(err))
		return err
	}
	s.logger.Debug("Created pending jobs", zap.Int("count", len(jobs)))
	return nil
}

// ExistsPendingOrRunning checks if a pending or running job exists for scene+phase.
// Used for deduplication before creating new pending jobs.
func (s *JobHistoryService) ExistsPendingOrRunning(sceneID uint, phase string) (bool, error) {
	return s.repo.ExistsPendingOrRunning(sceneID, phase)
}

// CountPendingByPhase returns the count of pending jobs per phase.
func (s *JobHistoryService) CountPendingByPhase() (map[string]int, error) {
	return s.repo.CountPendingByPhase()
}

// CancelPendingJob cancels a single pending job by job ID in the database.
func (s *JobHistoryService) CancelPendingJob(jobID string) error {
	return s.repo.CancelPendingJob(jobID)
}

// CountRecentFailedByPhase returns the count of recently failed jobs per phase.
func (s *JobHistoryService) CountRecentFailedByPhase(since time.Duration) (map[string]int, error) {
	return s.repo.CountRecentFailedByPhase(since)
}

// RetryAllFailed retries all failed jobs by resubmitting them with elevated priority.
// Returns the number of jobs successfully retried.
func (s *JobHistoryService) RetryAllFailed() (int, error) {
	if s.processingService == nil {
		return 0, apperrors.NewInternalError("processing service not configured", nil)
	}

	jobs, err := s.repo.GetFailedJobs()
	if err != nil {
		return 0, apperrors.NewInternalError("failed to fetch failed jobs", err)
	}

	retried := 0
	for _, job := range jobs {
		if err := s.repo.MarkNotRetryable(job.JobID); err != nil {
			s.logger.Error("Failed to mark job as not retryable during bulk retry",
				zap.String("job_id", job.JobID),
				zap.Error(err),
			)
			continue
		}

		if err := s.processingService.SubmitPhaseWithPriority(job.SceneID, job.Phase, 1); err != nil {
			s.logger.Error("Failed to resubmit job during bulk retry",
				zap.String("job_id", job.JobID),
				zap.Uint("scene_id", job.SceneID),
				zap.String("phase", job.Phase),
				zap.Error(err),
			)
			continue
		}

		retried++
	}

	s.logger.Info("Bulk retried failed jobs",
		zap.Int("total_failed", len(jobs)),
		zap.Int("retried", retried),
	)

	return retried, nil
}

// RetryBatch retries a batch of jobs by their IDs.
// Returns the number of successfully retried jobs and the number of errors.
func (s *JobHistoryService) RetryBatch(jobIDs []string) (int, int) {
	retried := 0
	errored := 0

	for _, jobID := range jobIDs {
		if err := s.RetryJob(jobID); err != nil {
			s.logger.Error("Failed to retry job in batch",
				zap.String("job_id", jobID),
				zap.Error(err),
			)
			errored++
		} else {
			retried++
		}
	}

	return retried, errored
}

// ClearFailed deletes all failed jobs from history.
// Returns the number of deleted records.
func (s *JobHistoryService) ClearFailed() (int64, error) {
	deleted, err := s.repo.DeleteByStatus(data.JobStatusFailed)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to clear failed jobs", err)
	}

	s.logger.Info("Cleared failed jobs", zap.Int64("deleted", deleted))
	return deleted, nil
}
