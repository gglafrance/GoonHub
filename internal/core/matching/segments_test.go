package matching

import (
	"math"
	"math/bits"
	"math/rand"
	"testing"
)

// Synthetic fingerprints: random items, "encoded again" by flipping a few bits of some items.

func randomAudio(r *rand.Rand, seconds float64) []int32 {
	out := make([]int32, int(seconds/AudioStepSeconds))
	for i := range out {
		out[i] = int32(r.Uint32())
	}
	return out
}

func reencodeAudio(r *rand.Rand, in []int32) []int32 {
	out := append([]int32(nil), in...)
	for i := range out {
		if r.Intn(100) < 55 {
			for k := 0; k < 1+r.Intn(4); k++ {
				out[i] ^= 1 << r.Intn(32)
			}
		}
	}
	return out
}

// randomFrames changes a part of the picture every frame, like a moving scene.
func randomFrames(r *rand.Rand, seconds float64) []uint64 {
	out := make([]uint64, int(seconds/VisualStepSeconds))
	h := r.Uint64()
	for i := range out {
		for k := 0; k < 14; k++ {
			h ^= 1 << r.Intn(64)
		}
		out[i] = h
	}
	return out
}

func reencodeFrames(r *rand.Rand, in []uint64) []uint64 {
	out := append([]uint64(nil), in...)
	for i := range out {
		for k := 0; k < r.Intn(3); k++ {
			out[i] ^= 1 << r.Intn(64)
		}
	}
	return out
}

func audioCut(in []int32, from, to float64) []int32 {
	return in[int(from/AudioStepSeconds):int(to/AudioStepSeconds)]
}

