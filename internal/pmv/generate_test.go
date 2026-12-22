package pmv

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// grid is a regular rhythm at bpm with a calm, a build and a drop section, twice.
func grid(bpm, duration float64) Rhythm {
	r := Rhythm{BPM: bpm, BeatsPerBar: 4}
	for t := 0.25; t < duration; t += 60 / bpm {
		r.Beats = append(r.Beats, round3(t))
	}
	kinds := []string{"calm", "build", "drop", "calm", "build", "drop"}
	size := duration / float64(len(kinds))
	for i, k := range kinds {
		r.Sections = append(r.Sections, Section{ID: fmt.Sprintf("s%d", i), Start: float64(i) * size, End: float64(i+1) * size, Kind: k, Energy: 0.5})
	}
	return r
}

func pool(scenes, perScene int) []Candidate {
	var out []Candidate
	for s := 1; s <= scenes; s++ {
		for m := 0; m < perScene; m++ {
			start := 60 + float64(m)*60
			out = append(out, Candidate{
				SceneID: uint(s), MarkerID: uint(s*100 + m), Label: fmt.Sprintf("label %d", m), Start: start, End: start + 30,
				SceneDuration: 1200, Strength: float64((s*7+m*13)%100) / 100, Width: 1920, Height: 1080, Direct: true,
			})
		}
	}
	return out
}

func generate(t *testing.T, in Input) ([]Cut, Stats) {
	t.Helper()
	cuts, stats, err := Generate(in)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	clean, err := NormalizeCuts(cuts, in.Duration, in.MaxCuts)
	if err != nil {
		t.Fatalf("invalid edit: %v", err)
	}
	if !reflect.DeepEqual(clean, cuts) {
		t.Fatal("a generated edit should already be normalized")
	}
	return cuts, stats
}

func input(seed uint32) Input {
	s := DefaultSettings()
	s.Seed = seed
	return Input{Duration: 180, Rhythm: grid(120, 180), Candidates: pool(40, 3), Settings: s}
}

func TestGenerateIsReproducible(t *testing.T) {
	a, _ := generate(t, input(7))
	in := input(7)
	rand.New(rand.NewPCG(1, 1)).Shuffle(len(in.Candidates), func(i, j int) {
		in.Candidates[i], in.Candidates[j] = in.Candidates[j], in.Candidates[i]
	})
	b, _ := generate(t, in)
	if !reflect.DeepEqual(a, b) {
		t.Error("the same seed should give the same edit whatever the order of the pool")
	}
	c, _ := generate(t, input(8))
	if reflect.DeepEqual(a, c) {
		t.Error("another seed should give another edit")
	}
}

func TestGenerateCutsOnTheBeat(t *testing.T) {
	in := input(3)
	cuts, _ := generate(t, in)
	for i, c := range cuts[1:] {
		best := math.Inf(1)
		for k, b := range in.Rhythm.Beats {
			best = math.Min(best, math.Abs(b-c.Start))
			if k > 0 {
				best = math.Min(best, math.Abs((b+in.Rhythm.Beats[k-1])/2-c.Start))
			}
		}
		if best > 0.002 {
			t.Errorf("cut %d at %.3f is %.3f s off the beat", i+1, c.Start, best)
		}
	}
	for _, s := range in.Rhythm.Sections[1:] {
		found := false
		for _, c := range cuts {
			found = found || math.Abs(c.Start-s.Start) <= 0.26
		}
		if !found {
			t.Errorf("no cut at the start of the section at %.1f", s.Start)
		}
	}
}

func TestGenerateFollowsTheMusic(t *testing.T) {
	in := input(5)
	cuts, _ := generate(t, in)
	length, n, strength := map[string]float64{}, map[string]float64{}, map[string]float64{}
	byMarker := map[uint]float64{}
	for _, c := range in.Candidates {
		byMarker[c.MarkerID] = c.Strength
	}
	for _, c := range cuts {
		s, _ := sectionAt(in.Rhythm, c.Start+0.3)
		length[s.Kind] += c.Length()
		strength[s.Kind] += byMarker[c.MarkerID]
		n[s.Kind]++
	}
	calm, build, drop := length["calm"]/n["calm"], length["build"]/n["build"], length["drop"]/n["drop"]
	if !(calm > 1.4*build && build > 1.4*drop) {
		t.Errorf("average shots calm %.2f, build %.2f, drop %.2f", calm, build, drop)
	}
	if strength["drop"]/n["drop"] < strength["calm"]/n["calm"]+0.2 {
		t.Errorf("strength on drops %.2f, on calm parts %.2f", strength["drop"]/n["drop"], strength["calm"]/n["calm"])
	}
}

