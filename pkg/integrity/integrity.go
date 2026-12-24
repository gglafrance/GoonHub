// Package integrity checks that a video file is readable and decodable, without modifying it.
//
// The check only reads the file: ffprobe for the container, then ffmpeg decoding to the null
// muxer (`-v error ... -f null -`). Two modes: quick decodes a few short windows (start, some
// sample points, the last seconds), full decodes the whole file. See docs/INTEGRITY_CHECK.md.
package integrity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Mode is how deep a check goes.
type Mode string

const (
	ModeQuick Mode = "quick"
	ModeFull  Mode = "full"
)

// ParseMode returns the mode of a string ("" = quick) and whether it is valid.
func ParseMode(s string) (Mode, bool) {
	switch Mode(s) {
	case "", ModeQuick:
		return ModeQuick, true
	case ModeFull:
		return ModeFull, true
	}
	return "", false
}

// Status is the result of a check.
type Status string

const (
	StatusOK         Status = "ok"
	StatusWarning    Status = "warning"
	StatusCorrupt    Status = "corrupt"
	StatusUnreadable Status = "unreadable"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusOK, StatusWarning, StatusCorrupt, StatusUnreadable:
		return true
	}
	return false
}

// Options tunes a check (zero values take the defaults).
type Options struct {
	Mode Mode
	// Threads limits the decoding threads (0 = ffmpeg's choice)
	Threads int
	// QuickSamples windows between the start and the end, QuickWindow seconds each, and the
	// last QuickTail seconds (quick mode)
	QuickSamples int
	QuickWindow  float64
	QuickTail    float64
	// CorruptErrorThreshold is the number of decode errors from which the file is corrupt
	CorruptErrorThreshold int
	// ExcerptLines is the number of error lines kept in the result
	ExcerptLines int
}

const (
	defaultQuickSamples   = 3
	defaultQuickWindow    = 5.0
	defaultQuickTail      = 30.0
	defaultCorruptErrors  = 50
	defaultExcerptLines   = 20
	maxExcerptLineLength  = 240
	maxSummaryLength      = 500
	sizeShortfallRatio    = 0.85 // file size below this share of what the streams declare: truncated
	lowBitrateBitsPerSec  = 32_000
	lowBitrateMinDuration = 60.0
	videoShortRatio       = 0.8
	videoShortMinSeconds  = 10.0
	fullShortfallSeconds  = 2.0
	fullShortfallRatio    = 0.02
)

func (o Options) withDefaults() Options {
	if m, ok := ParseMode(string(o.Mode)); ok {
		o.Mode = m
	} else {
		o.Mode = ModeQuick
	}
	if o.QuickSamples < 0 {
		o.QuickSamples = 0
	} else if o.QuickSamples == 0 {
		o.QuickSamples = defaultQuickSamples
	}
	if o.QuickWindow <= 0 {
		o.QuickWindow = defaultQuickWindow
	}
	if o.QuickTail <= 0 {
		o.QuickTail = defaultQuickTail
	}
	if o.CorruptErrorThreshold <= 0 {
		o.CorruptErrorThreshold = defaultCorruptErrors
	}
	if o.ExcerptLines <= 0 {
		o.ExcerptLines = defaultExcerptLines
	}
	if o.Threads < 0 {
		o.Threads = 0
	}
	return o
}

// Result is the outcome of a check.
type Result struct {
	Status     Status
	Mode       Mode
	ErrorCount int
	// Summary says why in one short sentence ("" when ok)
	Summary string
	// Excerpt holds the first error lines, the file path replaced by "<file>"
	Excerpt string
	// DecodedSeconds is how much media was decoded (full mode: how far the decode went)
	DecodedSeconds float64
	// ExpectedSeconds is the duration the container declares (0 when unknown)
	ExpectedSeconds float64
	// FileSize and FileModTime describe the file when it was checked (nil when unreadable)
	FileSize    *int64
	FileModTime *time.Time
	Elapsed     time.Duration
}

// Window is a part of the file to decode: from Start (seconds), Length seconds (0 = to the end).
type Window struct {
	Label  string
	Start  float64
	Length float64
	// Tail is the last window: frames must be decoded there or the file is truncated
	Tail bool
}

