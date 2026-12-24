package matching

import (
	"math/bits"
	"sort"
)

// Segment analysis: every passage two scenes share, however short, unlike FindAudioMatches and
// FindVisualMatches which keep the single best alignment of a pair (duplicate detection).
//
// It works in two steps:
//  1. the index gives the positions where a hash of the query also occurs in other scenes; the
//     positions on a same diagonal (same offset difference) within a short distance make a
//     Candidate. A few exact hashes are enough, false candidates are expected;
//  2. each candidate is verified by comparing both stored fingerprints bit by bit along the
//     diagonal (VerifyAudio, VerifyVisual), which also gives the exact limits of the passage.
//     Stale index rows (a scene fingerprinted again) can't pass this step.

const (
	// AudioStepSeconds is the time between two chromaprint items: 4096/3 samples at 11025 Hz.
	AudioStepSeconds = 4096.0 / 3.0 / 11025.0
	// VisualStepSeconds is the time between two dHash frames (fps=1/2, see pkg/dhash).
	VisualStepSeconds = 2.0

	// A chromaprint item covers about 2.6 s of audio from its position, so the first item that
	// matches well starts a little before the passage and the last one ends before its end.
	// Measured with fpcalc 1.6 on excerpts of generated audio, error at most 0.6 s.
	audioLeadSeconds = 0.8
	audioTailSeconds = 1.9
)

// Alignment types.
const (
	SegmentAudio  = "audio"
	SegmentVisual = "visual"
	SegmentBoth   = "both"
)

// Candidate is a possible shared passage: the query positions Start to End seem to match the
// other scene at the same positions + Delta.
type Candidate struct {
	Delta int
	Start int
	End   int
	Votes int
}

// Segment is a verified shared passage, in seconds.
type Segment struct {
	ThisStart  float64
	ThisEnd    float64
	OtherStart float64
	OtherEnd   float64
	Type       string
	// Confidence is 1 for identical fingerprints and 0 for unrelated ones
	Confidence float64
}

// Length is the duration of the passage in the query scene, in seconds.
func (s Segment) Length() float64 { return s.ThisEnd - s.ThisStart }

func (s Segment) offset() float64 { return s.OtherStart - s.ThisStart }

// LookupLimits bounds a lookup of the hashes of many scenes in the index.
type LookupLimits struct {
	MaxScenes   int // audio: hashes present in more scenes are left out
	MaxDistance int // visual: different bits tolerated
	Threads     int // threads the index may use
}

// VoteParams tunes the grouping of the index hits into candidates.
type VoteParams struct {
	MinVotes int // distinct query positions on the diagonal
	MaxGap   int // positions between two votes of a same candidate
}

// DefaultAudioVotes and DefaultVisualVotes are deliberately permissive: the verification
// decides.
var (
	DefaultAudioVotes  = VoteParams{MinVotes: 3, MaxGap: 40}
	DefaultVisualVotes = VoteParams{MinVotes: 2, MaxGap: 5}
)

type vote struct {
	scene uint
	delta int32
	pos   int32
}

// AudioCandidates groups the index hits of a query fingerprint by other scene. Hashes that
// repeat within the query (silence, constant tones) are ignored.
func AudioCandidates(self uint, query []int32, hits map[int32][]AudioHit, p VoteParams) map[uint][]Candidate {
	counts := make(map[int32]int, len(query))
	for _, h := range query {
		counts[h]++
	}
	var votes []vote
	for pos, h := range query {
		if counts[h] > MaxQueryHashRepeats {
			continue
		}
		for _, hit := range hits[h] {
			if hit.SceneID != self {
				votes = append(votes, vote{hit.SceneID, int32(int(hit.Offset) - pos), int32(pos)})
			}
		}
	}
	return groupVotes(votes, p)
}

