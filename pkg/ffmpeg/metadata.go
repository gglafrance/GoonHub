package ffmpeg

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type VideoMetadata struct {
	Duration float64 `json:"duration"`
	// VideoDuration is the duration of the video stream when the container gives it (0 when
	// unknown). It can be shorter than Duration, for example when the audio runs longer: no
	// frame can be extracted past it.
	VideoDuration float64 `json:"video_duration,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FrameRate     float64 `json:"frame_rate"`
	BitRate       int64   `json:"bit_rate"`
	VideoCodec    string  `json:"video_codec"`
	AudioCodec    string  `json:"audio_codec"`
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		RFrameRate   string `json:"r_frame_rate"`
		AvgFrameRate string `json:"avg_frame_rate"`
		Duration     string `json:"duration"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
		BitRate  string `json:"bit_rate"`
	} `json:"format"`
}

func GetMetadata(videoPath string) (*VideoMetadata, error) {
	return GetMetadataWithContext(context.Background(), videoPath)
}

func GetMetadataWithContext(ctx context.Context, videoPath string) (*VideoMetadata, error) {
	return GetMetadataWithBinary(ctx, FFprobePath(), videoPath)
}

// GetMetadataWithBinary probes videoPath (a local path or an http(s) URL) with the given
// ffprobe binary.
func GetMetadataWithBinary(ctx context.Context, ffprobeBin, videoPath string) (*VideoMetadata, error) {
	if ffprobeBin == "" {
		ffprobeBin = FFprobePath()
	}
	args := []string{
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		videoPath,
	}

	cmd := exec.CommandContext(ctx, ffprobeBin, args...)
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}

	var probe ffprobeOutput
	if err := json.Unmarshal(output, &probe); err != nil {
		return nil, fmt.Errorf("failed to parse ffprobe output: %w", err)
	}

	var width, height int
	var videoCodec, audioCodec string
	var frameRate, videoDuration float64
	for _, stream := range probe.Streams {
		if stream.CodecType == "video" && width == 0 {
			width = stream.Width
			height = stream.Height
			videoCodec = stream.CodecName
			frameRate = parseFrameRate(stream.RFrameRate)
			if d, err := strconv.ParseFloat(stream.Duration, 64); err == nil && d > 0 {
				videoDuration = d
			}
		}
		if stream.CodecType == "audio" && audioCodec == "" {
			audioCodec = stream.CodecName
		}
	}

	duration, err := strconv.ParseFloat(probe.Format.Duration, 64)
	if err != nil {
		return nil, fmt.Errorf("failed to parse duration: %w", err)
	}

	var bitRate int64
	if probe.Format.BitRate != "" {
		bitRate, _ = strconv.ParseInt(probe.Format.BitRate, 10, 64)
	}

	return &VideoMetadata{
		Duration:      duration,
		VideoDuration: videoDuration,
		Width:         width,
		Height:        height,
		FrameRate:     frameRate,
		BitRate:       bitRate,
		VideoCodec:    videoCodec,
		AudioCodec:    audioCodec,
	}, nil
}

func parseFrameRate(rate string) float64 {
	if rate == "" {
		return 0
	}
	parts := strings.SplitN(rate, "/", 2)
	if len(parts) != 2 {
		val, _ := strconv.ParseFloat(rate, 64)
		return val
	}
	num, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0
	}
	den, err := strconv.ParseFloat(parts[1], 64)
	if err != nil || den == 0 {
		return 0
	}
	return num / den
}
