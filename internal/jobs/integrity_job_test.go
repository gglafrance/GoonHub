package jobs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/pkg/integrity"

	"go.uber.org/zap"
)

// memIntegrityStore keeps the saved results in memory.
type memIntegrityStore struct {
	mu   sync.Mutex
	recs map[uint]*data.SceneIntegrityCheck
	err  error
}

func (s *memIntegrityStore) Upsert(rec *data.SceneIntegrityCheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if s.recs == nil {
		s.recs = map[uint]*data.SceneIntegrityCheck{}
	}
	s.recs[rec.SceneID] = rec
	return nil
}

// fakeFileChecker returns a scripted result or error.
type fakeFileChecker struct {
	res  *integrity.Result
	err  error
	mode integrity.Mode
}

func (f *fakeFileChecker) Check(ctx context.Context, _ string, opts integrity.Options) (*integrity.Result, error) {
	f.mode = opts.Mode
	if f.err != nil {
		return nil, f.err
	}
	if err := ctx.Err(); err != nil {
		return nil, &integrity.SystemError{Err: err}
	}
	return f.res, nil
}

func TestIntegrityJobStoresResult(t *testing.T) {
	size := int64(1234)
	checker := &fakeFileChecker{res: &integrity.Result{
		Status: integrity.StatusCorrupt, Mode: integrity.ModeFull, ErrorCount: 3,
		Summary: "decoding stops at 30:00 of 1:00:00 (truncated?)", FileSize: &size, Elapsed: 1500 * time.Millisecond,
	}}
	store := &memIntegrityStore{}
	job := NewIntegrityJobWithID("job-1", 7, "/m/a.mp4", "full", integrity.Options{}, checker, store, zap.NewNop())

	if err := job.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	// A corrupt file is a result: the job completes
	if job.GetStatus() != JobStatusCompleted || job.GetPhase() != "integrity" {
		t.Fatalf("status %s phase %s", job.GetStatus(), job.GetPhase())
	}
	if checker.mode != integrity.ModeFull {
		t.Fatalf("mode passed to the checker: %s", checker.mode)
	}
	rec := store.recs[7]
	if rec == nil || rec.Status != "corrupt" || rec.Mode != "full" || rec.ErrorCount != 3 || rec.CheckDurationMs != 1500 || *rec.FileSize != 1234 {
		t.Fatalf("stored: %+v", rec)
	}
	if job.GetResult() != rec {
		t.Fatal("GetResult does not return the stored record")
	}
}

func TestIntegrityJobFailures(t *testing.T) {
	// The check could not run: the job fails, nothing is stored
	store := &memIntegrityStore{}
	job := NewIntegrityJobWithID("job-2", 8, "/m/a.mp4", "", integrity.Options{},
		&fakeFileChecker{err: &integrity.SystemError{Err: errors.New("ffprobe not found")}}, store, zap.NewNop())
	if err := job.Execute(); err == nil || job.GetStatus() != JobStatusFailed || len(store.recs) != 0 {
		t.Fatalf("system error: err=%v status=%s stored=%d", err, job.GetStatus(), len(store.recs))
	}

	// Timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	job = NewIntegrityJobWithID("job-3", 9, "/m/a.mp4", "quick", integrity.Options{}, &fakeFileChecker{res: &integrity.Result{}}, store, zap.NewNop())
	if err := job.ExecuteWithContext(ctx); err == nil || job.GetStatus() != JobStatusTimedOut {
		t.Fatalf("expired context: err=%v status=%s", err, job.GetStatus())
	}

	// Saving fails
	job = NewIntegrityJobWithID("job-4", 10, "/m/a.mp4", "quick", integrity.Options{},
		&fakeFileChecker{res: &integrity.Result{Status: integrity.StatusOK, Mode: integrity.ModeQuick}},
		&memIntegrityStore{err: errors.New("db down")}, zap.NewNop())
	if err := job.Execute(); err == nil || job.GetStatus() != JobStatusFailed {
		t.Fatalf("store error: err=%v status=%s", err, job.GetStatus())
	}

	// Cancelled before it starts
	job = NewIntegrityJobWithID("job-5", 11, "/m/a.mp4", "quick", integrity.Options{}, &fakeFileChecker{res: &integrity.Result{}}, store, zap.NewNop())
	job.Cancel()
	if err := job.Execute(); err == nil || job.GetStatus() != JobStatusCancelled {
		t.Fatalf("cancelled: err=%v status=%s", err, job.GetStatus())
	}
}

func TestIntegrityJobTimeout(t *testing.T) {
	quick := NewIntegrityJobWithID("q", 1, "/m/a.mp4", "quick", integrity.Options{}, nil, nil, zap.NewNop())
	quick.SetFullTimeout(7200, time.Second)
	if got := quick.JobTimeout(10 * time.Minute); got != 10*time.Minute {
		t.Fatalf("quick timeout = %s, want the pool timeout", got)
	}
	full := NewIntegrityJobWithID("f", 1, "/m/a.mp4", "full", integrity.Options{}, nil, nil, zap.NewNop())
	full.SetFullTimeout(7200, time.Second)
	if got := full.JobTimeout(10 * time.Minute); got != 2*time.Hour {
		t.Fatalf("full timeout = %s, want 2h for a 2 h video", got)
	}
	full.SetFullTimeout(60, time.Second)
	if got := full.JobTimeout(10 * time.Minute); got != 10*time.Minute {
		t.Fatalf("full timeout of a short video = %s, want the pool timeout", got)
	}
	// An unknown mode falls back to quick
	if m := NewIntegrityJobWithID("x", 1, "", "bogus", integrity.Options{}, nil, nil, zap.NewNop()).Mode(); m != integrity.ModeQuick {
		t.Fatalf("mode = %s", m)
	}
}

// End to end with the real ffmpeg on a clip broken on purpose (skipped without ffmpeg).
func TestIntegrityJobWithFFmpeg(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "good.mkv")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=10:duration=120",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "20", "-pix_fmt", "yuv420p", "-y", good).CombinedOutput(); err != nil {
		t.Fatalf("render: %v: %s", err, out)
	}
	raw, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.mkv")
	if err := os.WriteFile(broken, raw[:len(raw)/2], 0o644); err != nil {
		t.Fatal(err)
	}

	store := &memIntegrityStore{}
	checker := integrity.NewChecker("ffprobe", "ffmpeg")
	for id, path := range map[uint]string{1: good, 2: broken} {
		job := NewIntegrityJobWithID("job", id, path, "quick", integrity.Options{Threads: 1}, checker, store, zap.NewNop())
		if err := job.Execute(); err != nil {
			t.Fatalf("scene %d: %v", id, err)
		}
	}
	if store.recs[1].Status != "ok" || store.recs[2].Status != "corrupt" {
		t.Fatalf("good: %+v, broken: %+v", store.recs[1], store.recs[2])
	}
	if store.recs[2].Summary == "" || store.recs[2].FileSize == nil || *store.recs[2].FileSize != int64(len(raw)/2) {
		t.Fatalf("broken result: %+v", store.recs[2])
	}
}
