package beat

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"sync"
	"testing"
)

// click adds a short decaying burst (a stick hit) at t.
func click(out []float32, t, gain, hz float64) {
	start := int(math.Round(t * SampleRate))
	for i := 0; i < SampleRate/25; i++ {
		if k := start + i; k >= 0 && k < len(out) {
			x := float64(i) / SampleRate
			out[k] += float32(gain * math.Exp(-x*90) * math.Sin(2*math.Pi*hz*x+0.7))
		}
	}
}

// clickTrack is seconds of clicks at bpm from offset, the first of each bar stronger.
func clickTrack(seconds, bpm, offset float64) []float32 {
	out := make([]float32, int(seconds*SampleRate))
	for i := 0; ; i++ {
		t := offset + float64(i)*60/bpm
		if t >= seconds {
			return out
		}
		if i%4 == 0 {
			click(out, t, 0.7, 90)
			click(out, t, 0.4, 1500)
		} else {
			click(out, t, 0.45, 1500)
		}
	}
}

func addNoise(out []float32, level float64) {
	r := rand.New(rand.NewSource(7))
	for i := range out {
		out[i] += float32(level * (2*r.Float64() - 1))
	}
}

// nearest is the distance from t to the closest beat.
func nearest(beats []float64, t float64) float64 {
	i := sort.SearchFloat64s(beats, t)
	best := math.Inf(1)
	for _, k := range []int{i - 1, i} {
		if k >= 0 && k < len(beats) {
			best = math.Min(best, math.Abs(beats[k]-t))
		}
	}
	return best
}

// checkGrid checks that every click has a beat within tolerance and that the grid has the
// density of the clicks (no double nor half tempo).
func checkGrid(t *testing.T, beats []float64, from, to, bpm, offset, tolerance float64) {
	t.Helper()
	clicks, worst := 0, 0.0
	for i := 0; ; i++ {
		at := offset + float64(i)*60/bpm
		if at >= to {
			break
		}
		if at < from {
			continue
		}
		clicks++
		worst = math.Max(worst, nearest(beats, at))
	}
	found := 0
	for _, b := range beats {
		if b >= from-0.05 && b < to-0.05 {
			found++
		}
	}
	if worst > tolerance {
		t.Errorf("bpm %.1f: worst beat is %.0f ms off, want at most %.0f", bpm, worst*1000, tolerance*1000)
	}
	if d := found - clicks; d < -2 || d > 2 {
		t.Errorf("bpm %.1f: %d beats for %d clicks", bpm, found, clicks)
	}
}

func TestAnalyzeClickTracks(t *testing.T) {
	for _, tc := range []struct{ bpm, offset float64 }{
		{72, 0}, {90, 0.31}, {100, 0.1}, {120, 0}, {128, 0.217}, {140, 0.05}, {174, 0.12},
	} {
		t.Run(fmt.Sprintf("%.0f bpm", tc.bpm), func(t *testing.T) {
			t.Parallel()
			a, err := Analyze(clickTrack(60, tc.bpm, tc.offset))
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(a.BPM-tc.bpm) > 0.5 {
				t.Errorf("bpm = %.1f, want %.1f", a.BPM, tc.bpm)
			}
			if a.Confidence < 0.4 {
				t.Errorf("confidence %.2f", a.Confidence)
			}
			checkGrid(t, a.Beats, 0, 60, tc.bpm, tc.offset, 0.012)
			// The stronger clicks are the bars
			if !a.DownbeatReliable {
				t.Error("bars not found")
			}
			first := a.Beats[a.Downbeat]
			bar := 4 * 60 / tc.bpm
			if d := math.Abs(math.Remainder(first-tc.offset, bar)); d > 0.02 {
				t.Errorf("first bar at %.3f, %.3f s off", first, d)
			}
		})
	}
}

func TestAnalyzeWithNoise(t *testing.T) {
	t.Parallel()
	samples := clickTrack(60, 126, 0.4)
	addNoise(samples, 0.08)
	a, err := Analyze(samples)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(a.BPM-126) > 0.5 {
		t.Errorf("bpm = %.1f, want 126", a.BPM)
	}
	checkGrid(t, a.Beats, 0, 60, 126, 0.4, 0.02)
}

func TestAnalyzeTempoChange(t *testing.T) {
	t.Parallel()
	first, second := clickTrack(45, 100, 0), clickTrack(45, 140, 0)
	a, err := Analyze(append(first, second...))
	if err != nil {
		t.Fatal(err)
	}
	// The window of the local tempo blurs the change: a few seconds around it are free
	checkGrid(t, a.Beats, 0, 38, 100, 0, 0.02)
	checkGrid(t, a.Beats, 52, 90, 140, 45, 0.02)
	for i := 1; i < len(a.Beats); i++ {
		if a.Beats[i] <= a.Beats[i-1] {
			t.Fatalf("beats go backwards at %d: %.3f after %.3f", i, a.Beats[i], a.Beats[i-1])
		}
	}
}

