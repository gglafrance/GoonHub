package integrity

import (
	"strings"
	"testing"
)

func TestClassifyLine(t *testing.T) {
	tests := []struct {
		line string
		want lineKind
	}{
		{"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x5581] moov atom not found", lineFatal},
		{"/media/a.mp4: Invalid data found when processing input", lineFatal},
		{"[mov,mp4,m4a,3gp,3g2,mj2 @ 0x55d0] stream 0, offset 0x2a51b9e: partial file", lineFatal},
		{"[matroska,webm @ 0x55] EBML header parsing failed", lineFatal},
		{"[mpegts @ 0x5612] Truncating packet of size 3024 to 1601", lineFatal},
		{"[h264 @ 0x55e5] error while decoding MB 54 31, bytestream -7", lineError},
		{"[h264 @ 0x55e5] concealing 1234 DC, 1234 AC, 1234 MV errors in P frame", lineError},
		{"[h264 @ 0x55e5] Invalid NAL unit size (1234 > 567).", lineError},
		{"Error while decoding stream #0:0: Invalid data found when processing input", lineError},
		{"[aac @ 0x55f1] Input buffer exhausted before END element found", lineError},
		{"[hevc @ 0x5600] Could not find ref with POC 12", lineError},
		{"[h264 @ 0x5600] SEI type 5 size 2040 truncated at 1872", lineError},
		{"[null @ 0x55a0] Application provided invalid, non monotonically increasing dts to muxer in stream 1", lineIgnored},
		{"[swscaler @ 0x55] deprecated pixel format used, make sure you did set range correctly", lineIgnored},
		{"   ", lineIgnored},
	}
	for _, tt := range tests {
		if got := classifyLine(tt.line); got != tt.want {
			t.Errorf("classifyLine(%q) = %d, want %d", tt.line, got, tt.want)
		}
	}
}

func TestAnalyzeLines(t *testing.T) {
	stderr := strings.Join([]string{
		"[h264 @ 0x55e5] error while decoding MB 54 31, bytestream -7",
		"[h264 @ 0x55e5] concealing 1234 DC, 1234 AC, 1234 MV errors in P frame",
		"    Last message repeated 4 times",
		"[null @ 0x55a0] Application provided invalid, non monotonically increasing dts to muxer in stream 1",
		"    Last message repeated 9 times",
		"[aac @ 0x55f1] Input buffer exhausted before END element found",
	}, "\n")
	st := analyzeLines(strings.Split(stderr, "\n"), 3)
	// 3 error lines + 4 repeats of the second + 3 dropped lines; the ignored line and its
	// repeats do not count
	if st.errors != 10 {
		t.Fatalf("errors = %d, want 10", st.errors)
	}
	if len(st.kept) != 3 {
		t.Fatalf("kept = %v, want 3 lines", st.kept)
	}
	if len(st.fatal) != 0 {
		t.Fatalf("fatal = %v, want none", st.fatal)
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		name       string
		unreadable bool
		fatal      []string
		warn       []string
		errors     int
		want       Status
	}{
		{"clean", false, nil, nil, 0, StatusOK},
		{"a few errors", false, nil, nil, 3, StatusWarning},
		{"oddity only", false, nil, []string{"no duration"}, 0, StatusWarning},
		{"many errors", false, nil, nil, 50, StatusCorrupt},
		{"fatal", false, []string{"moov atom not found"}, nil, 1, StatusCorrupt},
		{"unreadable wins", true, []string{"x"}, nil, 0, StatusUnreadable},
	}
	for _, tt := range tests {
		if got := Verdict(tt.unreadable, tt.fatal, tt.warn, tt.errors, 50); got != tt.want {
			t.Errorf("%s: Verdict = %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestParseProgress(t *testing.T) {
	out := "frame=10\nout_time_us=400000\nprogress=continue\nframe=250\nout_time_us=10000000\nout_time=00:00:10.000000\nprogress=end\n"
	frames, sec := ParseProgress(strings.NewReader(out))
	if frames != 250 || sec != 10 {
		t.Fatalf("got frames=%d sec=%v, want 250 and 10", frames, sec)
	}
	// N/A values are ignored
	frames, sec = ParseProgress(strings.NewReader("frame=0\nout_time_us=N/A\n"))
	if frames != 0 || sec != 0 {
		t.Fatalf("got frames=%d sec=%v, want zeros", frames, sec)
	}
}

func TestLineCollectorBoundsLines(t *testing.T) {
	c := &lineCollector{max: 2}
	_, _ = c.Write([]byte("a\nb\r\nc\nd"))
	c.flush()
	if len(c.lines) != 2 || c.dropped != 2 {
		t.Fatalf("lines=%v dropped=%d, want 2 kept and 2 dropped", c.lines, c.dropped)
	}
}

func TestSanitizeRemovesPath(t *testing.T) {
	path := "/mnt/nas/Studio/Some Scene 1080p.mp4"
	got := sanitize(path+": Invalid data found when processing input (Some Scene 1080p.mp4)", path)
	if strings.Contains(got, "/mnt") || strings.Contains(got, "Some Scene") {
		t.Fatalf("path leaked: %q", got)
	}
}

func TestDecodeArgsReadOnly(t *testing.T) {
	args := DecodeArgs("/m/a.mp4", Window{Start: 12.5, Length: 5}, 2)
	joined := strings.Join(args, " ")
	for _, want := range []string{"-threads 2", "-ss 12.500", "-i /m/a.mp4", "-t 5.000", "-f null -"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q miss %q", joined, want)
		}
	}
	// The only output is the null muxer
	if args[len(args)-1] != "-" || args[len(args)-2] != "null" {
		t.Fatalf("output is not the null muxer: %q", joined)
	}
	if strings.Contains(joined, "-y") {
		t.Fatalf("no overwrite flag expected: %q", joined)
	}
}
