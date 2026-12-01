package processing

import (
	"errors"
	"testing"

	"goonhub/internal/data"
)

// bulkBatchQueue is a JobQueueRecorder with the batched creation.
type bulkBatchQueue struct {
	bulkTestQueue
	batches [][]PendingJobSpec
	failAt  int // batch index that fails (-1: none)
}

func (q *bulkBatchQueue) CreatePendingJobs(jobs []PendingJobSpec) error {
	q.batches = append(q.batches, jobs)
	if len(q.batches)-1 == q.failAt {
		return errors.New("insert failed")
	}
	return nil
}

func newBatchSubmitter(t *testing.T, queue *bulkBatchQueue) *JobSubmitter {
	t.Helper()
	js, _, _ := newBulkTestSubmitter(t, nil)
	js.jobQueue = queue
	return js
}

func manyScenes(n int) []data.Scene {
	scenes := make([]data.Scene, n)
	for i := range scenes {
		scenes[i] = data.Scene{ID: uint(i + 1), Title: "s", Duration: 60}
	}
	return scenes
}

func TestCreatePendingJobs_BatchesAndCounts(t *testing.T) {
	queue := &bulkBatchQueue{failAt: 1}
	js := newBatchSubmitter(t, queue)
	scenes := manyScenes(2*bulkJobChunk + 5)
	scenes[0].Title = "first"

	submitted, errs := js.createPendingJobs("sprites", "markers", scenes)
	if submitted != bulkJobChunk+5 || errs != bulkJobChunk {
		t.Fatalf("submitted %d, errors %d: want one failed chunk counted as errors", submitted, errs)
	}
	if len(queue.batches) != 3 || len(queue.batches[2]) != 5 {
		t.Fatalf("batches %d", len(queue.batches))
	}
	seen := map[string]bool{}
	for b, batch := range queue.batches {
		for i, spec := range batch {
			if spec.SceneID != uint(b*bulkJobChunk+i+1) || spec.Phase != "sprites" || spec.ForceTarget != "markers" || spec.JobID == "" || seen[spec.JobID] {
				t.Fatalf("spec %+v", spec)
			}
			seen[spec.JobID] = true
		}
	}
	if queue.batches[0][0].SceneTitle != "first" {
		t.Fatal("the title comes from the scene")
	}
	if len(queue.created) != 0 {
		t.Fatal("the per-scene path must not be used")
	}
}

func TestSubmitBulkPhase_UsesBatches(t *testing.T) {
	queue := &bulkBatchQueue{failAt: -1}
	js, repo, _ := newBulkTestSubmitter(t, &bulkTestChecker{ids: map[uint]bool{2: true}})
	js.jobQueue = queue
	repo.EXPECT().GetScenesNeedingPhase("sprites").Return(bulkScenes(1, 2, 3), nil)
	result, err := js.SubmitBulkPhase("sprites", "missing", "", nil, false)
	if err != nil || result.Submitted != 2 || result.SkippedFailing != 1 || result.Errors != 0 {
		t.Fatalf("result %+v, %v", result, err)
	}
	if len(queue.batches) != 1 || len(queue.batches[0]) != 2 || queue.batches[0][0].SceneID != 1 || queue.batches[0][1].SceneID != 3 {
		t.Fatalf("batches %+v", queue.batches)
	}
}

func TestSubmitPhaseForScenes(t *testing.T) {
	queue := &bulkBatchQueue{failAt: -1}
	js := newBatchSubmitter(t, queue)
	scenes := []data.Scene{{ID: 1, Duration: 60}, {ID: 2}, {ID: 3, Duration: 5}}

	if failed := js.SubmitPhaseForScenes("sprites", scenes); failed != 1 {
		t.Fatalf("failed %d, want the scene without metadata", failed)
	}
	if len(queue.batches) != 1 || len(queue.batches[0]) != 2 {
		t.Fatalf("batches %+v", queue.batches)
	}
	if failed := js.SubmitPhaseForScenes("metadata", scenes); failed != 0 || len(queue.batches[1]) != 3 {
		t.Fatalf("metadata needs no duration: failed %d", failed)
	}
	if failed := js.SubmitPhaseForScenes("bogus", scenes); failed != 3 {
		t.Fatalf("unknown phase: failed %d", failed)
	}
	if failed := js.SubmitPhaseForScenes("fingerprint", scenes); failed != 3 {
		t.Fatalf("fingerprint without duplication: failed %d", failed)
	}
}