// song is a quiet pad with a light click, then a loud part with bass and kicks, then quiet.
func song() []float32 {
	const seconds, bpm = 96, 120.0
	out := make([]float32, seconds*SampleRate)
	for i := range out {
		t := float64(i) / SampleRate
		gain := 0.03
		if t >= 32 && t < 64 {
			gain = 0.2
			out[i] += float32(0.35 * math.Sin(2*math.Pi*55*t))
		}
		out[i] += float32(gain * (math.Sin(2*math.Pi*440*t) + math.Sin(2*math.Pi*554*t)) / 2)
	}
	for i := 0; i < seconds*2; i++ {
		at := float64(i) * 60 / bpm
		if at >= 32 && at < 64 {
			click(out, at, 0.6, 80)
			click(out, at, 0.5, 2000)
			click(out, at+0.25, 0.25, 5000)
		} else {
			click(out, at, 0.1, 1500)
		}
	}
	return out
}

// analyzedSong is the analysis of song, computed once: under the race detector one takes
// seconds.
var analyzedSong = sync.OnceValues(func() (*Analysis, error) { return Analyze(song()) })

func TestAnalyzeSections(t *testing.T) {
	t.Parallel()
	a, err := analyzedSong()
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Sections) != 3 {
		t.Fatalf("sections = %+v, want calm, drop, calm", a.Sections)
	}
	for i, want := range []struct {
		kind       string
		start, end float64
	}{{SectionCalm, 0, 32}, {SectionDrop, 32, 64}, {SectionCalm, 64, 96}} {
		s := a.Sections[i]
		if s.Kind != want.kind || math.Abs(s.Start-want.start) > 2.1 || math.Abs(s.End-want.end) > 2.1 {
			t.Errorf("section %d = %+v, want %+v", i, s, want)
		}
	}
	if a.Energy[80] <= a.Energy[20] {
		t.Errorf("energy: loud part %d, quiet part %d", a.Energy[80], a.Energy[20])
	}
}

func TestAnalyzeInvariants(t *testing.T) {
	t.Parallel()
	noise := make([]float32, 20*SampleRate)
	addNoise(noise, 0.5)
	analyze := func(samples []float32) func() (*Analysis, error) {
		return func() (*Analysis, error) { return Analyze(samples) }
	}
	silence := analyze(make([]float32, 20*SampleRate))
	for name, run := range map[string]func() (*Analysis, error){
		"silence": silence,
		"noise":   analyze(noise),
		"short":   analyze(clickTrack(6, 120, 0)),
		"song":    analyzedSong,
	} {
		a, err := run()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(a.Beats) < 5 || a.Beats[0] < 0 || a.Beats[len(a.Beats)-1] >= a.Duration+0.001 {
			t.Errorf("%s: beats do not cover the track: %d", name, len(a.Beats))
		}
		for i := 1; i < len(a.Beats); i++ {
			if a.Beats[i] <= a.Beats[i-1] {
				t.Fatalf("%s: beats not increasing at %d", name, i)
			}
		}
		if a.Sections[0].Start != 0 || a.Sections[len(a.Sections)-1].End != a.Duration {
			t.Errorf("%s: sections do not cover the track: %+v", name, a.Sections)
		}
		for i := 1; i < len(a.Sections); i++ {
			if a.Sections[i].Start != a.Sections[i-1].End {
				t.Errorf("%s: hole between sections %d and %d", name, i-1, i)
			}
		}
		if len(a.Peaks) == 0 || len(a.Peaks) > peakCount {
			t.Errorf("%s: %d peaks", name, len(a.Peaks))
		}
	}
	silent, _ := silence()
	if silent.BPM != 0 || silent.Confidence != 0 {
		t.Errorf("silence: bpm %.1f, confidence %.2f", silent.BPM, silent.Confidence)
	}
}

func TestAnalyzeIsDeterministic(t *testing.T) {
	t.Parallel()
	a, _ := analyzedSong()
	b, err := Analyze(song())
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("two analyses of the same music differ")
	}
}

func TestAnalyzeTooShort(t *testing.T) {
	if _, err := Analyze(make([]float32, SampleRate)); !errors.Is(err, ErrTooShort) {
		t.Fatalf("err = %v, want ErrTooShort", err)
	}
}
