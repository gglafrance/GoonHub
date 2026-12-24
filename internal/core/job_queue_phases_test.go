package core

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core/processing"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// phaseWorkers gives each phase its own pool size, so that a phase read from the field of another
// one is seen.
var phaseWorkers = map[string]int{
	"metadata": 1, "thumbnail": 2, "sprites": 3, "animated_thumbnails": 4, "fingerprint": 6, "integrity": 5,
}

func newPhaseProcessing(t *testing.T, history *JobHistoryService) *SceneProcessingService {
	t.Helper()
	dir := t.TempDir()
	cfg := config.ProcessingConfig{
		ThumbnailDir: dir, SpriteDir: dir, VttDir: dir, MarkerThumbnailDir: dir, ScenePreviewDir: dir,
		MetadataWorkers:           phaseWorkers["metadata"],
		ThumbnailWorkers:          phaseWorkers["thumbnail"],
		SpritesWorkers:            phaseWorkers["sprites"],
		AnimatedThumbnailsWorkers: phaseWorkers["animated_thumbnails"],
	}
	dup := &config.DuplicationConfig{Enabled: true, FingerprintWorkers: phaseWorkers["fingerprint"]}
	svc := NewSceneProcessingService(nil, nil, cfg, zap.NewNop(), nil, history, nil, nil, nil, dup)
	pm := svc.GetPoolManager()
	pm.SetIntegrityConfig(config.IntegrityConfig{Workers: phaseWorkers["integrity"]})
	// The jobs of these tests are not real ones: nothing to record nor to publish at their end
	pm.SetResultHandler(nil)
	pm.SetOnJobExecuting(nil)
	pm.Start()
	t.Cleanup(pm.Stop)
	return svc
}

// fillPhase keeps every worker of the phase busy and leaves queued jobs behind them. It returns
// the IDs of the running jobs.
func fillPhase(t *testing.T, pm *processing.PoolManager, phase string, queued int) []string {
	t.Helper()
	submit := map[string]func(*cancellableCoreJob) error{
		"metadata":            func(j *cancellableCoreJob) error { return pm.SubmitToMetadataPool(j) },
		"thumbnail":           func(j *cancellableCoreJob) error { return pm.SubmitToThumbnailPool(j) },
		"sprites":             func(j *cancellableCoreJob) error { return pm.SubmitToSpritesPool(j) },
		"animated_thumbnails": func(j *cancellableCoreJob) error { return pm.SubmitToAnimatedThumbnailsPool(j) },
		"fingerprint":         func(j *cancellableCoreJob) error { return pm.SubmitToFingerprintPool(j) },
		"integrity":           func(j *cancellableCoreJob) error { return pm.SubmitToIntegrityPool(j) },
	}[phase]
	workers := phaseWorkers[phase]
	started := make(chan string, workers+queued)
	for i := range workers + queued {
		if err := submit(newCancellableCoreJob(fmt.Sprintf("%s-%d", phase, i), uint(i+1), phase, started)); err != nil {
			t.Fatalf("submit %s job %d: %v", phase, i, err)
		}
	}
	running := make([]string, 0, workers)
	for range workers {
		select {
		case id := <-started:
			running = append(running, id)
		case <-time.After(10 * time.Second):
			t.Fatalf("the %s workers did not start", phase)
		}
	}
	return running
}

// A phase claims up to 10 jobs per worker, less the ones already queued, 50 at most.
func TestFeedPhase_ClaimsWhatThePoolOfThePhaseCanBuffer(t *testing.T) {
	queued := map[string]int{
		"metadata": 3, "thumbnail": 4, "sprites": 5, "animated_thumbnails": 6, "fingerprint": 7, "integrity": 8,
	}
	want := map[string]int{
		"metadata": 7, "thumbnail": 16, "sprites": 25, "animated_thumbnails": 34, "fingerprint": 50, "integrity": 42,
	}
	pm := newPhaseProcessing(t, nil).GetPoolManager()
	repo := mocks.NewMockJobHistoryRepository(gomock.NewController(t))
	feeder := NewJobQueueFeeder(repo, nil, nil, nil, pm, true, nil, zap.NewNop())
	for phase, n := range queued {
		fillPhase(t, pm, phase, n)
	}
	for phase, limit := range want {
		repo.EXPECT().ClaimPendingJobs(phase, limit, data.ClaimOptions{}).Return(nil, nil)
		feeder.feedPhase(phase)
	}
}

func TestFeedPhase_FullPoolClaimsNothing(t *testing.T) {
	pm := newPhaseProcessing(t, nil).GetPoolManager()
	repo := mocks.NewMockJobHistoryRepository(gomock.NewController(t))
	feeder := NewJobQueueFeeder(repo, nil, nil, nil, pm, true, nil, zap.NewNop())
	fillPhase(t, pm, "metadata", 10)
	feeder.feedPhase("metadata") // gomock fails on an unexpected ClaimPendingJobs
}

