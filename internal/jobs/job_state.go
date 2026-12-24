package jobs

import (
	"context"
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
