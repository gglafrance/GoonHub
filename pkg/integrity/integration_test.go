package integrity

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// These tests run the real ffprobe/ffmpeg on clips rendered with lavfi, then broken on
// purpose (copies in a temp dir). They skip when the binaries are not on PATH (the golang image
// has none; the gh-go-ffmpeg images do).

func requireBinaries(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
}

// renderClip renders a small clip; faststart puts the MP4 index (moov) at the front.
func renderClip(t *testing.T, path string, seconds int, faststart bool) {
	t.Helper()
	renderClipAs(t, path, seconds, faststart, "aac")
}

func renderClipAs(t *testing.T, path string, seconds int, faststart bool, audioCodec string) {
	t.Helper()
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=10:duration=" + itoa(seconds),
		"-f", "lavfi", "-i", "sine=frequency=440:duration=" + itoa(seconds),
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "20", "-pix_fmt", "yuv420p", "-c:a", audioCodec, "-shortest"}
	if faststart {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, "-y", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("render clip: %v: %s", err, out)
	}
}

func itoa(n int) string {
	return string([]byte{byte('0' + n/100%10), byte('0' + n/10%10), byte('0' + n%10)})
}

// truncateCopy writes the first ratio of src to dst.
func truncateCopy(t *testing.T, src, dst string, ratio float64) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data[:int(float64(len(data))*ratio)], 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRealFilesWithFFmpeg(t *testing.T) {
	requireBinaries(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.mp4")
	renderClip(t, good, 120, true)
	moovEnd := filepath.Join(dir, "moov-end.mp4")
	renderClip(t, moovEnd, 120, false)

	truncatedFront := filepath.Join(dir, "truncated-faststart.mp4")
	truncateCopy(t, good, truncatedFront, 0.5)
	truncatedNoIndex := filepath.Join(dir, "truncated-no-moov.mp4")
	truncateCopy(t, moovEnd, truncatedNoIndex, 0.6)
	mkv := filepath.Join(dir, "clip.mkv")
	renderClipAs(t, mkv, 120, false, "libopus")
	truncatedMKV := filepath.Join(dir, "truncated.mkv")
	truncateCopy(t, mkv, truncatedMKV, 0.5)
	notVideo := filepath.Join(dir, "not-a-video.mp4")
	if err := os.WriteFile(notVideo, []byte("this is not a video file at all"), 0o644); err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(good)
	if err != nil {
		t.Fatal(err)
	}

	c := NewChecker("ffprobe", "ffmpeg")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	tests := []struct {
		path string
		mode Mode
		want Status
	}{
		{good, ModeQuick, StatusOK},
		{good, ModeFull, StatusOK},
		{truncatedFront, ModeQuick, StatusCorrupt},
		{truncatedFront, ModeFull, StatusCorrupt},
		{truncatedNoIndex, ModeQuick, StatusCorrupt},
		{mkv, ModeQuick, StatusOK},
		{truncatedMKV, ModeQuick, StatusCorrupt},
		{truncatedMKV, ModeFull, StatusCorrupt},
		{notVideo, ModeQuick, StatusCorrupt},
		{filepath.Join(dir, "missing.mp4"), ModeQuick, StatusUnreadable},
	}
	for _, tt := range tests {
		res, err := c.Check(ctx, tt.path, Options{Mode: tt.mode, Threads: 1})
		if err != nil {
			t.Fatalf("%s (%s): %v", filepath.Base(tt.path), tt.mode, err)
		}
		t.Logf("%s (%s): %s in %s, %q", filepath.Base(tt.path), tt.mode, res.Status, res.Elapsed, res.Summary)
		if res.Status != tt.want {
			t.Errorf("%s (%s): status %s (%s, %d errors, excerpt %q), want %s",
				filepath.Base(tt.path), tt.mode, res.Status, res.Summary, res.ErrorCount, res.Excerpt, tt.want)
		}
		if tt.mode == ModeFull && tt.want == StatusOK && res.DecodedSeconds < 115 {
			t.Errorf("full decode of the good clip reached %.1f s, want about 120", res.DecodedSeconds)
		}
	}

	// The check never modifies the file
	after, err := os.Stat(good)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the checked file changed")
	}
}
