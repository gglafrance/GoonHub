package core

import (
	"context"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
	"sync"
	"time"

	"goonhub/internal/core/matching"
	"goonhub/internal/data"
)

// fpLibrary is a library of synthetic fingerprints, computed from what each scene is made of:
// parts of contents, a content being an endless random sequence. It stands for the scenes
// table, the analysis tables and the fingerprint index in the tests of the analyses.
type fpLibrary struct {
	mu         sync.Mutex
	scenes     map[uint]*fpScene
	exclusions []data.DuplicateExclusion
	states     map[string]map[uint]*data.AnalysisState
	runs       map[string]data.AnalysisRun
	index      *fpIndex
	loadErr    error // returned by LoadFingerprints
	lookupErr  error // returned by the index
	lookups    int
	loaded     int
}

type fpPart struct {
	content uint64
	from    float64 // position in the content, seconds
	length  float64
}

type fpScene struct {
	id       uint
	parts    []fpPart
	noise    bool // encoded again: some bits differ from the contents
	noAudio  bool
	noVisual bool
	version  int
	deleted  bool
}

const (
	fpSilence = uint64(1) // a content with the same item everywhere
	fpBlack   = fpSilence
)

func newFPLibrary() *fpLibrary {
	return &fpLibrary{scenes: map[uint]*fpScene{}, states: map[string]map[uint]*data.AnalysisState{}, runs: map[string]data.AnalysisRun{}}
}

func (l *fpLibrary) add(id uint, parts ...fpPart) *fpScene {
	s := &fpScene{id: id, parts: parts, noise: true}
	l.scenes[id] = s
	l.index = nil
	return s
}

func part(content uint64, from, length float64) fpPart {
	return fpPart{content: content, from: from, length: length}
}

func mix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func (s *fpScene) duration() float64 {
	d := 0.0
	for _, p := range s.parts {
		d += p.length
	}
	return d
}

// items calls fn with each position of the scene and its content position.
func (s *fpScene) items(step float64, fn func(content uint64, at int)) {
	n, start := 0, 0.0
	for _, p := range s.parts {
		end := int(math.Round((start + p.length) / step))
		first := int(math.Round(p.from / step))
		for i := 0; n < end; i++ {
			fn(p.content, first+i)
			n++
		}
		start += p.length
	}
}

func (s *fpScene) audio(fn func(offset int, hash int32)) {
	if s.noAudio {
		return
	}
	i, seed := 0, mix64(uint64(s.id)<<20|0xa0)
	s.items(matching.AudioStepSeconds, func(content uint64, at int) {
		h := uint32(627964279)
		if content != fpSilence {
			h = uint32(mix64(content<<32 ^ uint64(at)))
			if s.noise {
				if r := mix64(seed ^ uint64(i)); r%100 < 55 { // half of the items keep their exact value
					h ^= 1<<(r>>8&31) | 1<<(r>>16&31)
				}
			}
		}
		fn(i, int32(h))
		i++
	})
}

func (s *fpScene) visual(fn func(offset int, hash uint64)) {
	if s.noVisual {
		return
	}
	i, seed := 0, mix64(uint64(s.id)<<20|0xb0)
	s.items(matching.VisualStepSeconds, func(content uint64, at int) {
		h := uint64(0)
		if content != fpBlack {
			h = mix64(content<<32 ^ uint64(at) ^ 0x5555000000000000)
			if s.noise {
				r := mix64(seed ^ uint64(i))
				h ^= 1<<(r&63) | 1<<(r>>8&63)
			}
		}
		fn(i, h)
		i++
	})
}