// A claimed job that cannot be submitted is recorded as failed, never left running.
func TestFeedPhase_FailsTheJobsItCannotSubmit(t *testing.T) {
	claimed := []data.JobHistory{
		{JobID: "a", SceneID: 1, Phase: "sprites"},
		{JobID: "b", SceneID: 2, Phase: "sprites"},
	}
	cases := []struct {
		name   string
		scenes []data.Scene
		err    error
		want   map[string]string
	}{
		{"scenes unreadable", nil, errors.New("db down"), map[string]string{
			"a": "Failed to fetch scene data: db down",
			"b": "Failed to fetch scene data: db down",
		}},
		{"scene gone, scene without metadata", []data.Scene{{ID: 2}}, nil, map[string]string{
			"a": "Scene not found",
			"b": "Failed to submit to worker pool: scene duration is 0: metadata not yet extracted",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			feeder, repo, sceneRepo := newTestFeeder(t)
			repo.EXPECT().ClaimPendingJobs("sprites", 10, gomock.Any()).Return(claimed, nil)
			sceneRepo.EXPECT().GetByIDs([]uint{1, 2}).Return(tc.scenes, tc.err)
			got := map[string]string{}
			repo.EXPECT().UpdateStatus(gomock.Any(), data.JobStatusFailed, gomock.Any(), gomock.Any()).Times(2).
				DoAndReturn(func(id, _ string, msg *string, at *time.Time) error {
					if at == nil || time.Since(*at) > time.Minute {
						t.Errorf("job %s ended at %v", id, at)
					}
					got[id] = *msg
					return errors.New("the next job is handled all the same")
				})
			feeder.feedPhase("sprites")
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("failed jobs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFeedPhase_ClaimErrorSubmitsNothing(t *testing.T) {
	feeder, repo, _ := newTestFeeder(t)
	repo.EXPECT().ClaimPendingJobs("sprites", 10, gomock.Any()).Return(nil, errors.New("db down"))
	feeder.feedPhase("sprites")
}

func TestGetJobStatus_CountsPerPhase(t *testing.T) {
	repo := mocks.NewMockJobHistoryRepository(gomock.NewController(t))
	history := NewJobHistoryService(repo, config.ProcessingConfig{}, zap.NewNop())
	processingSvc := newPhaseProcessing(t, history)
	pm := processingSvc.GetPoolManager()
	svc := NewJobStatusService(history, processingSvc, zap.NewNop())

	queued := map[string]int{
		"metadata": 1, "thumbnail": 2, "sprites": 3, "animated_thumbnails": 4, "fingerprint": 5, "integrity": 6,
	}
	pending := map[string]int{"unknown": 1000}
	failed := map[string]int{"unknown": 1000}
	var active []data.JobHistory
	worker := uint(7)
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	want := map[string]PhaseStatus{}
	remote := map[string]int{"sprites": 1, "animated_thumbnails": 1, "fingerprint": 1}
	for i, phase := range []string{"metadata", "thumbnail", "sprites", "animated_thumbnails", "fingerprint", "integrity"} {
		pending[phase], failed[phase] = 10+i, 20+i
		fillPhase(t, pm, phase, queued[phase])
		// one job on a remote worker in each phase, only counted for the phases they can run
		active = append(active, data.JobHistory{
			JobID: "remote-" + phase, SceneID: uint(100 + i), SceneTitle: "Scene", Phase: phase, WorkerID: &worker, StartedAt: started,
		})
		want[phase] = PhaseStatus{
			Running: phaseWorkers[phase] + remote[phase], Queued: queued[phase], Pending: pending[phase], Failed: failed[phase],
		}
	}
	// ended or not started in its pool: running in the database only, not listed
	active = append([]data.JobHistory{{JobID: "ghost", SceneID: 99, Phase: "metadata", StartedAt: started}}, active...)
	repo.EXPECT().CountPendingByPhase().Return(pending, nil)
	repo.EXPECT().CountRecentFailedByPhase(time.Hour).Return(failed, nil)
	repo.EXPECT().ListActive().Return(active, nil)

	got := svc.GetJobStatus()
	if !reflect.DeepEqual(got.ByPhase, want) {
		t.Errorf("by phase = %+v\nwant %+v", got.ByPhase, want)
	}
	if got.TotalRunning != 24 || got.TotalQueued != 21 || got.TotalPending != 75 || got.TotalFailed != 135 {
		t.Errorf("totals = %d running, %d queued, %d pending, %d failed", got.TotalRunning, got.TotalQueued, got.TotalPending, got.TotalFailed)
	}
	if len(got.ActiveJobs) != 5 || got.MoreCount != 1 {
		t.Fatalf("%d jobs listed, %d more; want 5 and 1", len(got.ActiveJobs), got.MoreCount)
	}
	if first := (ActiveJob{JobID: "remote-metadata", SceneID: 100, SceneTitle: "Scene", Phase: "metadata", StartedAt: "2026-01-02T03:04:05Z"}); got.ActiveJobs[0] != first {
		t.Errorf("first job = %+v, want %+v", got.ActiveJobs[0], first)
	}
}

// The header keeps the counts of the pools when the database does not answer.
func TestGetJobStatus_DatabaseDown(t *testing.T) {
	repo := mocks.NewMockJobHistoryRepository(gomock.NewController(t))
	history := NewJobHistoryService(repo, config.ProcessingConfig{}, zap.NewNop())
	processingSvc := newPhaseProcessing(t, history)
	fillPhase(t, processingSvc.GetPoolManager(), "thumbnail", 1)
	down := errors.New("db down")
	repo.EXPECT().CountPendingByPhase().Return(nil, down)
	repo.EXPECT().CountRecentFailedByPhase(time.Hour).Return(nil, down)
	repo.EXPECT().ListActive().Return(nil, down)

	got := NewJobStatusService(history, processingSvc, zap.NewNop()).GetJobStatus()
	if len(got.ByPhase) != 6 || got.ByPhase["thumbnail"] != (PhaseStatus{Running: 2, Queued: 1}) {
		t.Errorf("by phase = %+v", got.ByPhase)
	}
	if got.TotalRunning != 2 || got.TotalQueued != 1 || got.TotalPending != 0 || got.TotalFailed != 0 {
		t.Errorf("totals = %+v", got)
	}
	if got.ActiveJobs == nil || len(got.ActiveJobs) != 0 {
		t.Errorf("active jobs = %#v, want an empty list (not null in JSON)", got.ActiveJobs)
	}
}
