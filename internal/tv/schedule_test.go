package tv

import (
	"reflect"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

// library makes n scenes with the IDs first.. and durations cycling through the given ones.
func library(first uint, n int, durations ...int) []Scene {
	out := make([]Scene, n)
	for i := range out {
		out[i] = Scene{ID: first + uint(i), Duration: durations[i%len(durations)]}
	}
	return out
}

func input(hours int, pool Pool, o Options) Input {
	return Input{Seed: 42, From: start, To: start.Add(time.Duration(hours) * time.Hour), Pools: map[int]Pool{BaseRule: pool}, Options: o}
}

// checkContiguous fails when a programme does not start gap after the one before (0 inside a
// block), or does not last what its scene does.
func checkContiguous(t *testing.T, in Input, programmes []Programme) {
	t.Helper()
	if len(programmes) == 0 {
		t.Fatal("no programme")
	}
	durations := map[uint]int{}
	for _, p := range in.Pools {
		for _, s := range p.Scenes {
			durations[s.ID] = s.Duration
		}
	}
	if !programmes[0].Start.Equal(in.From) {
		t.Fatalf("starts at %s, want %s", programmes[0].Start, in.From)
	}
	for i, p := range programmes {
		if got := int(p.End.Sub(p.Start).Seconds()); got != durations[p.SceneID] {
			t.Fatalf("programme %d lasts %d s, its scene %d s", i, got, durations[p.SceneID])
		}
		if i == 0 {
			continue
		}
		prev := programmes[i-1]
		want := in.Options.Gap
		if p.Block != 0 && p.Block == prev.Block {
			want = 0
		}
		if got := p.Start.Sub(prev.End); got != want {
			t.Fatalf("programme %d starts %s after the one before, want %s", i, got, want)
		}
	}
	if last := programmes[len(programmes)-1]; last.End.Add(in.Options.Gap).Before(in.To) {
		t.Fatalf("ends at %s, before %s", last.End, in.To)
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	o := Options{Gap: 5 * time.Second, Repeat: 12 * time.Hour, ShortMode: ShortBlock, ShortMax: 60, BlockLength: 10 * time.Minute}
	in := input(48, Pool{Scenes: library(1, 3000, 25, 600, 40, 1800, 55), Random: true}, o)
	a, b := Generate(in), Generate(in)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same input gave two schedules")
	}
	checkContiguous(t, in, a.Programmes)
	in.Seed = 43
	if reflect.DeepEqual(a.Programmes, Generate(in).Programmes) {
		t.Fatal("another seed gave the same schedule")
	}
}

func TestGenerateRespectsRepeatDelay(t *testing.T) {
	for _, random := range []bool{true, false} {
		o := Options{Repeat: 6 * time.Hour, ShortMode: ShortMix}
		in := input(48, Pool{Scenes: library(1, 60, 600), Random: random}, o) // 10 hours of videos
		res := Generate(in)
		checkContiguous(t, in, res.Programmes)
		if res.Repeats != 0 {
			t.Fatalf("random %v: %d early repeats with enough videos", random, res.Repeats)
		}
		last := map[uint]time.Time{}
		for _, p := range res.Programmes {
			if at, ok := last[p.SceneID]; ok && p.Start.Sub(at) < o.Repeat {
				t.Fatalf("random %v: scene %d again after %s", random, p.SceneID, p.Start.Sub(at))
			}
			last[p.SceneID] = p.Start
		}
	}
}

// What aired before the schedule counts for the delay too.
func TestGenerateAvoidsWhatJustAired(t *testing.T) {
	in := input(1, Pool{Scenes: library(1, 10, 600)}, Options{Repeat: 3 * time.Hour, ShortMode: ShortMix})
	in.LastAired = map[uint]time.Time{1: start.Add(-time.Hour), 2: start.Add(-4 * time.Hour)}
	got := Generate(in).Programmes
	if got[0].SceneID != 2 || got[1].SceneID != 3 {
		t.Fatalf("starts with %d, %d", got[0].SceneID, got[1].SceneID)
	}
	for _, p := range got {
		if p.SceneID == 1 {
			t.Fatal("scene 1 aired again too early")
		}
	}
}

// An ordered channel goes back to its first videos as soon as they may air again.
func TestGenerateOrdered(t *testing.T) {
	in := input(3, Pool{Scenes: library(10, 100, 600)}, Options{Repeat: time.Hour, ShortMode: ShortMix})
	got := Generate(in).Programmes
	for i, p := range got {
		if want := uint(10 + i%6); p.SceneID != want {
			t.Fatalf("programme %d is %d, want %d", i, p.SceneID, want)
		}
	}
}

func TestGenerateTinyPools(t *testing.T) {
	// One scene shorter than a minute: it loops
	in := input(2, Pool{Scenes: library(1, 1, 30), Random: true}, Options{Repeat: 24 * time.Hour, ShortMode: ShortBlock, ShortMax: 60, BlockLength: 10 * time.Minute, Gap: time.Second})
	res := Generate(in)
	checkContiguous(t, in, res.Programmes)
	if res.Repeats != len(res.Programmes)-1 {
		t.Fatalf("%d repeats of %d programmes", res.Repeats, len(res.Programmes))
	}
	// Three scenes: never the same twice in a row, each as often as the others
	for _, random := range []bool{true, false} {
		in = input(24, Pool{Scenes: library(1, 3, 900), Random: random}, Options{Repeat: 24 * time.Hour, ShortMode: ShortMix})
		res = Generate(in)
		checkContiguous(t, in, res.Programmes)
		counts := map[uint]int{}
		for i, p := range res.Programmes {
			counts[p.SceneID]++
			if i > 0 && res.Programmes[i-1].SceneID == p.SceneID {
				t.Fatalf("random %v: scene %d twice in a row", random, p.SceneID)
			}
		}
		if counts[1] != 32 || counts[2] != 32 || counts[3] != 32 {
			t.Fatalf("random %v: counts = %v", random, counts)
		}
	}
}

func TestGenerateEmptyPool(t *testing.T) {
	in := input(10, Pool{Random: true}, Options{Repeat: time.Hour, ShortMode: ShortMix})
	res := Generate(in)
	if len(res.Programmes) != 0 || res.OffAir != 10*time.Hour {
		t.Fatalf("empty pool = %d programmes, off air %s", len(res.Programmes), res.OffAir)
	}
	// Scenes without a duration can't be scheduled
	if got := Usable(library(1, 5, 0, -1), 0, 0, Options{}); len(got) != 0 {
		t.Fatalf("usable = %v", got)
	}
}

func TestUsable(t *testing.T) {
	scenes := library(1, 5, 20, 60, 61, 600, 7200)
	ids := func(s []Scene) []uint {
		out := []uint{}
		for _, x := range s {
			out = append(out, x.ID)
		}
		return out
	}
	if got := ids(Usable(scenes, 30, 600, Options{ShortMode: ShortMix, ShortMax: 60})); !reflect.DeepEqual(got, []uint{2, 3, 4}) {
		t.Errorf("30 s to 10 min = %v", got)
	}
	if got := ids(Usable(scenes, 0, 0, Options{ShortMode: ShortSkip, ShortMax: 60})); !reflect.DeepEqual(got, []uint{3, 4, 5}) {
		t.Errorf("without shorts = %v", got)
	}
}

func TestGenerateShortBlocks(t *testing.T) {
	o := Options{Gap: 10 * time.Second, Repeat: 24 * time.Hour, ShortMode: ShortBlock, ShortMax: 60, BlockLength: 10 * time.Minute}
	for _, random := range []bool{true, false} {
		in := input(24, Pool{Scenes: library(1, 4000, 30, 1200), Random: random}, o)
		res := Generate(in)
		checkContiguous(t, in, res.Programmes)
		blocks := map[int64]time.Duration{}
		normal := 0
		for _, p := range res.Programmes {
			short := p.End.Sub(p.Start) <= time.Minute
			if short != (p.Block != 0) {
				t.Fatalf("a %s video has block %d", p.End.Sub(p.Start), p.Block)
			}
			if short {
				blocks[p.Block] += p.End.Sub(p.Start)
			} else {
				normal++
			}
		}
		if normal == 0 || len(blocks) < 3 {
			t.Fatalf("random %v: %d normal programmes, %d blocks", random, normal, len(blocks))
		}
		for b, length := range blocks {
			if length < 10*time.Minute || length > 11*time.Minute {
				t.Fatalf("random %v: block %d lasts %s", random, b, length)
			}
		}
	}
}

// Slots: another pool at night, across midnight, and the base pool for a slot without scenes.
func TestGenerateTimeSlots(t *testing.T) {
	loc := paris(t)
	in := Input{
		Seed: 7, From: time.Date(2026, 10, 24, 20, 0, 0, 0, loc), To: time.Date(2026, 10, 26, 20, 0, 0, 0, loc),
		Timetable: Timetable{Location: loc, Slots: []Slot{
			{Days: everyDay(), Start: 23 * 60, End: 5 * 60},
			{Days: everyDay(), Start: 12 * 60, End: 13 * 60},
		}},
		Pools: map[int]Pool{
			BaseRule: {Scenes: library(1, 500, 300, 900, 1500), Random: true},
			0:        {Scenes: library(1000, 500, 300, 900, 1500), Random: true},
		},
		Options: Options{Repeat: 24 * time.Hour, ShortMode: ShortMix, Overrun: 5 * time.Minute},
	}
	res := Generate(in)
	checkContiguous(t, in, res.Programmes)
	var night time.Duration
	for _, p := range res.Programmes {
		rule := in.Timetable.At(p.Start)
		if isNight := p.SceneID >= 1000; isNight != (rule == 0) {
			t.Fatalf("scene %d at %s (rule %d)", p.SceneID, p.Start.In(loc), rule)
		}
		if p.SceneID >= 1000 {
			night += p.End.Sub(p.Start)
		}
		// A shorter video always exists: no programme runs further than the overrun
		change := in.Timetable.NextChange(p.Start, in.To)
		if change.Before(in.To) && p.End.After(change.Add(in.Options.Overrun)) {
			t.Fatalf("programme %s to %s runs over %s", p.Start.In(loc), p.End.In(loc), change.In(loc))
		}
	}
	// One night of 7 hours (the clocks go back), one of 6
	if night < 12*time.Hour+30*time.Minute || night > 13*time.Hour+30*time.Minute {
		t.Fatalf("night programmes last %s", night)
	}
}

// A slot with scenes and an empty base pool: off air outside the slot only.
func TestGenerateOffAirOutsideSlot(t *testing.T) {
	in := input(24, Pool{}, Options{ShortMode: ShortMix})
	in.Timetable = Timetable{Slots: []Slot{{Days: everyDay(), Start: 20 * 60, End: 21 * 60}}}
	in.Pools[0] = Pool{Scenes: library(1, 50, 600)}
	res := Generate(in)
	if len(res.Programmes) != 6 || res.OffAir != 23*time.Hour {
		t.Fatalf("%d programmes, off air %s", len(res.Programmes), res.OffAir)
	}
	if !res.Programmes[0].Start.Equal(start.Add(2 * time.Hour)) {
		t.Fatalf("starts at %s", res.Programmes[0].Start)
	}
}

// The size of the production library: a week of a random channel stays quick.
func TestGenerateLargeLibrary(t *testing.T) {
	in := input(7*24, Pool{Scenes: library(1, 95000, 20, 40, 300, 50, 1200, 30), Random: true},
		Options{Repeat: 7 * 24 * time.Hour, ShortMode: ShortMix, ShortMax: 60})
	began := time.Now()
	res := Generate(in)
	checkContiguous(t, in, res.Programmes)
	if res.Repeats != 0 {
		t.Fatalf("%d repeats", res.Repeats)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("took %s", took)
	}
}

func TestFill(t *testing.T) {
	o := Options{Gap: 5 * time.Second, Repeat: 24 * time.Hour}
	hole := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	check := func(programmes []Programme, to time.Time) {
		t.Helper()
		at := start
		for _, p := range programmes {
			if p.Start.Before(at) || p.End.After(to) {
				t.Fatalf("programme %s to %s outside of its place", p.Start, p.End)
			}
			at = p.End
		}
	}
	scenes := []Scene{{1, 7200}, {2, 1200}, {3, 1190}, {4, 600}, {5, 30}}

	got, left := Fill(1, start, hole(1200), scenes, nil, o, 0)
	check(got, hole(1200))
	if len(got) != 1 || left > 10*time.Second || got[0].SceneID == 4 {
		t.Fatalf("fill = %+v, left %s", got, left)
	}
	// Just aired, or about to: another one
	nearby := map[uint][]time.Time{2: {start.Add(-time.Hour)}, 3: {start.Add(2 * time.Hour)}}
	got, _ = Fill(1, start, hole(1200), scenes, nearby, o, 0)
	if got[0].SceneID != 4 {
		t.Fatalf("picked %d although it airs around", got[0].SceneID)
	}
	// Only repeats: still no hole
	got, _ = Fill(1, start, hole(1200), scenes[1:2], map[uint][]time.Time{2: {start.Add(-time.Hour)}}, o, 0)
	if len(got) != 1 || got[0].SceneID != 2 {
		t.Fatalf("only repeats = %+v", got)
	}
	// Nothing fits
	got, left = Fill(1, start, hole(20), scenes, nil, o, 0)
	if len(got) != 0 || left != 20*time.Second {
		t.Fatalf("nothing fits = %+v, left %s", got, left)
	}
	// Several short ones, in the block of the scene they replace
	got, left = Fill(1, start, hole(100), []Scene{{6, 40}, {7, 30}}, nil, o, 99)
	check(got, hole(100))
	if len(got) < 2 || left >= 30*time.Second || got[0].Block != 99 || !got[1].Start.Equal(got[0].End) {
		t.Fatalf("block fill = %+v, left %s", got, left)
	}
	if a, _ := Fill(1, start, hole(1200), scenes, nil, o, 0); !reflect.DeepEqual(a, func() []Programme { b, _ := Fill(1, start, hole(1200), scenes, nil, o, 0); return b }()) {
		t.Fatal("not deterministic")
	}
}

func TestOnAirAndOffset(t *testing.T) {
	at := func(s float64) time.Time { return start.Add(time.Duration(s * float64(time.Second))) }
	programmes := []Programme{{SceneID: 1, Start: at(0), End: at(60)}, {SceneID: 2, Start: at(65), End: at(100)}}
	cases := []struct {
		at            float64
		current, next int
	}{{-1, -1, 0}, {0, 0, 1}, {59.9, 0, 1}, {60, -1, 1}, {64.9, -1, 1}, {65, 1, 2}, {100, -1, 2}}
	for _, c := range cases {
		if current, next := OnAir(programmes, at(c.at)); current != c.current || next != c.next {
			t.Errorf("OnAir(%v) = %d, %d, want %d, %d", c.at, current, next, c.current, c.next)
		}
	}
	for s, want := range map[float64]time.Duration{-5: 0, 0: 0, 12.5: 12500 * time.Millisecond, 60: time.Minute, 90: time.Minute} {
		if got := programmes[0].Offset(at(s)); got != want {
			t.Errorf("Offset(%v) = %s, want %s", s, got, want)
		}
	}
}
