package processing

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/jobs"
	"goonhub/internal/mocks"
	"goonhub/pkg/ffmpeg"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// callLog records, in order, what the result handler does: history, events, triggers, statuses.
type callLog struct{ calls []string }

func (l *callLog) add(format string, args ...any) {
	l.calls = append(l.calls, fmt.Sprintf(format, args...))
}

func (l *callLog) Publish(e SceneEvent) { l.add("event %s %d %v", e.Type, e.SceneID, e.Data) }
func (l *callLog) RecordJobStart(_ string, sceneID uint, title, phase string) {
	l.add("start %s %d %q", phase, sceneID, title)
}
func (l *callLog) RecordJobStartWithRetry(string, uint, string, string, int, int) {}
func (l *callLog) RecordJobComplete(id string, sceneID uint, phase string) {
	l.add("history completed %s %d %s", id, sceneID, phase)
}
func (l *callLog) RecordJobCancelled(id string) { l.add("history cancelled %s", id) }
func (l *callLog) RecordJobFailedWithRetry(id string, sceneID uint, phase string, err error) {
	l.add("history failed %s %d %s %v", id, sceneID, phase, err)
}
func (l *callLog) UpdateProgress(string, int) {}

func (l *callLog) expect(t *testing.T, want ...string) {
	t.Helper()
	if len(l.calls) != len(want) || (len(want) > 0 && !reflect.DeepEqual(l.calls, want)) {
		t.Fatalf("calls\n got  %q\n want %q", l.calls, want)
	}
	l.calls = nil
}

func afterJob(phase, after string) data.TriggerConfigRecord {
	return data.TriggerConfigRecord{Phase: phase, TriggerType: "after_job", AfterPhase: &after}
}

func newPhaseTestHandler(t *testing.T, pm *PoolManager, triggers ...data.TriggerConfigRecord) (*ResultHandler, *callLog, *mocks.MockSceneRepository, *observer.ObservedLogs) {
	t.Helper()
	tracker := NewPhaseTracker(nil, true)
	tracker.triggerCache = triggers
	log := &callLog{}
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	repo.EXPECT().UpdateProcessingStatus(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(id uint, status, msg string) error {
		log.add("status %d %s %q", id, status, msg)
		return nil
	}).AnyTimes()
	core, logs := observer.New(zapcore.InfoLevel)
	handler := NewResultHandler(repo, nil, log, log, tracker, pm, zap.New(core))
	handler.SetOnPhaseComplete(func(sceneID uint, phase string) error {
		log.add("trigger %s %d", phase, sceneID)
		return nil
	})
	return handler, log, repo, logs
}

func TestHandleResult_CompletedPhases(t *testing.T) {
	tests := []struct {
		phase string
		data  any
		event string
	}{
		{"thumbnail", nil, ""},
		{"thumbnail", &jobs.ThumbnailJob{}, ""},
		{"sprites", nil, ""},
		{"sprites", &jobs.SpritesJob{}, ""},
		{"sprites", &jobs.SpritesResult{VttPath: "v", SpriteSheetPath: "s"}, "event scene:sprites_complete 5 map[sprite_sheet_path:s vtt_path:v]"},
		{"animated_thumbnails", nil, "event scene:animated_thumbnails_complete 5 map[]"},
		{"fingerprint", &jobs.FingerprintResult{AudioFingerprint: []int32{1}}, "event scene:fingerprint_complete 5 map[fingerprint_type:audio]"},
		{"integrity", nil, "event scene:integrity_complete 5 map[scene_id:5]"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_%T", tt.phase, tt.data), func(t *testing.T) {
			// the only phase of the pipeline, followed by two others
			handler, log, _, _ := newPhaseTestHandler(t, nil, afterJob(tt.phase, "metadata"), afterJob("x", tt.phase), afterJob("y", tt.phase))
			handler.phaseTracker.InitPhaseState(5)
			handler.HandleResult(jobs.JobResult{JobID: "j", SceneID: 5, Phase: tt.phase, Status: jobs.JobStatusCompleted, Data: tt.data})
			want := []string{"history completed j 5 " + tt.phase}
			if tt.event != "" {
				want = append(want, tt.event)
			}
			log.expect(t, append(want, "trigger x 5", "trigger y 5", `status 5 completed ""`, "event scene:completed 5 map[]")...)
			if _, ok := handler.phaseTracker.GetPhaseState(5); ok {
				t.Fatal("the state of a completed scene must be forgotten")
			}
		})
	}
}

