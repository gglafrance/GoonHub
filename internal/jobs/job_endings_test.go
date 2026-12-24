package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"goonhub/internal/mocks"
	"goonhub/pkg/ffmpeg"
	"goonhub/pkg/integrity"
	"goonhub/pkg/workerproto"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// blockingFileChecker checks until its context ends, or fails when the file does not exist.
type blockingFileChecker struct{}

func (blockingFileChecker) Check(ctx context.Context, path string, _ integrity.Options) (*integrity.Result, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, errors.New("no such file")
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

// endingTestJobs builds one job of each phase on a file; the processing statuses they write
// are added to statuses.
func endingTestJobs(t *testing.T, input string, statuses *[]string) map[string]Job {
	t.Helper()
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	repo.EXPECT().UpdateProcessingStatus(uint(7), gomock.Any(), gomock.Any()).DoAndReturn(func(_ uint, status, msg string) error {
		*statuses = append(*statuses, strings.TrimSuffix(status+": "+msg, ": "))
		return nil
	}).AnyTimes()
	repo.EXPECT().UpdateIsCorrupted(uint(7), gomock.Any()).DoAndReturn(func(_ uint, corrupted bool) error {
		*statuses = append(*statuses, fmt.Sprintf("corrupted %v", corrupted))
		return nil
	}).AnyTimes()
	root := t.TempDir()
	log := zap.NewNop()
	generator := &fakeAnimatedGenerator{plan: &AnimatedThumbnailsPlan{
		Input: input, Video: workerproto.VideoInfo{DurationSec: 12},
		Params: workerproto.AnimatedThumbnailsParams{SceneID: 7, Preview: &workerproto.ScenePreviewSpec{Output: "7_preview.mp4", Segments: 2, SegmentDuration: 1, Width: 160, CRF: 30}},
	}}
	animated := NewAnimatedThumbnailJobWithID("j", 7, "", generator, log)
	animated.SetStagingRoot(filepath.Join(root, "staging"))
	return map[string]Job{
		"metadata":            NewMetadataJobWithID("j", 7, input, 160, 320, repo, log),
		"thumbnail":           NewThumbnailJobWithID("j", 7, input, filepath.Join(root, "t"), 64, 48, 128, 96, 12, 80, 80, repo, log, nil),
		"sprites":             NewSpritesJobWithID("j", 7, input, filepath.Join(root, "s"), filepath.Join(root, "v"), 64, 48, 12, 5, 60, 4, 2, 1, repo, log),
		"animated_thumbnails": animated,
		"fingerprint":         NewFingerprintJobWithID("j", 7, input, "", "audio_only", log),
		"integrity":           NewIntegrityJobWithID("j", 7, input, "", integrity.Options{}, blockingFileChecker{}, &memIntegrityStore{}, log),
	}
}

// blockingInput is a named pipe without a writer: ffmpeg waits on it until it is killed.
func blockingInput(t *testing.T) string {
	t.Helper()
	if err := ffmpeg.CheckInstallation(); err != nil {
		t.Skip("ffmpeg/ffprobe not on PATH")
	}
	path := filepath.Join(t.TempDir(), "pipe.mp4")
	if err := exec.Command("mkfifo", path).Run(); err != nil {
		t.Skip("no named pipes here")
	}
	return path
}

type jobEnding struct {
	status   JobStatus
	err      string // returned by ExecuteWithContext
	jobErr   string // GetError, "" for none
	statuses []string
}

func checkEnding(t *testing.T, phase string, job Job, err error, statuses []string, want jobEnding) {
	t.Helper()
	got := jobEnding{status: job.GetStatus(), err: fmt.Sprint(err), statuses: statuses}
	if job.GetError() != nil {
		got.jobErr = job.GetError().Error()
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s\n got  %+v\n want %+v", phase, got, want)
	}
	if job.GetID() != "j" || job.GetSceneID() != 7 || job.GetPhase() != phase {
		t.Fatalf("%s identity: %s %d %s", phase, job.GetID(), job.GetSceneID(), job.GetPhase())
	}
}

func cancelledEndings() map[string]jobEnding {
	plain := jobEnding{status: JobStatusCancelled, err: "job cancelled"}
	return map[string]jobEnding{
		"metadata":  {status: JobStatusCancelled, err: "job cancelled", statuses: []string{"processing", "cancelled: job was cancelled"}},
		"thumbnail": plain, "sprites": plain, "animated_thumbnails": plain, "fingerprint": plain, "integrity": plain,
	}
}

func TestJobEndings_CancelledBeforeTheyRun(t *testing.T) {
	var statuses []string
	want := cancelledEndings()
	for phase, job := range endingTestJobs(t, "/nowhere/a.mp4", &statuses) {
		if job.GetStatus() != JobStatusPending {
			t.Fatalf("%s: a new job is %s", phase, job.GetStatus())
		}
		statuses = nil
		job.Cancel()
		job.Cancel() // twice is harmless
		checkEnding(t, phase, job, job.Execute(), statuses, want[phase])
	}
}

// The pool context is over before the job starts: cancelled, except the integrity check that
// tells a timeout.
func TestJobEndings_DeadlineBeforeTheyRun(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	var statuses []string
	want := cancelledEndings()
	want["integrity"] = jobEnding{status: JobStatusTimedOut, err: "integrity check (quick) timed out", jobErr: "integrity check (quick) timed out"}
	for phase, job := range endingTestJobs(t, "/nowhere/a.mp4", &statuses) {
		statuses = nil
		checkEnding(t, phase, job, job.ExecuteWithContext(ctx), statuses, want[phase])
	}
}

func TestJobEndings_Timeout(t *testing.T) {
	timedOut := func(msg string, statuses ...string) jobEnding {
		return jobEnding{status: JobStatusTimedOut, err: msg, jobErr: msg, statuses: statuses}
	}
	want := map[string]jobEnding{
		"metadata":            timedOut("integrity check timed out", "processing", "timed_out: integrity check timed out"),
		"thumbnail":           timedOut("thumbnail extraction timed out", "timed_out: thumbnail extraction timed out"),
		"sprites":             timedOut("sprite sheet generation timed out", "timed_out: sprite sheet generation timed out"),
		"animated_thumbnails": timedOut("animated thumbnail generation timed out"),
		"fingerprint":         timedOut("visual fingerprint extraction timed out"),
		"integrity":           timedOut("integrity check (quick) timed out"),
	}
	var statuses []string
	for phase, job := range endingTestJobs(t, blockingInput(t), &statuses) {
		statuses = nil
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		err := job.ExecuteWithContext(ctx)
		cancel()
		checkEnding(t, phase, job, err, statuses, want[phase])
	}
}

// The pool stops while the job runs.
func TestJobEndings_ContextCancelledWhileRunning(t *testing.T) {
	var statuses []string
	want := cancelledEndings()
	want["integrity"] = jobEnding{status: JobStatusCancelled, err: "job cancelled", jobErr: "job cancelled"}
	for phase, job := range endingTestJobs(t, blockingInput(t), &statuses) {
		statuses = nil
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(200*time.Millisecond, cancel)
		err := job.ExecuteWithContext(ctx)
		cancel()
		checkEnding(t, phase, job, err, statuses, want[phase])
	}
}

func TestJobEndings_UnreadableFile(t *testing.T) {
	if err := ffmpeg.CheckInstallation(); err != nil {
		t.Skip("ffmpeg/ffprobe not on PATH")
	}
	missing := filepath.Join(t.TempDir(), "missing.mp4")
	failures := map[string]struct {
		statuses int    // processing statuses written
		jobErr   string // start of GetError
	}{
		"metadata":    {3, "video file is corrupted"}, // processing, corrupted true, failed
		"thumbnail":   {1, "small thumbnail extraction failed: "},
		"sprites":     {1, "sprite sheet generation failed"},
		"fingerprint": {0, ""},
		"integrity":   {0, "no such file"},
	}
	var statuses []string
	for phase, job := range endingTestJobs(t, missing, &statuses) {
		statuses = nil
		err := job.Execute()
		if phase == "animated_thumbnails" {
			// a failed preview is logged: the job is best effort
			if err != nil || job.GetStatus() != JobStatusCompleted {
				t.Fatalf("%s: %v, %s", phase, err, job.GetStatus())
			}
			continue
		}
		want := failures[phase]
		if err == nil || job.GetStatus() != JobStatusFailed || job.GetError() == nil || !strings.HasPrefix(job.GetError().Error(), want.jobErr) {
			t.Fatalf("%s: err %v, status %s, job error %v", phase, err, job.GetStatus(), job.GetError())
		}
		if len(statuses) != want.statuses || (want.statuses > 0 && statuses[want.statuses-1] != "failed: "+job.GetError().Error()) {
			t.Fatalf("%s: statuses %q", phase, statuses)
		}
	}
}

type fakeMarkerThumbs struct{ scenes []uint }

func (g *fakeMarkerThumbs) GenerateMissingForScene(_ context.Context, sceneID uint) (int, error) {
	g.scenes = append(g.scenes, sceneID)
	return 1, nil
}

func TestMetadataThenThumbnailJob_Complete(t *testing.T) {
	clip := renderClip(t, 6, true)
	repo := mocks.NewMockSceneRepository(gomock.NewController(t))
	dir := t.TempDir()
	small := filepath.Join(dir, "7_thumb_sm.webp")
	gomock.InOrder(
		repo.EXPECT().UpdateProcessingStatus(uint(7), "processing", "").Return(nil),
		repo.EXPECT().UpdateIsCorrupted(uint(7), false).Return(nil),
		repo.EXPECT().UpdateBasicMetadata(uint(7), 6, 320, 240, 25.0, gomock.Any(), "h264", "aac").Return(nil),
		repo.EXPECT().UpdateThumbnail(uint(7), small, 160, 120).Return(nil),
	)
	meta := NewMetadataJobWithID("job-1", 7, clip, 160, 320, repo, zap.NewNop())
	if err := meta.Execute(); err != nil {
		t.Fatal(err)
	}
	res := meta.GetResult()
	if meta.GetStatus() != JobStatusCompleted || meta.GetScenePath() != clip || meta.GetID() != "job-1" ||
		res.TileWidth != 160 || res.TileHeight != 120 || res.TileWidthLarge != 320 || res.TileHeightLarge != 240 {
		t.Fatalf("metadata %s %+v", meta.GetStatus(), res)
	}

	markers := &fakeMarkerThumbs{}
	thumb := NewThumbnailJob(7, clip, dir, res.TileWidth, res.TileHeight, res.TileWidthLarge, res.TileHeightLarge, res.Duration, 80, 80, repo, zap.NewNop(), markers)
	if err := thumb.Execute(); err != nil {
		t.Fatal(err)
	}
	want := ThumbnailResult{ThumbnailPath: small, ThumbnailWidth: 160, ThumbnailHeight: 120,
		ThumbnailPathLarge: filepath.Join(dir, "7_thumb_lg.webp"), ThumbnailWidthLarge: 320, ThumbnailHeightLarge: 240}
	if thumb.GetStatus() != JobStatusCompleted || *thumb.GetResult() != want || len(thumb.GetID()) != 36 || !reflect.DeepEqual(markers.scenes, []uint{7}) {
		t.Fatalf("thumbnail %s %+v markers %v", thumb.GetStatus(), thumb.GetResult(), markers.scenes)
	}
	for _, path := range []string{want.ThumbnailPath, want.ThumbnailPathLarge} {
		if st, err := os.Stat(path); err != nil || st.Size() == 0 {
			t.Fatalf("%s: %v", path, err)
		}
	}
}
