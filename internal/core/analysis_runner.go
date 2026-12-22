package core

import (
	"context"
	"fmt"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// AnalysisRunner drives an analysis of the stored fingerprints (docs/TRACKLISTS.md): the scenes
// whose fingerprint just completed, a few at a time, and the library run an administrator
// started, one batch after the other with a pause in between. One goroutine does both, so an
// analysis never has more than one batch in flight. It never starts a library run itself: a
// run interrupted by a restart comes back paused.
type AnalysisRunner struct {
	repo   data.FingerprintAnalysisRepository
	task   analysisTask
	logger *zap.Logger

	mu      sync.Mutex
	run     *data.AnalysisRun
	started bool
	ctx     context.Context
	cancel  context.CancelFunc
	wake    chan struct{}
	done    chan struct{}

	retryDelay time.Duration // wait after a failed batch, multiplied by the attempt
	idleDelay  time.Duration // time between two looks at the queue without a wake up
}

// analysisTask is what an analysis does with its scenes.
type analysisTask interface {
	kind() string
	// plan returns how to run now, or the reason why the analysis can't.
	plan() (analysisPlan, error)
	// process analyzes scenes and stores the result; returns how many items it found.
	process(ctx context.Context, scenes []data.AnalysisScene) (int, error)
}

type analysisPlan struct {
	analyzeNew bool
	batchItems int           // fingerprint items per batch
	pause      time.Duration // between two batches of a library run
}

const (
	analysisBatchScenes = 1000 // scenes per batch at most
	// Failed batches in a row before a library run is paused, and failures before a queued
	// scene is given up (the longer retry delays let the index come back)
	analysisRunAttempts   = 3
	analysisSceneAttempts = 10
	analysisStopWait      = 30 * time.Second
	analysisVisualWeight  = 4 // a frame costs more to look up than an audio item
)

func newAnalysisRunner(repo data.FingerprintAnalysisRepository, task analysisTask, logger *zap.Logger) *AnalysisRunner {
	ctx, cancel := context.WithCancel(context.Background())
	return &AnalysisRunner{
		repo: repo, task: task, logger: logger.With(zap.String("component", "analysis_"+task.kind())),
		ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), done: make(chan struct{}),
		retryDelay: 15 * time.Second, idleDelay: time.Minute,
	}
}

// AnalysisStatus is the state of an analysis for the administrators.
type AnalysisStatus struct {
	// Available is false when the analysis can't run, Reason tells why
	Available bool                `json:"available"`
	Reason    string              `json:"reason,omitempty"`
	Counts    data.AnalysisCounts `json:"counts"`
	Run       *data.AnalysisRun   `json:"run"`
}

// Start runs the loop until Stop.
func (r *AnalysisRunner) Start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return
	}
	r.started = true
	run, err := r.repo.GetRun(r.task.kind())
	if err != nil {
		r.logger.Error("Failed to load the library run", zap.Error(err))
	}
	if run != nil && run.Status == data.AnalysisRunRunning {
		run.Status, run.Message = data.AnalysisRunPaused, "Interrupted by a server restart"
		if err := r.repo.SaveRun(run); err != nil {
			r.logger.Error("Failed to pause the interrupted run", zap.Error(err))
		}
	}
	r.run = run
	go r.loop()
}

// Stop cancels the batch in flight (it is done again later) and waits for the loop to end.
func (r *AnalysisRunner) Stop() {
	r.cancel()
	r.mu.Lock()
	started := r.started
	r.mu.Unlock()
	if !started {
		return
	}
	select {
	case <-r.done:
	case <-time.After(analysisStopWait):
		r.logger.Warn("The analysis did not stop in time")
	}
}

func (r *AnalysisRunner) wakeUp() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// FingerprintCompleted queues a scene whose fingerprint was just stored and indexed.
func (r *AnalysisRunner) FingerprintCompleted(sceneID uint) {
	plan, err := r.task.plan()
	if err != nil || !plan.analyzeNew {
		return
	}
	if err := r.repo.MarkPending(r.task.kind(), sceneID); err != nil {
		r.logger.Error("Failed to queue a scene", zap.Uint("scene_id", sceneID), zap.Error(err))
		return
	}
	r.wakeUp()
}