func TestHandleResult_InvalidFingerprintResultStops(t *testing.T) {
	for name, value := range map[string]any{"invalid": nil, "nil result": &jobs.FingerprintJob{}} {
		t.Run(name, func(t *testing.T) {
			handler, log, _, _ := newPhaseTestHandler(t, nil, afterJob("x", "fingerprint"))
			handler.HandleResult(jobs.JobResult{JobID: "j", SceneID: 5, Phase: "fingerprint", Status: jobs.JobStatusCompleted, Data: value})
			log.expect(t, "history completed j 5 fingerprint")
		})
	}
}

func TestHandleResult_FailedTriggerIsLoggedAndTheOthersRun(t *testing.T) {
	for _, phase := range []string{"thumbnail", "sprites", "animated_thumbnails", "integrity"} {
		handler, log, _, logs := newPhaseTestHandler(t, nil, afterJob("x", phase), afterJob("y", phase))
		var triggered []string
		handler.SetOnPhaseComplete(func(_ uint, next string) error {
			triggered = append(triggered, next)
			return errors.New("refused")
		})
		handler.HandleResult(jobs.JobResult{JobID: "j", SceneID: 5, Phase: phase, Status: jobs.JobStatusCompleted})
		if !reflect.DeepEqual(triggered, []string{"x", "y"}) {
			t.Fatalf("%s triggered %q (%q)", phase, triggered, log.calls)
		}
		if n := logs.FilterMessage("Failed to submit phase after " + phase).Len(); n != 2 {
			t.Fatalf("%s: %d logs", phase, n)
		}
	}
}

func TestHandleResult_PipelineCompletesWithItsLastPhase(t *testing.T) {
	pipeline := []string{"thumbnail", "sprites", "animated_thumbnails", "fingerprint"}
	for last := range pipeline {
		triggers := []data.TriggerConfigRecord{afterJob("integrity", "metadata")} // never waited for
		for _, phase := range pipeline {
			triggers = append(triggers, afterJob(phase, "metadata"))
		}
		handler, log, _, _ := newPhaseTestHandler(t, nil, triggers...)
		handler.phaseTracker.InitPhaseState(5)
		finish := func(phase string) {
			var value any
			if phase == "fingerprint" {
				value = &jobs.FingerprintResult{}
			}
			handler.HandleResult(jobs.JobResult{SceneID: 5, Phase: phase, Status: jobs.JobStatusCompleted, Data: value})
		}
		for i, phase := range pipeline {
			if i != last {
				finish(phase)
				finish(phase) // twice is harmless
			}
		}
		for _, call := range log.calls {
			if call == "event scene:completed 5 map[]" {
				t.Fatalf("completed before %s", pipeline[last])
			}
		}
		finish(pipeline[last])
		if n := len(log.calls); log.calls[n-1] != "event scene:completed 5 map[]" || log.calls[n-2] != `status 5 completed ""` {
			t.Fatalf("not completed by %s: %q", pipeline[last], log.calls)
		}
		// a phase run by hand afterwards does not complete the scene again
		log.calls = nil
		finish("thumbnail")
		log.expect(t, "history completed  5 thumbnail")
	}
}

func TestHandleResult_FailedCancelledTimedOut(t *testing.T) {
	tests := []struct {
		status jobs.JobStatus
		want   []string
	}{
		{jobs.JobStatusFailed, []string{"history failed j 5 sprites boom", "event scene:failed 5 map[error:boom phase:sprites]"}},
		{jobs.JobStatusCancelled, []string{"history cancelled j", "event scene:cancelled 5 map[phase:sprites]"}},
		{jobs.JobStatusTimedOut, []string{"history failed j 5 sprites job timed out", "event scene:timed_out 5 map[phase:sprites]"}},
		{jobs.JobStatusRunning, nil},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			handler, log, _, _ := newPhaseTestHandler(t, nil)
			handler.phaseTracker.InitPhaseState(5)
			handler.HandleResult(jobs.JobResult{JobID: "j", SceneID: 5, Phase: "sprites", Status: tt.status, Error: errors.New("boom")})
			log.expect(t, tt.want...)
			if _, ok := handler.phaseTracker.GetPhaseState(5); ok != (tt.want == nil) {
				t.Fatalf("phase state kept: %v", ok)
			}
		})
	}
}

func TestOnMetadataComplete_InvalidData(t *testing.T) {
	for name, value := range map[string]any{"invalid": nil, "nil result": &jobs.MetadataJob{}} {
		t.Run(name, func(t *testing.T) {
			handler, log, _, _ := newPhaseTestHandler(t, nil, afterJob("thumbnail", "metadata"))
			handler.HandleResult(jobs.JobResult{JobID: "j", SceneID: 5, Phase: "metadata", Status: jobs.JobStatusCompleted, Data: value})
			log.expect(t, "history completed j 5 metadata")
		})
	}
}

