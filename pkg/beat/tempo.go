package beat

import (
	"math"
	"sort"
)

const (
	// Local tempo: a window of 10 s every 2 s
	tempoWindow = 10.0
	tempoHop    = 2.0
	// tightness of the beat intervals around the local period
	tightness = 400.0
	// onsetDelay corrects the onset curve, which rises when an attack enters the frame, a
	// little before the frame is centred on it (seconds, measured on click tracks)
	onsetDelay = 0.0105
)

// tempoGrid are the periods tried (frames), 0.5 BPM apart.
func tempoGrid() []float64 {
	var out []float64
	for bpm := minBPM; bpm <= maxBPM; bpm += 0.5 {
		out = append(out, 60*frameRate/bpm)
	}
	return out
}

// localPeriods returns the beat period (frames) at each frame, and how strongly the music
// pulses (0 to 1).
func localPeriods(onset []float64) ([]float64, float64) {
	grid := tempoGrid()
	win, hop := frames(tempoWindow), frames(tempoHop)
	if win > len(onset) {
		win = len(onset)
	}
	steps := 1
	if len(onset) > win {
		steps += (len(onset) - win) / hop
	}
	scores := make([][]float64, steps)
	var confidence float64
	for s := range scores {
		var c float64
		scores[s], c = tempoScores(onset[s*hop:s*hop+win], grid)
		confidence += c / float64(steps)
	}
	path := smoothPath(scores)
	out := make([]float64, len(onset))
	for i := range out {
		s := min(steps-1, max(0, int(math.Round(float64(i-win/2)/float64(hop)))))
		out[i] = grid[path[s]]
	}
	return out, math.Min(1, confidence)
}

// tempoScores rates each period by the autocorrelation of the window at one, two and four
// beats, with a mild preference for the tempos people tap (around 120 BPM).
func tempoScores(x []float64, grid []float64) ([]float64, float64) {
	maxLag := min(len(x)-1, frames(4*60/minBPM)+2)
	// Mean removed: a constant curve has no pulse
	var mean float64
	for _, v := range x {
		mean += v / float64(len(x))
	}
	y := make([]float64, len(x))
	for i, v := range x {
		y[i] = v - mean
	}
	ac := make([]float64, maxLag+1)
	for lag := range ac {
		var sum float64
		for i := lag; i < len(y); i++ {
			sum += y[i] * y[i-lag]
		}
		ac[lag] = sum / float64(len(y)-lag)
	}
	if ac[0] <= 1e-9 {
		return make([]float64, len(grid)), 0
	}
	at := func(lag float64) float64 {
		// The best of the neighbouring lags: an onset can fall a frame off
		best := math.Inf(-1)
		for _, d := range []float64{-1, 0, 1} {
			i := int(math.Floor(lag + d))
			if i < 1 || i+1 > maxLag {
				continue
			}
			frac := lag + d - float64(i)
			best = math.Max(best, (ac[i]*(1-frac)+ac[i+1]*frac)*(1-0.05*math.Abs(d)))
		}
		if math.IsInf(best, -1) {
			return 0
		}
		return best / ac[0]
	}
	out := make([]float64, len(grid))
	var top float64
	for i, period := range grid {
		v := (at(period) + 0.7*at(2*period) + 0.5*at(4*period)) / 2.2
		// The point halfway between two beats is much weaker than the beats: guards against
		// half tempo
		v -= 0.5 * math.Max(0, at(period/2)-0.7*at(period))
		top = math.Max(top, v)
		oct := math.Log2(60 * frameRate / period / 120)
		out[i] = math.Max(0, v) * math.Exp(-0.5*oct*oct/(0.9*0.9))
	}
	return out, math.Min(1, math.Max(0, top*1.4))
}

// smoothPath picks one period per window: high scores, few jumps (Viterbi).
func smoothPath(scores [][]float64) []int {
	n, m := len(scores), len(scores[0])
	cost := make([]float64, m)
	back := make([][]int32, n)
	copy(cost, scores[0])
	const reach = 6 // 3 BPM: tempo drift between two windows
	for s := 1; s < n; s++ {
		back[s] = make([]int32, m)
		next := make([]float64, m)
		jump := 0
		for j, v := range cost {
			if v > cost[jump] {
				jump = j
			}
		}
		for j := range next {
			best, from := cost[jump]-0.45, jump // a sudden change of tempo
			for k := max(0, j-reach); k <= min(m-1, j+reach); k++ {
				if v := cost[k] - 0.02*math.Abs(float64(j-k)); v > best {
					best, from = v, k
				}
			}
			next[j], back[s][j] = best+scores[s][j], int32(from)
		}
		cost = next
	}
	path := make([]int, n)
	for j, v := range cost {
		if v > cost[path[n-1]] {
			path[n-1] = j
		}
	}
	for s := n - 1; s > 0; s-- {
		path[s-1] = int(back[s][path[s]])
	}
	return path
}

// trackBeats finds the beats (seconds): the sequence of onsets whose intervals stay close to
// the local period (Ellis 2007).
func trackBeats(onset, periods []float64) []float64 {
	n := len(onset)
	// Onsets smoothed over a few frames, so that a beat a little off is still rewarded
	local := make([]float64, n)
	for i := range local {
		for d := -2; d <= 2; d++ {
			if k := i + d; k >= 0 && k < n {
				local[i] += onset[k] * math.Exp(-0.5*float64(d*d))
			}
		}
	}
	score := make([]float64, n)
	back := make([]int, n)
	for i := range score {
		p := periods[i]
		best, from := 0.0, -1
		for k := i - int(2*p); k <= i-int(p/2); k++ {
			if k < 0 {
				continue
			}
			d := math.Log(float64(i-k) / p)
			if v := score[k] - tightness*d*d; from < 0 && v > 0 || v > best {
				best, from = v, k
			}
		}
		score[i], back[i] = local[i]+best, from
	}
	// Last beat: the best score within the last two periods
	end := n - 1
	for i := max(0, n-int(2*periods[n-1])); i < n; i++ {
		if score[i] > score[end] {
			end = i
		}
	}
	var frames []int
	for i := end; i >= 0; i = back[i] {
		frames = append(frames, i)
	}
	beats := make([]float64, len(frames))
	for i, f := range frames {
		beats[len(frames)-1-i] = refine(onset, f)/frameRate + onsetDelay
	}
	return beats
}

