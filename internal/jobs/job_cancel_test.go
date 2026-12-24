package jobs

import (
	"testing"
	"time"
)

// Cancel comes from an HTTP request while a worker runs the job.
func TestJobEndings_CancelWhileRunning(t *testing.T) {
	var statuses []string
	want := cancelledEndings()
	want["integrity"] = jobEnding{status: JobStatusCancelled, err: "job cancelled", jobErr: "job cancelled"}
	for phase, job := range endingTestJobs(t, blockingInput(t), &statuses) {
		statuses = nil
		go func() {
			time.Sleep(200 * time.Millisecond)
			job.Cancel()
		}()
		checkEnding(t, phase, job, job.Execute(), statuses, want[phase])
	}
}

// Whatever the moment of the cancel, before, during or after the start, it is never lost.
func TestJobEndings_CancelWhileStarting(t *testing.T) {
	input := blockingInput(t)
	for i := 0; i < 20; i++ {
		var statuses []string
		for phase, job := range endingTestJobs(t, input, &statuses) {
			go job.Cancel()
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				_ = job.Execute()
			}()
			select {
			case <-ended:
			case <-time.After(20 * time.Second):
				t.Fatalf("%s: the cancel was lost", phase)
			}
			if job.GetStatus() != JobStatusCancelled {
				t.Fatalf("%s: status %s", phase, job.GetStatus())
			}
		}
	}
}
