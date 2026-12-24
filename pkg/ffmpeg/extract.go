package ffmpeg

import (
	"context"
	"fmt"
	"strconv"
)

func ExtractThumbnail(videoPath, outputPath, seekPosition string, width, height, quality int) error {
	return ExtractThumbnailWithContext(context.Background(), videoPath, outputPath, seekPosition, width, height, quality)
}

// ExtractThumbnailWithContext writes one frame of a video as a WebP image. The output is replaced
// only by a complete image: on failure the previous one stays. ErrNoFrame means that the video
// holds no frame at this position (truncated file).
func ExtractThumbnailWithContext(ctx context.Context, videoPath, outputPath, seekPosition string, width, height, quality int) error {
	args := GetDefaultArgs()
	args = append(args, []string{
		"-ss", seekPosition,
		"-i", videoPath,
		"-vframes", "1",
		"-c:v", "libwebp",
		"-vf", fmt.Sprintf("scale=%d:%d", width, height),
		"-q:v", strconv.Itoa(quality),
	}...)

	return writeImage(ctx, args, outputPath)
}

// ResizeImageToWebp writes a resized copy of an image as WebP, replacing the output only when the
// new image is complete.
func ResizeImageToWebp(inputPath, outputPath string, width, height, quality int) error {
	args := GetDefaultArgs()
	args = append(args,
		"-i", inputPath,
		"-vf", fmt.Sprintf("scale=%d:%d", width, height),
		"-q:v", strconv.Itoa(quality),
	)

	return writeImage(context.Background(), args, outputPath)
}
