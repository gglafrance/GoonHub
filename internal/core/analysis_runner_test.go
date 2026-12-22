package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// countingTask records the scenes it was given; gate, when set, blocks each batch.
type countingTask struct {
	mu      sync.Mutex
	seen    []uint
	fail    error
	off     error
	batch   int
	gate    chan struct{}
	entered chan struct{}
}

func (c *countingTask) kind() string { return "test" }

func (c *countingTask) plan() (analysisPlan, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return analysisPlan{analyzeNew: true, batchItems: c.batch}, c.off
}

func (c *countingTask) process(ctx context.Context, scenes []data.AnalysisScene) (int, error) {
	if c.gate != nil {
		c.entered <- struct{}{}
		select {
		case <-c.gate:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		return 0, c.fail
	}
	for _, s := range scenes {
		c.seen = append(c.seen, s.ID)
	}
	return 2 * len(scenes), nil
}

func (c *countingTask) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.seen)
}

func newRunnerTest(t *testing.T, scenes int, task *countingTask) (*AnalysisRunner, *fpLibrary) {
	lib := newFPLibrary()
	for i := 1; i <= scenes; i++ {
		lib.add(uint(i), part(uint64(i)+10, 0, 10))
	}
	r := newAnalysisRunner(lib, task, zap.NewNop())
	r.retryDelay = time.Millisecond
	t.Cleanup(r.Stop)
	return r, lib
}

