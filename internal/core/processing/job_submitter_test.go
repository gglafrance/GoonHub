package processing

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// recordingQueue records the pending jobs with their options.
type recordingQueue struct {
	bulkTestQueue
	exists    bool
	existsErr error
	createErr error
	calls     []string
}

func (q *recordingQueue) add(format string, args ...any) error {
	q.calls = append(q.calls, fmt.Sprintf(format, args...))
	return q.createErr
}
func (q *recordingQueue) ExistsPendingOrRunning(uint, string) (bool, error) {
	return q.exists, q.existsErr
}
func (q *recordingQueue) CreatePendingJob(_ string, sceneID uint, title, phase, force string) error {
	return q.add("plain %d %s %s %q", sceneID, title, phase, force)
}
func (q *recordingQueue) CreatePendingJobWithPriority(_ string, sceneID uint, title, phase string, priority int, force string) error {
	return q.add("priority %d %s %s %d %q", sceneID, title, phase, priority, force)
}
func (q *recordingQueue) CreatePendingJobWithRetry(_ string, sceneID uint, title, phase string, retry, maxRetries int, force string) error {
	return q.add("retry %d %s %s %d/%d %q", sceneID, title, phase, retry, maxRetries, force)
}

func newRecordingSubmitter(t *testing.T, duplication bool) (*JobSubmitter, *mocks.MockSceneRepository, *recordingQueue) {
	t.Helper()
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	pm, _ := newTestPoolManager(t, poolTestConfig(t), &config.DuplicationConfig{Enabled: duplication})
	queue := &recordingQueue{}
	return NewJobSubmitter(repo, pm, NewPhaseTracker(nil, duplication), queue, zap.NewNop()), repo, queue
}

// submitVariants are the ways to submit one phase: they share the same checks.
var submitVariants = map[string]func(*JobSubmitter, string) error{
	"SubmitPhase":             func(js *JobSubmitter, phase string) error { return js.SubmitPhase(5, phase) },
	"SubmitPhaseWithPriority": func(js *JobSubmitter, phase string) error { return js.SubmitPhaseWithPriority(5, phase, 3) },
	"SubmitPhaseWithForce":    func(js *JobSubmitter, phase string) error { return js.SubmitPhaseWithForce(5, phase, 3, "both") },
	"SubmitPhaseWithRetry":    func(js *JobSubmitter, phase string) error { return js.SubmitPhaseWithRetry(5, phase, 1, 4) },
}

func TestSubmitPhase_Checks(t *testing.T) {
	for name, submit := range submitVariants {
		t.Run(name, func(t *testing.T) {
			expect := func(js *JobSubmitter, phase, want string) {
				t.Helper()
				if err := submit(js, phase); err == nil || err.Error() != want {
					t.Fatalf("%s: err = %v, want %q", phase, err, want)
				}
			}
			js, _, _ := newRecordingSubmitter(t, false)
			expect(js, "scan", "unknown phase: scan")
			expect(js, "", "unknown phase: ")
			expect(js, "fingerprint", "fingerprint processing requires duplication detection to be enabled")

			js, repo, queue := newRecordingSubmitter(t, true)
			for _, phase := range []string{"thumbnail", "sprites", "animated_thumbnails", "fingerprint"} {
				repo.EXPECT().GetByID(uint(5)).Return(nil, errors.New("gone"))
				expect(js, phase, "failed to get scene: gone")
				repo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5}, nil)
				expect(js, phase, "metadata must be extracted before "+phase+" generation")
			}
			if len(queue.calls) != 0 {
				t.Fatalf("created %q", queue.calls)
			}
			// metadata and integrity need no metadata
			repo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5, Title: "t"}, nil).Times(2)
			for _, phase := range []string{"metadata", "integrity"} {
				if err := submit(js, phase); err != nil {
					t.Fatal(err)
				}
			}
			if len(queue.calls) != 2 {
				t.Fatalf("created %q", queue.calls)
			}
		})
	}
}

