package beat

import "math"

const (
	// minSectionBeats is the shortest section (four bars)
	minSectionBeats = 16
	// steadyRange: under this spread (dB) of the bars, the music keeps one intensity
	steadyRange = 4.0
)

// findDownbeat guesses which beat starts the bars: the kick, a change of harmony. Reliable
// when one position clearly wins.
func findDownbeat(beats []float64, f *features) (int, bool) {
	if len(beats) < 4*beatsPerBar {
		return 0, false
	}
	var low, change, all [beatsPerBar]float64
	var counts [beatsPerBar]float64
	for i := range beats {
		p := i % beatsPerBar
		k := frameAt(beats[i], len(f.onset))
		low[p] += peakAround(f.lowOnset, k, 3)
		all[p] += peakAround(f.onset, k, 3)
		if i > 0 && i+1 < len(beats) {
			change[p] += bandDistance(f, beats[i-1], beats[i], beats[i+1])
		}
		counts[p]++
	}
	var scores [beatsPerBar]float64
	for _, part := range []struct {
		v *[beatsPerBar]float64
		w float64
	}{{&low, 0.4}, {&change, 0.4}, {&all, 0.2}} {
		var mean float64
		for p := range part.v {
			part.v[p] /= math.Max(1, counts[p])
			mean += part.v[p] / beatsPerBar
		}
		if mean <= 1e-9 {
			continue
		}
		for p := range part.v {
			scores[p] += part.w * part.v[p] / mean
		}
	}
	best, second := 0, -1
	for p := 1; p < beatsPerBar; p++ {
		if scores[p] > scores[best] {
			best = p
		}
	}
	for p := range scores {
		if p != best && (second < 0 || scores[p] > scores[second]) {
			second = p
		}
	}
	return best, scores[best] > 1.12*scores[second]
}

func frameAt(t float64, n int) int {
	return min(n-1, max(0, int(math.Round(t*frameRate))))
}

func peakAround(x []float64, k, r int) float64 {
	var top float64
	for i := max(0, k-r); i <= min(len(x)-1, k+r); i++ {
		top = math.Max(top, x[i])
	}
	return top
}

// bandDistance is how much the spectrum changes at the middle time.
func bandDistance(f *features, a, b, c float64) float64 {
	var sum float64
	before, after := meanBands(f, a, b), meanBands(f, b, c)
	for i := range before {
		sum += math.Abs(after[i] - before[i])
	}
	return sum
}

func meanBands(f *features, from, to float64) [bandCount]float64 {
	var out [bandCount]float64
	lo := frameAt(from, len(f.bands))
	hi := max(lo+1, frameAt(to, len(f.bands)))
	for i := lo; i < hi; i++ {
		for b, v := range f.bands[i] {
			out[b] += float64(v) / float64(hi-lo)
		}
	}
	return out
}

// findSections cuts the track where its intensity changes (loudness, low end, activity of
// each bar) and names the parts relative to the rest of the track.
func findSections(beats []float64, downbeat int, f *features, duration float64) []Section {
	bars := barTimes(beats, downbeat, duration)
	n := len(bars) - 1
	if n < 4 {
		return []Section{{Start: 0, End: round3(duration), Kind: SectionBuild, Energy: 0.5}}
	}
	loud, low, active := make([]float64, n), make([]float64, n), make([]float64, n)
	for i := 0; i < n; i++ {
		lo := frameAt(bars[i], len(f.loud))
		hi := max(lo+1, frameAt(bars[i+1], len(f.loud)))
		for k := lo; k < hi; k++ {
			loud[i] += f.loud[k] / float64(hi-lo)
			low[i] += f.low[k] / float64(hi-lo)
			active[i] += f.onset[k] / float64(hi-lo)
		}
	}
	spread := percentile(loud, 0.95) - percentile(loud, 0.1)
	lowSpread := percentile(low, 0.95) - percentile(low, 0.1)
	if spread < steadyRange && lowSpread < 2*steadyRange {
		return []Section{{Start: 0, End: round3(duration), Kind: SectionBuild, Energy: 0.5}}
	}
	energy := make([]float64, n)
	for i := range energy {
		energy[i] = 0.5*normalized(loud, loud[i], steadyRange) +
			0.35*normalized(low, low[i], 2*steadyRange) +
			0.15*normalized(active, active[i], 0.2)
	}

	cuts := splitSteady(energy, max(2, minSectionBeats/beatsPerBar))
	sections := make([]Section, 0, len(cuts))
	for i, from := range cuts {
		to := n
		if i+1 < len(cuts) {
			to = cuts[i+1]
		}
		var mean float64
		for _, e := range energy[from:to] {
			mean += e / float64(to-from)
		}
		kind := SectionBuild
		switch {
		case mean >= 0.68:
			kind = SectionDrop
		case mean <= 0.36:
			kind = SectionCalm
		}
		s := Section{Start: round3(bars[from]), End: round3(bars[to]), Kind: kind, Energy: round3(mean)}
		// Neighbours of the same kind are one section
		if k := len(sections) - 1; k >= 0 && sections[k].Kind == kind {
			prev := &sections[k]
			a, b := prev.End-prev.Start, s.End-s.Start
			prev.Energy = round3((prev.Energy*a + s.Energy*b) / (a + b))
			prev.End = s.End
			continue
		}
		sections = append(sections, s)
	}
	sections[0].Start = 0
	sections[len(sections)-1].End = round3(duration)
	return sections
}

// normalized places v between the low and high bars of the track.
func normalized(all []float64, v, minSpread float64) float64 {
	lo, hi := percentile(all, 0.05), percentile(all, 0.95)
	return scale(v, lo, math.Max(hi, lo+minSpread))
}

// barTimes are the starts of the bars, from 0 to the end of the track.
func barTimes(beats []float64, downbeat int, duration float64) []float64 {
	out := []float64{0}
	for i := downbeat; i < len(beats); i += beatsPerBar {
		if beats[i] > out[len(out)-1]+0.2 && beats[i] < duration-0.2 {
			out = append(out, beats[i])
		}
	}
	return append(out, duration)
}

// splitSteady cuts a curve into parts of steady value: least squares with a price per cut,
// solved exactly by dynamic programming. Returns the first index of each part.
func splitSteady(x []float64, minLen int) []int {
	const price = 0.12
	n := len(x)
	sum, sq := make([]float64, n+1), make([]float64, n+1)
	for i, v := range x {
		sum[i+1], sq[i+1] = sum[i]+v, sq[i]+v*v
	}
	best := make([]float64, n+1)
	from := make([]int, n+1)
	for i := 1; i <= n; i++ {
		best[i] = math.Inf(1)
		for k := 0; k < i; k++ {
			if (i-k < minLen && k > 0) || (k > 0 && k < minLen) {
				continue
			}
			s := sum[i] - sum[k]
			cost := best[k] + sq[i] - sq[k] - s*s/float64(i-k) + price
			if cost < best[i] {
				best[i], from[i] = cost, k
			}
		}
	}
	var cuts []int
	for i := n; i > 0; i = from[i] {
		cuts = append(cuts, from[i])
	}
	for i, j := 0, len(cuts)-1; i < j; i, j = i+1, j-1 {
		cuts[i], cuts[j] = cuts[j], cuts[i]
	}
	return cuts
}
