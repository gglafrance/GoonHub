package processing

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/jobs"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// poolTestJob runs until released, cancelled or its context ends.
type poolTestJob struct {
	id        string
	sceneID   uint
	phase     string
	started   chan struct{}
	done      chan struct{}
	hold      chan struct{} // when set, the job ends after its context only once it is closed
	cancelled atomic.Bool
}

func newPoolTestJob(phase, id string, sceneID uint) *poolTestJob {
	return &poolTestJob{id: id, sceneID: sceneID, phase: phase, started: make(chan struct{}), done: make(chan struct{})}
}

func (j *poolTestJob) Execute() error { return j.ExecuteWithContext(context.Background()) }
func (j *poolTestJob) ExecuteWithContext(ctx context.Context) error {
	close(j.started)
	select {
	case <-j.done:
		return errors.New("job cancelled")
	case <-ctx.Done():
		j.cancelled.Store(true)
		if j.hold != nil {
			<-j.hold
		}
		return ctx.Err()
	}
}
func (j *poolTestJob) Cancel() {
	if j.cancelled.CompareAndSwap(false, true) {
		close(j.done)
	}
}
func (j *poolTestJob) GetID() string    { return j.id }
func (j *poolTestJob) GetSceneID() uint { return j.sceneID }
func (j *poolTestJob) GetPhase() string { return j.phase }
func (j *poolTestJob) GetError() error  { return nil }
func (j *poolTestJob) GetStatus() jobs.JobStatus {
	if j.cancelled.Load() {
		return jobs.JobStatusCancelled
	}
	return jobs.JobStatusRunning
}

var poolTestPhases = []string{"metadata", "thumbnail", "sprites", "animated_thumbnails", "integrity", "fingerprint"}

func submitTestJob(pm *PoolManager, job *poolTestJob) error {
	switch job.phase {
	case "metadata":
		return pm.SubmitToMetadataPool(job)
	case "thumbnail":
		return pm.SubmitToThumbnailPool(job)
	case "sprites":
		return pm.SubmitToSpritesPool(job)
	case "animated_thumbnails":
		return pm.SubmitToAnimatedThumbnailsPool(job)
	case "integrity":
		return pm.SubmitToIntegrityPool(job)
	default:
		return pm.SubmitToFingerprintPool(job)
	}
}

func poolTestConfig(t *testing.T) config.ProcessingConfig {
	dir := t.TempDir()
	return config.ProcessingConfig{
		MetadataWorkers: 2, ThumbnailWorkers: 3, SpritesWorkers: 4, AnimatedThumbnailsWorkers: 5,
		SpriteDir: filepath.Join(dir, "sprites"), VttDir: filepath.Join(dir, "vtt"), ThumbnailDir: filepath.Join(dir, "thumbs"),
		MarkerThumbnailDir: filepath.Join(dir, "markers"), ScenePreviewDir: filepath.Join(dir, "previews"),
	}
}

func newTestPoolManager(t *testing.T, cfg config.ProcessingConfig, dup *config.DuplicationConfig) (*PoolManager, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	return NewPoolManager(cfg, zap.New(core), nil, nil, dup), logs
}

func waitStarted(t *testing.T, job *poolTestJob) {
	t.Helper()
	select {
	case <-job.started:
	case <-time.After(5 * time.Second):
		t.Fatalf("job %s did not start", job.id)
	}
}

func TestPoolManager_SizesFromConfig(t *testing.T) {
	pm, logs := newTestPoolManager(t, poolTestConfig(t), &config.DuplicationConfig{Enabled: true, FingerprintWorkers: 6})
	want := PoolConfig{MetadataWorkers: 2, ThumbnailWorkers: 3, SpritesWorkers: 4, AnimatedThumbnailsWorkers: 5,
		FingerprintWorkers: 6, IntegrityWorkers: 1, DuplicationEnabled: true}
	if got := pm.GetPoolConfig(); got != want {
		t.Fatalf("pool config %+v, want %+v", got, want)
	}
	if got := pm.GetBasePoolConfig(); got != want {
		t.Fatalf("base pool config %+v, want %+v", got, want)
	}
	for _, dir := range []string{pm.config.SpriteDir, pm.config.VttDir, pm.config.ThumbnailDir, pm.config.MarkerThumbnailDir, pm.config.ScenePreviewDir} {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			t.Fatalf("directory %s not created: %v", dir, err)
		}
	}
	if logs.FilterMessage("Directory ready").Len() != 5 || logs.FilterMessage("Initializing pool manager").Len() != 1 {
		t.Fatal("missing startup logs")
	}
}

