package integrity

import (
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// fakeInfo is the fs.FileInfo of a fake file.
type fakeInfo struct{ size int64 }

func (f fakeInfo) Name() string       { return "a.mp4" }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() fs.FileMode  { return 0o644 }
func (f fakeInfo) ModTime() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
func (f fakeInfo) IsDir() bool        { return false }
func (f fakeInfo) Sys() any           { return nil }

// fakeRunner answers the probe and the decodes from scripted outputs.
type fakeRunner struct {
	probe   ProbeOutput
	decode  func(w Window) DecodeOutput
	windows []Window
}

func (r *fakeRunner) Probe(context.Context, string) ProbeOutput { return r.probe }

func (r *fakeRunner) Decode(_ context.Context, _ string, w Window, _ int) DecodeOutput {
	r.windows = append(r.windows, w)
	if r.decode == nil {
		return DecodeOutput{Frames: int64(w.Length*30) + 1, OutSeconds: w.Length}
	}
	return r.decode(w)
}

const probe1h = `{"streams":[{"codec_type":"video","codec_name":"h264","duration":"3600.0","bit_rate":"4000000"},
{"codec_type":"audio","codec_name":"aac","duration":"3600.0","bit_rate":"128000"}],
"format":{"duration":"3600.0","size":"1857600000"}}`

func checker(r Runner, size int64) *Checker {
	return &Checker{Runner: r, Open: func(string) (fs.FileInfo, error) { return fakeInfo{size: size}, nil }}
}

// fullSize is the size the streams of probe1h declare
const fullSize = int64((4_000_000 + 128_000) * 3600 / 8)

func TestCheckQuickClean(t *testing.T) {
	r := &fakeRunner{probe: ProbeOutput{Stdout: []byte(probe1h)}}
	res, err := checker(r, fullSize).Check(context.Background(), "/m/a.mp4", Options{})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if res.Status != StatusOK || res.Summary != "" || res.ErrorCount != 0 {
		t.Fatalf("got %+v, want ok", res)
	}
	// start, 3 samples, end
	if len(r.windows) != 5 {
		t.Fatalf("windows = %d, want 5", len(r.windows))
	}
	last := r.windows[len(r.windows)-1]
	if !last.Tail || last.Start != 3600-30 || last.Length != 30 {
		t.Fatalf("last window = %+v, want the last 30 s", last)
	}
	if res.FileSize == nil || *res.FileSize != fullSize || res.FileModTime == nil {
		t.Fatalf("file state not recorded: %+v", res)
	}
	if res.ExpectedSeconds != 3600 {
		t.Fatalf("expected seconds = %v", res.ExpectedSeconds)
	}
}

func TestCheckClassifications(t *testing.T) {
	decodeErrors := func(n int) func(w Window) DecodeOutput {
		return func(w Window) DecodeOutput {
			lines := make([]string, n)
			for i := range lines {
				lines[i] = "[h264 @ 0x55e5] error while decoding MB 54 31, bytestream -7"
			}
			return DecodeOutput{Lines: lines, Frames: 100, OutSeconds: w.Length}
		}
	}
	tests := []struct {
		name        string
		probe       ProbeOutput
		size        int64
		decode      func(w Window) DecodeOutput
		mode        Mode
		want        Status
		summaryPart string
	}{
		{
			name:        "moov atom missing",
			probe:       ProbeOutput{Lines: []string{"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x5581] moov atom not found", "/m/a.mp4: Invalid data found when processing input"}, Err: errors.New("exit status 1")},
			size:        fullSize,
			want:        StatusCorrupt,
			summaryPart: "moov atom not found",
		},
		{
			name:        "no video stream",
			probe:       ProbeOutput{Stdout: []byte(`{"streams":[{"codec_type":"audio","codec_name":"aac"}],"format":{"duration":"60"}}`)},
			size:        fullSize,
			want:        StatusCorrupt,
			summaryPart: "no video stream",
		},
		{
			name:        "truncated: smaller than the streams declare",
			probe:       ProbeOutput{Stdout: []byte(probe1h)},
			size:        fullSize / 3,
			want:        StatusCorrupt,
			summaryPart: "truncated",
		},
		{
			name:  "truncated: nothing at the end",
			probe: ProbeOutput{Stdout: []byte(probe1h)},
			size:  fullSize,
			decode: func(w Window) DecodeOutput {
				if w.Tail {
					return DecodeOutput{Lines: []string{"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x55d0] stream 0, offset 0x2a51b9e: partial file"}}
				}
				return DecodeOutput{Frames: 150, OutSeconds: w.Length}
			},
			want:        StatusCorrupt,
			summaryPart: "partial file",
		},
		{
			name:        "a few decode errors",
			probe:       ProbeOutput{Stdout: []byte(probe1h)},
			size:        fullSize,
			decode:      decodeErrors(2),
			want:        StatusWarning,
			summaryPart: "10 decode errors",
		},
		{
			name:        "many decode errors",
			probe:       ProbeOutput{Stdout: []byte(probe1h)},
			size:        fullSize,
			decode:      decodeErrors(20),
			want:        StatusCorrupt,
			summaryPart: "100 decode errors",
		},
		{
			name:  "full decode stops early",
			probe: ProbeOutput{Stdout: []byte(probe1h)},
			size:  fullSize,
			mode:  ModeFull,
			decode: func(w Window) DecodeOutput {
				return DecodeOutput{Frames: 50000, OutSeconds: 1800}
			},
			want:        StatusCorrupt,
			summaryPart: "decoding stops at 30:00 of 1:00:00",
		},
		{
			name:        "full decode reaches the end",
			probe:       ProbeOutput{Stdout: []byte(probe1h)},
			size:        fullSize,
			mode:        ModeFull,
			decode:      func(w Window) DecodeOutput { return DecodeOutput{Frames: 108000, OutSeconds: 3599.5} },
			want:        StatusOK,
			summaryPart: "",
		},
		{
			name:        "unknown duration",
			probe:       ProbeOutput{Stdout: []byte(`{"streams":[{"codec_type":"video","codec_name":"h264"}],"format":{"duration":"N/A"}}`)},
			size:        fullSize,
			want:        StatusWarning,
			summaryPart: "does not declare a duration",
		},
		{
			name:        "video shorter than audio",
			probe:       ProbeOutput{Stdout: []byte(`{"streams":[{"codec_type":"video","codec_name":"h264","duration":"1200"},{"codec_type":"audio","codec_name":"aac","duration":"3600"}],"format":{"duration":"3600","size":"1000000000"}}`)},
			size:        1_000_000_000,
			want:        StatusWarning,
			summaryPart: "video stream ends at 20:00",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeRunner{probe: tt.probe, decode: tt.decode}
			res, err := checker(r, tt.size).Check(context.Background(), "/m/a.mp4", Options{Mode: tt.mode})
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			if res.Status != tt.want {
				t.Fatalf("status = %s (%s), want %s", res.Status, res.Summary, tt.want)
			}
			if !strings.Contains(res.Summary, tt.summaryPart) {
				t.Fatalf("summary = %q, want it to contain %q", res.Summary, tt.summaryPart)
			}
			if strings.Contains(res.Excerpt, "/m/a.mp4") {
				t.Fatalf("excerpt leaks the path: %q", res.Excerpt)
			}
		})
	}
}

