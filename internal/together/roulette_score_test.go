package together

import (
	"math"
	"reflect"
	"testing"

	"goonhub/internal/data"
)

func items(pairs ...float64) []data.TasteItem {
	out := make([]data.TasteItem, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, data.TasteItem{ID: uint(pairs[i]), Weight: pairs[i+1]})
	}
	return out
}

func ids(list []data.TasteItem) []uint {
	out := make([]uint, len(list))
	for i, it := range list {
		out[i] = it.ID
	}
	return out
}

func TestTasteOfWeighsTagsByRarity(t *testing.T) {
	// Tag 1 is on every scene of the library, tag 2 on a few: the same count weighs less for
	// the common tag
	p := data.TasteProfile{
		Scenes: []uint{10, 11},
		Tags: []data.TasteItem{
			{ID: 1, Name: "HD", Weight: 4, DF: 1000},
			{ID: 2, Name: "Rare", Weight: 4, DF: 10},
			{ID: 3, Name: "Mid", Weight: 1, DF: 10},
		},
		Actors: items(7, 6, 8, 3),
	}
	ta := tasteOf(p, 1000, 10, 10)
	if !near(ta.tags[2], 1) || ta.tags[1] >= ta.tags[3] || ta.tags[3] >= ta.tags[2] {
		t.Fatalf("tag weights: %v", ta.tags)
	}
	if !near(ta.actors[7], 1) || !near(ta.actors[8], 0.5) {
		t.Fatalf("actor weights: %v", ta.actors)
	}
	if !ta.scenes[10] || !ta.scenes[11] {
		t.Fatalf("scenes: %v", ta.scenes)
	}
	// Cut to the limit, ties by ID
	ta = tasteOf(data.TasteProfile{Actors: items(5, 1, 3, 1, 4, 2)}, 1000, 10, 2)
	if len(ta.actors) != 2 || !near(ta.actors[4], 1) || !near(ta.actors[3], 0.5) {
		t.Fatalf("cut actors: %v", ta.actors)
	}
}

func TestSharedTasteIntersectionAndUnion(t *testing.T) {
	alice := data.TasteProfile{UserID: 1, Scenes: []uint{100, 101},
		Tags:   []data.TasteItem{{ID: 1, Name: "a", Weight: 4, DF: 10}, {ID: 2, Name: "b", Weight: 2, DF: 10}, {ID: 3, Name: "c", Weight: 1, DF: 10}},
		Actors: []data.TasteItem{{ID: 50, Name: "x", Weight: 2}, {ID: 51, Name: "y", Weight: 1}}}
	bob := data.TasteProfile{UserID: 2, Scenes: []uint{101},
		Tags:   []data.TasteItem{{ID: 1, Name: "a", Weight: 1, DF: 10}, {ID: 2, Name: "b", Weight: 2, DF: 10}, {ID: 4, Name: "d", Weight: 3, DF: 10}},
		Actors: []data.TasteItem{{ID: 50, Name: "x", Weight: 1}}}
	empty := data.TasteProfile{UserID: 3}

	// Tags 1 and 2 and actor 50 are shared: three items, the intersection is used. The
	// member without any taste does not narrow it.
	s := sharedTasteOf([]data.TasteProfile{alice, bob, empty}, 1000, 10, 10, 3)
	if s.mode != tasteShared {
		t.Fatalf("mode %q", s.mode)
	}
	if got := ids(s.tags); !reflect.DeepEqual(got, []uint{2, 1}) {
		t.Fatalf("shared tags %v", s.tags)
	}
	// Weight: the lowest of the members' normalized weights
	if !near(s.tags[0].Weight, 0.5) || !near(s.tags[1].Weight, 1.0/3) || s.tags[0].Name != "b" {
		t.Fatalf("shared tag weights %+v", s.tags)
	}
	if got := ids(s.actors); !reflect.DeepEqual(got, []uint{50}) || !near(s.actors[0].Weight, 1) || s.actors[0].Name != "x" {
		t.Fatalf("shared actors %+v", s.actors)
	}
	// Seed scenes: 101 liked by both comes first
	if got := ids(s.scenes); !reflect.DeepEqual(got, []uint{101, 100}) || !near(s.scenes[0].Weight, 1) || !near(s.scenes[1].Weight, 0.5) {
		t.Fatalf("seed scenes %+v", s.scenes)
	}

	// Asking for more in common than they share: the union (mean weight, missing counts 0)
	s = sharedTasteOf([]data.TasteProfile{alice, bob}, 1000, 10, 10, 4)
	if s.mode != tasteUnion {
		t.Fatalf("mode %q", s.mode)
	}
	if got := ids(s.tags); !reflect.DeepEqual(got, []uint{1, 2, 4, 3}) {
		t.Fatalf("union tags %+v", s.tags)
	}
	if !near(s.tags[2].Weight, 0.5) {
		t.Fatalf("union weight of a tag only bob has: %+v", s.tags[2])
	}

	// Nobody with a taste: random scenes
	if s := sharedTasteOf([]data.TasteProfile{empty}, 1000, 10, 10, 3); s.mode != tasteNone || len(s.tags) != 0 {
		t.Fatalf("no taste: %+v", s)
	}
	// One member: their own taste, as the shared one
	if s := sharedTasteOf([]data.TasteProfile{alice}, 1000, 10, 10, 3); s.mode != tasteShared || len(s.tags) != 3 {
		t.Fatalf("one member: %+v", s)
	}
	// Same input, same output (deterministic despite the maps)
	a := sharedTasteOf([]data.TasteProfile{alice, bob}, 1000, 10, 10, 4)
	for i := 0; i < 20; i++ {
		if b := sharedTasteOf([]data.TasteProfile{alice, bob}, 1000, 10, 10, 4); !reflect.DeepEqual(a, b) {
			t.Fatal("shared taste is not deterministic")
		}
	}
}