// AnalyzeScene queues a scene on request.
func (r *AnalysisRunner) AnalyzeScene(sceneID uint) error {
	if _, err := r.task.plan(); err != nil {
		return err
	}
	if err := r.repo.MarkPending(r.task.kind(), sceneID); err != nil {
		return apperrors.NewInternalError("failed to queue the scene", err)
	}
	r.wakeUp()
	return nil
}

func (r *AnalysisRunner) Status() (*AnalysisStatus, error) {
	counts, err := r.repo.Counts(r.task.kind())
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the analyzed scenes", err)
	}
	st := &AnalysisStatus{Available: true, Counts: counts}
	if _, err := r.task.plan(); err != nil {
		st.Available, st.Reason = false, err.Error()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil {
		run := *r.run
		st.Run = &run
	}
	return st, nil
}

// StartRun starts a library run over the scenes of a scope.
func (r *AnalysisRunner) StartRun(scope string, userID uint) (*data.AnalysisRun, error) {
	if scope != data.AnalysisScopeMissing && scope != data.AnalysisScopeAll {
		return nil, apperrors.NewValidationErrorWithField("scope", "scope must be missing or all")
	}
	if _, err := r.task.plan(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil && (r.run.Status == data.AnalysisRunRunning || r.run.Status == data.AnalysisRunPaused) {
		return nil, apperrors.NewConflictError("analysis", "a run is already in progress: cancel it first")
	}
	total, err := r.repo.CountForRun(r.task.kind(), scope, 0)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the scenes to analyze", err)
	}
	run := &data.AnalysisRun{Kind: r.task.kind(), Status: data.AnalysisRunRunning, Scope: scope, Total: total, StartedAt: time.Now()}
	if userID > 0 {
		run.StartedBy = &userID
	}
	return r.setRunLocked(run)
}

// PauseRun, ResumeRun and CancelRun take effect after the batch in flight.
func (r *AnalysisRunner) PauseRun() (*data.AnalysisRun, error) {
	return r.changeRun(data.AnalysisRunPaused, data.AnalysisRunRunning)
}

func (r *AnalysisRunner) ResumeRun() (*data.AnalysisRun, error) {
	if _, err := r.task.plan(); err != nil {
		return nil, err
	}
	return r.changeRun(data.AnalysisRunRunning, data.AnalysisRunPaused)
}

func (r *AnalysisRunner) CancelRun() (*data.AnalysisRun, error) {
	return r.changeRun(data.AnalysisRunCancelled, data.AnalysisRunRunning, data.AnalysisRunPaused)
}

func (r *AnalysisRunner) changeRun(to string, from ...string) (*data.AnalysisRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil {
		for _, status := range from {
			if r.run.Status == status {
				run := *r.run
				run.Status, run.Message = to, ""
				if to == data.AnalysisRunCancelled {
					now := time.Now()
					run.FinishedAt = &now
				}
				return r.setRunLocked(&run)
			}
		}
	}
	return nil, apperrors.NewConflictError("analysis", "no run to change")
}

func (r *AnalysisRunner) setRunLocked(run *data.AnalysisRun) (*data.AnalysisRun, error) {
	if err := r.repo.SaveRun(run); err != nil {
		return nil, apperrors.NewInternalError("failed to save the run", err)
	}
	r.run = run
	r.wakeUp()
	out := *run
	return &out, nil
}

func (r *AnalysisRunner) loop() {
	defer close(r.done)
	failures := 0
	for r.ctx.Err() == nil {
		plan, err := r.task.plan()
		if err != nil {
			r.wait(r.idleDelay)
			continue
		}
		worked, err := r.pendingBatch(plan)
		if !worked && err == nil {
			worked, err = r.runBatch(plan)
		}
		switch {
		case r.ctx.Err() != nil:
		case err != nil:
			failures++
			r.logger.Error("Analysis batch failed", zap.Int("attempt", failures), zap.Error(err))
			if failures >= analysisRunAttempts {
				r.pauseAfterFailure(err)
			}
			r.sleep(r.retryDelay * time.Duration(min(failures, analysisSceneAttempts)))
		case worked:
			failures = 0
			r.sleep(plan.pause)
		default:
			r.wait(r.idleDelay)
		}
	}
}