func (l *fpLibrary) sceneIDs() []uint {
	ids := make([]uint, 0, len(l.scenes))
	for id, s := range l.scenes {
		if !s.deleted {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (l *fpLibrary) analysisScene(s *fpScene) data.AnalysisScene {
	at := time.Unix(int64(1000+s.version), 0)
	out := data.AnalysisScene{ID: s.id, Duration: int(s.duration()), FingerprintAt: &at}
	if !s.noAudio {
		out.AudioItems = int(s.duration() / matching.AudioStepSeconds)
	}
	if !s.noVisual {
		out.VisualItems = int(s.duration() / matching.VisualStepSeconds)
	}
	return out
}

// ---- data.FingerprintAnalysisRepository

func (l *fpLibrary) kind(kind string) map[uint]*data.AnalysisState {
	if l.states[kind] == nil {
		l.states[kind] = map[uint]*data.AnalysisState{}
	}
	return l.states[kind]
}

func (l *fpLibrary) MarkPending(kind string, id uint) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kind(kind)[id] = &data.AnalysisState{Status: data.AnalysisPending}
	return nil
}

func (l *fpLibrary) NextPending(kind string, limit int) ([]data.AnalysisScene, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []data.AnalysisScene
	for _, id := range l.sceneIDs() {
		if st := l.kind(kind)[id]; st != nil && st.Status == data.AnalysisPending && len(out) < limit {
			out = append(out, l.analysisScene(l.scenes[id]))
		}
	}
	return out, nil
}

func (l *fpLibrary) inScope(kind, scope string, id, after uint) bool {
	if id <= after {
		return false
	}
	st := l.kind(kind)[id]
	return scope == data.AnalysisScopeAll || st == nil || st.Status != data.AnalysisDone || !st.FingerprintAt.Equal(*l.analysisScene(l.scenes[id]).FingerprintAt)
}

func (l *fpLibrary) NextForRun(kind, scope string, after uint, limit int) ([]data.AnalysisScene, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []data.AnalysisScene
	for _, id := range l.sceneIDs() {
		if len(out) < limit && l.inScope(kind, scope, id, after) {
			out = append(out, l.analysisScene(l.scenes[id]))
		}
	}
	return out, nil
}

func (l *fpLibrary) CountForRun(kind, scope string, after uint) (int, error) {
	rows, err := l.NextForRun(kind, scope, after, math.MaxInt)
	return len(rows), err
}

func (l *fpLibrary) SetDone(kind string, scenes []data.AnalysisScene) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range scenes {
		l.kind(kind)[s.ID] = &data.AnalysisState{Status: data.AnalysisDone, FingerprintAt: s.FingerprintAt}
	}
	return nil
}

func (l *fpLibrary) SetFailed(kind string, scenes []data.AnalysisScene, message string, maxAttempts int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range scenes {
		st := l.kind(kind)[s.ID]
		st.Attempts++
		st.Error = message
		if st.Attempts >= maxAttempts {
			st.Status = data.AnalysisFailed
		}
	}
	return nil
}

func (l *fpLibrary) Counts(kind string) (data.AnalysisCounts, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := data.AnalysisCounts{Total: int64(len(l.sceneIDs()))}
	for _, st := range l.kind(kind) {
		switch st.Status {
		case data.AnalysisDone:
			c.Done++
		case data.AnalysisPending:
			c.Pending++
		case data.AnalysisFailed:
			c.Failed++
		}
	}
	return c, nil
}

func (l *fpLibrary) SceneStatus(kind string, id uint) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st := l.kind(kind)[id]; st != nil {
		return st.Status, nil
	}
	return data.AnalysisSceneNone, nil
}

func (l *fpLibrary) GetRun(kind string) (*data.AnalysisRun, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if run, ok := l.runs[kind]; ok {
		return &run, nil
	}
	return nil, nil
}

func (l *fpLibrary) SaveRun(run *data.AnalysisRun) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs[run.Kind] = *run
	return nil
}

func (l *fpLibrary) LoadFingerprints(ids []uint) ([]data.SceneFingerprint, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.loadErr != nil {
		return nil, l.loadErr
	}
	var out []data.SceneFingerprint
	for _, id := range ids {
		s := l.scenes[id]
		if s == nil || s.deleted {
			continue
		}
		l.loaded++
		f := data.SceneFingerprint{ID: id, Duration: int(s.duration())}
		s.audio(func(_ int, h int32) { f.Audio = binary.LittleEndian.AppendUint32(f.Audio, uint32(h)) })
		s.visual(func(_ int, h uint64) { f.Visual = binary.LittleEndian.AppendUint64(f.Visual, h) })
		out = append(out, f)
	}
	return out, nil
}

func (l *fpLibrary) ListExclusions(ids []uint) ([]data.DuplicateExclusion, error) {
	var out []data.DuplicateExclusion
	for _, e := range l.exclusions {
		if slices.Contains(ids, e.SceneIDA) || slices.Contains(ids, e.SceneIDB) {
			out = append(out, e)
		}
	}
	return out, nil
}

// ---- FingerprintIndex

