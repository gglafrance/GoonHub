package core

import (
	"testing"
	"time"

	"goonhub/internal/data"
)

// tl builds the input of a tracklist: scenes, then passages.
type tl struct {
	scenes   map[uint]data.SegmentScene
	segments []data.SceneSegment
}

func newTL() *tl { return &tl{scenes: map[uint]data.SegmentScene{}} }

func (t *tl) scene(id uint, duration int, opts ...func(*data.SegmentScene)) *tl {
	s := data.SegmentScene{ID: id, Duration: duration, Width: 1280, Height: 720, Type: data.SceneTypeStandard}
	for _, o := range opts {
		o(&s)
	}
	t.scenes[id] = s
	return t
}

func ofType(v string) func(*data.SegmentScene) { return func(s *data.SegmentScene) { s.Type = v } }
func said(v bool) func(*data.SegmentScene) {
	return func(s *data.SegmentScene) { s.IsCompilation = &v }
}
func height(h int) func(*data.SegmentScene) {
	return func(s *data.SegmentScene) { s.Width, s.Height = h*16/9, h }
}

// match adds a passage: a from as to ae is b from bs.
func (t *tl) match(a uint, as, ae float64, b uint, bs float64) *tl {
	s := data.SceneSegment{ID: uint(len(t.segments) + 1), SceneAID: a, AStart: as, AEnd: ae, SceneBID: b, BStart: bs, BEnd: bs + ae - as,
		MatchType: "audio", Confidence: 0.9}
	if a > b {
		s = flipSegment(s)
	}
	t.segments = append(t.segments, s)
	return t
}

func (t *tl) of(id uint) *Tracklist {
	return buildTracklist(tracklistInput{sceneID: id, scenes: t.scenes, segments: t.segments, copyCoverage: 0.85})
}

// compilation: scene 100 (600 s) uses four long scenes, one of them twice.
func compilation() *tl {
	return newTL().scene(100, 600).scene(1, 1800).scene(2, 1200).scene(3, 2400).scene(4, 900).
		match(100, 0, 100, 1, 300).match(100, 100, 220, 2, 50).match(100, 280, 400, 3, 1000).match(100, 404, 500, 1, 900).match(100, 500, 540, 4, 10)
}

func TestTracklistOfACompilation(t *testing.T) {
	got := compilation().of(100)
	want := []uint{1, 2, 3, 1, 4}
	if len(got.Entries) != len(want) {
		t.Fatalf("entries = %+v", got.Entries)
	}
	for i, e := range got.Entries {
		if e.Scene.ID != want[i] {
			t.Errorf("entry %d is scene %d, want %d", i, e.Scene.ID, want[i])
		}
	}
	if e := got.Entries[2]; e.Start != 280 || e.SceneStart != 1000 {
		t.Errorf("third entry = %+v", e)
	}
	// 220-280 and 540-600 are unknown, the 4 s transition is not a part
	if len(got.Gaps) != 2 || got.Parts != 7 || got.Gaps[0] != (TracklistGap{220, 280}) || got.Gaps[1] != (TracklistGap{540, 600}) {
		t.Errorf("gaps = %+v, parts %d", got.Gaps, got.Parts)
	}
	if got.CoveredSeconds != 476 || len(got.Appearances) != 0 || len(got.Shared) != 0 {
		t.Errorf("covered %v, %d appearances, %d shared", got.CoveredSeconds, len(got.Appearances), len(got.Shared))
	}
}

func TestTracklistOfAnOriginal(t *testing.T) {
	got := compilation().of(1)
	if len(got.Entries) != 0 || len(got.Shared) != 0 || len(got.Appearances) != 1 {
		t.Fatalf("tracklist = %+v", got)
	}
	a := got.Appearances[0]
	if a.Scene.ID != 100 || len(a.Passages) != 2 || a.Passages[0].SceneStart != 0 || a.Passages[1].SceneStart != 404 || a.Passages[1].Start != 900 {
		t.Errorf("appearance = %+v", a)
	}
}

func TestTracklistFoldsCopies(t *testing.T) {
	c := compilation()
	// 5 is a better file of scene 2, 101 another file of the compilation, 102 a copy of scene 1
	c.scene(5, 1200, height(1080)).match(2, 0, 1200, 5, 0).match(100, 100, 220, 5, 50)
	c.scene(101, 600, height(480)).match(100, 0, 600, 101, 0)
	for _, s := range append([]data.SceneSegment(nil), c.segments...) {
		if s.SceneBID == 100 {
			c.match(101, s.BStart, s.BEnd, s.SceneAID, s.AStart)
		}
	}
	c.scene(102, 1800).match(1, 0, 1800, 102, 0)

	got := c.of(100)
	if len(got.Entries) != 5 || len(got.Appearances) != 0 || len(got.Shared) != 0 {
		t.Fatalf("%d entries, %d appearances, %d shared", len(got.Entries), len(got.Appearances), len(got.Shared))
	}
	if e := got.Entries[1]; e.Scene.ID != 5 || len(e.Copies) != 1 || e.Copies[0].Scene.ID != 2 || len(e.Alternatives) != 0 {
		t.Errorf("entry with a copy = %+v", e)
	}
	// Both files of the compilation are one line on the original
	orig := c.of(1)
	if len(orig.Appearances) != 1 || orig.Appearances[0].Scene.ID != 100 || len(orig.Appearances[0].Copies) != 1 {
		t.Errorf("appearances = %+v", orig.Appearances)
	}
	// A copy is never listed as an excerpt
	if len(orig.Shared) != 0 || len(orig.Entries) != 0 {
		t.Errorf("the copy is listed: %+v", orig)
	}
}