// wait returns after d, or before when there is something new to do.
func (r *AnalysisRunner) wait(d time.Duration) {
	select {
	case <-r.ctx.Done():
	case <-r.wake:
	case <-time.After(d):
	}
}

// sleep always lasts d: the pause is what limits the load.
func (r *AnalysisRunner) sleep(d time.Duration) {
	select {
	case <-r.ctx.Done():
	case <-time.After(d):
	}
}

// pendingBatch analyzes the queued scenes.
func (r *AnalysisRunner) pendingBatch(plan analysisPlan) (bool, error) {
	scenes, err := r.repo.NextPending(r.task.kind(), analysisBatchScenes)
	if err != nil {
		return false, err
	}
	scenes = cutBatch(scenes, plan.batchItems)
	if len(scenes) == 0 {
		return false, nil
	}
	if _, err := r.task.process(r.ctx, scenes); err != nil {
		if r.ctx.Err() == nil {
			if stateErr := r.repo.SetFailed(r.task.kind(), scenes, err.Error(), analysisSceneAttempts); stateErr != nil {
				r.logger.Error("Failed to record a failed analysis", zap.Error(stateErr))
			}
		}
		return true, err
	}
	return true, r.repo.SetDone(r.task.kind(), scenes)
}

// runBatch analyzes the next scenes of the library run.
func (r *AnalysisRunner) runBatch(plan analysisPlan) (bool, error) {
	r.mu.Lock()
	if r.run == nil || r.run.Status != data.AnalysisRunRunning {
		r.mu.Unlock()
		return false, nil
	}
	run := *r.run
	r.mu.Unlock()

	begin := time.Now()
	scenes, err := r.repo.NextForRun(run.Kind, run.Scope, run.LastSceneID, analysisBatchScenes)
	if err != nil {
		return true, err
	}
	scenes = cutBatch(scenes, plan.batchItems)
	found := 0
	if len(scenes) > 0 {
		if found, err = r.task.process(r.ctx, scenes); err != nil {
			return true, err
		}
		if err := r.repo.SetDone(run.Kind, scenes); err != nil {
			return true, err
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run == nil || !r.run.StartedAt.Equal(run.StartedAt) {
		return true, nil // cancelled and started again meanwhile
	}
	next := *r.run // its status may have changed during the batch
	next.Found += found
	next.Processed += len(scenes)
	next.Total = max(next.Total, next.Processed)
	next.ActiveMs += time.Since(begin).Milliseconds()
	if len(scenes) > 0 {
		next.LastSceneID = scenes[len(scenes)-1].ID
	} else if next.Status == data.AnalysisRunRunning {
		now := time.Now()
		next.Status, next.FinishedAt = data.AnalysisRunCompleted, &now
		r.logger.Info("Library run completed", zap.Int("scenes", next.Processed), zap.Int("found", next.Found))
	}
	if err := r.repo.SaveRun(&next); err != nil {
		return true, fmt.Errorf("failed to save the progress: %w", err)
	}
	r.run = &next
	return true, nil
}

// pauseAfterFailure pauses the library run when its batches keep failing (index unreachable).
func (r *AnalysisRunner) pauseAfterFailure(cause error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run == nil || r.run.Status != data.AnalysisRunRunning {
		return
	}
	run := *r.run
	run.Status, run.Message = data.AnalysisRunPaused, "Paused after repeated errors: "+cause.Error()
	if err := r.repo.SaveRun(&run); err != nil {
		r.logger.Error("Failed to pause the run", zap.Error(err))
	}
	r.run = &run
}

// cutBatch keeps the first scenes fitting in items fingerprint items, one at least.
func cutBatch(scenes []data.AnalysisScene, items int) []data.AnalysisScene {
	total := 0
	for i, s := range scenes {
		total += s.AudioItems + analysisVisualWeight*s.VisualItems
		if i > 0 && total > items {
			return scenes[:i]
		}
	}
	return scenes
}