// fpIndex holds the whole index in flat arrays, to fit a library of the production size: the
// rows are in buckets by the first bits of the hash.
type fpIndex struct {
	audioAt  []uint32 // first row of each bucket
	audio    []uint64 // hash (32 bits), scene (18), offset (14, enough for 33 minutes)
	frames   []uint64
	frameRef []uint64    // scene << 32 | offset
	chunkAt  [4][]uint32 // first row of each value of the 4 chunks of 16 bits
	chunks   [4][]uint32 // frame numbers
}

const fpAudioBucketBits = 20

func (l *fpLibrary) build() *fpIndex {
	if l.index != nil {
		return l.index
	}
	x := &fpIndex{audioAt: make([]uint32, 1<<fpAudioBucketBits+1)}
	bucket := func(h int32) uint32 { return uint32(h) >> (32 - fpAudioBucketBits) }
	ids := l.sceneIDs()
	for _, id := range ids {
		l.scenes[id].audio(func(_ int, h int32) { x.audioAt[bucket(h)+1]++ })
		l.scenes[id].visual(func(i int, h uint64) {
			x.frames = append(x.frames, h)
			x.frameRef = append(x.frameRef, uint64(id)<<32|uint64(i))
		})
	}
	for i := 1; i < len(x.audioAt); i++ {
		x.audioAt[i] += x.audioAt[i-1]
	}
	x.audio = make([]uint64, x.audioAt[len(x.audioAt)-1])
	next := slices.Clone(x.audioAt)
	for _, id := range ids {
		l.scenes[id].audio(func(i int, h int32) {
			b := bucket(h)
			x.audio[next[b]] = uint64(uint32(h))<<32 | uint64(id)<<14 | uint64(min(i, 1<<14-1))
			next[b]++
		})
	}
	for c := range x.chunks {
		at := make([]uint32, 1<<16+1)
		for _, h := range x.frames {
			at[int(uint16(h>>(16*c)))+1]++
		}
		for i := 1; i < len(at); i++ {
			at[i] += at[i-1]
		}
		rows, pos := make([]uint32, len(x.frames)), slices.Clone(at)
		for i, h := range x.frames {
			v := uint16(h >> (16 * c))
			rows[pos[v]] = uint32(i)
			pos[v]++
		}
		x.chunkAt[c], x.chunks[c] = at, rows
	}
	l.index = x
	return x
}

func (l *fpLibrary) LookupSharedAudio(_ context.Context, hashes []int32, limits matching.LookupLimits) (map[int32][]matching.AudioHit, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lookups++
	if l.lookupErr != nil {
		return nil, l.lookupErr
	}
	x, out := l.build(), map[int32][]matching.AudioHit{}
	for _, h := range hashes {
		b := uint32(h) >> (32 - fpAudioBucketBits)
		var hits []matching.AudioHit
		scenes := map[uint]bool{}
		for _, row := range x.audio[x.audioAt[b]:x.audioAt[b+1]] {
			if uint32(row>>32) == uint32(h) {
				id := uint(row >> 14 & (1<<18 - 1))
				scenes[id] = true
				hits = append(hits, matching.AudioHit{SceneID: id, Offset: uint32(row & (1<<14 - 1))})
			}
		}
		if len(scenes) >= 2 && len(scenes) <= limits.MaxScenes {
			out[h] = hits
		}
	}
	return out, nil
}

func (l *fpLibrary) LookupNearFrames(_ context.Context, hashes []uint64, limits matching.LookupLimits) (map[uint64][]matching.VisualHit, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lookupErr != nil {
		return nil, l.lookupErr
	}
	x, out := l.build(), map[uint64][]matching.VisualHit{}
	for _, h := range hashes {
		var hits []matching.VisualHit
		for c := range x.chunks {
			v := int(uint16(h >> (16 * c)))
			for _, n := range x.chunks[c][x.chunkAt[c][v]:x.chunkAt[c][v+1]] {
				if bits.OnesCount64(x.frames[n]^h) <= limits.MaxDistance && !slices.ContainsFunc(hits, func(k matching.VisualHit) bool {
					return uint64(k.SceneID)<<32|uint64(k.FrameOffset) == x.frameRef[n]
				}) {
					hits = append(hits, matching.VisualHit{SceneID: uint(x.frameRef[n] >> 32), FrameOffset: uint32(x.frameRef[n]), FullHash: x.frames[n]})
				}
			}
		}
		if len(hits) > 0 {
			out[h] = hits
		}
	}
	return out, nil
}