// VisualCandidates is AudioCandidates for frames; hits maps a query frame hash to the frames of
// other scenes close to it.
func VisualCandidates(self uint, query []uint64, hits map[uint64][]VisualHit, p VoteParams) map[uint][]Candidate {
	usable := UsableFrames(query)
	var votes []vote
	for pos, h := range query {
		if !usable[pos] {
			continue
		}
		for _, hit := range hits[h] {
			if hit.SceneID != self {
				votes = append(votes, vote{hit.SceneID, int32(int(hit.FrameOffset) - pos), int32(pos)})
			}
		}
	}
	return groupVotes(votes, p)
}

// groupVotes makes the candidates: runs of votes on a diagonal or its next one (an encoder
// shifts the audio by a fraction of an item), without a gap longer than p.MaxGap.
func groupVotes(votes []vote, p VoteParams) map[uint][]Candidate {
	sort.Slice(votes, func(i, j int) bool {
		a, b := votes[i], votes[j]
		if a.scene != b.scene {
			return a.scene < b.scene
		}
		if a.delta != b.delta {
			return a.delta < b.delta
		}
		return a.pos < b.pos
	})
	out := make(map[uint][]Candidate)
	diagonal := func(from int) int {
		to := from
		for to < len(votes) && votes[to].scene == votes[from].scene && votes[to].delta == votes[from].delta {
			to++
		}
		return to
	}
	var merged []int32
	for i := 0; i < len(votes); {
		end := diagonal(i)
		merged = merged[:0]
		next := end
		if end < len(votes) && votes[end].scene == votes[i].scene && votes[end].delta == votes[i].delta+1 {
			next = diagonal(end)
		}
		for a, b := i, end; a < end || b < next; {
			switch {
			case b >= next || (a < end && votes[a].pos <= votes[b].pos):
				merged = append(merged, votes[a].pos)
				a++
			default:
				merged = append(merged, votes[b].pos)
				b++
			}
		}
		scene, delta := votes[i].scene, int(votes[i].delta)
		start, last, count := merged[0], merged[0], 1
		flush := func() {
			if count >= p.MinVotes {
				out[scene] = append(out[scene], Candidate{Delta: delta, Start: int(start), End: int(last), Votes: count})
			}
		}
		for _, pos := range merged[1:] {
			switch {
			case pos == last:
			case int(pos-last) > p.MaxGap:
				flush()
				start, last, count = pos, pos, 1
			default:
				last = pos
				count++
			}
		}
		flush()
		i = end
	}
	return out
}

// maxCandidatesPerPair bounds the diagonals verified for one pair of scenes (looped content
// matches itself on many of them).
const maxCandidatesPerPair = 64

// AudioVerifyParams tunes VerifyAudio.
type AudioVerifyParams struct {
	// MaxBitError is the mean number of different bits (of 32) tolerated: unrelated audio is
	// around 16, the same audio encoded again under 3
	MaxBitError float64
	// MinSeconds is the shortest passage kept
	MinSeconds float64
}

const (
	audioSmoothing = 9  // items averaged around each one
	audioMaxGap    = 16 // items without match joined inside a passage (2 s)
	audioMinHashes = 8  // distinct items a passage must have (silence has 1)
)

// VerifyAudio compares two audio fingerprints along the candidates and returns the passages
// they really share.
func VerifyAudio(query, other []int32, candidates []Candidate, p AudioVerifyParams) []Segment {
	repeated := make(map[int32]int, len(query))
	for _, h := range query {
		repeated[h]++
	}
	diff := func(i, j int) (int, bool) {
		if repeated[query[i]] > MaxQueryHashRepeats {
			return 0, false
		}
		return bits.OnesCount32(uint32(query[i] ^ other[j])), true
	}
	var found []Segment
	for _, c := range sortedCandidates(candidates) {
		if coveredBy(found, c, AudioStepSeconds) {
			continue
		}
		delta := bestDelta(c, len(query), len(other), diff)
		for _, r := range diagonalRuns(len(query), len(other), delta, audioSmoothing, p.MaxBitError, audioMaxGap, diff) {
			if r.end < c.Start || r.start > c.End || r.mean > p.MaxBitError {
				continue
			}
			distinct := make(map[int32]struct{})
			for i := r.start; i <= r.end; i++ {
				if repeated[query[i]] <= MaxQueryHashRepeats {
					distinct[query[i]] = struct{}{}
				}
			}
			if len(distinct) < max(audioMinHashes, (r.end-r.start+1)/8) {
				continue
			}
			seg := audioSegment(r, delta, len(query), len(other))
			if seg.Length() >= p.MinSeconds {
				found = append(found, seg)
			}
		}
	}
	return tidySegments(found)
}