func TestQueryTagsAddsIncludedTags(t *testing.T) {
	s := sharedTaste{tags: items(1, 1, 2, 0.5, 3, 0.4), df: map[uint]int{1: 10, 2: 10, 3: 300}, live: 1000}
	got := s.queryTags([]uint{2, 9})
	// Tag 3 is on 30 % of the library: it scores but does not find candidates
	if len(got) != 3 || got[0].ID != 1 || got[1].Weight != 0.5 || got[2].ID != 9 || got[2].Weight != includeTagWeight {
		t.Fatalf("query tags %+v", got)
	}
	// An included common tag is searched
	if got := s.queryTags([]uint{3}); len(got) != 3 || got[2].ID != 3 {
		t.Fatalf("included common tag %+v", got)
	}
}

func TestScoreCandidate(t *testing.T) {
	s := sharedTaste{tags: items(1, 1, 2, 0.5), actors: items(50, 1)}
	base := data.RouletteCandidate{SceneID: 1}
	if got := scoreCandidate(s, base, 2); !near(got, scoreBase) {
		t.Fatalf("no match: %v", got)
	}
	tagged := data.RouletteCandidate{SceneID: 2, TagIDs: []uint{1, 2, 2}}
	if got := scoreCandidate(s, tagged, 2); !near(got, scoreBase+1.5) {
		t.Fatalf("tags (duplicates counted once): %v", got)
	}
	actor := data.RouletteCandidate{SceneID: 3, ActorIDs: []uint{50}}
	if got := scoreCandidate(s, actor, 2); !near(got, scoreBase+scoreActorWeight) {
		t.Fatalf("actor: %v", got)
	}
	liked := data.RouletteCandidate{SceneID: 4, Likes: 1, Ratings: 2, RatingSum: 10}
	if got := scoreCandidate(s, liked, 2); !near(got, scoreBase+scoreLikeWeight/2+scoreRatingWeight) {
		t.Fatalf("liked and rated 5: %v", got)
	}
	watched := data.RouletteCandidate{SceneID: 5, TagIDs: []uint{1}, Watched: 2}
	if got := scoreCandidate(s, watched, 2); !near(got, scoreBase+1-scoreWatchedMalus) {
		t.Fatalf("watched by everyone: %v", got)
	}
	disliked := data.RouletteCandidate{SceneID: 6, Ratings: 1, RatingSum: 1}
	if got := scoreCandidate(s, disliked, 2); got != scoreFloor {
		t.Fatalf("disliked: %v", got)
	}
	// Caps: many matching tags do not outweigh everything
	many := sharedTaste{tags: items(1, 1, 2, 1, 3, 1, 4, 1, 5, 1)}
	if got := scoreCandidate(many, data.RouletteCandidate{TagIDs: []uint{1, 2, 3, 4, 5}}, 1); !near(got, scoreBase+scoreTagCap) {
		t.Fatalf("tag cap: %v", got)
	}
}

