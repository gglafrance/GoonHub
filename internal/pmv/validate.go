package pmv

import (
	"errors"
	"fmt"
	"math"
	"regexp"
)

// seam is the largest hole or overlap (seconds) between two cuts repaired silently: clients
// round their times.
const seam = 0.02

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// NormalizeCuts checks an edit sent by a client against the length of the music and returns it
// clean: in order, without a hole, each source range as long as its place on the timeline. An
// empty edit is accepted (a project not generated yet).
func NormalizeCuts(cuts []Cut, duration float64, maxCuts int) ([]Cut, error) {
	if maxCuts > 0 && len(cuts) > maxCuts {
		return nil, fmt.Errorf("too many cuts (%d, at most %d)", len(cuts), maxCuts)
	}
	out := make([]Cut, len(cuts))
	seen := make(map[string]bool, len(cuts))
	at := 0.0
	for i, c := range cuts {
		for _, v := range []float64{c.In, c.Out, c.Start, c.End} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return nil, fmt.Errorf("cut %d has an invalid time", i+1)
			}
		}
		if !idPattern.MatchString(c.ID) || seen[c.ID] {
			return nil, fmt.Errorf("cut %d has a missing or repeated id", i+1)
		}
		seen[c.ID] = true
		if c.SceneID == 0 {
			return nil, fmt.Errorf("cut %d has no scene", i+1)
		}
		if math.Abs(c.Start-at) > seam {
			return nil, fmt.Errorf("cut %d does not start where the previous one ends", i+1)
		}
		c.Start = at
		c.End = round3(c.End)
		if i == len(cuts)-1 {
			if math.Abs(c.End-duration) > 0.1 {
				return nil, errors.New("the cuts do not cover the whole music")
			}
			c.End = duration
		}
		if c.Length() < MinCutLength-1e-6 {
			return nil, fmt.Errorf("cut %d is too short", i+1)
		}
		if math.Abs((c.Out-c.In)-c.Length()) > 0.15 {
			return nil, fmt.Errorf("the source of cut %d is not as long as the cut", i+1)
		}
		c.In = round3(c.In)
		c.Out = round3(c.In + c.Length())
		c.Fit = oneOf(c.Fit, "", FitCrop, FitBlur, FitContain)
		if r := []rune(c.Label); len(r) > 100 {
			c.Label = string(r[:100])
		}
		out[i], at = c, c.End
	}
	return out, nil
}

// NormalizeRhythm checks a rhythm corrected by a client: beats in order within the music, and
// sections covering it.
func NormalizeRhythm(r Rhythm, duration float64) (Rhythm, error) {
	if len(r.Beats) < 2 || float64(len(r.Beats)) > duration*8+8 {
		return r, errors.New("the beat grid has too few or too many beats")
	}
	beats := make([]float64, len(r.Beats))
	for i, b := range r.Beats {
		if math.IsNaN(b) || b < 0 || b > duration {
			return r, errors.New("a beat is outside the music")
		}
		beats[i] = round3(b)
		if i > 0 && beats[i]-beats[i-1] < 0.1 {
			return r, errors.New("two beats are too close")
		}
	}
	r.Beats = beats
	r.BPM = math.Round(clamp(r.BPM, 0, 400)*100) / 100
	r.BeatsPerBar = clampInt(r.BeatsPerBar, 1, 12)
	if r.Downbeat < 0 {
		r.Downbeat = 0
	}
	r.Downbeat %= r.BeatsPerBar

	if len(r.Sections) == 0 || len(r.Sections) > maxMixSections {
		return r, errors.New("the music needs between 1 and 100 sections")
	}
	sections := make([]Section, len(r.Sections))
	seen := map[string]bool{}
	at := 0.0
	for i, s := range r.Sections {
		if !idPattern.MatchString(s.ID) || seen[s.ID] {
			return r, fmt.Errorf("section %d has a missing or repeated id", i+1)
		}
		seen[s.ID] = true
		if oneOf(s.Kind, "", "calm", "build", "drop") == "" {
			return r, fmt.Errorf("section %d has an unknown kind", i+1)
		}
		if math.Abs(s.Start-at) > seam || math.IsNaN(s.End) || s.End-at < 0.5 {
			return r, fmt.Errorf("section %d leaves a hole or is too short", i+1)
		}
		s.Start, s.End, s.Energy = at, round3(s.End), round3(clamp(s.Energy, 0, 1))
		sections[i], at = s, s.End
	}
	if math.Abs(at-duration) > 0.1 {
		return r, errors.New("the sections do not cover the whole music")
	}
	sections[len(sections)-1].End = duration
	r.Sections, r.Edited = sections, true
	return r, nil
}