// ProbeOutput is what ffprobe printed.
type ProbeOutput struct {
	Stdout []byte
	Lines  []string // error lines
	// Err is the exit error (nil when ffprobe succeeded)
	Err error
}

// DecodeOutput is what one ffmpeg decode run printed.
type DecodeOutput struct {
	Lines   []string // error lines kept
	Dropped int      // error lines not kept (too many)
	// Frames is the number of video frames decoded, OutSeconds how far the output went
	Frames     int64
	OutSeconds float64
	// Err is the exit error (nil when ffmpeg succeeded)
	Err error
}

// Runner runs ffprobe and ffmpeg (ExecRunner; a fake in tests).
type Runner interface {
	Probe(ctx context.Context, path string) ProbeOutput
	Decode(ctx context.Context, path string, w Window, threads int) DecodeOutput
}

// SystemError is a failure of the check itself (ffmpeg missing, cancelled, timed out), not a
// finding about the file.
type SystemError struct{ Err error }

func (e *SystemError) Error() string { return "integrity check failed: " + e.Err.Error() }
func (e *SystemError) Unwrap() error { return e.Err }

// Checker runs checks.
type Checker struct {
	Runner Runner
	// Open tells whether the file can be opened for reading and returns its info
	// (openForRead by default; replaced in tests)
	Open func(path string) (fs.FileInfo, error)
	Now  func() time.Time
}

// NewChecker returns a checker running the ffprobe and ffmpeg binaries.
func NewChecker(ffprobeBin, ffmpegBin string) *Checker {
	return &Checker{Runner: &ExecRunner{FFprobe: ffprobeBin, FFmpeg: ffmpegBin}}
}

// openForRead opens the file read-only (never writes), closes it and returns its info.
func openForRead(path string) (fs.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("is a directory")
	}
	return info, nil
}

