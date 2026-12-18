package core

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"goonhub/pkg/ffmpeg"
)

// previewMediaTool resizes images and extracts video frames for the previews (ffmpeg in
// production, a fake in the tests). Outputs are WebP files.
type previewMediaTool interface {
	// ResizeImage writes a WebP of the image fitting in maxDim x maxDim (never upscaled; the
	// first frame of an animation).
	ResizeImage(ctx context.Context, in, out string, maxDim, quality int) error
	// Duration probes the duration of a (possibly partial) video, in seconds.
	Duration(ctx context.Context, in string) (float64, error)
	// ExtractFrame writes one frame of a (possibly partial) video at a time, maxWidth wide.
	ExtractFrame(ctx context.Context, in, out string, at float64, maxWidth, quality int) error
}

// ffmpegPreviewTool is the ffmpeg implementation.
type ffmpegPreviewTool struct{}

func runPreviewCommand(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		return nil, fmt.Errorf("%s failed: %w: %s", bin, err, msg)
	}
	return out, nil
}

func (ffmpegPreviewTool) ResizeImage(ctx context.Context, in, out string, maxDim, quality int) error {
	d := strconv.Itoa(maxDim)
	args := append(ffmpeg.GetDefaultArgs(), "-v", "error", "-i", in, "-frames:v", "1",
		"-vf", "scale=w='min(iw,"+d+")':h='min(ih,"+d+")':force_original_aspect_ratio=decrease",
		"-c:v", "libwebp", "-quality", strconv.Itoa(quality), "-f", "webp", "-y", out)
	_, err := runPreviewCommand(ctx, ffmpeg.FFMpegPath(), args...)
	return err
}

func (ffmpegPreviewTool) Duration(ctx context.Context, in string) (float64, error) {
	out, err := runPreviewCommand(ctx, ffmpeg.FFprobePath(), "-v", "error", "-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", in)
	if err != nil {
		return 0, err
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("no duration: %w", err)
	}
	return d, nil
}

func (ffmpegPreviewTool) ExtractFrame(ctx context.Context, in, out string, at float64, maxWidth, quality int) error {
	w := strconv.Itoa(maxWidth)
	args := append(ffmpeg.GetDefaultArgs(), "-v", "error", "-ss", strconv.FormatFloat(at, 'f', 3, 64), "-i", in,
		"-frames:v", "1", "-vf", "scale=w='min(iw,"+w+")':h=-2", "-c:v", "libwebp", "-quality", strconv.Itoa(quality),
		"-f", "webp", "-y", out)
	_, err := runPreviewCommand(ctx, ffmpeg.FFMpegPath(), args...)
	return err
}

// peekNeedsTail reports whether a peek must also download the end of a video: the MP4 family
// (mp4, m4v, mov, 3gp, f4v) may keep its index (moov box) at the end of the file, without
// which nothing can be decoded. Other containers are read from their beginning.
func peekNeedsTail(name string) bool {
	switch previewFileExt(name) {
	case "mp4", "m4v", "mov", "3gp", "f4v":
		return true
	}
	return false
}
