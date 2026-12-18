package data

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the roulette repository (Goon2gether roulette). It reuses the import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN, disposable) and fixtures.
func TestRouletteRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewRouletteRepository(db)
	suffix := f.tags[0].Name[len("import-a-"):]

	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	u1 := f.user.ID
	other := User{Username: "roulette-other-" + suffix, Password: "x", Role: "admin"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&other) })
	u2 := other.ID
	tagC := Tag{Name: "import-c-" + suffix}
	if err := db.Create(&tagC).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&tagC) })
	actorY := Actor{Name: "Roulette Actor " + suffix}
	if err := db.Create(&actorY).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&actorY) })
	tagA, tagB, actorX := f.tags[0].ID, f.tags[1].ID, f.actor.ID

	// Scenes S1..S6 (S6 in the trash, S7 without a thumbnail)
	durations := []int{100, 300, 300, 1000, 500, 300, 300}
	scenes := make([]*Scene, len(durations))
	for i, d := range durations {
		s := &Scene{Title: "Roulette " + string(rune('1'+i)), Duration: d, ThumbnailPath: "thumb.jpg",
			StoredPath: "/import-test/" + suffix + "/roulette-" + string(rune('1'+i)) + ".mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if i == 6 {
			s.ThumbnailPath = ""
		}
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
		scenes[i] = s
	}
	S := func(n int) uint { return scenes[n-1].ID }
	exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, S(6))
	for _, st := range [][2]uint{{S(1), tagA}, {S(1), tagB}, {S(2), tagA}, {S(3), tagC.ID}, {S(4), tagA}, {S(5), tagA}, {S(5), tagC.ID}, {S(6), tagA}, {S(7), tagA}} {
		exec(`INSERT INTO scene_tags (scene_id, tag_id) VALUES (?, ?)`, st[0], st[1])
	}
	for _, sa := range [][2]uint{{S(1), actorX}, {S(5), actorX}} {
		exec(`INSERT INTO scene_actors (scene_id, actor_id) VALUES (?, ?)`, sa[0], sa[1])
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	exec(`INSERT INTO user_scene_likes (user_id, scene_id, created_at) VALUES (?, ?, ?), (?, ?, ?), (?, ?, ?)`,
		u1, S(1), base, u1, S(2), base.Add(time.Hour), u1, S(6), base.Add(2*time.Hour))
	exec(`INSERT INTO user_scene_ratings (user_id, scene_id, rating, created_at, updated_at) VALUES
		(?, ?, 5.0, ?, ?), (?, ?, 4.5, ?, ?), (?, ?, 2.0, ?, ?)`,
		u2, S(2), base, base, u2, S(3), base.Add(time.Hour), base.Add(time.Hour), u2, S(4), base, base)
	exec(`INSERT INTO user_actor_likes (user_id, actor_id) VALUES (?, ?)`, u1, actorY.ID)
	exec(`INSERT INTO user_actor_ratings (user_id, actor_id, rating) VALUES (?, ?, 5.0)`, u2, actorX)
	exec(`INSERT INTO user_scene_watches (user_id, scene_id, watched_at) VALUES (?, ?, NOW()), (?, ?, NOW()), (?, ?, NOW()), (?, ?, NOW())`,
		u1, S(5), u2, S(5), u2, S(5), u1, S(4))

	// --- tastes ---
	profiles, live, err := repo.TasteProfiles([]uint{u1, u2}, TasteLimits{Scenes: 10, Tags: 10, Actors: 10, MinRating: 4})
	if err != nil || len(profiles) != 2 || live < 5 {
		t.Fatalf("profiles: %+v %d %v", profiles, live, err)
	}
	p1, p2 := profiles[0], profiles[1]
	// The trashed liked scene is left out; most recent first
	if !reflect.DeepEqual(p1.Scenes, []uint{S(2), S(1)}) {
		t.Fatalf("u1 scenes %v", p1.Scenes)
	}
	if len(p1.Tags) != 2 || p1.Tags[0].ID != tagA || p1.Tags[0].Weight != 2 || p1.Tags[0].DF != 6 || p1.Tags[1].ID != tagB || p1.Tags[0].Name != f.tags[0].Name {
		t.Fatalf("u1 tags %+v", p1.Tags)
	}
	if len(p1.Actors) != 2 || p1.Actors[0].ID != actorY.ID || p1.Actors[0].Weight != 3 || p1.Actors[1].ID != actorX || p1.Actors[1].Weight != 1 {
		t.Fatalf("u1 actors %+v", p1.Actors)
	}
	// A 2-star rating is not liked; the rated actor gets (5 - 3) * 2
	if !reflect.DeepEqual(p2.Scenes, []uint{S(3), S(2)}) || len(p2.Tags) != 2 {
		t.Fatalf("u2 %+v", p2)
	}
	if len(p2.Actors) != 1 || p2.Actors[0].ID != actorX || p2.Actors[0].Weight != 4 {
		t.Fatalf("u2 actors %+v", p2.Actors)
	}
	// A user without anything has an empty taste
	if ps, _, err := repo.TasteProfiles([]uint{999999999}, TasteLimits{Scenes: 10, Tags: 10, Actors: 10, MinRating: 4}); err != nil || len(ps) != 1 || len(ps[0].Scenes)+len(ps[0].Tags)+len(ps[0].Actors) != 0 {
		t.Fatalf("empty profile %+v %v", ps, err)
	}

	// --- candidates ---
	users := []uint{u1, u2}
	q := RouletteQuery{
		UserIDs: users,
		Tags:    []TasteItem{{ID: tagA, Weight: 1}},
		Actors:  []TasteItem{{ID: actorX, Weight: 1}},
		Scenes:  []TasteItem{{ID: S(1), Weight: 1}},
		Exclude: []uint{S(2)},
		Limit:   10,
	}
	order := func(cands []RouletteCandidate) []uint {
		out := make([]uint, len(cands))
		for i, c := range cands {
			out[i] = c.SceneID
		}
		return out
	}
	cands, err := repo.Candidates(q)
	if err != nil {
		t.Fatal(err)
	}
	// S1 matches three times, S5 twice; S2 excluded, S6 trashed, S7 without a thumbnail
	if got := order(cands); !reflect.DeepEqual(got, []uint{S(1), S(5), S(4)}) {
		t.Fatalf("candidates %v", got)
	}
	c1, c5, c4 := cands[0], cands[1], cands[2]
	if c1.Title != "Roulette 1" || c1.Duration != 100 || !reflect.DeepEqual(c1.TagIDs, sortedUints(tagA, tagB)) ||
		!reflect.DeepEqual(c1.ActorIDs, []uint{actorX}) || c1.Likes != 1 || c1.Watched != 0 {
		t.Fatalf("S1 features %+v", c1)
	}
	if c5.Watched != 2 || c4.Watched != 1 || c4.Ratings != 1 || c4.RatingSum != 2 {
		t.Fatalf("S5/S4 features %+v %+v", c5, c4)
	}

	run := func(what string, mutate func(*RouletteQuery), want ...uint) {
		t.Helper()
		qq := q
		mutate(&qq)
		got, err := repo.Candidates(qq)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if want == nil {
			want = []uint{}
		}
		if g := order(got); !reflect.DeepEqual(g, want) {
			t.Fatalf("%s: %v, want %v", what, g, want)
		}
	}
	run("unwatched by everyone", func(q *RouletteQuery) { q.Filters.Watched = RouletteWatchedNone }, S(1))
	run("not watched by all", func(q *RouletteQuery) { q.Filters.Watched = RouletteWatchedNotAll }, S(1), S(4))
	run("include tags", func(q *RouletteQuery) { q.Filters.IncludeTags = []uint{tagA, tagB} }, S(1))
	run("exclude tags", func(q *RouletteQuery) { q.Filters.ExcludeTags = []uint{tagC.ID} }, S(1), S(4))
	run("duration", func(q *RouletteQuery) { q.Filters.MinDuration, q.Filters.MaxDuration = 200, 800 }, S(5))
	run("min rating", func(q *RouletteQuery) {
		q.Tags = []TasteItem{{ID: tagC.ID, Weight: 1}}
		q.Filters.MinRating = 3
	}, S(3))
	run("limit", func(q *RouletteQuery) { q.Limit = 1 }, S(1))
	if got, err := repo.Candidates(RouletteQuery{UserIDs: users, Limit: 10}); err != nil || len(got) != 0 {
		t.Fatalf("no weights: %v %v", got, err)
	}

	// --- random fallback ---
	rq := RouletteQuery{UserIDs: users, Filters: RouletteFilters{IncludeTags: []uint{tagC.ID}}}
	got, err := repo.RandomCandidates(rq, 5, []float64{0, 0.5, 1})
	if err != nil {
		t.Fatal(err)
	}
	if g := order(got); !reflect.DeepEqual(sortedUints(g...), sortedUints(S(3), S(5))) {
		t.Fatalf("random %v", g)
	}
	for _, c := range got {
		if c.SceneID == S(5) && c.Watched != 2 {
			t.Fatalf("random features %+v", c)
		}
	}
	rq.Exclude = []uint{S(3)}
	if got, err := repo.RandomCandidates(rq, 5, []float64{1}); err != nil || len(got) != 1 || got[0].SceneID != S(5) {
		t.Fatalf("random with exclusion %+v %v", got, err)
	}

	// --- tag names ---
	refs, err := repo.TagRefs([]uint{tagC.ID, tagA, 999999999, tagA})
	if err != nil || len(refs) != 2 || refs[0].ID != tagA || refs[1].Name != tagC.Name {
		t.Fatalf("tag refs %+v %v", refs, err)
	}
}

func sortedUints(v ...uint) []uint {
	out := append([]uint{}, v...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