func TestTracklistKeepsAlternatives(t *testing.T) {
	c := compilation()
	c.scene(6, 1500).match(100, 110, 200, 6, 700)
	got := c.of(100)
	e := got.Entries[1]
	if len(got.Entries) != 5 || e.Scene.ID != 2 || len(e.Alternatives) != 1 || e.Alternatives[0].Scene.ID != 6 {
		t.Fatalf("entry = %+v", e)
	}
}

func TestTracklistDirection(t *testing.T) {
	cases := []struct {
		name     string
		build    *tl
		relation string // "" when a direction is expected
		entries  int
		appears  int
	}{
		{"excerpt with its own ending", newTL().scene(1, 60).scene(2, 1800).match(1, 0, 45, 2, 600), "", 1, 0},
		{"whole clip in a longer video: a teaser or a compilation", newTL().scene(1, 60).scene(2, 1800).match(1, 0, 60, 2, 600), TracklistContained, 0, 0},
		{"long video with one short clip inside", newTL().scene(1, 1800).scene(2, 60).match(1, 600, 660, 2, 0), TracklistContains, 0, 0},
		{"declared compilation", newTL().scene(1, 1800, ofType(data.SceneTypeCompilation)).scene(2, 60).match(1, 600, 660, 2, 0), "", 1, 0},
		{"declared compilation on the other side", newTL().scene(1, 60).scene(2, 1800, ofType(data.SceneTypePMV)).match(1, 0, 60, 2, 600), "", 0, 1},
		{"an editor said it is one", newTL().scene(1, 1800, said(true)).scene(2, 60).match(1, 600, 660, 2, 0), "", 1, 0},
		{"an editor said it is not one", newTL().scene(1, 300, said(false)).scene(2, 60).scene(3, 60).scene(4, 60).
			match(1, 0, 60, 2, 0).match(1, 60, 120, 3, 0).match(1, 120, 180, 4, 0), TracklistContains, 0, 0},
		{"two long videos with a common passage", newTL().scene(1, 1800).scene(2, 1500).match(1, 300, 400, 2, 700), TracklistPartial, 0, 0},
		{"full clips one after the other", newTL().scene(1, 300).scene(2, 60).scene(3, 60).scene(4, 60).
			match(1, 0, 60, 2, 0).match(1, 60, 120, 3, 0).match(1, 120, 180, 4, 0), "", 3, 0},
	}
	for _, c := range cases {
		got := c.build.of(1)
		if len(got.Entries) != c.entries || len(got.Appearances) != c.appears {
			t.Errorf("%s: %d entries, %d appearances", c.name, len(got.Entries), len(got.Appearances))
		}
		if c.relation == "" && len(got.Shared) != 0 || c.relation != "" && (len(got.Shared) == 0 || got.Shared[0].Relation != c.relation) {
			t.Errorf("%s: shared = %+v", c.name, got.Shared)
		}
	}
}

func TestTracklistIgnoresACommonIntro(t *testing.T) {
	got := newTL().scene(1, 1800).scene(2, 1500).match(1, 0, 12, 2, 1).of(1)
	if len(got.Shared)+len(got.Entries)+len(got.Appearances) != 0 {
		t.Errorf("a common intro is listed: %+v", got)
	}
}

// Every pair is seen the same way from both sides.
func TestTracklistBothSidesAgree(t *testing.T) {
	c := compilation()
	for _, id := range []uint{1, 2, 3, 4} {
		if got := c.of(id); len(got.Appearances) != 1 || got.Appearances[0].Scene.ID != 100 {
			t.Errorf("scene %d: %+v", id, got)
		}
	}
}

func TestTracklistOfAnUnknownScene(t *testing.T) {
	if got := buildTracklist(tracklistInput{sceneID: 9}); got.Entries == nil || got.Gaps == nil || got.Appearances == nil || got.Shared == nil {
		t.Errorf("lists must never be null: %+v", got)
	}
}