// audioSegment converts a run of items to seconds, see audioLeadSeconds.
func audioSegment(r run, delta, queryLen, otherLen int) Segment {
	start := float64(r.start) * AudioStepSeconds
	end := float64(r.end)*AudioStepSeconds + audioTailSeconds
	if r.start > 0 && r.start+delta > 0 {
		start += audioLeadSeconds
	}
	if r.end == queryLen-1 || r.end+delta == otherLen-1 {
		// the last item of a file covers everything up to its end
		end += audioLeadSeconds
	}
	shift := float64(delta) * AudioStepSeconds
	return Segment{
		ThisStart: start, ThisEnd: end,
		OtherStart: max(0, start+shift), OtherEnd: end + shift,
		Type: SegmentAudio, Confidence: clamp01(1 - r.mean/16),
	}
}

// VisualVerifyParams tunes VerifyVisual.
type VisualVerifyParams struct {
	// MaxDistance is the number of different bits (of 64) tolerated between two frames
	MaxDistance int
	MinSeconds  float64
}

const (
	visualMaxGap = 2 // frames without match joined inside a passage
	// visualMinContrast is how much closer (in bits) the frames must be on the diagonal than a
	// few seconds away from it: a still camera on the same set matches at any offset
	visualMinContrast = 4.0
	visualMinFrames   = 3
	visualMinDensity  = 0.6
)

// visualShifts are the offsets (frames) compared for the contrast.
var visualShifts = []int{-13, -8, -5, -3, 3, 5, 8, 13}

// VerifyVisual compares two visual fingerprints along the candidates. The frames of both
// scenes are sampled every 2 s at different instants, so a frame may match its neighbour.
func VerifyVisual(query, other []uint64, candidates []Candidate, p VisualVerifyParams) []Segment {
	usable := UsableFrames(query)
	diff := func(i, j int) (int, bool) {
		if !usable[i] {
			return 0, false
		}
		return frameDistance(query[i], other, j), true
	}
	var found []Segment
	for _, c := range sortedCandidates(candidates) {
		if coveredBy(found, c, VisualStepSeconds) {
			continue
		}
		delta := bestDelta(c, len(query), len(other), diff)
		for _, r := range diagonalRuns(len(query), len(other), delta, 1, float64(p.MaxDistance), visualMaxGap, diff) {
			if r.end < c.Start || r.start > c.End {
				continue
			}
			distinct := make(map[uint64]struct{})
			good, seen, sum := 0, 0, 0
			for i := r.start; i <= r.end; i++ {
				d, ok := diff(i, i+delta)
				if !ok {
					continue
				}
				seen++
				if d <= p.MaxDistance {
					good++
					sum += d
					distinct[query[i]] = struct{}{}
				}
			}
			if good < visualMinFrames || len(distinct) < visualMinFrames || float64(good) < visualMinDensity*float64(seen) {
				continue
			}
			mean := float64(sum) / float64(good)
			if contrast(query, other, usable, r, delta) < mean+visualMinContrast {
				continue
			}
			seg := visualSegment(r, delta)
			seg.Confidence = clamp01(1-mean/32) * float64(good) / float64(seen)
			if seg.Length() >= p.MinSeconds {
				found = append(found, seg)
			}
		}
	}
	return tidySegments(found)
}

func visualSegment(r run, delta int) Segment {
	start := max(0, float64(r.start)*VisualStepSeconds-VisualStepSeconds/2)
	end := float64(r.end)*VisualStepSeconds + VisualStepSeconds/2
	shift := float64(delta) * VisualStepSeconds
	return Segment{ThisStart: start, ThisEnd: end, OtherStart: max(0, start+shift), OtherEnd: end + shift, Type: SegmentVisual}
}