func TestRankCandidatesIsDeterministic(t *testing.T) {
	s := sharedTaste{tags: items(1, 1)}
	cands := []data.RouletteCandidate{
		{SceneID: 9},
		{SceneID: 3, TagIDs: []uint{1}},
		{SceneID: 7},
		{SceneID: 3, TagIDs: []uint{1}}, // twice: kept once
		{SceneID: 5, TagIDs: []uint{1}},
	}
	got := rankCandidates(s, cands, 1)
	var order []uint
	for _, c := range got {
		order = append(order, c.SceneID)
	}
	if !reflect.DeepEqual(order, []uint{3, 5, 7, 9}) {
		t.Fatalf("ranking %v", order)
	}
}

func TestPickWeighted(t *testing.T) {
	ranked := []scoredCandidate{{score: 3}, {score: 1}, {score: 1}, {score: 100}}
	cases := []struct {
		pool int
		u    float64
		want int
	}{
		{3, 0, 0},
		{3, 0.59, 0},  // 0.59 * 5 = 2.95 < 3
		{3, 0.61, 1},  // 3.05
		{3, 0.99, 2},  // 4.95
		{3, 1, 0},     // out of range: treated as 0
		{3, -0.5, 0},  // idem
		{0, 0.5, 3},   // no pool limit: the 100 dominates
		{10, 0.02, 0}, // pool larger than the list
		{3, math.NaN(), 0},
	}
	for _, c := range cases {
		if got := pickWeighted(ranked, c.pool, c.u); got != c.want {
			t.Errorf("pool %d u %v: got %d, want %d", c.pool, c.u, got, c.want)
		}
	}
	if got := pickWeighted(nil, 3, 0.5); got != -1 {
		t.Fatalf("empty: %d", got)
	}
}

func TestBuildReel(t *testing.T) {
	var pool []scoredCandidate
	for i := uint(1); i <= 20; i++ {
		pool = append(pool, scoredCandidate{RouletteCandidate: data.RouletteCandidate{SceneID: i, Title: "s"}, score: 1})
	}
	seq := []float64{0.3, 0.9, 0.1, 0.5, 0.7, 0.2, 0.8, 0.4, 0.6, 0.05}
	i := 0
	rnd := func() float64 { v := seq[i%len(seq)]; i++; return v }
	winner := pool[4]
	reel, at := buildReel(pool, winner, 12, rnd)
	if len(reel) != 12 || reel[at].SceneID != winner.SceneID || at < 6 {
		t.Fatalf("reel %+v winner at %d", reel, at)
	}
	seen := map[uint]bool{}
	for _, c := range reel {
		if seen[c.SceneID] {
			t.Fatalf("scene %d twice in the reel", c.SceneID)
		}
		seen[c.SceneID] = true
	}
	// A pool smaller than the reel: every scene once, the winner included
	reel, at = buildReel(pool[:3], pool[0], 12, rnd)
	if len(reel) != 3 || reel[at].SceneID != 1 {
		t.Fatalf("small reel %+v at %d", reel, at)
	}
	// Only the winner
	reel, at = buildReel(nil, pool[0], 12, rnd)
	if len(reel) != 1 || at != 0 {
		t.Fatalf("single reel %+v at %d", reel, at)
	}
}

func TestReasonsNameSharedTagsAndActors(t *testing.T) {
	s := sharedTaste{
		tags:   []data.TasteItem{{ID: 1, Name: "a", Weight: 1}, {ID: 2, Name: "b", Weight: 0.9}, {ID: 3, Name: "c", Weight: 0.8}, {ID: 4, Name: "d", Weight: 0.7}},
		actors: []data.TasteItem{{ID: 7, Name: "x", Weight: 1}, {ID: 8, Name: "y", Weight: 0.5}, {ID: 9, Name: "z", Weight: 0.4}},
	}
	tags, actors := s.reasons(data.RouletteCandidate{TagIDs: []uint{4, 2, 3, 1}, ActorIDs: []uint{9, 8}})
	if !reflect.DeepEqual(tags, []string{"a", "b", "c"}) || !reflect.DeepEqual(actors, []string{"y", "z"}) {
		t.Fatalf("reasons %v %v", tags, actors)
	}
}
