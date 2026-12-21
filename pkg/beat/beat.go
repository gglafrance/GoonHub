// Package beat finds the rhythm of a piece of music: tempo, beats (following tempo changes),
// bars, loudness curve and sections (calm, build, drop). It works on mono PCM samples and has
// no dependency: ffmpeg decodes the file, this package only computes. It is deterministic.
//
// Method: a spectral flux onset curve (24 log-spaced bands), the local tempo from the
// autocorrelation of that curve along a Viterbi path, beats by dynamic programming (Ellis 2007)
// around the local period, then a regular grid fitted on each stretch of constant tempo.
package beat

import (
	"errors"
	"math"
)

// SampleRate is the rate (Hz) of the samples Analyze expects.
const SampleRate = 22050

// Version changes when the analysis changes enough to be worth running again.
const Version = 1

const (
	frameSize = 1024
	hopSize   = 256
	bandCount = 24
	// frameRate is the number of onset values per second (about 86)
	frameRate = float64(SampleRate) / hopSize
	// lowBandHz bounds the kick and bass band (bars, sections)
	lowBandHz = 150.0

	minBPM = 60.0
	maxBPM = 200.0
	// peakCount is the most points of the waveform overview
	peakCount = 3000
	// EnergyStep is the distance (seconds) between two points of the energy curve
	EnergyStep = 0.5
	// beatsPerBar: music made for editing is in 4/4 nearly always, other meters are corrected by hand
	beatsPerBar = 4
	// minDuration is the shortest music worth analysing (seconds)
	minDuration = 5.0
)

// Kinds of sections.
const (
	SectionCalm  = "calm"
	SectionBuild = "build"
	SectionDrop  = "drop"
)

// ErrTooShort is returned for less than 5 seconds of music.
var ErrTooShort = errors.New("the music is too short to be analysed")

// Section is a part of the music with a steady intensity.
type Section struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Kind  string  `json:"kind"`
	// Energy is the mean intensity of the section, 0 to 1 within the track
	Energy float64 `json:"energy"`
}

// Analysis is the rhythm of a track. Times are in seconds.
type Analysis struct {
	Version  int     `json:"version"`
	Duration float64 `json:"duration"`
	// BPM is the main tempo (0: no pulse found, Beats is then a regular 120 BPM grid)
	BPM float64 `json:"bpm"`
	// Confidence of the pulse, 0 to 1. Under about 0.3 the beats are a guess.
	Confidence float64   `json:"confidence"`
	Beats      []float64 `json:"beats"`
	// BeatsPerBar and Downbeat (index of the first beat that starts a bar)
	BeatsPerBar int `json:"beats_per_bar"`
	Downbeat    int `json:"downbeat"`
	// DownbeatReliable: the first beat of the bars stands out clearly
	DownbeatReliable bool      `json:"downbeat_reliable"`
	Sections         []Section `json:"sections"`
	// Peaks is the waveform overview (0 to 100), equally spaced over the track
	Peaks []int `json:"peaks"`
	// Energy is the loudness (0 to 100) every EnergyStep seconds
	Energy []int `json:"energy"`
}

// Analyze computes the rhythm of mono samples at SampleRate (-1 to 1).
func Analyze(samples []float32) (*Analysis, error) {
	duration := float64(len(samples)) / SampleRate
	if duration < minDuration {
		return nil, ErrTooShort
	}
	a := &Analysis{Version: Version, Duration: round3(duration), BeatsPerBar: beatsPerBar}
	a.Peaks = waveform(samples, peakCount)

	feat := extract(samples)
	a.Energy = energyCurve(feat.loud, duration)

	periods, confidence := localPeriods(feat.onset)
	a.Confidence = round3(confidence)
	if confidence < 0.05 {
		// Nothing pulses (silence, drones): a neutral grid the user can correct
		a.Beats = regularBeats(0, 0.5, duration)
	} else {
		beats := trackBeats(feat.onset, periods)
		beats = regularize(beats)
		a.Beats = coverTrack(beats, duration)
		a.BPM = mainTempo(a.Beats)
	}
	a.Downbeat, a.DownbeatReliable = findDownbeat(a.Beats, feat)
	a.Sections = findSections(a.Beats, a.Downbeat, feat, duration)
	for i, b := range a.Beats {
		a.Beats[i] = round3(b)
	}
	return a, nil
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// features are the curves the analysis works on, one value per hop.
type features struct {
	// onset strength, all bands and low band (local mean removed, scaled)
	onset, lowOnset []float64
	// loudness: RMS in dB (floor -60)
	loud []float64
	// low is the level of the low band, in dB; density the mean onset activity
	low []float64
	// bands are the log band levels (harmonic changes, bars)
	bands [][bandCount]float32
}

func extract(samples []float32) *features {
	n := len(samples)/hopSize + 1
	f := &features{
		onset: make([]float64, n), lowOnset: make([]float64, n),
		loud: make([]float64, n), low: make([]float64, n), bands: make([][bandCount]float32, n),
	}
	window := make([]float64, frameSize)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/frameSize)
	}
	edges := bandEdges()
	transform := newFFT(frameSize)
	frame := make([]float64, frameSize)
	var prev [bandCount]float64
	lowBins := int(math.Floor(float64(lowBandHz) * frameSize / SampleRate))
	for i := 0; i < n; i++ {
		// Frame centred on the hop
		from := i*hopSize - frameSize/2
		var sum float64
		for j := range frame {
			var v float64
			if k := from + j; k >= 0 && k < len(samples) {
				v = float64(samples[k])
			}
			sum += v * v
			frame[j] = v * window[j]
		}
		f.loud[i] = decibels(sum / frameSize)
		mags := transform.magnitudes(frame)
		var low float64
		for b := 1; b <= lowBins; b++ {
			low += mags[b] * mags[b]
		}
		f.low[i] = decibels(low / (frameSize * frameSize / 16))
		var flux, lowFlux float64
		for b := 0; b < bandCount; b++ {
			var e float64
			for k := edges[b]; k < edges[b+1]; k++ {
				e += mags[k]
			}
			// Compressed level: quiet and loud passages weigh about the same
			level := math.Log1p(10 * e / float64(edges[b+1]-edges[b]))
			f.bands[i][b] = float32(level)
			if d := level - prev[b]; d > 0 && i > 0 {
				flux += d
				if b < 4 {
					lowFlux += d
				}
			}
			prev[b] = level
		}
		f.onset[i], f.lowOnset[i] = flux, lowFlux
	}
	f.onset = whiten(f.onset)
	f.lowOnset = whiten(f.lowOnset)
	return f
}