func waitAnalysis(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

func runStatus(t *testing.T, r *AnalysisRunner) *data.AnalysisRun {
	t.Helper()
	st, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st.Run
}

func TestAnalysisRunnerNeverStartsByItself(t *testing.T) {
	task := &countingTask{batch: 1}
	r, _ := newRunnerTest(t, 5, task)
	r.Start()
	time.Sleep(30 * time.Millisecond)
	if task.count() != 0 || runStatus(t, r) != nil {
		t.Error("the library must only be analyzed on request")
	}
	// A completed fingerprint only analyzes its scene
	r.FingerprintCompleted(3)
	waitAnalysis(t, "the new scene", func() bool { return task.count() == 1 })
	time.Sleep(10 * time.Millisecond)
	if task.count() != 1 || task.seen[0] != 3 {
		t.Errorf("analyzed %v", task.seen)
	}
}

func TestAnalysisRunnerWholeRun(t *testing.T) {
	task := &countingTask{batch: 1}
	r, lib := newRunnerTest(t, 7, task)
	_ = lib.SetDone("test", []data.AnalysisScene{lib.analysisScene(lib.scenes[2])})
	r.Start()
	if _, err := r.StartRun("everything", 1); !apperrors.IsValidation(err) {
		t.Errorf("unknown scope: %v", err)
	}
	if _, err := r.StartRun(data.AnalysisScopeMissing, 1); err != nil {
		t.Fatal(err)
	}
	waitAnalysis(t, "the end of the run", func() bool { return runStatus(t, r).Status == data.AnalysisRunCompleted })
	run := runStatus(t, r)
	if run.Total != 6 || run.Processed != 6 || run.Found != 12 || run.FinishedAt == nil {
		t.Errorf("run = %+v", run)
	}
	if saved, _ := lib.GetRun("test"); saved.Status != data.AnalysisRunCompleted {
		t.Errorf("saved run = %+v", saved)
	}
}

func TestAnalysisRunnerPauseResumeCancel(t *testing.T) {
	task := &countingTask{batch: 1, gate: make(chan struct{}), entered: make(chan struct{}, 100)}
	r, _ := newRunnerTest(t, 10, task)
	r.Start()
	if _, err := r.PauseRun(); !apperrors.IsConflict(err) {
		t.Errorf("pause without a run: %v", err)
	}
	if _, err := r.StartRun(data.AnalysisScopeAll, 1); err != nil {
		t.Fatal(err)
	}
	<-task.entered
	if _, err := r.PauseRun(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.StartRun(data.AnalysisScopeAll, 1); !apperrors.IsConflict(err) {
		t.Errorf("second run: %v", err)
	}
	task.gate <- struct{}{} // the batch in flight ends, and is counted
	waitAnalysis(t, "the last batch", func() bool { return runStatus(t, r).Processed == 1 })
	time.Sleep(20 * time.Millisecond)
	if n := task.count(); n != 1 || runStatus(t, r).Status != data.AnalysisRunPaused {
		t.Errorf("%d scenes analyzed while paused", n)
	}
	if _, err := r.ResumeRun(); err != nil {
		t.Fatal(err)
	}
	<-task.entered
	task.gate <- struct{}{}
	waitAnalysis(t, "the resumed run", func() bool { return task.count() == 2 })
	if _, err := r.CancelRun(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ResumeRun(); !apperrors.IsConflict(err) {
		t.Errorf("a cancelled run can't be resumed: %v", err)
	}
	if run := runStatus(t, r); run.Status != data.AnalysisRunCancelled || run.FinishedAt == nil {
		t.Errorf("run = %+v", run)
	}
}

func TestAnalysisRunnerRestartPausesTheRun(t *testing.T) {
	task := &countingTask{batch: 1}
	r, lib := newRunnerTest(t, 5, task)
	_ = lib.SaveRun(&data.AnalysisRun{Kind: "test", Status: data.AnalysisRunRunning, Scope: data.AnalysisScopeAll, LastSceneID: 3, Total: 5, Processed: 3})
	r.Start()
	time.Sleep(20 * time.Millisecond)
	if run := runStatus(t, r); run.Status != data.AnalysisRunPaused || run.Message == "" || task.count() != 0 {
		t.Fatalf("run = %+v, %d scenes", run, task.count())
	}
	if _, err := r.ResumeRun(); err != nil {
		t.Fatal(err)
	}
	waitAnalysis(t, "the end of the run", func() bool { return runStatus(t, r).Status == data.AnalysisRunCompleted })
	if task.count() != 2 || runStatus(t, r).Processed != 5 {
		t.Errorf("resumed with %v", task.seen)
	}
}

func TestAnalysisRunnerPausesAfterRepeatedErrors(t *testing.T) {
	task := &countingTask{batch: 1, fail: errors.New("index unreachable")}
	r, _ := newRunnerTest(t, 5, task)
	r.Start()
	if _, err := r.StartRun(data.AnalysisScopeAll, 1); err != nil {
		t.Fatal(err)
	}
	waitAnalysis(t, "the pause", func() bool { return runStatus(t, r).Status == data.AnalysisRunPaused })
	if run := runStatus(t, r); run.Processed != 0 || run.Message == "" {
		t.Errorf("run = %+v", run)
	}
}

func TestAnalysisRunnerGivesUpOnAScene(t *testing.T) {
	task := &countingTask{batch: 1, fail: errors.New("boom")}
	r, lib := newRunnerTest(t, 1, task)
	if err := r.AnalyzeScene(1); err != nil {
		t.Fatal(err)
	}
	r.Start()
	waitAnalysis(t, "the failure", func() bool { st, _ := lib.SceneStatus("test", 1); return st == data.AnalysisFailed })
}

func TestAnalysisRunnerOff(t *testing.T) {
	task := &countingTask{batch: 1, off: errAnalysisNoIndex}
	r, lib := newRunnerTest(t, 1, task)
	r.Start()
	if err := r.AnalyzeScene(1); !apperrors.IsConflict(err) {
		t.Errorf("err = %v", err)
	}
	r.FingerprintCompleted(1)
	if c, _ := lib.Counts("test"); c.Pending != 0 {
		t.Errorf("counts = %+v", c)
	}
}

func TestCutBatch(t *testing.T) {
	scenes := []data.AnalysisScene{{ID: 1, AudioItems: 500}, {ID: 2, AudioItems: 10, VisualItems: 10}, {ID: 3, AudioItems: 60}}
	for items, want := range map[int]int{100: 1, 550: 2, 610: 3} {
		if got := len(cutBatch(scenes, items)); got != want {
			t.Errorf("cutBatch(%d) = %d scenes, want %d", items, got, want)
		}
	}
}
