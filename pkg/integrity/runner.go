package integrity

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// maxKeptLines bounds the error lines kept per run: a badly broken file can print millions of
// them over a full decode; the others are only counted.
const maxKeptLines = 2000

// ExecRunner runs the ffprobe and ffmpeg binaries. Both only read the input: ffmpeg writes to
// the null muxer ("-f null -"), never to a file.
type ExecRunner struct {
	FFprobe string
	FFmpeg  string
}

func (r *ExecRunner) ffprobe() string {
	if r.FFprobe == "" {
		return "ffprobe"
	}
	return r.FFprobe
}

func (r *ExecRunner) ffmpeg() string {
	if r.FFmpeg == "" {
		return "ffmpeg"
	}
	return r.FFmpeg
}

// Probe runs ffprobe on the file (JSON on stdout, errors on stderr).
func (r *ExecRunner) Probe(ctx context.Context, path string) ProbeOutput {
	cmd := exec.CommandContext(ctx, r.ffprobe(),
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		path,
	)
	var stdout bytes.Buffer
	lines := &lineCollector{max: maxKeptLines}
	cmd.Stdout = &stdout
	cmd.Stderr = lines
	err := cmd.Run()
	lines.flush()
	return ProbeOutput{Stdout: stdout.Bytes(), Lines: lines.lines, Err: err}
}

// DecodeArgs returns the ffmpeg arguments decoding a window of the file to the null muxer.
func DecodeArgs(path string, w Window, threads int) []string {
	var args []string
	if runtime.GOOS == "linux" {
		args = append(args, "-nostdin")
	}
	args = append(args, "-hide_banner", "-nostats", "-v", "error", "-progress", "pipe:1")
	if threads > 0 {
		args = append(args, "-threads", strconv.Itoa(threads))
	}
	if w.Start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(w.Start, 'f', 3, 64))
	}
	args = append(args, "-i", path)
	if w.Length > 0 {
		args = append(args, "-t", strconv.FormatFloat(w.Length, 'f', 3, 64))
	}
	args = append(args, "-map", "0:v:0", "-map", "0:a?", "-f", "null", "-")
	return args
}

// Decode decodes a window of the file and reads ffmpeg's progress (frames, output time).
func (r *ExecRunner) Decode(ctx context.Context, path string, w Window, threads int) DecodeOutput {
	cmd := exec.CommandContext(ctx, r.ffmpeg(), DecodeArgs(path, w, threads)...)
	lines := &lineCollector{max: maxKeptLines}
	progress := &progressReader{}
	cmd.Stdout = progress
	cmd.Stderr = lines
	err := cmd.Run()
	lines.flush()
	progress.flush()
	frames, out := progress.result()
	return DecodeOutput{Lines: lines.lines, Dropped: lines.dropped, Frames: frames, OutSeconds: out, Err: err}
}

// lineCollector keeps the first max lines written to it and counts the others.
type lineCollector struct {
	mu      sync.Mutex
	max     int
	partial []byte
	lines   []string
	dropped int
}

func (c *lineCollector) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	data := append(c.partial, p...)
	for {
		i := bytes.IndexAny(data, "\r\n")
		if i < 0 {
			break
		}
		c.add(string(data[:i]))
		data = data[i+1:]
	}
	// Bound a line without end
	if len(data) > 64*1024 {
		c.add(string(data))
		data = nil
	}
	c.partial = append([]byte(nil), data...)
	return len(p), nil
}

func (c *lineCollector) add(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if len(c.lines) < c.max {
		c.lines = append(c.lines, line)
		return
	}
	c.dropped++
}

func (c *lineCollector) flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.partial) > 0 {
		c.add(string(c.partial))
		c.partial = nil
	}
}

// progressReader parses "-progress" output (key=value lines) and keeps the last frame count
// and output time.
type progressReader struct {
	mu      sync.Mutex
	partial []byte
	frames  int64
	outUS   int64
}

func (p *progressReader) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data := append(p.partial, b...)
	for {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		p.parse(string(data[:i]))
		data = data[i+1:]
	}
	p.partial = append([]byte(nil), data...)
	return len(b), nil
}

func (p *progressReader) parse(line string) {
	key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return
	}
	switch key {
	case "frame":
		if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && n >= 0 {
			p.frames = n
		}
	case "out_time_us", "out_time_ms": // out_time_ms is in microseconds too (historical name)
		if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && n >= 0 {
			p.outUS = n
		}
	}
}

func (p *progressReader) flush() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.partial) > 0 {
		p.parse(string(p.partial))
		p.partial = nil
	}
}

func (p *progressReader) result() (int64, float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.frames, float64(p.outUS) / 1e6
}

// ParseProgress parses a complete "-progress" output (tests and tools).
func ParseProgress(r io.Reader) (frames int64, outSeconds float64) {
	p := &progressReader{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		p.parse(sc.Text())
	}
	return p.result()
}