func concat[T any](parts ...[]T) []T {
	var out []T
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func audioIndex(scenes map[uint][]int32) map[int32][]AudioHit {
	idx := map[int32][]AudioHit{}
	for id, fp := range scenes {
		for i, h := range fp {
			idx[h] = append(idx[h], AudioHit{SceneID: id, Offset: uint32(i)})
		}
	}
	return idx
}

func visualHits(self uint, query []uint64, scenes map[uint][]uint64, maxDistance int) map[uint64][]VisualHit {
	hits := map[uint64][]VisualHit{}
	for _, h := range query {
		if _, done := hits[h]; done {
			continue
		}
		hits[h] = []VisualHit{}
		for id, fp := range scenes {
			for i, o := range fp {
				if id != self && bits.OnesCount64(h^o) <= maxDistance {
					hits[h] = append(hits[h], VisualHit{SceneID: id, FrameOffset: uint32(i), FullHash: o})
				}
			}
		}
	}
	return hits
}

var (
	testAudio  = AudioVerifyParams{MaxBitError: 8, MinSeconds: 5}
	testVisual = VisualVerifyParams{MaxDistance: 8, MinSeconds: 8}
)

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

// Two excerpts of a same scene, one of another one, a stretch of unknown content between them:
// every excerpt is found, with its times on both sides.
func TestAudioSegmentsKeepsEveryExcerpt(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	a, b := randomAudio(r, 900), randomAudio(r, 600)
	comp := concat(
		randomAudio(r, 30),
		reencodeAudio(r, audioCut(a, 100, 112)),
		randomAudio(r, 20),
		reencodeAudio(r, audioCut(b, 300, 330)),
		reencodeAudio(r, audioCut(a, 700, 707)),
		randomAudio(r, 40),
	)
	scenes := map[uint][]int32{1: comp, 2: a, 3: b}
	cands := AudioCandidates(1, comp, audioIndex(scenes), DefaultAudioVotes)

	got := VerifyAudio(comp, a, cands[2], testAudio)
	if len(got) != 2 {
		t.Fatalf("want 2 excerpts of scene 2, got %+v", got)
	}
	for i, want := range []Segment{{ThisStart: 30, ThisEnd: 42, OtherStart: 100, OtherEnd: 112}, {ThisStart: 92, ThisEnd: 99, OtherStart: 700, OtherEnd: 707}} {
		g := got[i]
		// Synthetic items don't overlap in time as real ones do: the lead and tail
		// corrections show as an error of up to 2 s here
		if !near(g.ThisStart, want.ThisStart, 1.5) || !near(g.ThisEnd, want.ThisEnd, 2.5) ||
			!near(g.OtherStart-g.ThisStart, want.OtherStart-want.ThisStart, 0.3) {
			t.Errorf("excerpt %d: want %+v, got %+v", i, want, g)
		}
		if g.Confidence < 0.8 {
			t.Errorf("excerpt %d: low confidence %v", i, g.Confidence)
		}
	}
	if got := VerifyAudio(comp, b, cands[3], testAudio); len(got) != 1 || !near(got[0].Length(), 30, 2.5) {
		t.Fatalf("want the 30 s excerpt of scene 3, got %+v", got)
	}
}

// The same excerpt used twice gives two passages, seen from both sides.
func TestAudioSegmentsRepeatedExcerpt(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	a := randomAudio(r, 300)
	cut := audioCut(a, 50, 60)
	comp := concat(randomAudio(r, 10), cut, randomAudio(r, 15), cut, randomAudio(r, 10))
	idx := audioIndex(map[uint][]int32{1: comp, 2: a})
	if got := VerifyAudio(comp, a, AudioCandidates(1, comp, idx, DefaultAudioVotes)[2], testAudio); len(got) != 2 {
		t.Fatalf("compilation side: want 2 passages, got %+v", got)
	}
	if got := VerifyAudio(a, comp, AudioCandidates(2, a, idx, DefaultAudioVotes)[1], testAudio); len(got) != 2 {
		t.Fatalf("original side: want 2 passages, got %+v", got)
	}
}

func TestAudioSegmentsIgnoresNoiseSilenceAndStaleHits(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	silence := make([]int32, 400)
	for i := range silence {
		silence[i] = 627964279
	}
	a := concat(randomAudio(r, 60), silence, randomAudio(r, 60))
	b := concat(randomAudio(r, 30), silence, randomAudio(r, 90))
	idx := audioIndex(map[uint][]int32{1: a, 2: b})
	if got := AudioCandidates(1, a, idx, DefaultAudioVotes)[2]; len(got) != 0 {
		t.Fatalf("silence must not vote, got %+v", got)
	}
	// Even proposed as a candidate, silence is refused
	if got := VerifyAudio(a, b, []Candidate{{Delta: -242, Start: 490, End: 880, Votes: 300}}, testAudio); len(got) != 0 {
		t.Fatalf("silence must not match, got %+v", got)
	}
	// Scene 2 was fingerprinted again: the index still has its old hashes, copied from scene 1
	stale := audioIndex(map[uint][]int32{1: a, 2: a})
	if got := VerifyAudio(a, b, AudioCandidates(1, a, stale, DefaultAudioVotes)[2], testAudio); len(got) != 0 {
		t.Fatalf("stale index rows must not match, got %+v", got)
	}
}

func TestVisualSegments(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	a := randomFrames(r, 1200)
	comp := concat(randomFrames(r, 40), reencodeFrames(r, a[100:110]), randomFrames(r, 60))
	scenes := map[uint][]uint64{1: comp, 2: a}
	cands := VisualCandidates(1, comp, visualHits(1, comp, scenes, 6), DefaultVisualVotes)
	got := VerifyVisual(comp, a, cands[2], testVisual)
	if len(got) != 1 || !near(got[0].ThisStart, 40, 3) || !near(got[0].ThisEnd, 60, 3) || !near(got[0].OtherStart, 200, 3) {
		t.Fatalf("want 40-60 matching 200-220, got %+v", got)
	}
}

// A still camera on the same set, and black frames: close at any offset, so not a passage.
func TestVisualSegmentsRejectsStillAndBlackPictures(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	set := r.Uint64()
	still := func(n int) []uint64 {
		out := make([]uint64, n)
		for i := range out {
			out[i] = set ^ 1<<r.Intn(64) ^ 1<<r.Intn(64) ^ 1<<r.Intn(64)
		}
		return out
	}
	a, b := still(120), still(200)
	cands := VisualCandidates(1, a, visualHits(1, a, map[uint][]uint64{1: a, 2: b}, 6), DefaultVisualVotes)
	if got := VerifyVisual(a, b, cands[2], testVisual); len(got) != 0 {
		t.Fatalf("a still camera must not match, got %+v", got)
	}
	black := concat(make([]uint64, 6), randomFrames(r, 60))
	black2 := concat(make([]uint64, 6), randomFrames(r, 60))
	if got := VisualCandidates(1, black, visualHits(1, black, map[uint][]uint64{1: black, 2: black2}, 6), DefaultVisualVotes); len(got[2]) != 0 {
		t.Fatalf("black frames must not vote, got %+v", got)
	}
	if got := VerifyVisual(black, black2, []Candidate{{Start: 0, End: 5, Votes: 6}}, testVisual); len(got) != 0 {
		t.Fatalf("black frames must not match, got %+v", got)
	}
}

func TestMergeAudioVisual(t *testing.T) {
	audio := []Segment{{ThisStart: 10.4, ThisEnd: 20.2, OtherStart: 110.4, OtherEnd: 120.2, Type: SegmentAudio, Confidence: 0.9}}
	visual := []Segment{
		{ThisStart: 9, ThisEnd: 41, OtherStart: 111, OtherEnd: 143, Type: SegmentVisual, Confidence: 0.7},
		{ThisStart: 60, ThisEnd: 72, OtherStart: 10, OtherEnd: 22, Type: SegmentVisual, Confidence: 0.6},
	}
	got := MergeAudioVisual(audio, visual)
	if len(got) != 2 {
		t.Fatalf("want 2 passages, got %+v", got)
	}
	// the sound stops at 20.2 but the picture goes on
	if g := got[0]; g.Type != SegmentBoth || g.ThisStart != 10.4 || g.ThisEnd != 41 || g.OtherStart != 110.4 || !near(g.OtherEnd, 141, 0.01) || g.Confidence != 0.9 {
		t.Fatalf("merged passage: %+v", g)
	}
	if got[1].Type != SegmentVisual {
		t.Fatalf("visual only passage: %+v", got[1])
	}
}
