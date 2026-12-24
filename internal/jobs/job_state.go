package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// jobState is what the jobs of every phase share: their identity, their status and their
// cancellation. The status goes from pending to running, then to completed, failed, cancelled or
// timed_out; only the goroutine running the job changes it. Cancel may be called at any time and
// from any goroutine.
type jobState struct {
	id        string
	sceneID   uint
	status    JobStatus
	error     error
	cancelled atomic.Bool
	ctx       context.Context // of the execution, set by begin

	cancelMu sync.Mutex
	cancelFn context.CancelFunc // ends ctx, nil before begin
}

func newJobState(id string, sceneID uint) jobState {
	return jobState{id: id, sceneID: sceneID, status: JobStatusPending}
}

func (s *jobState) GetID() string        { return s.id }
func (s *jobState) GetSceneID() uint     { return s.sceneID }
func (s *jobState) GetStatus() JobStatus { return s.status }
func (s *jobState) GetError() error      { return s.error }

// begin marks the job running under a cancellable context derived from ctx. The caller must call
// the returned function when the execution ends.
func (s *jobState) begin(ctx context.Context) context.CancelFunc {
	ctx, cancel := context.WithCancel(ctx)
	s.cancelMu.Lock()
	s.cancelFn = cancel
	s.cancelMu.Unlock()
	s.ctx = ctx
	s.status = JobStatusRunning
	return cancel
}

// Cancel stops the job if it runs; otherwise it will end as cancelled as soon as it starts.
func (s *jobState) Cancel() {
	s.cancelled.Store(true)
	s.cancelMu.Lock()
	cancel := s.cancelFn
	s.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// end sets the final status of a job that did not complete, and returns its error.
func (s *jobState) end(status JobStatus, err error) error {
	s.status, s.error = status, err
	return err
}

// endCancelled ends the job as cancelled: a cancellation is not an error of the job.
func (s *jobState) endCancelled() error {
	s.status = JobStatusCancelled
	return fmt.Errorf("job cancelled")
}

// stopRequested reports whether the job must stop before its next step.
func (s *jobState) stopRequested() bool {
	return s.cancelled.Load() || s.ctx.Err() != nil
}

// endStopped ends a job whose step failed because its context did: timed out (with the message
// given) or cancelled. It returns nil, and changes nothing, when the step failed by itself.
func (s *jobState) endStopped(timeoutMessage string) error {
	switch {
	case s.ctx.Err() == context.DeadlineExceeded:
		return s.end(JobStatusTimedOut, errors.New(timeoutMessage))
	case s.ctx.Err() == context.Canceled || s.cancelled.Load():
		return s.endCancelled()
	}
	return nil
}

// sceneStatusWriter records the outcome of a job on its scene (data.SceneRepository).
type sceneStatusWriter interface {
	UpdateProcessingStatus(id uint, status string, errorMsg string) error
}

// failOnScene ends the job as failed, with the error written on the scene.
func (s *jobState) failOnScene(repo sceneStatusWriter, err error) error {
	repo.UpdateProcessingStatus(s.sceneID, string(JobStatusFailed), err.Error())
	return s.end(JobStatusFailed, err)
}

// endStoppedOnScene is endStopped, with a timeout written on the scene.
func (s *jobState) endStoppedOnScene(repo sceneStatusWriter, timeoutMessage string) error {
	err := s.endStopped(timeoutMessage)
	if err != nil && s.status == JobStatusTimedOut {
		repo.UpdateProcessingStatus(s.sceneID, string(JobStatusTimedOut), timeoutMessage)
	}
	return err
}