func TestPoolManager_DefaultsAndDisabledFingerprint(t *testing.T) {
	cfg := poolTestConfig(t)
	cfg.AnimatedThumbnailsWorkers = 0
	pm, _ := newTestPoolManager(t, cfg, &config.DuplicationConfig{Enabled: false, FingerprintWorkers: 6})
	got := pm.GetPoolConfig()
	if got.AnimatedThumbnailsWorkers != 1 || got.FingerprintWorkers != 0 || got.IntegrityWorkers != 1 || got.DuplicationEnabled {
		t.Fatalf("pool config %+v", got)
	}
	if pm.GetBasePoolConfig() != got || pm.IsDuplicationEnabled() {
		t.Fatalf("base pool config %+v", pm.GetBasePoolConfig())
	}
	err := pm.SubmitToFingerprintPool(newPoolTestJob("fingerprint", "fp", 1))
	if err == nil || err.Error() != "fingerprint pool not enabled: duplication detection is disabled" {
		t.Fatalf("err = %v", err)
	}
	if ids := pm.DrainQueued("fingerprint"); ids != nil {
		t.Fatalf("drained %v", ids)
	}
	if w, e := pm.CancelRegistered("fingerprint", true); w != 0 || e != 0 {
		t.Fatalf("cancelled %d %d", w, e)
	}

	pm, _ = newTestPoolManager(t, cfg, &config.DuplicationConfig{Enabled: true})
	if got := pm.GetPoolConfig().FingerprintWorkers; got != 1 {
		t.Fatalf("default fingerprint workers %d, want 1", got)
	}
}

func TestPoolManager_SizesFromDatabase(t *testing.T) {
	ctrl := gomock.NewController(t)
	pools := mocks.NewMockPoolConfigRepository(ctrl)
	pools.EXPECT().Get().Return(&data.PoolConfigRecord{MetadataWorkers: 7, ThumbnailWorkers: 8, SpritesWorkers: 9,
		AnimatedThumbnailsWorkers: 2, FingerprintWorkers: 3, IntegrityWorkers: 4}, nil).AnyTimes()
	pm := NewPoolManager(poolTestConfig(t), zap.NewNop(), pools, nil, &config.DuplicationConfig{Enabled: true, FingerprintWorkers: 6})
	want := PoolConfig{MetadataWorkers: 7, ThumbnailWorkers: 8, SpritesWorkers: 9, AnimatedThumbnailsWorkers: 2,
		FingerprintWorkers: 3, IntegrityWorkers: 4, DuplicationEnabled: true}
	if got := pm.GetPoolConfig(); got != want {
		t.Fatalf("pool config %+v, want %+v", got, want)
	}
	// a saved integrity size wins over the configured one
	pm.SetIntegrityConfig(config.IntegrityConfig{Workers: 9, Timeout: time.Minute})
	if got := pm.GetPoolConfig().IntegrityWorkers; got != 4 || pm.IntegrityConfig().Workers != 9 {
		t.Fatalf("integrity workers %d", got)
	}

	// zero values of the optional phases keep the configuration
	pools = mocks.NewMockPoolConfigRepository(ctrl)
	pools.EXPECT().Get().Return(&data.PoolConfigRecord{MetadataWorkers: 1, ThumbnailWorkers: 1, SpritesWorkers: 1}, nil).AnyTimes()
	pm = NewPoolManager(poolTestConfig(t), zap.NewNop(), pools, nil, &config.DuplicationConfig{Enabled: true, FingerprintWorkers: 6})
	if got := pm.GetPoolConfig(); got.AnimatedThumbnailsWorkers != 5 || got.FingerprintWorkers != 6 || got.IntegrityWorkers != 1 {
		t.Fatalf("pool config %+v", got)
	}
	// without a saved size the configured one applies, 10 at most
	pm.SetIntegrityConfig(config.IntegrityConfig{Workers: 50})
	if got := pm.GetPoolConfig().IntegrityWorkers; got != 10 {
		t.Fatalf("integrity workers %d, want 10", got)
	}

	// an unreadable configuration is ignored
	pools = mocks.NewMockPoolConfigRepository(ctrl)
	pools.EXPECT().Get().Return(nil, errors.New("db down")).AnyTimes()
	pm = NewPoolManager(poolTestConfig(t), zap.NewNop(), pools, nil, nil)
	if got := pm.GetPoolConfig(); got.MetadataWorkers != 2 || got.SpritesWorkers != 4 {
		t.Fatalf("pool config %+v", got)
	}
}

