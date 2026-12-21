package pmv

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
)

// ErrNoCandidates is returned when no passage can be used.
var ErrNoCandidates = errors.New("no excerpt can be used")

// Input is what an edit is generated from.
type Input struct {
	Duration   float64
	Rhythm     Rhythm
	Candidates []Candidate
	Settings   Settings
	// Locked cuts are kept as they are; the rest of the music is filled around them
	Locked []Cut
	// MaxCuts bounds the edit (0: no limit): the pace is slowed down to fit
	MaxCuts int
}

// Stats tells what the generator had to do, for the warnings of the interface.
type Stats struct {
	Cuts int `json:"cuts"`
	// Scenes is the number of distinct scenes, Moments of distinct passages
	Scenes  int `json:"scenes"`
	Moments int `json:"moments"`
	// Pool is the number of passages available
	Pool int `json:"pool"`
	// Conversions is the number of cuts the server has to convert
	Conversions int `json:"conversions"`
	// Stretched cuts go past the end of their passage (it was shorter than the cut)
	Stretched int `json:"stretched"`
	// Slowed: the pace was slowed down to respect the maximum number of cuts
	Slowed bool `json:"slowed"`
	// OrientationIgnored: no passage had the orientation asked for
	OrientationIgnored bool `json:"orientation_ignored"`
}

// slot is a free place of the timeline.
type slot struct {
	start, end float64
	// intensity of the music there, 0 to 1
	intensity float64
	progress  float64
}

// Generate builds the edit of a music track. Deterministic: the order of the candidates does
// not matter, only their content and the seed.
func Generate(in Input) ([]Cut, Stats, error) {
	settings := in.Settings.Normalized()
	stats := Stats{}
	p := newPicker(in.Candidates, settings, &stats)
	if len(p.pool) == 0 {
		return nil, stats, ErrNoCandidates
	}
	locked := keptCuts(in.Locked, in.Duration)

	var slots []slot
	slow := 1
	for ; ; slow *= 2 {
		// The cut points have their own random sequence: they do not depend on the pool
		rng := rand.New(rand.NewPCG(uint64(settings.Seed), 1))
		slots = slots[:0]
		at := 0.0
		for _, c := range append(append([]Cut(nil), locked...), Cut{Start: in.Duration}) {
			slots = append(slots, fillGap(at, c.Start, in, settings, slow, rng)...)
			at = c.End
		}
		if in.MaxCuts <= 0 || len(slots)+len(locked) <= in.MaxCuts || slow >= 1<<12 {
			break
		}
	}
	stats.Slowed = slow > 1

	// The timeline with the locked cuts in place
	cuts := make([]Cut, 0, len(slots)+len(locked))
	free := make([]int, 0, len(slots))
	li := 0
	bySlot := map[int]slot{}
	for _, s := range slots {
		for li < len(locked) && locked[li].Start < s.start+1e-9 {
			cuts = append(cuts, locked[li])
			li++
		}
		free = append(free, len(cuts))
		bySlot[len(cuts)] = s
		cuts = append(cuts, Cut{Start: s.start, End: s.end})
	}
	cuts = append(cuts, locked[li:]...)
	ids := newIDs(uint64(settings.Seed), cuts)
	for _, c := range locked {
		p.use(c)
	}

	// The strongest places choose first, so that they get the strongest moments
	order := append([]int(nil), free...)
	// (two scenes only: they alternate, which needs the order of time)
	if settings.Order == OrderIntensity && p.scenes != 2 {
		sort.SliceStable(order, func(a, b int) bool {
			return bySlot[order[a]].intensity > bySlot[order[b]].intensity
		})
	}
	for _, i := range order {
		s := bySlot[i]
		c, ok := p.pick(s, neighbours(cuts, i))
		if !ok {
			return nil, stats, ErrNoCandidates
		}
		cut := p.excerpt(c, s)
		cut.ID = ids.next()
		cuts[i] = cut
		p.use(cut)
	}
	p.summarize(cuts, &stats)
	return cuts, stats, nil
}

// Alternatives proposes up to n other excerpts for the cut at index i of an edit, the best
// ones first, each from another scene than its neighbours. variant changes the proposals.
func Alternatives(in Input, cuts []Cut, i, n int, variant uint32) ([]Cut, error) {
	settings := in.Settings.Normalized()
	settings.Seed ^= variant * 2654435761
	var stats Stats
	p := newPicker(in.Candidates, settings, &stats)
	if i < 0 || i >= len(cuts) {
		return nil, ErrNoCandidates
	}
	for k, c := range cuts {
		if k != i {
			p.use(c)
		}
	}
	// Not the excerpt it already has
	p.exclude(cuts[i])
	s := slot{start: cuts[i].Start, end: cuts[i].End, progress: progressOf(cuts[i].Start, cuts[i].End, in.Duration)}
	s.intensity = intensityAt(in.Rhythm, s.start)
	ids := newIDs(uint64(settings.Seed), cuts)
	var out []Cut
	for len(out) < n {
		c, ok := p.pick(s, neighbours(cuts, i))
		if !ok {
			break
		}
		cut := p.excerpt(c, s)
		cut.ID, cut.Fit = ids.next(), cuts[i].Fit
		out = append(out, cut)
		p.exclude(cut)
	}
	if len(out) == 0 {
		return nil, ErrNoCandidates
	}
	return out, nil
}

