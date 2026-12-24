package processing

import (
	"sync"
	"sync/atomic"
	"testing"
)

// Each pool has its own result goroutine: the phases of one scene may end at the same time. The
// scene completes exactly once.
func TestPhaseTracker_ParallelPhasesCompleteTheSceneOnce(t *testing.T) {
	phases := []string{"thumbnail", "sprites", "animated_thumbnails", "fingerprint"}
	tracker := NewPhaseTracker(nil, true)
	for _, phase := range phases {
		tracker.triggerCache = append(tracker.triggerCache, afterJob(phase, "metadata"))
	}
	for scene := uint(1); scene <= 300; scene++ {
		tracker.InitPhaseState(scene)
		var completed atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, phase := range phases {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				tracker.MarkPhaseComplete(scene, phase)
				if tracker.CheckAllPhasesComplete(scene, phase) {
					completed.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if n := completed.Load(); n != 1 {
			t.Fatalf("scene %d completed %d times, want once", scene, n)
		}
	}
}