func TestPoolManager_Timeouts(t *testing.T) {
	cfg := poolTestConfig(t)
	cfg.MetadataTimeout, cfg.ThumbnailTimeout = time.Second, 2*time.Second
	cfg.SpritesTimeout, cfg.AnimatedThumbnailsTimeout = 3*time.Second, 4*time.Second
	pm, logs := newTestPoolManager(t, cfg, &config.DuplicationConfig{Enabled: true, FingerprintTimeout: 5 * time.Second})
	pm.SetIntegrityConfig(config.IntegrityConfig{Timeout: 6 * time.Second})
	for i, phase := range []string{"metadata", "thumbnail", "sprites", "animated_thumbnails", "fingerprint", "integrity"} {
		if got := pm.poolForPhaseLocked(phase).GetTimeout(); got != time.Duration(i+1)*time.Second {
			t.Fatalf("%s timeout %v", phase, got)
		}
	}
	if pm.poolForPhaseLocked("scan") != nil {
		t.Fatal("an unknown phase has no pool")
	}
	var messages []string
	for _, e := range logs.All() {
		if strings.HasSuffix(e.Message, "pool timeout set") {
			messages = append(messages, e.Message)
		}
	}
	want := []string{"Metadata pool timeout set", "Thumbnail pool timeout set", "Sprites pool timeout set", "Animated thumbnails pool timeout set"}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("messages %q", messages)
	}
}