// contrast is the median distance of the frames of a run to the other scene at other offsets.
func contrast(query, other []uint64, usable []bool, r run, delta int) float64 {
	var means []float64
	for _, shift := range visualShifts {
		sum, n := 0, 0
		for i := r.start; i <= r.end; i++ {
			j := i + delta + shift
			if usable[i] && j >= 0 && j < len(other) {
				sum += frameDistance(query[i], other, j)
				n++
			}
		}
		if n >= visualMinFrames {
			means = append(means, float64(sum)/float64(n))
		}
	}
	if len(means) == 0 {
		return 64 // both scenes are the passage itself: nothing else to compare with
	}
	sort.Float64s(means)
	return means[len(means)/2]
}

// frameDistance is the distance of a frame to frame j of the other scene or one of its
// neighbours.
func frameDistance(h uint64, other []uint64, j int) int {
	best := 64
	for k := max(0, j-1); k <= min(len(other)-1, j+1); k++ {
		best = min(best, bits.OnesCount64(h^other[k]))
	}
	return best
}

// UsableFrames tells the frames that identify a video: not black, flat or a plain gradient
// (few bits set or unset), not repeated through the video (still image, title card).
func UsableFrames(hashes []uint64) []bool {
	counts := make(map[uint64]int, len(hashes))
	for _, h := range hashes {
		counts[h]++
	}
	out := make([]bool, len(hashes))
	for i, h := range hashes {
		out[i] = InformativeFrame(h) && counts[h] <= MaxQueryHashRepeats
	}
	return out
}

// InformativeFrame tells whether a frame hash has enough detail to be compared.
func InformativeFrame(h uint64) bool {
	n := bits.OnesCount64(h)
	return n >= 8 && n <= 56
}

type run struct {
	start, end int // query positions, both included
	mean       float64
}

// bestDelta tries the diagonals next to the one of the candidate and returns the closest.
func bestDelta(c Candidate, queryLen, otherLen int, diff func(i, j int) (int, bool)) int {
	best, bestMean := c.Delta, 1e9
	for _, delta := range []int{c.Delta, c.Delta + 1, c.Delta - 1} {
		sum, n := 0, 0
		for i := max(c.Start, -delta); i <= c.End && i < queryLen && i+delta < otherLen; i++ {
			if d, ok := diff(i, i+delta); ok {
				sum += d
				n++
			}
		}
		if n == 0 {
			continue
		}
		if mean := float64(sum) / float64(n); mean < bestMean {
			best, bestMean = delta, mean
		}
	}
	return best
}

// diagonalRuns returns the parts of a diagonal where the difference, averaged over window
// positions, stays under limit. Parts at most maxGap apart are joined.
func diagonalRuns(queryLen, otherLen, delta, window int, limit float64, maxGap int, diff func(i, j int) (int, bool)) []run {
	from, to := max(0, -delta), min(queryLen, otherLen-delta)
	if to <= from {
		return nil
	}
	n := to - from
	sums, counts := make([]int, n+1), make([]int, n+1)
	for k := 0; k < n; k++ {
		d, ok := diff(from+k, from+k+delta)
		sums[k+1], counts[k+1] = sums[k], counts[k]
		if ok {
			sums[k+1] += d
			counts[k+1]++
		}
	}
	mean := func(a, b int) (float64, bool) { // [a, b)
		if c := counts[b] - counts[a]; c > 0 {
			return float64(sums[b]-sums[a]) / float64(c), true
		}
		return 0, false
	}
	half := window / 2
	var runs []run
	for k := 0; k < n; k++ {
		m, ok := mean(max(0, k-half), min(n, k+half+1))
		if !ok || m > limit {
			continue
		}
		if last := len(runs) - 1; last >= 0 && k-runs[last].end-1 <= maxGap {
			runs[last].end = k
		} else {
			runs = append(runs, run{start: k, end: k})
		}
	}
	for i := range runs {
		runs[i].mean, _ = mean(runs[i].start, runs[i].end+1)
		runs[i].start += from
		runs[i].end += from
	}
	return runs
}