func TestGenerateVariety(t *testing.T) {
	cuts, stats := generate(t, input(11))
	uses := map[uint]int{}
	for i, c := range cuts {
		if i > 0 && cuts[i-1].SceneID == c.SceneID {
			t.Errorf("cut %d uses the scene of the previous one", i)
		}
		uses[c.SceneID]++
	}
	if stats.Scenes != 40 {
		t.Errorf("%d scenes used of 40", stats.Scenes)
	}
	for id, n := range uses {
		if float64(n) > 2.5*float64(len(cuts))/40 {
			t.Errorf("scene %d used %d times in %d cuts", id, n, len(cuts))
		}
	}
	// Two scenes: they alternate. One: it is used all along, at different places.
	in := input(1)
	in.Candidates = pool(2, 3)
	cuts, _ = generate(t, in)
	for i := 1; i < len(cuts); i++ {
		if cuts[i].SceneID == cuts[i-1].SceneID {
			t.Fatalf("cut %d repeats the scene with two scenes available", i)
		}
	}
	in.Candidates = pool(1, 3)
	if _, stats = generate(t, in); stats.Scenes != 1 || stats.Moments != 3 {
		t.Errorf("one scene: %+v", stats)
	}
}

func TestGenerateShotLengths(t *testing.T) {
	in := input(2)
	in.Settings.MinShot, in.Settings.MaxShot = 0.9, 3
	cuts, _ := generate(t, in)
	for i, c := range cuts {
		// The end of a section or of the music may stretch a cut by less than one shot
		if c.Length() < 0.9-0.01 || c.Length() > 3+0.9+0.01 {
			t.Errorf("cut %d lasts %.2f s", i, c.Length())
		}
	}
	in = input(2)
	in.MaxCuts = 20
	cuts, stats := generate(t, in)
	if len(cuts) > 20 || !stats.Slowed {
		t.Errorf("%d cuts for a maximum of 20 (slowed %v)", len(cuts), stats.Slowed)
	}
}

func TestGenerateKeepsLockedCuts(t *testing.T) {
	in := input(4)
	cuts, _ := generate(t, in)
	for _, i := range []int{0, 5, 6, len(cuts) - 1} {
		cuts[i].Locked, cuts[i].Fit = true, FitCrop
		in.Locked = append(in.Locked, cuts[i])
	}
	in.Settings.Seed = 99
	again, _ := generate(t, in)
	kept := 0
	for i, c := range again {
		for _, l := range in.Locked {
			if c.ID == l.ID {
				kept++
				if c != l {
					t.Errorf("locked cut changed: %+v -> %+v", l, c)
				}
			}
		}
		if i > 0 && again[i-1].SceneID == c.SceneID {
			t.Errorf("cut %d repeats the scene of its neighbour", i)
		}
	}
	if kept != len(in.Locked) {
		t.Errorf("%d locked cuts kept of %d", kept, len(in.Locked))
	}
}

func TestGenerateThemeOrder(t *testing.T) {
	in := input(6)
	in.Candidates = pool(60, 3)
	in.Settings.Order = OrderTheme
	in.Settings.LabelOrder = []string{"Label 0", "label 1", "label 2"}
	cuts, _ := generate(t, in)
	wrong := 0
	for _, c := range cuts {
		third := min(2, int((c.Start+c.End)/2/in.Duration*3))
		if c.Label != fmt.Sprintf("label %d", third) {
			wrong++
		}
	}
	if wrong > len(cuts)/10 {
		t.Errorf("%d cuts of %d out of the thematic order", wrong, len(cuts))
	}
}

func TestGeneratePreferences(t *testing.T) {
	in := input(9)
	in.Candidates = pool(100, 3)
	for i := range in.Candidates {
		in.Candidates[i].Direct = in.Candidates[i].SceneID%2 == 0
		if in.Candidates[i].SceneID > 30 {
			in.Candidates[i].Width, in.Candidates[i].Height = 1080, 1920
		}
	}
	_, stats := generate(t, in)
	if stats.Conversions > stats.Cuts/10 {
		t.Errorf("%d conversions in %d cuts while half of the pool plays directly", stats.Conversions, stats.Cuts)
	}
	in.Settings.Orientation = OrientationPortrait
	cuts, _ := generate(t, in)
	for _, c := range cuts {
		if c.SceneID <= 30 {
			t.Fatalf("landscape scene %d in a portrait edit", c.SceneID)
		}
	}
	in.Candidates = pool(4, 2)
	if _, stats = generate(t, in); !stats.OrientationIgnored {
		t.Error("a pool without portrait videos should be used anyway, with a warning")
	}
}