// completedMetadataJob runs a real metadata job on a rendered 3 second clip; skipped without
// ffmpeg.
func completedMetadataJob(t *testing.T) *jobs.MetadataJob {
	t.Helper()
	if err := ffmpeg.CheckInstallation(); err != nil {
		t.Skip("ffmpeg/ffprobe not on PATH")
	}
	clip := filepath.Join(t.TempDir(), "clip.mp4")
	out, err := exec.Command(ffmpeg.FFMpegPath(), "-f", "lavfi", "-i", "testsrc=duration=3:size=320x240:rate=25",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", clip).CombinedOutput()
	if err != nil {
		t.Fatalf("failed to render clip: %v, output: %s", err, out)
	}
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	repo.EXPECT().UpdateProcessingStatus(uint(5), "processing", "").Return(nil)
	repo.EXPECT().UpdateIsCorrupted(uint(5), false).Return(nil)
	repo.EXPECT().UpdateBasicMetadata(uint(5), 3, 320, 240, gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	job := jobs.NewMetadataJobWithID("j", 5, clip, 160, 320, repo, zap.NewNop())
	if err := job.Execute(); err != nil {
		t.Fatal(err)
	}
	return job
}

func TestOnMetadataComplete_SubmitsTheFollowingPhases(t *testing.T) {
	job := completedMetadataJob(t)
	result := jobs.JobResult{JobID: "j", SceneID: 5, Phase: "metadata", Status: jobs.JobStatusCompleted, Data: job}
	const published = "event scene:metadata_complete 5 map[duration:3 height:240 width:320]"

	newPools := func(t *testing.T) *PoolManager {
		cfg := poolTestConfig(t)
		cfg.ThumbnailWorkers, cfg.SpritesWorkers = 1, 1
		cfg.StagingDir = filepath.Join(t.TempDir(), "staging")
		pm, _ := newTestPoolManager(t, cfg, &config.DuplicationConfig{Enabled: true})
		return pm
	}
	triggers := []data.TriggerConfigRecord{afterJob("sprites", "metadata"), afterJob("fingerprint", "metadata"), afterJob("thumbnail", "metadata")}

	t.Run("nothing follows", func(t *testing.T) {
		handler, log, _, _ := newPhaseTestHandler(t, nil)
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, `status 5 completed ""`, "event scene:completed 5 map[]")
	})

	t.Run("direct submission", func(t *testing.T) {
		pm := newPools(t)
		pm.Start()
		t.Cleanup(pm.Stop)
		// a busy worker per pool keeps the submitted jobs queued
		for i, phase := range []string{"thumbnail", "sprites"} {
			busy := newPoolTestJob(phase, "busy-"+phase, uint(100+i))
			if err := submitTestJob(pm, busy); err != nil {
				t.Fatal(err)
			}
			waitStarted(t, busy)
		}
		handler, log, repo, _ := newPhaseTestHandler(t, pm, triggers...)
		repo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5, Title: "title"}, nil).AnyTimes()
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, `start thumbnail 5 "title"`, `start sprites 5 "title"`, "trigger fingerprint 5")
		if q := pm.GetQueueStatus(); q.ThumbnailQueued != 1 || q.SpritesQueued != 1 {
			t.Fatalf("queue status %+v", q)
		}
		if _, ok := handler.phaseTracker.GetPhaseState(5); !ok {
			t.Fatal("the scene is not followed")
		}
		// a second result finds the jobs already queued: skipped, nothing recorded for them
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, "trigger fingerprint 5")
	})

	t.Run("sprites through the queue", func(t *testing.T) {
		handler, log, repo, _ := newPhaseTestHandler(t, newPools(t), afterJob("sprites", "metadata"), afterJob("integrity", "metadata"))
		repo.EXPECT().GetByID(uint(5)).Return(nil, errors.New("gone")).AnyTimes()
		handler.SetPhaseRouter(remoteSpritesRouter{})
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, "trigger sprites 5", "trigger integrity 5")
	})

	t.Run("pool not running", func(t *testing.T) {
		handler, log, _, _ := newPhaseTestHandler(t, newPools(t), triggers...)
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, `status 5 failed "failed to submit thumbnail job"`)
		handler, log, _, _ = newPhaseTestHandler(t, newPools(t), afterJob("sprites", "metadata"))
		handler.HandleResult(result)
		log.expect(t, "history completed j 5 metadata", published, `status 5 failed "failed to submit sprites job"`)
	})
}
