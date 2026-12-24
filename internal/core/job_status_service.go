package core

import (
	"slices"
	"time"

	"goonhub/pkg/workerproto"

	"go.uber.org/zap"
)

// JobStatus represents the aggregated job status for the header indicator
type JobStatus struct {
	TotalRunning int                    `json:"total_running"`
	TotalQueued  int                    `json:"total_queued"`
	TotalPending int                    `json:"total_pending"`
	TotalFailed  int                    `json:"total_failed"`
	ByPhase      map[string]PhaseStatus `json:"by_phase"`
	ActiveJobs   []ActiveJob            `json:"active_jobs"`
	MoreCount    int                    `json:"more_count"`
}

// PhaseStatus represents the running/queued/pending counts for a single processing phase
type PhaseStatus struct {
	Running int `json:"running"`
	Queued  int `json:"queued"`
	Pending int `json:"pending"`
	Failed  int `json:"failed"`
}

// ActiveJob represents a currently running job for display in the header popup
type ActiveJob struct {
	JobID      string `json:"job_id"`
	SceneID    uint   `json:"scene_id"`
	SceneTitle string `json:"scene_title"`
	Phase      string `json:"phase"`
	StartedAt  string `json:"started_at"`
}

// JobStatusService provides aggregated job status for real-time header display
type JobStatusService struct {
	jobHistoryService *JobHistoryService
	processingService *SceneProcessingService
	logger            *zap.Logger
}

// NewJobStatusService creates a new JobStatusService
func NewJobStatusService(
	jobHistoryService *JobHistoryService,
	processingService *SceneProcessingService,
	logger *zap.Logger,
) *JobStatusService {
	return &JobStatusService{
		jobHistoryService: jobHistoryService,
		processingService: processingService,
		logger:            logger.With(zap.String("component", "job_status")),
	}
}

// GetJobStatus returns the current aggregated job status
func (s *JobStatusService) GetJobStatus() *JobStatus {
	// Get queue status (queued + active counts per phase from worker pools)
	queueStatus := s.processingService.GetQueueStatus()

	// Get pending counts from database (jobs waiting in DB queue)
	pendingByPhase, err := s.jobHistoryService.CountPendingByPhase()
	if err != nil {
		s.logger.Error("Failed to count pending jobs", zap.Error(err))
		pendingByPhase = make(map[string]int)
	}

	// Get recent failed counts (last 1 hour)
	failedByPhase, err := s.jobHistoryService.CountRecentFailedByPhase(1 * time.Hour)
	if err != nil {
		s.logger.Error("Failed to count recent failed jobs", zap.Error(err))
		failedByPhase = make(map[string]int)
	}

	// Get active jobs from job history (status='running') for display in popup
	activeJobs, err := s.jobHistoryService.ListActiveJobs()
	if err != nil {
		s.logger.Error("Failed to list active jobs", zap.Error(err))
		activeJobs = nil
	}

	// Use worker pool active counts for accurate running numbers.
	// Previously we computed running = dbRunning - channelQueued, which had a race
	// condition: between reading the channel size and the DB count, the feeder could
	// claim jobs (increasing DB running count while channel count was stale).
	// Now we use the pool's atomic active counter which tracks jobs truly being
	// executed by workers, independent of the DB state.
	// Jobs leased to remote workers run outside the pools: counted from their rows.
	remoteRunning := map[string]int{}
	for _, job := range activeJobs {
		if job.WorkerID != nil {
			remoteRunning[job.Phase]++
		}
	}

	status := &JobStatus{ByPhase: make(map[string]PhaseStatus, len(QueuePhases))}
	for _, phase := range QueuePhases {
		queued, running := queueStatus.Phase(phase)
		if slices.Contains(workerproto.RemotePhases, workerproto.Phase(phase)) {
			running += remoteRunning[phase]
		}
		counts := PhaseStatus{Running: running, Queued: queued, Pending: pendingByPhase[phase], Failed: failedByPhase[phase]}
		status.ByPhase[phase] = counts
		status.TotalRunning += counts.Running
		status.TotalQueued += counts.Queued
		status.TotalPending += counts.Pending
		status.TotalFailed += counts.Failed
	}

	// Filter active jobs to only those actually in the worker pool.
	// The DB marks jobs as 'running' when claimed by the feeder, but the job may
	// have already completed (result handler hasn't updated DB yet) or be sitting
	// in the channel buffer. The pool registry is the source of truth.
	var verifiedJobs []ActiveJob
	for _, job := range activeJobs {
		if _, inPool := s.processingService.GetExecutingJob(job.JobID); inPool || job.WorkerID != nil {
			verifiedJobs = append(verifiedJobs, ActiveJob{
				JobID:      job.JobID,
				SceneID:    job.SceneID,
				SceneTitle: job.SceneTitle,
				Phase:      job.Phase,
				StartedAt:  job.StartedAt.Format("2006-01-02T15:04:05Z07:00"),
			})
		}
	}

	// Limit active jobs list to 5 for display
	const maxActiveJobs = 5
	shown := min(len(verifiedJobs), maxActiveJobs)
	status.ActiveJobs = append([]ActiveJob{}, verifiedJobs[:shown]...)
	status.MoreCount = len(verifiedJobs) - shown
	return status
}