func TestGenerateShortSources(t *testing.T) {
	in := input(1)
	for i := range in.Candidates {
		in.Candidates[i].End = in.Candidates[i].Start + 0.6
	}
	if _, stats := generate(t, in); stats.Stretched == 0 {
		t.Error("cuts longer than their marker should be counted")
	}
	for i := range in.Candidates {
		in.Candidates[i].Start, in.Candidates[i].End, in.Candidates[i].SceneDuration = 0, 0.2, 0.2
	}
	if _, _, err := Generate(in); err != ErrNoCandidates {
		t.Errorf("scenes shorter than the cuts: %v", err)
	}
	in.Candidates = nil
	if _, _, err := Generate(in); err != ErrNoCandidates {
		t.Errorf("empty pool: %v", err)
	}
}

func TestGenerateWithoutBeats(t *testing.T) {
	in := input(1)
	in.Rhythm = Rhythm{BeatsPerBar: 4}
	cuts, _ := generate(t, in)
	for _, c := range cuts {
		if c.Length() > in.Settings.MaxShot+in.Settings.MinShot+0.01 {
			t.Errorf("a cut lasts %.1f s", c.Length())
		}
	}
}

func TestAlternatives(t *testing.T) {
	in := input(12)
	cuts, _ := generate(t, in)
	alts, err := Alternatives(in, cuts, 4, 6, 0)
	if err != nil || len(alts) != 6 {
		t.Fatalf("%d alternatives, %v", len(alts), err)
	}
	seen := map[string]bool{}
	for _, a := range alts {
		if a.SceneID == cuts[3].SceneID || a.SceneID == cuts[5].SceneID || a.MarkerID == cuts[4].MarkerID {
			t.Errorf("unwanted alternative %+v", a)
		}
		if a.Start != cuts[4].Start || a.End != cuts[4].End || math.Abs(a.Out-a.In-a.Length()) > 0.002 {
			t.Errorf("alternative of another length: %+v", a)
		}
		seen[a.ID] = true
	}
	if len(seen) != 6 {
		t.Error("the alternatives need distinct ids")
	}
	more, _ := Alternatives(in, cuts, 4, 6, 1)
	if reflect.DeepEqual(alts, more) {
		t.Error("another variant should propose something else")
	}
}

func TestSceneWindows(t *testing.T) {
	heat := make([]int32, 100)
	for i := range heat {
		heat[i] = 1000
	}
	heat[70], heat[71] = 9000, 8000
	w := SceneWindows(1000, heat, []float64{850}, 5)
	if len(w) != 5 {
		t.Fatalf("%d windows", len(w))
	}
	if w[0].Strength != 1 || w[0].Start > 850 || w[0].End < 850 {
		t.Errorf("the O comes first: %+v", w[0])
	}
	if w[1].Start != 700 || w[1].End != 720 || w[1].Strength < 0.9 {
		t.Errorf("then the replayed part: %+v", w[1])
	}
	for i, a := range w {
		if a.Start < 0 || a.End > 1000 || a.End <= a.Start {
			t.Errorf("window %d out of the scene: %+v", i, a)
		}
	}
	if w = SceneWindows(12, nil, nil, 5); len(w) != 1 || w[0].End != 12 {
		t.Errorf("short scene: %+v", w)
	}
	if SceneWindows(0, nil, nil, 5) != nil {
		t.Error("a scene of unknown length has no window")
	}
}

func TestMarkerStrength(t *testing.T) {
	heat := make([]int32, 100)
	heat[10] = 5000
	plain := MarkerStrength(500, 530, 1000, heat, nil, 0)
	replayed := MarkerStrength(100, 109, 1000, heat, nil, 0)
	if !(plain < replayed && replayed < 1) || MarkerStrength(500, 530, 1000, heat, []float64{535}, 1) != 1 {
		t.Errorf("plain %.2f, replayed %.2f", plain, replayed)
	}
	if MarkerStrength(500, 530, 0, nil, nil, 2) <= 0.5 {
		t.Error("an O on the scene counts")
	}
}

