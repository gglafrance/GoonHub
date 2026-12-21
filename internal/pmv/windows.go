package pmv

import (
	"math"
	"sort"
)

// Candidate is a passage of a scene the generator may take an excerpt from.
type Candidate struct {
	SceneID  uint
	MarkerID uint
	Label    string
	// Start and End bound the passage (seconds of the scene)
	Start, End float64
	// SceneDuration is the length of the scene
	SceneDuration float64
	// Strength of the moment, 0 to 1
	Strength      float64
	Width, Height int
	// Direct: the browser plays the file without a conversion
	Direct bool
}

// Window is a passage of a scene with its strength.
type Window struct {
	Start, End float64
	Strength   float64
}

const (
	windowLength = 30.0
	// around an O: mostly what comes before it
	climaxBefore = 20.0
	climaxAfter  = 6.0
)

// SceneWindows finds up to n passages of a scene without markers: around the user's O, where
// they replayed it the most (heat: watched time per equal part of the scene), then evenly
// spread. Later passages of a scene are taken as slightly stronger.
func SceneWindows(duration float64, heat []int32, climaxes []float64, n int) []Window {
	if duration <= 0 || n <= 0 {
		return nil
	}
	if duration <= windowLength {
		s := 0.45
		if len(climaxes) > 0 {
			s = 1
		}
		return []Window{{Start: 0, End: duration, Strength: s}}
	}
	var out []Window
	add := func(w Window) {
		w.Start, w.End = math.Max(0, w.Start), math.Min(duration, w.End)
		if w.End-w.Start < 1 || len(out) >= n {
			return
		}
		for _, o := range out {
			if overlap(w.Start, w.End, o.Start, o.End) > 0.5*(w.End-w.Start) {
				return
			}
		}
		out = append(out, w)
	}
	for _, c := range climaxes {
		add(Window{Start: c - climaxBefore, End: c + climaxAfter, Strength: 1})
	}
	for _, w := range hotWindows(duration, heat) {
		add(w)
	}
	// Openings and credits are left out of long scenes
	from, to := 0.0, duration
	if duration > 120 {
		from, to = 0.05*duration, 0.97*duration
	}
	for i := 0; i < n; i++ {
		progress := (float64(i) + 0.5) / float64(n)
		mid := from + progress*(to-from)
		half := math.Min(windowLength, (to-from)/float64(n)) / 2
		add(Window{Start: mid - half, End: mid + half, Strength: 0.35 + 0.2*progress})
	}
	return out
}

// hotWindows are the parts replayed clearly more than the rest, the hottest first.
func hotWindows(duration float64, heat []int32) []Window {
	var top, sum float64
	for _, v := range heat {
		top = math.Max(top, float64(v))
		sum += float64(v)
	}
	if top <= 0 {
		return nil
	}
	mean := sum / float64(len(heat))
	size := duration / float64(len(heat))
	var out []Window
	for i := 0; i < len(heat); {
		if float64(heat[i]) < 1.4*mean {
			i++
			continue
		}
		start, best := i, i
		for ; i < len(heat) && float64(heat[i]) >= 1.4*mean; i++ {
			if heat[i] > heat[best] {
				best = i
			}
		}
		w := Window{Start: float64(start) * size, End: float64(i) * size, Strength: 0.55 + 0.4*float64(heat[best])/top}
		// A long run is narrowed around its hottest part, a narrow one widened
		if mid := (float64(best) + 0.5) * size; w.End-w.Start > 2*windowLength {
			w.Start, w.End = math.Max(w.Start, mid-windowLength), math.Min(w.End, mid+windowLength)
		} else if w.End-w.Start < 6 {
			w.Start, w.End = mid-3, mid+3
		}
		out = append(out, w)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Strength > out[j].Strength })
	return out
}

// MarkerStrength rates a marker (start to end) from what the user did with its scene: parts
// replayed, O near the marker, O on the scene.
func MarkerStrength(start, end, duration float64, heat []int32, climaxes []float64, sceneOs int) float64 {
	for _, c := range climaxes {
		if c >= start-5 && c <= end+15 {
			return 1
		}
	}
	s := 0.5
	if sceneOs > 0 {
		s += 0.1
	}
	if duration > 0 && len(heat) > 0 {
		var top, sum float64
		n := 0
		lo := clampInt(int(start/duration*float64(len(heat))), 0, len(heat)-1)
		hi := clampInt(int(end/duration*float64(len(heat))), lo, len(heat)-1)
		for i, v := range heat {
			top = math.Max(top, float64(v))
			if i >= lo && i <= hi {
				sum += float64(v)
				n++
			}
		}
		if top > 0 {
			s += 0.35 * sum / float64(n) / top
		}
	}
	return math.Min(1, s)
}

func overlap(a0, a1, b0, b1 float64) float64 {
	return math.Max(0, math.Min(a1, b1)-math.Max(a0, b0))
}
