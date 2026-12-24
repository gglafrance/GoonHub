package ffmpeg

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestIsQuarterTurn(t *testing.T) {
	cases := map[float64]bool{
		0: false, 90: true, -90: true, 180: false, -180: false,
		270: true, -270: true, 360: false, 450: true, 89.6: true, 45: false,
	}
	for rotation, want := range cases {
		if got := isQuarterTurn(rotation); got != want {
			t.Errorf("isQuarterTurn(%v) = %v, want %v", rotation, got, want)
		}
	}
}

func TestStreamRotation(t *testing.T) {
	matrix := []probeSideData{{SideDataType: "Display Matrix", Rotation: -90}}
	if got := streamRotation("", matrix); got != -90 {
		t.Errorf("display matrix: got %v, want -90", got)
	}
	// The display matrix wins over the legacy tag.
	if got := streamRotation("180", matrix); got != -90 {
		t.Errorf("matrix and tag: got %v, want -90", got)
	}
	if got := streamRotation("90", nil); got != 90 {
		t.Errorf("legacy tag: got %v, want 90", got)
	}
	other := []probeSideData{{SideDataType: "Stereo 3D"}}
	if got := streamRotation("", other); got != 0 {
		t.Errorf("no rotation: got %v, want 0", got)
	}
	if got := streamRotation("bogus", nil); got != 0 {
		t.Errorf("bad tag: got %v, want 0", got)
	}
}

// A video stored sideways with a display rotation reports the displayed frame size.
func TestGetMetadataRotatedVideo(t *testing.T) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not installed")
	}
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.mp4")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(ffmpegBin, args...).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
		}
	}
	run("-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=64x36:rate=10", "-t", "1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", plain)

	for _, tc := range []struct {
		rotation string
		w, h     int
	}{
		{"0", 64, 36},
		{"90", 36, 64},
		{"-90", 36, 64},
		{"180", 64, 36},
	} {
		out := filepath.Join(dir, "rot"+tc.rotation+".mp4")
		run("-v", "error", "-y", "-display_rotation", tc.rotation, "-i", plain, "-c", "copy", out)
		md, err := GetMetadataWithBinary(context.Background(), ffprobeBin, out)
		if err != nil {
			t.Fatalf("rotation %s: %v", tc.rotation, err)
		}
		if md.Width != tc.w || md.Height != tc.h {
			t.Errorf("rotation %s: got %dx%d, want %dx%d", tc.rotation, md.Width, md.Height, tc.w, tc.h)
		}
	}
}