func decibels(power float64) float64 {
	if power <= 1e-6 {
		return -60
	}
	return math.Max(-60, 10*math.Log10(power))
}

// bandEdges are the FFT bins bounding the bands, log-spaced from 40 Hz to 10 kHz, each at
// least one bin wide.
func bandEdges() [bandCount + 1]int {
	var edges [bandCount + 1]int
	last := 0
	for b := range edges {
		hz := 40 * math.Pow(10000.0/40, float64(b)/bandCount)
		bin := int(math.Round(hz * frameSize / SampleRate))
		if bin <= last {
			bin = last + 1
		}
		edges[b], last = bin, bin
	}
	return edges
}

// whiten removes the local mean (one second around), drops the negative part and scales to a
// unit deviation.
func whiten(x []float64) []float64 {
	mean := movingAverage(x, frames(0.5))
	out := make([]float64, len(x))
	var sum float64
	for i, v := range x {
		if d := v - mean[i]; d > 0 {
			out[i] = d
			sum += d * d
		}
	}
	if sd := math.Sqrt(sum / float64(max(1, len(x)))); sd > 1e-9 {
		for i := range out {
			out[i] /= sd
		}
	}
	return out
}

// movingAverage is the mean over [i-r, i+r].
func movingAverage(x []float64, r int) []float64 {
	out := make([]float64, len(x))
	prefix := make([]float64, len(x)+1)
	for i, v := range x {
		prefix[i+1] = prefix[i] + v
	}
	for i := range x {
		lo, hi := max(0, i-r), min(len(x), i+r+1)
		out[i] = (prefix[hi] - prefix[lo]) / float64(hi-lo)
	}
	return out
}

func waveform(samples []float32, points int) []int {
	points = min(points, len(samples))
	out := make([]int, points)
	raw := make([]float64, points)
	var top float64
	for i := range raw {
		lo, hi := i*len(samples)/points, (i+1)*len(samples)/points
		for _, v := range samples[lo:hi] {
			raw[i] = math.Max(raw[i], math.Abs(float64(v)))
		}
		top = math.Max(top, raw[i])
	}
	if top > 0 {
		for i, v := range raw {
			out[i] = int(math.Round(100 * v / top))
		}
	}
	return out
}

func energyCurve(loud []float64, duration float64) []int {
	smooth := movingAverage(loud, frames(EnergyStep/2))
	n := int(duration/EnergyStep) + 1
	values := make([]float64, n)
	for i := range values {
		values[i] = smooth[min(len(smooth)-1, int(float64(i)*EnergyStep*frameRate))]
	}
	lo, hi := percentile(values, 0.02), percentile(values, 0.98)
	out := make([]int, n)
	for i, v := range values {
		out[i] = int(math.Round(100 * scale(v, lo, math.Max(hi, lo+6))))
	}
	return out
}

// scale maps lo..hi to 0..1, clamped.
func scale(v, lo, hi float64) float64 {
	if hi <= lo {
		return 0
	}
	return math.Min(1, math.Max(0, (v-lo)/(hi-lo)))
}

// frames is a duration in seconds as a number of hops.
func frames(seconds float64) int { return int(math.Round(seconds * frameRate)) }