// keptCuts are the locked cuts in order, those that overlap or leave the music dropped.
func keptCuts(locked []Cut, duration float64) []Cut {
	out := append([]Cut(nil), locked...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	kept := out[:0]
	at := 0.0
	for _, c := range out {
		if c.Start < at-1e-6 || c.End > duration+1e-6 || c.Length() < MinCutLength {
			continue
		}
		c.Locked = true
		kept = append(kept, c)
		at = c.End
	}
	return kept
}

func neighbours(cuts []Cut, i int) [2]uint {
	var out [2]uint
	if i > 0 {
		out[0] = cuts[i-1].SceneID
	}
	if i+1 < len(cuts) {
		out[1] = cuts[i+1].SceneID
	}
	return out
}

func progressOf(start, end, duration float64) float64 {
	if duration <= 0 {
		return 0
	}
	return clamp((start+end)/2/duration, 0, 1)
}

func sectionAt(r Rhythm, t float64) (Section, bool) {
	for _, s := range r.Sections {
		if t < s.End-1e-6 {
			return s, true
		}
	}
	if n := len(r.Sections); n > 0 {
		return r.Sections[n-1], true
	}
	return Section{}, false
}

func intensityAt(r Rhythm, t float64) float64 {
	s, ok := sectionAt(r, t)
	if !ok {
		return 0.5
	}
	base := 0.5
	switch s.Kind {
	case "calm":
		base = 0.15
	case "drop":
		base = 0.85
		if t-s.Start < 0.05 {
			// The very first cut of a drop is the one people remember
			return 1
		}
	}
	return clamp(base+0.2*(s.Energy-0.5), 0, 0.99)
}

// fillGap cuts the free part from..to of the timeline on the beat.
func fillGap(from, to float64, in Input, s Settings, slow int, rng *rand.Rand) []slot {
	if to-from < 1e-3 {
		return nil
	}
	points := cutPoints(from, to, in.Rhythm, s, slow, rng)
	out := make([]slot, 0, len(points)-1)
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		out = append(out, slot{start: a, end: b, intensity: intensityAt(in.Rhythm, a), progress: progressOf(a, b, in.Duration)})
	}
	return out
}

// cutPoints are the times of the cuts between from and to, both included. A cut lasts the
// pace of its section, falls on a multiple of that pace counted from the first beat of the
// bars, and the start of a section is always a cut.
func cutPoints(from, to float64, r Rhythm, s Settings, slow int, rng *rand.Rand) []float64 {
	// Half beats, so that a pace of 0.5 is one step
	grid := make([]float64, 0, 2*len(r.Beats))
	for i, b := range r.Beats {
		grid = append(grid, b)
		if i+1 < len(r.Beats) {
			grid = append(grid, (b+r.Beats[i+1])/2)
		}
	}
	minShot, maxShot := s.MinShot, math.Max(s.MaxShot, s.MinShot)*float64(slow)
	first := 2 * r.Downbeat
	points := []float64{from}
	for t := from; ; {
		steps := max(1, int(math.Round(2*s.Pace.of(kindAt(r, t))))) * slow
		if rng.Float64() < 0.5*s.Variation {
			if rng.IntN(2) == 0 && steps > 1 {
				steps /= 2
			} else {
				steps *= 2
			}
		}
		next := nextPoint(grid, t, steps, first, minShot, maxShot)
		// The start of a section is a cut, on the closest beat
		if b, ok := sectionBeat(r, t+minShot); ok && b < next+minShot {
			next = b
		}
		if next >= to-minShot {
			break
		}
		next = round3(next)
		points = append(points, next)
		t = next
	}
	last := points[len(points)-1]
	// The end of the music or a locked cut can be far from the last beat
	for to-last > maxShot+minShot {
		last = round3(last + maxShot)
		points = append(points, last)
	}
	return append(points, to)
}

func kindAt(r Rhythm, t float64) string {
	s, _ := sectionAt(r, t+0.05)
	return s.Kind
}

