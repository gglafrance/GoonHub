package ffmpeg

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExtractThumbnailKeepsPreviousImage(t *testing.T) {
	if err := CheckInstallation(); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	video, out := filepath.Join(dir, "v.mp4"), filepath.Join(dir, "7_thumb_sm.webp")
	if b, err := exec.Command(FFMpegPath(), "-v", "error", "-f", "lavfi", "-i", "testsrc=d=4:s=64x64:r=5", "-c:v", "mpeg4", video).CombinedOutput(); err != nil {
		t.Fatalf("make video: %v %s", err, b)
	}
	if err := ExtractThumbnailWithContext(context.Background(), video, out, "1", 32, 32, 80); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(out)
	if err != nil || len(before) == 0 {
		t.Fatalf("no image: %v", err)
	}

	// after the end: ffmpeg writes nothing, with or without an error depending on its version
	if err := ExtractThumbnailWithContext(context.Background(), video, out, "60", 32, 32, 80); err == nil {
		t.Fatal("expected an error past the end of the video")
	} else {
		t.Logf("past the end: ErrNoFrame=%v", errors.Is(err, ErrNoFrame))
	}
	if err := ResizeImageToWebp(filepath.Join(dir, "missing.png"), out, 32, 32, 80); err == nil {
		t.Fatal("expected an error for a missing image")
	}
	if after, err := os.ReadFile(out); err != nil || string(after) != string(before) {
		t.Fatalf("the previous image was replaced (%v)", err)
	}
	if err := ResizeImageToWebp(out, filepath.Join(dir, "small.webp"), 16, 16, 80); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Fatalf("temporary files left: %v", entries)
	}
}