func TestPoolManager_RunsCancelsAndFindsJobsOfEachPhase(t *testing.T) {
	pm, logs := newTestPoolManager(t, poolTestConfig(t), &config.DuplicationConfig{Enabled: true})
	var mu sync.Mutex
	executing := map[string]bool{}
	pm.SetOnJobExecuting(func(id string) {
		mu.Lock()
		defer mu.Unlock()
		executing[id] = true
	})
	results := make(chan jobs.JobResult, len(poolTestPhases))
	pm.SetResultHandler(func(pool *jobs.WorkerPool) {
		for r := range pool.Results() {
			results <- r
		}
	})
	pm.Start()
	t.Cleanup(pm.Stop)

	started := logs.FilterMessage("Pool manager started").All()
	if len(started) != 1 {
		t.Fatal("missing start log")
	}
	wantFields := map[string]any{"metadata_workers": int64(2), "thumbnail_workers": int64(3), "sprites_workers": int64(4),
		"animated_thumbnails_workers": int64(5), "integrity_workers": int64(1), "fingerprint_workers": int64(1)}
	if got := started[0].ContextMap(); !reflect.DeepEqual(got, wantFields) {
		t.Fatalf("start log %v", got)
	}

	for i, phase := range poolTestPhases {
		job := newPoolTestJob(phase, "job-"+phase, uint(i+1))
		if err := submitTestJob(pm, job); err != nil {
			t.Fatalf("%s: %v", phase, err)
		}
		waitStarted(t, job)
		if got, ok := pm.GetJob(job.id); !ok || got != jobs.Job(job) {
			t.Fatalf("%s: GetJob = %v, %v", phase, got, ok)
		}
		if got, ok := pm.GetExecutingJob(job.id); !ok || got != jobs.Job(job) {
			t.Fatalf("%s: GetExecutingJob = %v, %v", phase, got, ok)
		}
		mu.Lock()
		called := executing[job.id]
		mu.Unlock()
		if !called {
			t.Fatalf("%s: executing callback not called", phase)
		}
	}

	st := pm.GetQueueStatus()
	if st != (QueueStatus{MetadataActive: 1, ThumbnailActive: 1, SpritesActive: 1, AnimatedThumbnailsActive: 1, FingerprintActive: 1, IntegrityActive: 1}) {
		t.Fatalf("queue status %+v", st)
	}
	if pm.RunningJobCount() != len(poolTestPhases) {
		t.Fatalf("running %d", pm.RunningJobCount())
	}

	for _, phase := range poolTestPhases {
		if err := pm.CancelJob("job-" + phase); err != nil {
			t.Fatalf("cancel %s: %v", phase, err)
		}
		select {
		case r := <-results:
			if r.Phase != phase || r.Status != jobs.JobStatusCancelled {
				t.Fatalf("result %+v", r)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no result for %s", phase)
		}
		name := strings.ReplaceAll(phase, "_", " ")
		if logs.FilterMessage("Job cancelled in "+name+" pool").Len() != 1 {
			t.Fatalf("missing cancel log for %s", phase)
		}
	}
	if err := pm.CancelJob("nope"); err == nil || err.Error() != "job not found: nope" {
		t.Fatalf("err = %v", err)
	}
	if _, ok := pm.GetJob("nope"); ok {
		t.Fatal("unknown job found")
	}
	if _, ok := pm.GetExecutingJob("nope"); ok {
		t.Fatal("unknown executing job found")
	}

	pm.LogStatus()
	if n := logs.FilterMessage("Worker pool status").Len(); n != 6 {
		t.Fatalf("%d pool status logs, want 6", n)
	}
}

func TestPoolManager_GracefulStopReturnsQueuedJobsByPhase(t *testing.T) {
	cfg := poolTestConfig(t)
	cfg.MetadataWorkers, cfg.ThumbnailWorkers, cfg.SpritesWorkers, cfg.AnimatedThumbnailsWorkers = 1, 1, 1, 1
	pm, logs := newTestPoolManager(t, cfg, &config.DuplicationConfig{Enabled: true})
	// one slot in all: the sprites job runs, the worker of every other pool waits for the slot
	// with its first job, which is reclaimed like the queued one
	pm.ApplySchedule(ScheduleSettings{MaxConcurrentJobs: 1})
	pm.Start()
	run := newPoolTestJob("sprites", "run", 100)
	run.hold = make(chan struct{})
	if err := submitTestJob(pm, run); err != nil {
		t.Fatal(err)
	}
	waitStarted(t, run)
	total := 0
	for i, phase := range poolTestPhases {
		if phase == "sprites" { // nothing queued: absent from the result
			continue
		}
		for n, id := range []string{phase + "-1", phase + "-2"} {
			if err := submitTestJob(pm, newPoolTestJob(phase, id, uint(200+10*i+n))); err != nil {
				t.Fatal(err)
			}
			total++
			if _, ok := pm.GetExecutingJob(id); ok {
				t.Fatal("a waiting job is not executing")
			}
		}
	}
	go func() {
		// the slot is freed once the other pools have stopped, so that no waiting job starts
		for logs.FilterMessage("Worker pool graceful shutdown complete").Len() < 5 {
			time.Sleep(time.Millisecond)
		}
		close(run.hold)
	}()
	got := pm.GracefulStop(30 * time.Second)
	if len(got) != 5 {
		t.Fatalf("reclaimed %v", got)
	}
	for _, phase := range poolTestPhases {
		ids := map[string]bool{}
		for _, id := range got[phase] {
			ids[id] = true
		}
		if phase == "sprites" {
			if _, ok := got[phase]; ok {
				t.Fatalf("sprites reclaimed %v", got[phase])
			}
		} else if len(got[phase]) != 2 || !ids[phase+"-1"] || !ids[phase+"-2"] {
			t.Fatalf("%s: reclaimed %v", phase, got[phase])
		}
	}
	done := logs.FilterMessage("Pool manager graceful shutdown complete").All()
	if len(done) != 1 {
		t.Fatal("missing shutdown log")
	}
	wantFields := map[string]any{"total_jobs_reclaimed": int64(total), "metadata_reclaimed": int64(2), "thumbnail_reclaimed": int64(2),
		"sprites_reclaimed": int64(0), "animated_thumbnails_reclaimed": int64(2), "integrity_reclaimed": int64(2), "fingerprint_reclaimed": int64(2)}
	if fields := done[0].ContextMap(); !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("shutdown log %v", fields)
	}
	if !run.cancelled.Load() {
		t.Fatal("the running job was not stopped")
	}
	if err := pm.SubmitToMetadataPool(newPoolTestJob("metadata", "late", 9)); err == nil || err.Error() != "worker pool is stopped" {
		t.Fatalf("err = %v", err)
	}
	if again := pm.GracefulStop(time.Second); len(again) != 0 {
		t.Fatalf("second stop reclaimed %v", again)
	}
	pm.Stop() // harmless after a graceful stop
}