// nextPoint is the first multiple of steps after t that respects the shot lengths.
func nextPoint(grid []float64, t float64, steps, first int, minShot, maxShot float64) float64 {
	i := sort.SearchFloat64s(grid, t+minShot-1e-6)
	if i >= len(grid) {
		return math.Inf(1)
	}
	j := i
	if off := (j - first) % steps; off != 0 {
		j += steps - (off+steps)%steps
	}
	if j < len(grid) && grid[j]-t <= maxShot+1e-6 {
		return grid[j]
	}
	// Too long: the last whole beat within the longest shot, else the last step
	k := sort.SearchFloat64s(grid, t+maxShot+1e-6) - 1
	if k%2 != 0 && k-1 >= i {
		k--
	}
	if k < i {
		k = i
	}
	return grid[min(k, len(grid)-1)]
}

// sectionBeat is the beat closest to the first section start after t.
func sectionBeat(r Rhythm, t float64) (float64, bool) {
	for _, s := range r.Sections {
		if s.Start < t {
			continue
		}
		i := sort.SearchFloat64s(r.Beats, s.Start)
		if i > 0 && (i == len(r.Beats) || s.Start-r.Beats[i-1] < r.Beats[i]-s.Start) {
			i--
		}
		if i < len(r.Beats) && r.Beats[i] >= t && math.Abs(r.Beats[i]-s.Start) < 1 {
			return r.Beats[i], true
		}
		return s.Start, true
	}
	return 0, false
}

// picker chooses the passages and remembers what was used.
type picker struct {
	pool     []Candidate
	settings Settings
	rng      *rand.Rand
	// rank of the strength within the pool, place of the label in the thematic order (-1: none)
	rank, theme []float64
	used        []int
	excluded    []bool
	sceneUsed   map[uint]int
	intervals   map[uint][][2]float64
	scenes      int
}

func newPicker(candidates []Candidate, s Settings, stats *Stats) *picker {
	pool := make([]Candidate, 0, len(candidates))
	for _, c := range candidates {
		if c.SceneID != 0 && c.SceneDuration > 0 && c.End > c.Start && c.Start < c.SceneDuration {
			c.End = math.Min(c.End, c.SceneDuration)
			pool = append(pool, c)
		}
	}
	sort.Slice(pool, func(i, j int) bool {
		a, b := pool[i], pool[j]
		if a.SceneID != b.SceneID {
			return a.SceneID < b.SceneID
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return a.MarkerID < b.MarkerID
	})
	if s.Orientation != OrientationAny {
		var kept []Candidate
		for _, c := range pool {
			if (c.Height > c.Width) == (s.Orientation == OrientationPortrait) {
				kept = append(kept, c)
			}
		}
		if len(kept) > 0 {
			pool = kept
		} else {
			stats.OrientationIgnored = len(pool) > 0
		}
	}
	stats.Pool = len(pool)
	p := &picker{
		pool: pool, settings: s, rng: rand.New(rand.NewPCG(uint64(s.Seed), 2)),
		used: make([]int, len(pool)), excluded: make([]bool, len(pool)),
		sceneUsed: map[uint]int{}, intervals: map[uint][][2]float64{},
	}
	p.rank = strengthRanks(pool)
	p.theme = make([]float64, len(pool))
	place := map[string]int{}
	for i, l := range s.LabelOrder {
		if _, ok := place[strings.ToLower(l)]; !ok {
			place[strings.ToLower(l)] = i
		}
	}
	scenes := map[uint]bool{}
	for i, c := range pool {
		scenes[c.SceneID] = true
		p.theme[i] = -1
		if k, ok := place[strings.ToLower(c.Label)]; ok {
			p.theme[i] = (float64(k) + 0.5) / float64(len(s.LabelOrder))
		}
	}
	p.scenes = len(scenes)
	return p
}

// strengthRanks spreads the strengths over 0 to 1 (equal strengths share their rank).
func strengthRanks(pool []Candidate) []float64 {
	order := make([]int, len(pool))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return pool[order[a]].Strength < pool[order[b]].Strength })
	out := make([]float64, len(pool))
	for i := 0; i < len(order); {
		j := i
		for j < len(order) && pool[order[j]].Strength == pool[order[i]].Strength {
			j++
		}
		for k := i; k < j; k++ {
			out[order[k]] = (float64(i+j) / 2) / float64(len(order))
		}
		i = j
	}
	return out
}