func sortedCandidates(candidates []Candidate) []Candidate {
	out := append([]Candidate(nil), candidates...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Votes != b.Votes {
			return a.Votes > b.Votes
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return a.Delta < b.Delta
	})
	if len(out) > maxCandidatesPerPair {
		out = out[:maxCandidatesPerPair]
	}
	return out
}

// coveredBy tells whether a passage already found contains the candidate on the same diagonal.
func coveredBy(found []Segment, c Candidate, step float64) bool {
	shift := float64(c.Delta) * step
	middle := float64(c.Start+c.End) / 2 * step
	for _, s := range found {
		if middle >= s.ThisStart && middle <= s.ThisEnd && abs(s.offset()-shift) <= 2*step {
			return true
		}
	}
	return false
}

// tidySegments joins the consecutive passages of a pair and drops the ones that repeat a
// better one: loops match themselves at several offsets.
func tidySegments(segs []Segment) []Segment {
	sort.Slice(segs, func(i, j int) bool {
		a, b := segs[i].Length()*segs[i].Confidence, segs[j].Length()*segs[j].Confidence
		if a != b {
			return a > b
		}
		return segs[i].ThisStart < segs[j].ThisStart
	})
	kept := segs[:0:0]
	for _, s := range segs {
		repeats := false
		for _, k := range kept {
			if overlapShare(s.ThisStart, s.ThisEnd, k.ThisStart, k.ThisEnd) >= 0.5 &&
				overlapShare(s.OtherStart, s.OtherEnd, k.OtherStart, k.OtherEnd) >= 0.5 {
				repeats = true
				break
			}
		}
		if !repeats {
			kept = append(kept, s)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].ThisStart < kept[j].ThisStart })
	out := kept[:0:0]
	for _, s := range kept {
		if n := len(out) - 1; n >= 0 {
			last := &out[n]
			gap := s.ThisStart - last.ThisEnd
			if gap <= 3 && abs(s.offset()-last.offset()) <= 0.5+0.01*(s.Length()+last.Length()) {
				w := last.Length() + s.Length()
				last.Confidence = (last.Confidence*last.Length() + s.Confidence*s.Length()) / max(w, 1e-9)
				last.ThisEnd, last.OtherEnd = max(last.ThisEnd, s.ThisEnd), max(last.OtherEnd, s.OtherEnd)
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// MergeAudioVisual joins the audio and visual passages of a pair of scenes. A passage found by
// both keeps the audio limits where they agree (the visual ones are 2 s apart) and extends to
// the longer one otherwise: the picture may go on after the sound was replaced.
func MergeAudioVisual(audio, visual []Segment) []Segment {
	const (
		offsetTolerance = 3.0
		edgeTolerance   = 4.0
	)
	out := append([]Segment(nil), audio...)
	for _, v := range visual {
		merged := false
		for i := range out {
			a := &out[i]
			if a.Type == SegmentVisual || abs(a.offset()-v.offset()) > offsetTolerance ||
				overlapShare(a.ThisStart, a.ThisEnd, v.ThisStart, v.ThisEnd) < 0.5 {
				continue
			}
			shift := a.offset()
			if v.ThisStart < a.ThisStart-edgeTolerance {
				a.ThisStart = max(v.ThisStart, -shift)
			}
			if v.ThisEnd > a.ThisEnd+edgeTolerance {
				a.ThisEnd = v.ThisEnd
			}
			a.OtherStart, a.OtherEnd = a.ThisStart+shift, a.ThisEnd+shift
			a.Type, a.Confidence = SegmentBoth, max(a.Confidence, v.Confidence)
			merged = true
			break
		}
		if !merged {
			out = append(out, v)
		}
	}
	return tidySegments(out)
}

// overlapShare is the common part of two ranges over the shorter one.
func overlapShare(aStart, aEnd, bStart, bEnd float64) float64 {
	common := min(aEnd, bEnd) - max(aStart, bStart)
	shorter := min(aEnd-aStart, bEnd-bStart)
	if common <= 0 || shorter <= 0 {
		return 0
	}
	return common / shorter
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func clamp01(x float64) float64 { return max(0, min(1, x)) }
