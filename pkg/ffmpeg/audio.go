package ffmpeg

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// Audio helpers for files uploaded by users (docs/PMV.md). The real type of the file is what
// ffmpeg recognizes, whatever its name, and only among plain media containers: playlists
// (HLS, concat...) could make ffmpeg open other files or addresses.

// audioFormats are the ffmpeg demuxers accepted.
const audioFormats = "mp3,flac,wav,ogg,mov,mp4,m4a,aac,matroska,webm,aiff,asf,caf,w64,wv,ape,tta"

// ErrNotAudio is returned for a file ffmpeg does not recognize as one of the accepted formats
// or that has no sound.
var ErrNotAudio = errors.New("not an audio file")

// AudioInfo describes the sound of a file.
type AudioInfo struct {
	Codec string
	// Format is the ffmpeg name of the container
	Format string
	// Duration in seconds, 0 when the container does not tell
	Duration float64
}

func safeAudioInput(path string) []string {
	return []string{"-protocol_whitelist", "file", "-format_whitelist", audioFormats, "-i", path}
}

// ProbeAudio reads the first sound stream of an uploaded file.
func ProbeAudio(ctx context.Context, path string) (*AudioInfo, error) {
	args := append([]string{"-v", "error", "-show_entries", "format=format_name,duration:stream=codec_type,codec_name", "-of", "json"}, safeAudioInput(path)...)
	out, err := exec.CommandContext(ctx, FFprobePath(), args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if ctx.Err() == nil && errors.As(err, &exit) {
			return nil, ErrNotAudio
		}
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}
	var probe struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
		} `json:"streams"`
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &probe); err != nil {
		return nil, fmt.Errorf("failed to parse ffprobe output: %w", err)
	}
	info := &AudioInfo{Format: probe.Format.FormatName}
	for _, s := range probe.Streams {
		if s.CodecType == "audio" {
			info.Codec = s.CodecName
			break
		}
	}
	if info.Codec == "" {
		return nil, ErrNotAudio
	}
	if d, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil && d > 0 {
		info.Duration = d
	}
	return info, nil
}

// PackageAudio writes the sound of an uploaded file, up to maxSeconds, to an M4A (AAC) every
// browser plays and seeks in, without its pictures and tags. AAC already in an MP4 container
// is copied, the rest encoded.
func PackageAudio(ctx context.Context, in, out string, info *AudioInfo, maxSeconds float64) error {
	args := append(append(GetDefaultArgs(), "-v", "error", "-y"), safeAudioInput(in)...)
	args = append(args, "-map", "0:a:0", "-vn", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		"-t", strconv.FormatFloat(maxSeconds, 'f', 3, 64))
	if info.Codec == "aac" && strings.Contains(info.Format, "mp4") {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "256k", "-ac", "2", "-ar", "44100")
	}
	args = append(args, "-movflags", "+faststart", "-f", "mp4", out)
	if output, err := exec.CommandContext(ctx, FFMpegPath(), args...).CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg failed: %w: %s", err, lastLine(output))
	}
	return nil
}

func lastLine(output []byte) string {
	s := strings.TrimSpace(string(output))
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// DecodeMono decodes the sound of a file to mono samples (-1 to 1) at rate Hz, up to
// maxSeconds.
func DecodeMono(ctx context.Context, path string, rate int, maxSeconds float64) ([]float32, error) {
	args := append(append(GetDefaultArgs(), "-v", "error"), safeAudioInput(path)...)
	args = append(args, "-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(rate), "-t", strconv.FormatFloat(maxSeconds, 'f', 3, 64),
		"-f", "f32le", "pipe:1")
	cmd := exec.CommandContext(ctx, FFMpegPath(), args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg failed to start: %w", err)
	}
	samples, readErr := readFloats(bufio.NewReaderSize(pipe, 1<<16))
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("ffmpeg failed: %w: %s", err, lastLine([]byte(stderr.String())))
	}
	return samples, readErr
}

func readFloats(r io.Reader) ([]float32, error) {
	var out []float32
	buf := make([]byte, 1<<16)
	for {
		n, err := io.ReadFull(r, buf)
		for i := 0; i+4 <= n; i += 4 {
			out = append(out, math.Float32frombits(binary.LittleEndian.Uint32(buf[i:])))
		}
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return out, nil
		case err != nil:
			return nil, err
		}
	}
}
