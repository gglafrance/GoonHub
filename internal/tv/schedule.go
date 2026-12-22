package tv

import (
	"math/rand/v2"
	"sort"
	"time"
)

// How the short videos of a channel are handled.
const (
	// ShortMix treats them like any video
	ShortMix = "mix"
	// ShortBlock airs them in blocks of a given length, shown as one programme
	ShortBlock = "block"
	// ShortSkip leaves them out
	ShortSkip = "skip"
)

// MaxProgrammes bounds one generation (a week of ten second videos is 60 480 programmes).
const MaxProgrammes = 70000

// Scene is a video a channel may air; Duration is in seconds.
type Scene struct {
	ID       uint
	Duration int
}

// Programme is a scene on air from Start to End. The programmes of a block of short videos
// share its Block, the Unix time the block starts at (0: not in a block).
type Programme struct {
	SceneID uint
	Start   time.Time
	End     time.Time
	Block   int64
}

// Pool is what a rule airs: its scenes, in the order of the rule, or drawn at random.
type Pool struct {
	Scenes []Scene
	Random bool
}

// Options are the settings of a schedule.
type Options struct {
	// Gap is the time left between two programmes (none inside a block)
	Gap time.Duration
	// Repeat is the minimum time between two airings of a scene, while there is anything else
	Repeat time.Duration
	// ShortMode is ShortMix, ShortBlock or ShortSkip; a video of at most ShortMax seconds is
	// short, a block lasts about BlockLength
	ShortMode   string
	ShortMax    int
	BlockLength time.Duration
	// Overrun is how far a programme may run into the next time slot when something shorter
	// exists
	Overrun time.Duration
}

// Usable returns the scenes of a pool that may air: a known duration, within the limits
// (seconds, 0: none), without the short ones in ShortSkip. The order is kept.
func Usable(scenes []Scene, minDuration, maxDuration int, o Options) []Scene {
	out := make([]Scene, 0, len(scenes))
	for _, s := range scenes {
		if s.Duration <= 0 || s.Duration < minDuration || (maxDuration > 0 && s.Duration > maxDuration) {
			continue
		}
		if o.ShortMode == ShortSkip && s.Duration <= o.ShortMax {
			continue
		}
		out = append(out, s)
	}
	return out
}

// Input is what Generate works on. Everything counts in the result: the same input gives the
// same schedule.
type Input struct {
	Seed      int64
	From, To  time.Time
	Timetable Timetable
	// Pools by rule index (BaseRule and the slots); a slot without scenes airs the base pool
	Pools map[int]Pool
	// LastAired is when the scenes last aired on the channel before From
	LastAired map[uint]time.Time
	Options   Options
}

// Result is a generated schedule.
type Result struct {
	Programmes []Programme
	// Repeats counts the programmes aired again before the repeat delay, for lack of others
	Repeats int
	// OffAir is the time left without programme because no rule had any scene
	OffAir time.Duration
}

// rule airs one pool: its normal and its short videos are drawn separately.
type rule struct {
	normal, short *deck
	random        bool
}

func newRule(p Pool, o Options, a *airings) *rule {
	var normal, short []Scene
	for _, s := range p.Scenes {
		if o.ShortMode == ShortBlock && s.Duration <= o.ShortMax {
			short = append(short, s)
		} else {
			normal = append(normal, s)
		}
	}
	return &rule{normal: newDeck(normal, p.Random, a), short: newDeck(short, p.Random, a), random: p.Random}
}

func (r *rule) empty() bool { return r == nil || r.normal.size()+r.short.size() == 0 }

// first is the deck to draw from: weighted by their sizes at random. An ordered pool gives the
// one whose next scene comes first; positions compares the scenes of both decks.
func (r *rule) first(rng *rand.Rand, at time.Time, position map[uint]int) (*deck, *deck) {
	if r.short.size() == 0 {
		return r.normal, r.short
	}
	if r.normal.size() == 0 {
		return r.short, r.normal
	}
	if r.random {
		if rng.IntN(r.normal.size()+r.short.size()) < r.normal.size() {
			return r.normal, r.short
		}
		return r.short, r.normal
	}
	n, s := r.normal.peek(at), r.short.peek(at)
	if n < 0 || (s >= 0 && position[r.short.scenes[s].ID] < position[r.normal.scenes[n].ID]) {
		return r.short, r.normal
	}
	return r.normal, r.short
}

// next takes the next scene: one that may air and fits in maxDuration if any, else one that may
// air, else the one aired the longest ago (repeat true).
func (r *rule) next(rng *rand.Rand, at time.Time, maxDuration int, position map[uint]int) (d *deck, index int, repeat bool) {
	a, b := r.first(rng, at, position)
	limits := []int{maxDuration, 0}
	if maxDuration <= 0 {
		limits = limits[1:]
	}
	for _, limit := range limits {
		for _, d := range []*deck{a, b} {
			if i := d.draw(rng, at, limit); i >= 0 {
				return d, i, false
			}
		}
	}
	ia, fa := a.oldest()
	ib, fb := b.oldest()
	if ia < 0 || (ib >= 0 && fb < fa) {
		return b, b.takeOldest(), true
	}
	return a, a.takeOldest(), true
}