func TestNormalizeCuts(t *testing.T) {
	ok := []Cut{
		{ID: "a", SceneID: 1, In: 10, Out: 12.004, Start: 0, End: 2},
		{ID: "b", SceneID: 2, In: 5, Out: 8, Start: 2.004, End: 5.004, Fit: "wat"},
	}
	out, err := NormalizeCuts(ok, 5, 10)
	if err != nil {
		t.Fatal(err)
	}
	if out[1].Start != 2 || out[1].End != 5 || out[1].Out != 8 || out[1].Fit != "" || out[0].Out != 12 {
		t.Errorf("not repaired: %+v", out)
	}
	if out, err = NormalizeCuts(nil, 5, 10); err != nil || len(out) != 0 {
		t.Errorf("empty edit: %v %v", out, err)
	}
	bad := map[string]func(c []Cut) []Cut{
		"hole":        func(c []Cut) []Cut { c[1].Start = 2.5; return c },
		"same id":     func(c []Cut) []Cut { c[1].ID = "a"; return c },
		"bad id":      func(c []Cut) []Cut { c[1].ID = "<b>"; return c },
		"no scene":    func(c []Cut) []Cut { c[0].SceneID = 0; return c },
		"negative":    func(c []Cut) []Cut { c[0].In = -1; return c },
		"nan":         func(c []Cut) []Cut { c[0].In = math.NaN(); return c },
		"source":      func(c []Cut) []Cut { c[0].Out = 20; return c },
		"unfinished":  func(c []Cut) []Cut { return c[:1] },
		"too many":    func(c []Cut) []Cut { return append(c, make([]Cut, 10)...) },
		"empty cut":   func(c []Cut) []Cut { c[0].End, c[0].Out, c[1].Start = 0, 10, 0; return c },
		"goes beyond": func(c []Cut) []Cut { c[1].End, c[1].Out = 7, 10; return c },
	}
	for name, change := range bad {
		if _, err := NormalizeCuts(change(append([]Cut(nil), ok...)), 5, 10); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNormalizeRhythm(t *testing.T) {
	r := grid(120, 60)
	r.Downbeat = 9
	out, err := NormalizeRhythm(r, 60)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Edited || out.Downbeat != 1 || out.Sections[5].End != 60 {
		t.Errorf("%+v", out)
	}
	bad := map[string]func(r *Rhythm){
		"no beat":         func(r *Rhythm) { r.Beats = nil },
		"order":           func(r *Rhythm) { r.Beats[3] = r.Beats[1] },
		"outside":         func(r *Rhythm) { r.Beats[len(r.Beats)-1] = 61 },
		"no section":      func(r *Rhythm) { r.Sections = nil },
		"kind":            func(r *Rhythm) { r.Sections[0].Kind = "chorus" },
		"section hole":    func(r *Rhythm) { r.Sections[1].Start += 2 },
		"section missing": func(r *Rhythm) { r.Sections = r.Sections[:5] },
		"section id":      func(r *Rhythm) { r.Sections[1].ID = r.Sections[0].ID },
	}
	for name, change := range bad {
		r := grid(120, 60)
		change(&r)
		if _, err := NormalizeRhythm(r, 60); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSettingsNormalized(t *testing.T) {
	if got := (Settings{}).Normalized(); got.Pace != DefaultSettings().Pace || got.Fit != FitBlur || got.Order != OrderIntensity {
		t.Errorf("zero settings: %+v", got)
	}
	s := DefaultSettings()
	s.Pace.Drop, s.MinShot, s.MaxShot, s.Mix.Music, s.Effects.Strength = 1000, 5, 1, 300, -4
	s.LabelOrder = append([]string{" a ", ""}, strings.Split(strings.Repeat("x,", 200), ",")...)
	s.Mix.Sections = map[string]MixLevel{"drop": {Music: 50, Original: 120}, strings.Repeat("x", 40): {}}
	got := s.Normalized()
	if got.Pace.Drop != 32 || got.MaxShot != 5 || got.Mix.Music != 100 || got.Effects.Strength != 0 || got.LabelOrder[0] != "a" || len(got.LabelOrder) != maxLabelOrder {
		t.Errorf("%+v", got)
	}
	if len(got.Mix.Sections) != 1 || got.Mix.Sections["drop"] != (MixLevel{Music: 50, Original: 100}) {
		t.Errorf("mix: %+v", got.Mix)
	}
	b, _ := json.Marshal(got.Mix)
	if !strings.HasPrefix(string(b), `{"music":100,"original":0,"sections":`) {
		t.Errorf("mix json %s", b)
	}
}

func BenchmarkGenerate(b *testing.B) {
	in := input(1)
	in.Candidates = pool(1000, 3)
	in.Settings.Pace = Pace{Calm: 1, Build: 1, Drop: 1}
	in.Duration, in.Rhythm = 600, grid(140, 600)
	for i := 0; i < b.N; i++ {
		if _, _, err := Generate(in); err != nil {
			b.Fatal(err)
		}
	}
}
