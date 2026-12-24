package jobs

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// stubbornJob ignores its context: it ends only when released.
type stubbornJob struct {
	id      string
	started chan struct{}
	release chan struct{}
}

func (j *stubbornJob) Execute() error { return j.ExecuteWithContext(context.Background()) }
func (j *stubbornJob) ExecuteWithContext(context.Context) error {
	close(j.started)
	<-j.release
	return nil
}
func (j *stubbornJob) Cancel()              {}
func (j *stubbornJob) GetID() string        { return j.id }
func (j *stubbornJob) GetSceneID() uint     { return 1 }
func (j *stubbornJob) GetPhase() string     { return "test" }
func (j *stubbornJob) GetStatus() JobStatus { return JobStatusRunning }
func (j *stubbornJob) GetError() error      { return nil }

// A job that outlives the graceful stop delivers or drops its result, it never sends on a
// closed channel (which would crash the whole process while it shuts down).
func TestGracefulStop_JobEndingAfterTheTimeout(t *testing.T) {
	for i := 0; i < 40; i++ {
		pool := NewWorkerPool(1, 4)
		pool.Start()
		job := &stubbornJob{id: fmt.Sprint(i), started: make(chan struct{}), release: make(chan struct{})}
		if err := pool.Submit(job); err != nil {
			t.Fatal(err)
		}
		<-job.started
		pool.GracefulStop(time.Millisecond)
		close(job.release)
		pool.wg.Wait()
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			for range pool.Results() {
			}
		}()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Fatal("the results never end: their reader would leak")
		}
	}
}

// Submitting while the pool stops is refused or queued, never a panic.
func TestSubmitWhileStopping(t *testing.T) {
	for i := 0; i < 100; i++ {
		pool := NewWorkerPool(1, 1)
		pool.Start()
		var wg sync.WaitGroup
		for s := 0; s < 4; s++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for n := 0; ; n++ {
					job := &stubbornJob{id: fmt.Sprintf("%d-%d", s, n), started: make(chan struct{}), release: make(chan struct{})}
					close(job.release)
					if err := pool.Submit(job); err != nil && !IsDuplicateJobError(err) {
						return
					}
				}
			}()
		}
		go func() {
			for range pool.Results() {
			}
		}()
		if i%2 == 0 {
			pool.Stop()
		} else {
			pool.GracefulStop(5 * time.Second)
		}
		wg.Wait()
	}
}

// A stopped pool is never started again: its context is over and its results are closed.
func TestStartAfterStopDoesNothing(t *testing.T) {
	pool := NewWorkerPool(1, 1)
	pool.Stop() // not started: nothing to stop, it can still start
	pool.Start()
	if !pool.Running() {
		t.Fatal("the pool must run")
	}
	pool.Stop()
	pool.Start()
	if pool.Running() {
		t.Fatal("a stopped pool must not run again")
	}
	pool.Stop()
	pool.GracefulStop(time.Second)
}
