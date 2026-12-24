package ffmpeg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// ErrNoFrame is returned when ffmpeg ends without writing any image, which it does not always
// report as a failure: the video holds no frame at the asked position.
var ErrNoFrame = errors.New("no frame at this position")

// writeImage runs ffmpeg with args plus an output file next to outputPath, then renames it to
// outputPath. ffmpeg empties its output before it reads the first frame: written in place, a
// failure would replace a good image by an empty file.
func writeImage(ctx context.Context, args []string, outputPath string) error {
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return fmt.Errorf("failed to name the temporary image: %w", err)
	}
	// the extension stays last: ffmpeg picks the format from it
	tmp := filepath.Join(filepath.Dir(outputPath), "."+filepath.Base(outputPath)+".tmp-"+hex.EncodeToString(suffix)+filepath.Ext(outputPath))
	defer os.Remove(tmp) // already renamed on success

	cmd := exec.CommandContext(ctx, FFMpegPath(), append(args, "-y", tmp)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg failed: %w, output: %s", err, string(output))
	}
	info, err := os.Stat(tmp)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		return ErrNoFrame
	}
	if err != nil {
		return fmt.Errorf("failed to read the image: %w", err)
	}
	if err := os.Rename(tmp, outputPath); err != nil {
		return fmt.Errorf("failed to save the image: %w", err)
	}
	return nil
}