func TestPoolManager_UpdatePoolConfigValidates(t *testing.T) {
	ok := PoolConfig{MetadataWorkers: 1, ThumbnailWorkers: 1, SpritesWorkers: 1, AnimatedThumbnailsWorkers: 1, FingerprintWorkers: 1, IntegrityWorkers: 1}
	with := func(f func(*PoolConfig)) PoolConfig { c := ok; f(&c); return c }
	tests := []struct {
		cfg PoolConfig
		err string
	}{
		{with(func(c *PoolConfig) { c.MetadataWorkers = 0 }), "metadata_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.MetadataWorkers = 11 }), "metadata_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.ThumbnailWorkers = 0 }), "thumbnail_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.SpritesWorkers = 11 }), "sprites_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.AnimatedThumbnailsWorkers = 0 }), "animated_thumbnails_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.FingerprintWorkers = 0 }), "fingerprint_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.IntegrityWorkers = 11 }), "integrity_workers must be between 1 and 10"},
		{with(func(c *PoolConfig) { c.IntegrityWorkers = -1 }), "integrity_workers must be between 1 and 10"},
		// the first wrong field is reported
		{PoolConfig{}, "metadata_workers must be between 1 and 10"},
		{PoolConfig{MetadataWorkers: 1, ThumbnailWorkers: 1, SpritesWorkers: 1, AnimatedThumbnailsWorkers: 1, IntegrityWorkers: 99}, "fingerprint_workers must be between 1 and 10"},
	}
	pm, _ := newTestPoolManager(t, poolTestConfig(t), &config.DuplicationConfig{Enabled: true})
	before := pm.GetPoolConfig()
	for _, tt := range tests {
		if err := pm.UpdatePoolConfig(tt.cfg); err == nil || err.Error() != tt.err {
			t.Fatalf("%+v: err = %v, want %q", tt.cfg, err, tt.err)
		}
	}
	if pm.GetPoolConfig() != before {
		t.Fatal("a refused update changed the pools")
	}
	pm, _ = newTestPoolManager(t, poolTestConfig(t), nil)
	if err := pm.UpdatePoolConfig(with(func(c *PoolConfig) { c.FingerprintWorkers = 0 })); err != nil {
		t.Fatalf("fingerprint is not checked without duplication: %v", err)
	}
	if err := pm.UpdatePoolConfig(with(func(c *PoolConfig) { c.FingerprintWorkers = 7 })); err != nil || pm.GetBasePoolConfig().FingerprintWorkers != 0 {
		t.Fatalf("without duplication the fingerprint size stays 0: %v, %+v", err, pm.GetBasePoolConfig())
	}
}

func TestPoolManager_UpdatePoolConfigAndSchedule(t *testing.T) {
	pm, logs := newTestPoolManager(t, poolTestConfig(t), &config.DuplicationConfig{Enabled: true})
	base := PoolConfig{MetadataWorkers: 3, ThumbnailWorkers: 4, SpritesWorkers: 5, AnimatedThumbnailsWorkers: 6, FingerprintWorkers: 7, IntegrityWorkers: 0, DuplicationEnabled: true}
	if err := pm.UpdatePoolConfig(base); err != nil {
		t.Fatal(err)
	}
	base.IntegrityWorkers = 1 // 0 keeps the current size
	if got := pm.GetPoolConfig(); got != base {
		t.Fatalf("pool config %+v, want %+v", got, base)
	}

	pm.ApplySchedule(ScheduleSettings{
		WorkerOverrides:   map[string]int{"sprites": 9, "fingerprint": 2, "metadata": 0, "unknown": 4},
		Priorities:        map[string]int{"sprites": 5},
		MaxConcurrentJobs: 3,
	})
	want := base
	want.SpritesWorkers, want.FingerprintWorkers = 9, 2
	if got := pm.GetPoolConfig(); got != want {
		t.Fatalf("scheduled pool config %+v, want %+v", got, want)
	}
	if pm.GetBasePoolConfig() != base || pm.MaxConcurrentJobs() != 3 {
		t.Fatalf("base %+v cap %d", pm.GetBasePoolConfig(), pm.MaxConcurrentJobs())
	}
	resized := logs.FilterMessage("Resized worker pool").FilterField(zap.String("phase", "sprites")).All()
	if len(resized) != 2 || !reflect.DeepEqual(resized[1].ContextMap(), map[string]any{"phase": "sprites", "workers": int64(9), "configured_workers": int64(5)}) {
		t.Fatalf("resize logs %v", resized)
	}

	pm.ApplySchedule(ScheduleSettings{})
	if pm.GetPoolConfig() != base || pm.MaxConcurrentJobs() != 0 {
		t.Fatalf("pool config %+v after the end of the schedule", pm.GetPoolConfig())
	}

	// a saved integrity size is no longer replaced by the configuration
	base.IntegrityWorkers = 2
	if err := pm.UpdatePoolConfig(base); err != nil {
		t.Fatal(err)
	}
	pm.SetIntegrityConfig(config.IntegrityConfig{Workers: 8})
	if got := pm.GetPoolConfig().IntegrityWorkers; got != 2 {
		t.Fatalf("integrity workers %d, want 2", got)
	}
}