// pick is the best passage for a slot: little used, of the right strength or theme, long
// enough. Never the scene of a neighbour while there is another one.
func (p *picker) pick(s slot, near [2]uint) (int, bool) {
	length := s.end - s.start
	best, bestCost := -1, math.Inf(1)
	for pass := 0; pass < 2 && best < 0; pass++ {
		for i, c := range p.pool {
			jitter := p.rng.Float64()
			if p.excluded[i] || c.SceneDuration < length {
				continue
			}
			if pass == 0 && (c.SceneID == near[0] || c.SceneID == near[1]) {
				continue
			}
			cost := 0.6*jitter + 2.5*float64(p.used[i]) + 0.6*float64(p.sceneUsed[c.SceneID])
			switch p.settings.Order {
			case OrderIntensity:
				cost += 1.5 * math.Abs(p.rank[i]-s.intensity)
			case OrderTheme:
				if p.theme[i] < 0 {
					cost += 6
				} else {
					// Stronger than the reuse of a passage: the order comes first
					cost += 12 * math.Max(0, math.Abs(p.theme[i]-s.progress)-0.5/float64(len(p.settings.LabelOrder)))
				}
			}
			if room := c.End - c.Start; room < length {
				cost += 1.5 * (1 - room/length)
			}
			if p.settings.PreferDirect && !c.Direct {
				// The shorter the cut, the harder a conversion is to start in time
				cost += 1.5 + 3/math.Max(0.75, length)
			}
			if cost < bestCost {
				best, bestCost = i, cost
			}
		}
	}
	return best, best >= 0
}

// excerpt places the slot inside the passage, away from the parts already used.
func (p *picker) excerpt(i int, s slot) Cut {
	c, length := p.pool[i], s.end-s.start
	room := c.End - c.Start - length
	in := c.Start
	if room > 0 {
		least := math.Inf(1)
		for try := 0; try < 8; try++ {
			at := c.Start + room*p.rng.Float64()
			var covered float64
			for _, u := range p.intervals[c.SceneID] {
				covered += overlap(at, at+length, u[0], u[1])
			}
			if covered < least {
				in, least = at, covered
			}
			if covered == 0 {
				break
			}
		}
	}
	in = round3(clamp(in, 0, math.Max(0, c.SceneDuration-length)))
	return Cut{
		SceneID: c.SceneID, MarkerID: c.MarkerID, Label: c.Label,
		In: in, Out: round3(in + length), Start: s.start, End: s.end,
	}
}

// matches reports whether the excerpt was taken from candidate i.
func (p *picker) matches(i int, cut Cut) bool {
	c := p.pool[i]
	if c.SceneID != cut.SceneID {
		return false
	}
	if cut.MarkerID != 0 || c.MarkerID != 0 {
		return c.MarkerID == cut.MarkerID
	}
	return overlap(c.Start, c.End, cut.In, cut.Out) > 0.5*(cut.Out-cut.In)
}

// inScene is the range of the pool (sorted by scene) holding a scene.
func (p *picker) inScene(id uint) (int, int) {
	lo := sort.Search(len(p.pool), func(i int) bool { return p.pool[i].SceneID >= id })
	hi := sort.Search(len(p.pool), func(i int) bool { return p.pool[i].SceneID > id })
	return lo, hi
}

func (p *picker) use(cut Cut) {
	p.sceneUsed[cut.SceneID]++
	p.intervals[cut.SceneID] = append(p.intervals[cut.SceneID], [2]float64{cut.In, cut.Out})
	lo, hi := p.inScene(cut.SceneID)
	for i := lo; i < hi; i++ {
		if p.matches(i, cut) {
			p.used[i]++
			return
		}
	}
}

func (p *picker) exclude(cut Cut) {
	lo, hi := p.inScene(cut.SceneID)
	for i := lo; i < hi; i++ {
		if p.matches(i, cut) {
			p.excluded[i] = true
		}
	}
}

func (p *picker) summarize(cuts []Cut, stats *Stats) {
	stats.Cuts = len(cuts)
	scenes := map[uint]bool{}
	moments := map[int]bool{}
	for _, cut := range cuts {
		scenes[cut.SceneID] = true
		lo, hi := p.inScene(cut.SceneID)
		for i := lo; i < hi; i++ {
			if !p.matches(i, cut) {
				continue
			}
			moments[i] = true
			if !p.pool[i].Direct {
				stats.Conversions++
			}
			if cut.Out > p.pool[i].End+0.05 || cut.In < p.pool[i].Start-0.05 {
				stats.Stretched++
			}
			break
		}
	}
	stats.Scenes, stats.Moments = len(scenes), len(moments)
}

// idSource gives ids that no cut of the edit has.
type idSource struct {
	rng   *rand.Rand
	taken map[string]bool
}

func newIDs(seed uint64, cuts []Cut) *idSource {
	s := &idSource{rng: rand.New(rand.NewPCG(seed, 3)), taken: map[string]bool{}}
	for _, c := range cuts {
		s.taken[c.ID] = true
	}
	return s
}

func (s *idSource) next() string {
	for {
		id := fmt.Sprintf("c%08x", s.rng.Uint32())
		if !s.taken[id] {
			s.taken[id] = true
			return id
		}
	}
}