func TestCheckUnreadable(t *testing.T) {
	c := &Checker{Runner: &fakeRunner{}, Open: func(string) (fs.FileInfo, error) {
		return nil, &fs.PathError{Op: "open", Path: "/m/a.mp4", Err: fs.ErrNotExist}
	}}
	res, err := c.Check(context.Background(), "/m/a.mp4", Options{})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if res.Status != StatusUnreadable || res.Summary != "the file does not exist" {
		t.Fatalf("got %+v", res)
	}
	if strings.Contains(res.Excerpt, "/m/a.mp4") || res.FileSize != nil {
		t.Fatalf("unexpected excerpt/file state: %+v", res)
	}
}

func TestCheckSystemErrors(t *testing.T) {
	// ffprobe not installed
	r := &fakeRunner{probe: ProbeOutput{Err: &exec.Error{Name: "ffprobe", Err: exec.ErrNotFound}}}
	_, err := checker(r, fullSize).Check(context.Background(), "/m/a.mp4", Options{})
	var sysErr *SystemError
	if !errors.As(err, &sysErr) {
		t.Fatalf("err = %v, want a SystemError", err)
	}
	// cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = &fakeRunner{probe: ProbeOutput{Stdout: []byte(probe1h)}}
	if _, err := checker(r, fullSize).Check(ctx, "/m/a.mp4", Options{}); !errors.As(err, &sysErr) {
		t.Fatalf("err = %v, want a SystemError on cancel", err)
	}
}

func TestPlanWindowsShortFile(t *testing.T) {
	w := planWindows(Options{}.withDefaults(), 40)
	if len(w) != 1 || w[0].Length != 0 || !w[0].Tail {
		t.Fatalf("windows = %+v, want one window over the whole file", w)
	}
}