func TestPoolManager_DrainAndCancelRegistered(t *testing.T) {
	cfg := poolTestConfig(t)
	cfg.SpritesWorkers = 1
	pm, _ := newTestPoolManager(t, cfg, nil)
	pm.Start()
	t.Cleanup(pm.Stop)
	run := newPoolTestJob("sprites", "run", 1)
	if err := submitTestJob(pm, run); err != nil {
		t.Fatal(err)
	}
	waitStarted(t, run)
	if err := submitTestJob(pm, newPoolTestJob("sprites", "queued", 2)); err != nil {
		t.Fatal(err)
	}
	if err := submitTestJob(pm, newPoolTestJob("sprites", "dup", 2)); !jobs.IsDuplicateJobError(err) {
		t.Fatalf("err = %v, want a duplicate", err)
	}
	if q := pm.GetQueueStatus(); q.SpritesQueued != 1 || q.SpritesActive != 1 {
		t.Fatalf("queue status %+v", q)
	}
	if ids := pm.DrainQueued("sprites"); len(ids) != 1 || ids[0] != "queued" {
		t.Fatalf("drained %v", ids)
	}
	if w, e := pm.CancelRegistered("sprites", true); w != 0 || e != 1 || !run.cancelled.Load() {
		t.Fatalf("cancelled %d waiting %d running", w, e)
	}
}

func TestPoolManager_QualityConfig(t *testing.T) {
	cfg := poolTestConfig(t)
	cfg.MaxFrameDimension, cfg.MaxFrameDimensionLarge = 320, 1280
	cfg.FrameQuality, cfg.FrameQualityLg, cfg.FrameQualitySprites, cfg.SpritesConcurrency = 80, 85, 70, 2
	pm, _ := newTestPoolManager(t, cfg, nil)
	defaults := QualityConfig{MaxFrameDimensionSm: 320, MaxFrameDimensionLg: 1280, FrameQualitySm: 80, FrameQualityLg: 85,
		FrameQualitySprites: 70, SpritesConcurrency: 2, MarkerThumbnailType: "static", MarkerAnimatedDuration: 10,
		ScenePreviewSegments: 12, ScenePreviewSegmentDuration: 1, MarkerPreviewCRF: 32, ScenePreviewCRF: 27}
	if got := pm.GetQualityConfig(); got != defaults {
		t.Fatalf("quality %+v, want %+v", got, defaults)
	}

	repo := mocks.NewMockProcessingConfigRepository(gomock.NewController(t))
	repo.EXPECT().Get().Return(&data.ProcessingConfigRecord{MaxFrameDimensionSm: 160, MaxFrameDimensionLg: 640, FrameQualitySm: 1,
		FrameQualityLg: 2, FrameQualitySprites: 3, SpritesConcurrency: 4, ScenePreviewEnabled: true, MarkerPreviewCRF: 20}, nil)
	core, logs := observer.New(zapcore.InfoLevel)
	pm = NewPoolManager(cfg, zap.New(core), nil, repo, nil)
	saved := QualityConfig{MaxFrameDimensionSm: 160, MaxFrameDimensionLg: 640, FrameQualitySm: 1, FrameQualityLg: 2, FrameQualitySprites: 3,
		SpritesConcurrency: 4, MarkerThumbnailType: "static", MarkerAnimatedDuration: 10, ScenePreviewEnabled: true,
		ScenePreviewSegments: 12, ScenePreviewSegmentDuration: 1, MarkerPreviewCRF: 20, ScenePreviewCRF: 27}
	if got := pm.GetQualityConfig(); got != saved {
		t.Fatalf("quality %+v, want %+v", got, saved)
	}

	updated := defaults
	updated.MarkerThumbnailType, updated.ScenePreviewEnabled = "animated", true
	if err := pm.UpdateQualityConfig(updated); err != nil || pm.GetQualityConfig() != updated {
		t.Fatalf("update: %v, %+v", err, pm.GetQualityConfig())
	}
	// both logs carry each setting under its JSON name
	for message, quality := range map[string]QualityConfig{"Loaded processing config from database": saved, "Updated processing quality config": updated} {
		entries := logs.FilterMessage(message).All()
		if len(entries) != 1 {
			t.Fatalf("%d logs %q", len(entries), message)
		}
		gotJSON, _ := json.Marshal(entries[0].ContextMap())
		raw, _ := json.Marshal(quality)
		var wantMap map[string]any
		_ = json.Unmarshal(raw, &wantMap)
		wantJSON, _ := json.Marshal(wantMap)
		if string(gotJSON) != string(wantJSON) {
			t.Fatalf("%q fields %s, want %s", message, gotJSON, wantJSON)
		}
	}
}