// What another match covers beyond the best one is a part too, not an unknown passage.
func TestTracklistKeepsWhatAnotherSourceCovers(t *testing.T) {
	c := newTL().scene(100, 300, said(true)).scene(1, 1800).scene(2, 1800).
		match(100, 0, 160, 1, 0).match(100, 60, 210, 2, 500).match(100, 210, 300, 1, 900)
	got := c.of(100)
	if len(got.Entries) != 3 || len(got.Gaps) != 0 {
		t.Fatalf("entries %+v, gaps %+v", got.Entries, got.Gaps)
	}
	if len(got.Entries[0].Alternatives) != 1 {
		t.Errorf("first entry = %+v", got.Entries[0])
	}
	if e := got.Entries[1]; e.Scene.ID != 2 || e.Start != 160 || e.End != 210 || e.SceneStart != 600 || e.SceneEnd != 650 {
		t.Errorf("second entry = %+v", e)
	}
}

func TestTracklistJoinsThePiecesOfAnExcerpt(t *testing.T) {
	cases := []struct {
		name    string
		build   *tl
		entries int
		gaps    int
	}{
		{"same excerpt with a hole", newTL().scene(9, 200, said(true)).scene(1, 1800).match(9, 0, 80, 1, 300).match(9, 95, 200, 1, 396), 1, 0},
		{"the source jumps", newTL().scene(9, 200, said(true)).scene(1, 1800).match(9, 0, 80, 1, 300).match(9, 81, 200, 1, 900), 2, 0},
		{"too far apart", newTL().scene(9, 200, said(true)).scene(1, 1800).match(9, 0, 80, 1, 300).match(9, 120, 200, 1, 420), 2, 1},
		{"another source in between", newTL().scene(9, 200, said(true)).scene(1, 1800).scene(2, 900).
			match(9, 0, 80, 1, 300).match(9, 80, 100, 2, 0).match(9, 100, 200, 1, 400), 3, 0},
	}
	for _, c := range cases {
		got := c.build.of(9)
		if len(got.Entries) != c.entries || len(got.Gaps) != c.gaps {
			t.Errorf("%s: %d entries, %d gaps: %+v", c.name, len(got.Entries), len(got.Gaps), got.Entries)
		}
		if c.entries == 1 {
			if e := got.Entries[0]; e.Start != 0 || e.End != 200 || e.SceneStart != 300 || e.SceneEnd != 501 || len(e.SegmentIDs) != 2 {
				t.Errorf("%s: %+v", c.name, e)
			}
		}
	}
}

// A compilation of 14 h 45 with 450 passages of 177 scenes, as one of the real library: many
// excerpts are cut in pieces, some have a copy or another candidate, some parts are unknown.
func TestTracklistOfAVeryLongCompilation(t *testing.T) {
	const duration, sources, excerpts = 53100, 177, 225
	c := newTL().scene(1000, duration)
	for id := uint(1); id <= sources; id++ {
		c.scene(id, 1500)
		c.match(id, 200, 500, 2000+id, 100).scene(2000+id, 2400) // the originals share things of their own
	}
	for i := 0; i < excerpts; i++ {
		at, id, from := float64(i*236), uint(i*50%sources+1), float64(100+i*3)
		c.match(1000, at, at+90, id, from).match(1000, at+98, at+200, id, from+98.5) // two pieces of one excerpt, then 36 s unknown
	}
	// Another file of the first source, and another candidate at the second place
	c.scene(500, 1500, height(1080)).match(1, 0, 1500, 500, 0).match(1000, 0, 200, 500, 100)
	c.scene(501, 3000).match(1000, 240, 320, 501, 1000)

	begin := time.Now()
	got := c.of(1000)
	if took := time.Since(begin); took > 5*time.Second { // a few ms, far more with the race detector
		t.Errorf("built in %v", took)
	}
	if len(got.Entries) != excerpts || len(got.Gaps) != excerpts || got.Parts != 2*excerpts {
		t.Fatalf("%d entries, %d gaps, %d parts", len(got.Entries), len(got.Gaps), got.Parts)
	}
	seen, at := map[uint]bool{}, 0.0
	for i, e := range got.Entries {
		seen[e.Scene.ID] = true
		if e.Start < at || e.length() != 200 {
			t.Fatalf("entry %d = %+v", i, e)
		}
		at = e.End
	}
	if len(seen) != sources+1 { // the first source is shown under its better file where that one matches
		t.Errorf("%d different sources", len(seen))
	}
	if e := got.Entries[0]; e.Scene.ID != 500 || len(e.Copies) != 1 || len(e.Alternatives) != 0 {
		t.Errorf("entry with a copy = %+v", e)
	}
	if e := got.Entries[1]; len(e.Alternatives) != 1 || e.Alternatives[0].Scene.ID != 501 {
		t.Errorf("entry with another candidate = %+v", e)
	}
	if len(got.Shared)+len(got.Appearances) != 0 {
		t.Errorf("%d shared, %d appearances", len(got.Shared), len(got.Appearances))
	}
}
