package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"goonhub/internal/data"
	"goonhub/pkg/integrity"

	"go.uber.org/zap"
)

// IntegrityStore saves the result of an integrity check (data.IntegrityRepository).
type IntegrityStore interface {
	Upsert(rec *data.SceneIntegrityCheck) error
}

// IntegrityFileChecker runs the check of one file (*integrity.Checker).
type IntegrityFileChecker interface {
	Check(ctx context.Context, path string, opts integrity.Options) (*integrity.Result, error)
}

// IntegrityJob checks that the video file of a scene is readable and decodable
// (docs/INTEGRITY_CHECK.md). It only READS the file: it never modifies, moves or deletes it,
// and never trashes the scene. A broken file is a result (stored, job completed); the job fails
// only when the check itself cannot run (timeout, ffmpeg missing, database error).
type IntegrityJob struct {
	id        string
	sceneID   uint
	scenePath string
	opts      integrity.Options
	// duration of the video (seconds), scales the timeout of full checks
	duration      int
	fullPerSecond time.Duration
	checker       IntegrityFileChecker
	store         IntegrityStore
	status        JobStatus
	error         error
	result        *data.SceneIntegrityCheck
	cancelled     atomic.Bool
	cancelFn      context.CancelFunc
	logger        *zap.Logger
}

// NewIntegrityJobWithID creates an IntegrityJob with a pre-assigned job ID (JobQueueFeeder).
// mode is the job's force_target ("quick", "full"; "" = quick).
func NewIntegrityJobWithID(
	jobID string,
	sceneID uint,
	scenePath string,
	mode string,
	opts integrity.Options,
	checker IntegrityFileChecker,
	store IntegrityStore,
	logger *zap.Logger,
) *IntegrityJob {
	m, ok := integrity.ParseMode(mode)
	if !ok {
		m = integrity.ModeQuick
	}
	opts.Mode = m
	return &IntegrityJob{
		id:        jobID,
		sceneID:   sceneID,
		scenePath: scenePath,
		opts:      opts,
		checker:   checker,
		store:     store,
		status:    JobStatusPending,
		logger:    logger,
	}
}

// SetFullTimeout sets the video duration (seconds) and the time allowed per second of video to
// a full check: a long video gets more than the pool timeout.
func (j *IntegrityJob) SetFullTimeout(durationSeconds int, perVideoSecond time.Duration) {
	j.duration = durationSeconds
	j.fullPerSecond = perVideoSecond
}

// JobTimeout implements TimeoutScaler: quick checks get the pool timeout, full checks at least
// the duration of the video times the per-second allowance.
func (j *IntegrityJob) JobTimeout(base time.Duration) time.Duration {
	if j.opts.Mode != integrity.ModeFull {
		return base
	}
	scaled := time.Duration(j.duration) * j.fullPerSecond
	if scaled > base {
		return scaled
	}
	return base
}

func (j *IntegrityJob) GetID() string                        { return j.id }
func (j *IntegrityJob) GetSceneID() uint                     { return j.sceneID }
func (j *IntegrityJob) GetPhase() string                     { return "integrity" }
func (j *IntegrityJob) GetStatus() JobStatus                 { return j.status }
func (j *IntegrityJob) GetError() error                      { return j.error }
func (j *IntegrityJob) GetResult() *data.SceneIntegrityCheck { return j.result }
func (j *IntegrityJob) Mode() integrity.Mode                 { return j.opts.Mode }
func (j *IntegrityJob) Execute() error                       { return j.ExecuteWithContext(context.Background()) }

func (j *IntegrityJob) Cancel() {
	j.cancelled.Store(true)
	if j.cancelFn != nil {
		j.cancelFn()
	}
}

func (j *IntegrityJob) ExecuteWithContext(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	j.cancelFn = cancel
	defer cancel()

	j.status = JobStatusRunning
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		j.status = JobStatusTimedOut
		j.error = fmt.Errorf("integrity check (%s) timed out", j.opts.Mode)
		return j.error
	}
	if j.cancelled.Load() || ctx.Err() != nil {
		j.status = JobStatusCancelled
		return fmt.Errorf("job cancelled")
	}
	if j.checker == nil || j.store == nil {
		j.status = JobStatusFailed
		j.error = fmt.Errorf("integrity check not configured")
		return j.error
	}

	j.logger.Info("Starting integrity check",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.String("mode", string(j.opts.Mode)),
	)

	res, err := j.checker.Check(ctx, j.scenePath, j.opts)
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
			j.status = JobStatusTimedOut
			j.error = fmt.Errorf("integrity check (%s) timed out", j.opts.Mode)
		case j.cancelled.Load() || errors.Is(err, context.Canceled):
			j.status = JobStatusCancelled
			j.error = fmt.Errorf("job cancelled")
		default:
			j.status = JobStatusFailed
			j.error = err
		}
		return j.error
	}

	rec := &data.SceneIntegrityCheck{
		SceneID:         j.sceneID,
		Status:          string(res.Status),
		Mode:            string(res.Mode),
		ErrorCount:      res.ErrorCount,
		Summary:         res.Summary,
		ErrorExcerpt:    res.Excerpt,
		DecodedSeconds:  res.DecodedSeconds,
		ExpectedSeconds: res.ExpectedSeconds,
		FileSize:        res.FileSize,
		FileModTime:     res.FileModTime,
		CheckedAt:       time.Now().UTC(),
		CheckDurationMs: res.Elapsed.Milliseconds(),
	}
	if err := j.store.Upsert(rec); err != nil {
		j.status = JobStatusFailed
		j.error = fmt.Errorf("failed to save the integrity result: %w", err)
		return j.error
	}
	j.result = rec
	j.status = JobStatusCompleted

	level := j.logger.Info
	if res.Status != integrity.StatusOK {
		level = j.logger.Warn
	}
	level("Integrity check completed",
		zap.String("job_id", j.id),
		zap.Uint("scene_id", j.sceneID),
		zap.String("mode", string(res.Mode)),
		zap.String("status", string(res.Status)),
		zap.Int("errors", res.ErrorCount),
		zap.String("summary", res.Summary),
		zap.Duration("elapsed", res.Elapsed),
	)
	return nil
}