func TestSubmitPhase_CreatesTheRightJob(t *testing.T) {
	js, repo, queue := newRecordingSubmitter(t, true)
	repo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5, Title: "t", Duration: 60}, nil).AnyTimes()
	for i, err := range []error{
		js.SubmitPhase(5, "sprites"),
		js.SubmitPhaseWithPriority(5, "sprites", 0),
		js.SubmitPhaseWithPriority(5, "sprites", 2),
		js.SubmitPhaseWithForce(5, "animated_thumbnails", 0, "markers"),
		js.SubmitPhaseWithForce(5, "animated_thumbnails", 9, "both"),
		js.SubmitPhaseWithRetry(5, "sprites", 0, 0),
		js.SubmitPhaseWithRetry(5, "sprites", 0, 3),
		js.SubmitPhaseWithRetry(5, "fingerprint", 2, 3),
	} {
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	want := []string{
		`plain 5 t sprites ""`, `plain 5 t sprites ""`, `priority 5 t sprites 2 ""`,
		`plain 5 t animated_thumbnails "markers"`, `priority 5 t animated_thumbnails 9 "both"`,
		`plain 5 t sprites ""`, `retry 5 t sprites 0/3 ""`, `retry 5 t fingerprint 2/3 ""`,
	}
	if !reflect.DeepEqual(queue.calls, want) {
		t.Fatalf("calls %q", queue.calls)
	}
}

func TestSubmitPhase_QueueStates(t *testing.T) {
	for _, retries := range []int{0, 3} {
		js, repo, queue := newRecordingSubmitter(t, true)
		submit := func() error { return js.SubmitPhaseWithRetry(5, "metadata", 0, retries) }

		queue.exists = true
		if err := submit(); err != nil || len(queue.calls) != 0 {
			t.Fatalf("an active job is skipped: %v, %q", err, queue.calls)
		}
		queue.exists, queue.existsErr = false, errors.New("db down")
		if err := submit(); err == nil || err.Error() != "failed to check for existing job: db down" {
			t.Fatalf("err = %v", err)
		}
		queue.existsErr, queue.createErr = nil, errors.New("insert")
		repo.EXPECT().GetByID(uint(5)).Return(nil, errors.New("gone"))
		if err := submit(); err == nil || err.Error() != "failed to create pending job: insert" {
			t.Fatalf("err = %v", err)
		}
		if len(queue.calls) != 1 {
			t.Fatalf("a scene without a readable title still gets its job: %q", queue.calls)
		}
		js.jobQueue = nil
		if err := submit(); err == nil || err.Error() != "job queue recorder not configured" {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestSubmitScene_FollowsTheMetadataTrigger(t *testing.T) {
	js, repo, queue := newRecordingSubmitter(t, true)
	repo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5, Title: "t"}, nil).AnyTimes()
	for _, tt := range []struct {
		trigger string
		created int
	}{{"", 1}, {"on_import", 1}, {"manual", 0}, {"scheduled", 0}} {
		queue.calls = nil
		js.phaseTracker.triggerCache = nil
		if tt.trigger != "" {
			js.phaseTracker.triggerCache = []data.TriggerConfigRecord{{Phase: "metadata", TriggerType: tt.trigger}}
		}
		if err := js.SubmitScene(5, "/x"); err != nil || len(queue.calls) != tt.created {
			t.Fatalf("trigger %q: %v, %q", tt.trigger, err, queue.calls)
		}
	}
}

func TestSubmitBulkPhase_MetadataNeededInAllMode(t *testing.T) {
	js, repo, queue := newRecordingSubmitter(t, true)
	repo.EXPECT().GetByID(gomock.Any()).Return(&data.Scene{Title: "t"}, nil).AnyTimes()
	scenes := []data.Scene{{ID: 1, Duration: 60}, {ID: 2}}
	repo.EXPECT().GetAllJobTargets().Return(scenes, nil).AnyTimes()
	for phase, skipped := range map[string]int{"metadata": 0, "integrity": 0, "thumbnail": 1, "sprites": 1, "animated_thumbnails": 1, "fingerprint": 1} {
		queue.calls = nil
		result, err := js.SubmitBulkPhase(phase, "all", "", nil, false)
		if err != nil || *result != (BulkPhaseResult{Submitted: 2 - skipped, Skipped: skipped}) || len(queue.calls) != 2-skipped {
			t.Fatalf("%s: %+v, %v, %q", phase, result, err, queue.calls)
		}
	}
	// chosen scenes are taken as they are
	repo.EXPECT().GetByIDs([]uint{1, 2}).Return(scenes, nil)
	if result, err := js.SubmitBulkPhase("sprites", "missing", "", []uint{1, 2}, false); err != nil || result.Submitted != 2 {
		t.Fatalf("%+v, %v", result, err)
	}
	js.poolManager = &PoolManager{}
	if _, err := js.SubmitBulkPhase("fingerprint", "all", "", nil, false); err == nil || err.Error() != "fingerprint processing requires duplication detection to be enabled" {
		t.Fatalf("err = %v", err)
	}
}