func TestPoolManager_UpdateQualityConfigValidates(t *testing.T) {
	ok := QualityConfig{MaxFrameDimensionSm: 320, MaxFrameDimensionLg: 1280, FrameQualitySm: 80, FrameQualityLg: 85, FrameQualitySprites: 70}
	with := func(f func(*QualityConfig)) QualityConfig { c := ok; f(&c); return c }
	tests := []struct {
		cfg QualityConfig
		err string
	}{
		{with(func(c *QualityConfig) { c.MaxFrameDimensionSm = 100 }), "max_frame_dimension_sm must be one of: 160, 240, 320, 480"},
		{with(func(c *QualityConfig) { c.MaxFrameDimensionLg = 100 }), "max_frame_dimension_lg must be one of: 640, 720, 960, 1280, 1920"},
		{with(func(c *QualityConfig) { c.FrameQualitySm = 0 }), "frame_quality_sm must be between 1 and 100"},
		{with(func(c *QualityConfig) { c.FrameQualityLg = 101 }), "frame_quality_lg must be between 1 and 100"},
		{with(func(c *QualityConfig) { c.FrameQualitySprites = 0 }), "frame_quality_sprites must be between 1 and 100"},
		{with(func(c *QualityConfig) { c.SpritesConcurrency = 65 }), "sprites_concurrency must be between 0 and 64 (0 = auto)"},
		{with(func(c *QualityConfig) { c.MarkerThumbnailType = "gif" }), "marker_thumbnail_type must be one of: static, animated"},
		{with(func(c *QualityConfig) { c.MarkerAnimatedDuration = 2 }), "marker_animated_duration must be between 3 and 15"},
		{with(func(c *QualityConfig) { c.ScenePreviewSegments = 25 }), "scene_preview_segments must be between 2 and 24"},
		{with(func(c *QualityConfig) { c.ScenePreviewSegmentDuration = 0.5 }), "scene_preview_segment_duration must be between 0.75 and 30.0"},
		{with(func(c *QualityConfig) { c.MarkerPreviewCRF = 17 }), "marker_preview_crf must be between 18 and 40"},
		{with(func(c *QualityConfig) { c.ScenePreviewCRF = 41 }), "scene_preview_crf must be between 18 and 40"},
	}
	pm, _ := newTestPoolManager(t, poolTestConfig(t), nil)
	for _, tt := range tests {
		if err := pm.UpdateQualityConfig(tt.cfg); err == nil || err.Error() != tt.err {
			t.Fatalf("%+v: err = %v, want %q", tt.cfg, err, tt.err)
		}
	}
	if err := pm.UpdateQualityConfig(ok); err != nil {
		t.Fatal(err)
	}
}