// Generate makes the schedule of [From, To): programmes one after the other, Gap apart, each
// following the rule that applies when it starts. The last one may end after To. Time is only
// left empty when neither the rule nor the channel's own rules have a scene.
func Generate(in Input) Result {
	from := in.From.Truncate(time.Second)
	res := Result{}
	air := &airings{last: make(map[uint]time.Time, len(in.LastAired)), repeat: in.Options.Repeat}
	for id, at := range in.LastAired {
		air.last[id] = at
	}
	rng := rand.New(rand.NewPCG(uint64(in.Seed), uint64(from.Unix())))
	rules := map[int]*rule{}
	positions := map[int]map[uint]int{}
	get := func(i int) *rule {
		r, ok := rules[i]
		if !ok {
			r = newRule(in.Pools[i], in.Options, air)
			rules[i] = r
			if !in.Pools[i].Random {
				pos := make(map[uint]int, len(in.Pools[i].Scenes))
				for n, s := range in.Pools[i].Scenes {
					pos[s.ID] = n
				}
				positions[i] = pos
			}
		}
		return r
	}

	at := from
	var change time.Time
	index := BaseRule
	for at.Before(in.To) && len(res.Programmes) < MaxProgrammes {
		if !at.Before(change) {
			index = in.Timetable.At(at)
			change = in.Timetable.NextChange(at, in.To)
		}
		use := index
		r := get(use)
		if r.empty() && use != BaseRule {
			use = BaseRule
			r = get(use)
		}
		if r.empty() {
			res.OffAir += change.Sub(at)
			at = change
			continue
		}
		// A programme should not run far into the next slot (the end of the schedule is not one)
		left := 0
		if change.Before(in.To) {
			left = max(int((change.Sub(at) + in.Options.Overrun).Seconds()), 1)
		}
		d, i, repeat := r.next(rng, at, left, positions[use])
		if repeat {
			res.Repeats++
		}
		scene := d.scenes[i]
		d.aired(i, at)
		end := at.Add(time.Duration(scene.Duration) * time.Second)
		if d != r.short {
			res.Programmes = append(res.Programmes, Programme{SceneID: scene.ID, Start: at, End: end})
			at = end.Add(in.Options.Gap)
			continue
		}
		// A block: other short videos follow while they are not repeats
		block := at.Unix()
		res.Programmes = append(res.Programmes, Programme{SceneID: scene.ID, Start: at, End: end, Block: block})
		full := at.Add(in.Options.BlockLength)
		for at = end; at.Before(full) && at.Before(change) && len(res.Programmes) < MaxProgrammes; at = end {
			i := r.short.draw(rng, at, 0)
			if i < 0 {
				break
			}
			scene = r.short.scenes[i]
			r.short.aired(i, at)
			end = at.Add(time.Duration(scene.Duration) * time.Second)
			res.Programmes = append(res.Programmes, Programme{SceneID: scene.ID, Start: at, End: end, Block: block})
		}
		at = at.Add(in.Options.Gap)
	}
	return res
}

// Fill finds programmes for a hole [from, to) left by a scene that can't air anymore, without
// moving what follows: the longest scenes that fit, those aired too recently (or about to air:
// airings holds both) last. It returns the time left at the end, too short for any scene.
func Fill(seed int64, from, to time.Time, scenes []Scene, nearby map[uint][]time.Time, o Options, block int64) ([]Programme, time.Duration) {
	from = from.Truncate(time.Second)
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(from.Unix())))
	byLength := append([]Scene(nil), scenes...)
	sort.SliceStable(byLength, func(a, b int) bool { return byLength[a].Duration > byLength[b].Duration })
	used := map[uint]bool{}
	recent := func(id uint, at time.Time) bool {
		if used[id] {
			return true
		}
		for _, aired := range nearby[id] {
			if d := at.Sub(aired).Abs(); d < o.Repeat {
				return true
			}
		}
		return false
	}
	gap := o.Gap
	if block != 0 {
		gap = 0
	}
	var out []Programme
	at := from
	for at.Before(to) {
		left := int(to.Sub(at).Seconds())
		first := sort.Search(len(byLength), func(i int) bool { return byLength[i].Duration <= left })
		if first == len(byLength) {
			break
		}
		// Among the scenes nearly as long as the best one, so that the same hole is not always
		// filled with the same scene
		var fresh []Scene
		for _, s := range byLength[first:] {
			if len(fresh) > 0 && s.Duration < fresh[0].Duration*9/10 {
				break
			}
			if !recent(s.ID, at) {
				fresh = append(fresh, s)
			}
		}
		pick := byLength[first]
		if len(fresh) > 0 {
			pick = fresh[rng.IntN(len(fresh))]
		} else if used[pick.ID] {
			// Nothing but repeats: any scene that fits and was not used for this hole yet
			for _, s := range byLength[first:] {
				if !used[s.ID] {
					pick = s
					break
				}
			}
		}
		used[pick.ID] = true
		end := at.Add(time.Duration(pick.Duration) * time.Second)
		out = append(out, Programme{SceneID: pick.ID, Start: at, End: end, Block: block})
		at = end.Add(gap)
	}
	if !at.Before(to) {
		return out, 0
	}
	return out, to.Sub(at)
}

// OnAir returns the position in programmes (in order) of the one playing at an instant, or -1
// and the position of the next one (len(programmes): none).
func OnAir(programmes []Programme, at time.Time) (current, next int) {
	next = sort.Search(len(programmes), func(i int) bool { return programmes[i].Start.After(at) })
	if next > 0 && at.Before(programmes[next-1].End) {
		return next - 1, next
	}
	return -1, next
}

// Offset is the live position in a programme: how far it is at an instant, within its length.
func (p Programme) Offset(at time.Time) time.Duration {
	return min(max(at.Sub(p.Start), 0), p.End.Sub(p.Start))
}
