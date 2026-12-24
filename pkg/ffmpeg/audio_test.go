package ffmpeg

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Uploaded files, whatever their name: recognized by their content, packaged to M4A and
// decoded. Needs ffmpeg.
func TestAudioUploads(t *testing.T) {
	if CheckInstallation() != nil {
		t.Skip("ffmpeg not installed")
	}
	ctx := context.Background()
	dir := t.TempDir()
	make := func(name string, args ...string) string {
		out := filepath.Join(dir, name)
		args = append(append([]string{"-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=3"}, args...), out)
		if b, err := exec.Command(FFMpegPath(), args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, b)
		}
		return out
	}
	files := map[string]string{
		"wav":  make("a.txt", "-f", "wav"),
		"flac": make("b.mp3", "-f", "flac"),
		"m4a":  make("c.m4a", "-c:a", "aac"),
		"aac":  make("d.aac", "-c:a", "aac", "-f", "adts"),
		"mkv":  make("e.mka", "-c:a", "aac"),
	}
	for name, path := range files {
		info, err := ProbeAudio(ctx, path)
		if err != nil {
			t.Errorf("%s: probe: %v", name, err)
			continue
		}
		out := filepath.Join(dir, name+".out.m4a")
		if err := PackageAudio(ctx, path, out, info, 2); err != nil {
			t.Errorf("%s: package: %v", name, err)
			continue
		}
		stored, err := ProbeAudio(ctx, out)
		if err != nil || stored.Codec != "aac" {
			t.Errorf("%s: stored %+v, %v", name, stored, err)
		}
		samples, err := DecodeMono(ctx, out, 22050, 60)
		if err != nil || math.Abs(float64(len(samples))/22050-2) > 0.1 {
			t.Errorf("%s: %d samples decoded, %v", name, len(samples), err)
		}
	}

	refused := map[string]string{"text": "hello", "empty": "", "hls": "#EXTM3U\n#EXT-X-TARGETDURATION:3\n#EXTINF:3,\n" + files["m4a"] + "\n#EXT-X-ENDLIST\n",
		"concat": "ffconcat version 1.0\nfile a.txt\n"}
	for name, content := range refused {
		path := filepath.Join(dir, name+".mp3")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ProbeAudio(ctx, path); !errors.Is(err, ErrNotAudio) {
			t.Errorf("%s: %v", name, err)
		}
	}
	silent := make("silent.mp4", "-f", "lavfi", "-i", "color=size=64x64:duration=1", "-map", "1:v")
	if _, err := ProbeAudio(ctx, silent); !errors.Is(err, ErrNotAudio) {
		t.Errorf("video without sound: %v", err)
	}
}