// refine is the sub-frame position of the onset peak at frame f.
func refine(x []float64, f int) float64 {
	if f <= 0 || f+1 >= len(x) {
		return float64(f)
	}
	for _, k := range []int{f - 1, f + 1} {
		if x[k] > x[f] && k > 0 && k+1 < len(x) {
			f = k
			break
		}
	}
	a, b, c := x[f-1], x[f], x[f+1]
	den := a - 2*b + c
	if den >= 0 {
		return float64(f)
	}
	return float64(f) + math.Max(-0.5, math.Min(0.5, 0.5*(a-c)/den))
}

// regularize replaces each stretch of steady beats by the straight line through them: music
// made on a computer has an exact tempo, only the detection wobbles. A stretch that does not
// fit a line (a live drummer) is left as detected.
func regularize(beats []float64) []float64 {
	const minRun = 16
	const tolerance = 0.03
	out := append([]float64(nil), beats...)
	for start := 0; start < len(beats); {
		end := start + minRun
		if end > len(beats) {
			break
		}
		if _, _, dev := fitLine(beats[start:end]); dev > tolerance {
			start++
			continue
		}
		// The longest run that stays on one line
		step := 8
		for end < len(beats) {
			next := min(len(beats), end+step)
			offset, period, dev := fitLine(beats[start:next])
			// The new beats must be on the line too: a slow drift bends away at the end
			off := 0
			for i := end; i < next; i++ {
				if math.Abs(beats[i]-(offset+period*float64(i-start))) > 2*tolerance {
					off++
				}
			}
			if dev > tolerance || off > (next-end)/2 {
				if step == 1 {
					break
				}
				step = 1
				continue
			}
			end = next
		}
		offset, period, _ := fitLine(beats[start:end])
		for i := start; i < end; i++ {
			out[i] = offset + period*float64(i-start)
		}
		start = end
	}
	// The junction of two stretches never goes backwards
	for i := 1; i < len(out); i++ {
		if out[i] <= out[i-1]+0.1 {
			out[i] = out[i-1] + 0.1
		}
	}
	return out
}

// fitLine fits t = offset + period*i robustly (outliers dropped once) and returns the median
// deviation.
func fitLine(t []float64) (offset, period, deviation float64) {
	keep := make([]bool, len(t))
	for i := range keep {
		keep[i] = true
	}
	for pass := 0; pass < 2; pass++ {
		var n, sx, sy, sxx, sxy float64
		for i, v := range t {
			if !keep[i] {
				continue
			}
			x := float64(i)
			n, sx, sy, sxx, sxy = n+1, sx+x, sy+v, sxx+x*x, sxy+x*v
		}
		den := n*sxx - sx*sx
		if den == 0 {
			return t[0], 0.5, math.Inf(1)
		}
		period = (n*sxy - sx*sy) / den
		offset = (sy - period*sx) / n
		devs := make([]float64, len(t))
		for i, v := range t {
			devs[i] = math.Abs(v - offset - period*float64(i))
		}
		sorted := append([]float64(nil), devs...)
		sort.Float64s(sorted)
		deviation = sorted[len(sorted)/2]
		for i, d := range devs {
			keep[i] = d <= math.Max(0.02, 3*deviation)
		}
	}
	return offset, period, deviation
}

// coverTrack extends the beats at their first and last tempo to the whole track.
func coverTrack(beats []float64, duration float64) []float64 {
	if len(beats) < 2 {
		return regularBeats(0, 0.5, duration)
	}
	first := beats[min(4, len(beats)-1)] - beats[0]
	first /= float64(min(4, len(beats)-1))
	k := max(0, len(beats)-5)
	last := (beats[len(beats)-1] - beats[k]) / float64(len(beats)-1-k)
	var head []float64
	for t := beats[0] - first; t >= -0.005; t -= first {
		head = append(head, math.Max(0, t))
	}
	out := make([]float64, 0, len(head)+len(beats)+8)
	for i := len(head) - 1; i >= 0; i-- {
		out = append(out, head[i])
	}
	for _, b := range beats {
		if b >= 0 && b < duration {
			out = append(out, b)
		}
	}
	for t := out[len(out)-1] + last; t < duration; t += last {
		out = append(out, t)
	}
	return out
}

func regularBeats(offset, period, duration float64) []float64 {
	var out []float64
	for i := 0; ; i++ {
		t := offset + period*float64(i)
		if t >= duration {
			return out
		}
		out = append(out, t)
	}
}

// mainTempo is the tempo of the median interval, a decimal kept.
func mainTempo(beats []float64) float64 {
	if len(beats) < 2 {
		return 0
	}
	gaps := make([]float64, len(beats)-1)
	for i := range gaps {
		gaps[i] = beats[i+1] - beats[i]
	}
	sort.Float64s(gaps)
	return math.Round(600/gaps[len(gaps)/2]) / 10
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	return s[int(p*float64(len(s)-1))]
}