// probeInfo is the part of the ffprobe output the check uses.
type probeInfo struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Duration  string `json:"duration"`
		BitRate   string `json:"bit_rate"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
		Size     string `json:"size"`
	} `json:"format"`
}

func parseFloat(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

// findings accumulates what a check found.
type findings struct {
	fatal  []string
	warn   []string
	errors int
	lines  []string
}

func (f *findings) addRun(label string, lines []string, dropped int) {
	st := analyzeLines(lines, dropped)
	f.errors += st.errors
	for _, l := range st.kept {
		if label != "" {
			l = "[" + label + "] " + l
		}
		f.lines = append(f.lines, l)
	}
	if len(st.fatal) > 0 {
		f.fatal = append(f.fatal, st.fatal[0])
	}
}

// Check checks one file. The returned error is a *SystemError (the check could not run: the
// result is meaningless); a broken file is a Result, never an error.
func (c *Checker) Check(ctx context.Context, path string, opts Options) (*Result, error) {
	opts = opts.withDefaults()
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	start := now()
	res := &Result{Mode: opts.Mode}
	finish := func(f *findings) (*Result, error) {
		if err := ctx.Err(); err != nil {
			return nil, &SystemError{Err: err}
		}
		res.ErrorCount = f.errors
		res.Status = Verdict(false, f.fatal, f.warn, f.errors, opts.CorruptErrorThreshold)
		res.Summary = sanitize(summarize(res.Status, f, opts.CorruptErrorThreshold), path)
		res.Excerpt = excerpt(f.lines, path, opts.ExcerptLines)
		res.Elapsed = now().Sub(start)
		return res, nil
	}

	open := c.Open
	if open == nil {
		open = openForRead
	}
	info, err := open(path)
	if err != nil {
		res.Status = StatusUnreadable
		res.Summary = truncate(unreadableReason(err), maxSummaryLength)
		res.Excerpt = sanitize(truncate(err.Error(), maxExcerptLineLength), path)
		res.Elapsed = now().Sub(start)
		return res, nil
	}
	size := info.Size()
	mod := info.ModTime().UTC().Truncate(time.Microsecond)
	res.FileSize, res.FileModTime = &size, &mod

	f := &findings{}
	probe := c.Runner.Probe(ctx, path)
	if ctx.Err() != nil {
		return nil, &SystemError{Err: ctx.Err()}
	}
	if isExecNotFound(probe.Err) {
		return nil, &SystemError{Err: probe.Err}
	}
	f.addRun("probe", probe.Lines, 0)
	if probe.Err != nil {
		if len(f.fatal) == 0 {
			f.fatal = append(f.fatal, "the container cannot be read (ffprobe failed)")
		}
		return finish(f)
	}
	var pi probeInfo
	if err := json.Unmarshal(probe.Stdout, &pi); err != nil {
		f.fatal = append(f.fatal, "the container cannot be read (unreadable probe output)")
		return finish(f)
	}

	hasVideo := false
	var videoDuration, declaredBitRate float64
	for _, s := range pi.Streams {
		if s.CodecType == "video" && !hasVideo && s.CodecName != "mjpeg" && s.CodecName != "png" {
			hasVideo = true
			videoDuration = parseFloat(s.Duration)
		}
		if s.CodecType == "video" || s.CodecType == "audio" {
			declaredBitRate += parseFloat(s.BitRate)
		}
	}
	if !hasVideo {
		f.fatal = append(f.fatal, "no video stream")
		return finish(f)
	}
	duration := parseFloat(pi.Format.Duration)
	res.ExpectedSeconds = duration
	if duration <= 0 {
		f.warn = append(f.warn, "the container does not declare a duration")
	}

	// Size plausibility: what the streams declare (MP4 index) against the bytes on disk
	if duration > 10 && declaredBitRate > 0 {
		expected := declaredBitRate * duration / 8
		if float64(size) < expected*sizeShortfallRatio {
			f.fatal = append(f.fatal, fmt.Sprintf("the file holds %s of the %s its streams declare (truncated?)",
				humanBytes(float64(size)), humanBytes(expected)))
		}
	}
	if duration > lowBitrateMinDuration && float64(size)*8/duration < lowBitrateBitsPerSec {
		f.warn = append(f.warn, fmt.Sprintf("implausibly low bitrate (%.0f kbit/s)", float64(size)*8/duration/1000))
	}
	if duration > 0 && videoDuration > 0 && videoDuration < duration*videoShortRatio && duration-videoDuration > videoShortMinSeconds {
		f.warn = append(f.warn, fmt.Sprintf("the video stream ends at %s, the file at %s", clock(videoDuration), clock(duration)))
	}

	// The windows are placed on the video duration when known (audio may run longer)
	span := duration
	if videoDuration > 0 && (span <= 0 || videoDuration < span) {
		span = videoDuration
	}

	for _, w := range planWindows(opts, span) {
		out := c.Runner.Decode(ctx, path, w, opts.Threads)
		if ctx.Err() != nil {
			return nil, &SystemError{Err: ctx.Err()}
		}
		if isExecNotFound(out.Err) {
			return nil, &SystemError{Err: out.Err}
		}
		label := w.Label
		if opts.Mode == ModeFull {
			label = ""
		}
		f.addRun(label, out.Lines, out.Dropped)
		res.DecodedSeconds += out.OutSeconds
		judgeWindow(f, w, out, span, duration, opts.Mode)
	}
	return finish(f)
}

// planWindows places the decode windows over a file of span seconds.
func planWindows(opts Options, span float64) []Window {
	if opts.Mode == ModeFull {
		return []Window{{Label: "full", Start: 0, Length: 0, Tail: true}}
	}
	if span <= 0 {
		// Unknown duration: the start only (the end cannot be located)
		return []Window{{Label: "start", Start: 0, Length: opts.QuickTail}}
	}
	covered := opts.QuickWindow*float64(opts.QuickSamples+1) + opts.QuickTail
	if span <= covered*1.5 {
		// Short file: decoding all of it costs about the same
		return []Window{{Label: "all", Start: 0, Length: 0, Tail: true}}
	}
	windows := []Window{{Label: "start", Start: 0, Length: opts.QuickWindow}}
	for i := 1; i <= opts.QuickSamples; i++ {
		at := span * float64(i) / float64(opts.QuickSamples+1)
		windows = append(windows, Window{Label: "at " + clock(at), Start: at, Length: opts.QuickWindow})
	}
	windows = append(windows, Window{Label: "end", Start: span - opts.QuickTail, Length: opts.QuickTail, Tail: true})
	return windows
}

// judgeWindow adds the findings of one decoded window.
func judgeWindow(f *findings, w Window, out DecodeOutput, span, duration float64, mode Mode) {
	if out.Err != nil && len(out.Lines) == 0 && out.Dropped == 0 {
		f.fatal = append(f.fatal, fmt.Sprintf("ffmpeg failed while decoding (%s)", w.Label))
		return
	}
	if out.Frames == 0 {
		if w.Tail && w.Start > 0 {
			f.fatal = append(f.fatal, fmt.Sprintf("no frame could be decoded in the last %.0f s (truncated?)", w.Length))
		} else {
			f.fatal = append(f.fatal, fmt.Sprintf("no frame could be decoded (%s)", w.Label))
		}
		return
	}
	if out.Err != nil && len(f.fatal) == 0 {
		f.fatal = append(f.fatal, fmt.Sprintf("ffmpeg stopped with an error while decoding (%s)", w.Label))
		return
	}
	switch {
	case mode == ModeFull || (w.Tail && w.Start == 0):
		// The whole file was decoded: it must reach (about) its declared end
		end := span
		if duration > end {
			end = duration
		}
		if end > 0 {
			missing := end - out.OutSeconds
			if missing > math.Max(fullShortfallSeconds, end*fullShortfallRatio) && out.OutSeconds < span-fullShortfallSeconds {
				f.fatal = append(f.fatal, fmt.Sprintf("decoding stops at %s of %s (truncated?)", clock(out.OutSeconds), clock(end)))
			}
		}
	case w.Tail:
		if out.OutSeconds < w.Length/2 {
			f.fatal = append(f.fatal, fmt.Sprintf("decoding stops %s before the declared end (truncated?)", clock(span-(w.Start+out.OutSeconds))))
		}
	}
}

// isExecNotFound reports whether the binary could not be started (not installed).
func isExecNotFound(err error) bool {
	var execErr *exec.Error
	return errors.As(err, &execErr)
}

func unreadableReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "the file does not exist"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case strings.Contains(err.Error(), "is a directory"):
		return "the path is a directory"
	default:
		return "the file cannot be opened"
	}
}

func summarize(status Status, f *findings, threshold int) string {
	var s string
	switch status {
	case StatusOK:
		return ""
	case StatusCorrupt:
		if len(f.fatal) > 0 {
			s = contextPrefixRe.ReplaceAllString(f.fatal[0], "$1: ")
		} else {
			s = fmt.Sprintf("%d decode errors (threshold %d)", f.errors, threshold)
		}
	case StatusWarning:
		parts := append([]string(nil), f.warn...)
		if f.errors > 0 {
			parts = append(parts, plural(f.errors, "decode error"))
		}
		s = strings.Join(parts, "; ")
	}
	return truncate(s, maxSummaryLength)
}

// contextPrefixRe matches the "[mov,mp4 @ 0x55d0] " prefix ffmpeg puts on its log lines.
var contextPrefixRe = regexp.MustCompile(`\[([^\]@]+?) @ 0x[0-9a-fA-F]+\] `)

// excerpt keeps the first lines (consecutive repeats folded), the path replaced.
func excerpt(lines []string, path string, max int) string {
	var out []string
	prev := ""
	for _, l := range lines {
		if l == prev {
			continue
		}
		prev = l
		out = append(out, truncate(sanitize(l, path), maxExcerptLineLength))
		if len(out) >= max {
			break
		}
	}
	return strings.Join(out, "\n")
}

// sanitize replaces the file path (and its name) by "<file>": the excerpt must not leak paths.
func sanitize(s, path string) string {
	if path == "" {
		return s
	}
	s = strings.ReplaceAll(s, path, "<file>")
	if base := filepath.Base(path); base != "." && base != "/" && len(base) > 3 {
		s = strings.ReplaceAll(s, base, "<file>")
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !isRuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// clock formats seconds as H:MM:SS or M:SS.
func clock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	t := int(math.Round(sec))
	h, m, s := t/3600, (t%3600)/60, t%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func humanBytes(b float64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%.0f B", b)
	}
	div, exp := float64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", b/div, "KMGTPE"[exp])
}
