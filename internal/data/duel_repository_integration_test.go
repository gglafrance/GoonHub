package data

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"

	"goonhub/pkg/glicko"
)

// Integration tests of the duels (docs/DUELS.md), on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).

type duelFixture struct {
	t      *testing.T
	db     *gorm.DB
	repo   *DuelRepositoryImpl
	base   *importFixture
	userID uint
	path   string
}

func newDuelFixture(t *testing.T) *duelFixture {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	return &duelFixture{t: t, db: db, repo: NewDuelRepository(db), base: f, userID: f.user.ID,
		path: "/import-test/" + f.user.Username[len("import-test-"):] + "/"}
}

func (f *duelFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *duelFixture) scenes(n int) []uint {
	f.t.Helper()
	ids := make([]uint, n)
	for i := range ids {
		s := &Scene{Title: "Duel", StoredPath: f.path + uuid.NewString() + ".mp4", Duration: 60, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		f.must(f.db.Create(s).Error)
		ids[i] = s.ID
	}
	return ids
}

func (f *duelFixture) session(itemType string, items ...uint) *DuelSession {
	f.t.Helper()
	s := &DuelSession{UserID: f.userID, ItemType: itemType, Mode: DuelModeEndless, Pool: ItemPool{Source: PoolLiked}, ItemIDs: uintsToInt64Array(items)}
	f.must(f.repo.CreateSession(s, 100))
	return s
}

func (f *duelFixture) duel(s *DuelSession, left, right uint, result string) uint {
	f.t.Helper()
	out, err := f.repo.Record(DuelAnswer{UserID: f.userID, ItemType: s.ItemType, SessionUUID: s.UUID, ClientID: uuid.New(), LeftID: left, RightID: right, Result: result}, nil)
	f.must(err)
	return out.Duel.ID
}

// state is everything an undo must restore.
func (f *duelFixture) state(itemType string) map[string]any {
	f.t.Helper()
	var ratings []DuelRating
	f.must(f.db.Where("user_id = ? AND item_type = ?", f.userID, itemType).Order("item_id").Find(&ratings).Error)
	var duels []Duel
	f.must(f.db.Where("user_id = ? AND item_type = ?", f.userID, itemType).Order("id").Find(&duels).Error)
	hidden, err := f.repo.HiddenItems(f.userID, itemType)
	f.must(err)
	return map[string]any{"ratings": ratings, "duels": duels, "hidden": hidden}
}

func (f *duelFixture) rating(itemType string, id uint) DuelRating {
	f.t.Helper()
	m, err := f.repo.Ratings(f.userID, itemType, []uint{id})
	f.must(err)
	return m[id]
}

func TestDuelRecordAndUndo(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(3)
	a, b, c := ids[0], ids[1], ids[2]
	f.must(f.db.Create(&UserSceneRating{UserID: f.userID, SceneID: a, Rating: 5}).Error)
	s := f.session(RankedScene, ids...)

	empty := f.state(RankedScene)
	f.duel(s, a, b, DuelRight)
	wantA, wantB := glicko.Update(glicko.Seed(5), glicko.Start(), glicko.Loss)
	if got := f.rating(RankedScene, a); got.Rating != wantA.Value || got.Deviation != wantA.Deviation || got.Duels != 1 || got.Losses != 1 {
		t.Fatalf("a = %+v, want %+v (seeded from 5 stars)", got, wantA)
	}
	if got := f.rating(RankedScene, b); got.Rating != wantB.Value || got.Wins != 1 {
		t.Fatalf("b = %+v, want %+v", got, wantB)
	}

	// Every kind of answer is undone exactly, one after the other
	states := []map[string]any{empty, f.state(RankedScene)}
	for _, step := range []struct {
		l, r   uint
		result string
	}{{b, c, DuelTie}, {c, a, DuelSkip}, {a, c, DuelLeft}, {b, a, DuelHideRight}, {b, c, DuelLeft}} {
		f.duel(s, step.l, step.r, step.result)
		states = append(states, f.state(RankedScene))
	}
	for i := len(states) - 2; i >= 0; i-- {
		if _, err := f.repo.Undo(f.userID, s.UUID, 0, nil); err != nil {
			t.Fatalf("undo %d: %v", i, err)
		}
		if got := f.state(RankedScene); !reflect.DeepEqual(got, states[i]) {
			t.Fatalf("undo to %d:\n got %+v\nwant %+v", i, got, states[i])
		}
	}
	if _, err := f.repo.Undo(f.userID, s.UUID, 0, nil); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("undo without a duel = %v", err)
	}
}

// Undoing a duel others were built on gives what the others alone would have given.
func TestDuelUndoAnOlderOne(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(6)
	s := f.session(RankedScene, ids...)
	rng := rand.New(rand.NewPCG(1, 2))
	type answer struct {
		l, r   uint
		result string
	}
	var answers []answer
	var duelIDs []uint
	for i := 0; i < 40; i++ {
		p := rng.Perm(len(ids))
		ans := answer{ids[p[0]], ids[p[1]], []string{DuelLeft, DuelRight, DuelTie, DuelSkip}[rng.IntN(4)]}
		answers = append(answers, ans)
		duelIDs = append(duelIDs, f.duel(s, ans.l, ans.r, ans.result))
	}
	const removed = 3
	if _, err := f.repo.Undo(f.userID, s.UUID, duelIDs[removed], nil); err != nil {
		t.Fatal(err)
	}
	ratings := func() map[uint]DuelRating {
		m, err := f.repo.Ratings(f.userID, RankedScene, ids)
		f.must(err)
		for id, r := range m {
			r.LastDuelAt = r.LastDuelAt.Truncate(0)
			m[id] = r
		}
		return m
	}
	got := ratings()
	f.must(f.db.Exec(`DELETE FROM duels WHERE user_id = ?`, f.userID).Error)
	f.must(f.db.Exec(`DELETE FROM duel_ratings WHERE user_id = ?`, f.userID).Error)
	for i, ans := range answers {
		if i != removed {
			f.duel(s, ans.l, ans.r, ans.result)
		}
	}
	want := ratings()
	if len(got) != len(want) {
		t.Fatalf("%d ratings, want %d", len(got), len(want))
	}
	for id, w := range want {
		g := got[id]
		if g.Rating != w.Rating || g.Deviation != w.Deviation || g.Duels != w.Duels || g.Wins != w.Wins || g.Losses != w.Losses || g.Ties != w.Ties {
			t.Errorf("item %d = %+v, want %+v", id, g, w)
		}
	}
}

// Two tabs answering at once: every answer counts once, none is lost, and the stored ratings
// are those of a replay of the history.
func TestDuelConcurrentTabs(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(4)
	s := f.session(RankedScene, ids...)
	const tabs, each = 4, 15
	repeated := uuid.New()
	var wg sync.WaitGroup
	for tab := 0; tab < tabs; tab++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				a := DuelAnswer{UserID: f.userID, ItemType: RankedScene, SessionUUID: s.UUID, ClientID: uuid.New(), Result: DuelLeft,
					LeftID: ids[(tab+i)%4], RightID: ids[(tab+i+1)%4]}
				if i == 0 {
					// The same answer sent by every tab
					a.ClientID = repeated
				}
				if _, err := f.repo.Record(a, nil); err != nil {
					t.Errorf("record: %v", err)
				}
			}
		}()
	}
	wg.Wait()
	const want = tabs*(each-1) + 1
	var count int64
	f.must(f.db.Model(&Duel{}).Where("user_id = ?", f.userID).Count(&count).Error)
	if count != want {
		t.Fatalf("%d duels, want %d", count, want)
	}
	before := f.state(RankedScene)
	total := 0
	for _, r := range before["ratings"].([]DuelRating) {
		total += r.Duels
	}
	if total != 2*want {
		t.Fatalf("%d duels counted in the ratings, want %d", total, 2*want)
	}
	f.must(f.db.Transaction(func(tx *gorm.DB) error { return replayDuels(tx, f.userID, RankedScene, nil) }))
	if got := f.state(RankedScene); !reflect.DeepEqual(got, before) {
		t.Fatalf("a replay changed the ratings:\n got %+v\nwant %+v", got, before)
	}
}

func TestDuelBracketUndoIsLastOnly(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(4)
	s := &DuelSession{UserID: f.userID, ItemType: RankedScene, Mode: DuelModeBracket, ItemIDs: uintsToInt64Array(ids),
		Bracket: &DuelBracket{Entrants: ids, Winners: make([]uint, 3)}}
	f.must(f.repo.CreateSession(s, 100))
	answer := func(match int, l, r uint) uint {
		out, err := f.repo.Record(DuelAnswer{UserID: f.userID, ItemType: RankedScene, SessionUUID: s.UUID, ClientID: uuid.New(), LeftID: l, RightID: r, Result: DuelLeft},
			func(s *DuelSession, m **int) error {
				s.Bracket.Winners[match] = l
				*m = &match
				return nil
			})
		f.must(err)
		return out.Duel.ID
	}
	first := answer(0, ids[0], ids[1])
	answer(1, ids[2], ids[3])
	if _, err := f.repo.Undo(f.userID, s.UUID, first, nil); !errors.Is(err, ErrDuelNotLast) {
		t.Fatalf("undo of an older match = %v", err)
	}
	undone, err := f.repo.Undo(f.userID, s.UUID, 0, func(s *DuelSession, m **int) error {
		s.Bracket.Winners[**m] = 0
		return nil
	})
	f.must(err)
	stored, err := f.repo.GetSession(f.userID, s.UUID)
	f.must(err)
	if *undone.Duel.MatchIndex != 1 || !reflect.DeepEqual(stored.Bracket.Winners, []uint{ids[0], 0, 0}) {
		t.Fatalf("winners = %v", stored.Bracket.Winners)
	}
}

func TestDuelMerge(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(4)
	src, dst, x, y := ids[0], ids[1], ids[2], ids[3]
	s := f.session(RankedScene, ids...)
	f.duel(s, dst, x, DuelLeft)
	f.duel(s, src, y, DuelRight)
	f.duel(s, src, dst, DuelLeft)
	f.duel(s, x, src, DuelTie)
	f.duel(s, y, x, DuelHideLeft)
	f.duel(s, x, src, DuelHideRight)

	lists := NewTierListRepository(f.db)
	key := func(k string) *string { return &k }
	newList := func(items ...TierListItem) *TierList {
		l := &TierList{UserID: f.userID, ItemType: RankedScene, Name: "Merge", Visibility: "private", AutoBy: TierAutoByShare,
			Tiers: Tiers{{Key: "s", Name: "S"}, {Key: "a", Name: "A"}}}
		f.must(lists.Create(l, items, 0))
		return l
	}
	onlySrc := newList(TierListItem{ItemID: src, TierKey: key("s"), Position: 2, Manual: true})
	both := newList(TierListItem{ItemID: src, TierKey: key("s"), Manual: true}, TierListItem{ItemID: dst, TierKey: key("a")})
	dstInTray := newList(TierListItem{ItemID: src, TierKey: key("a"), Position: 4}, TierListItem{ItemID: dst})

	f.must(NewInteractionRepository(f.db).ReassignInteractionsToScene(src, dst))

	// The duels of src are dst's, the one between them is gone, the ratings are a replay
	var left int64
	f.must(f.db.Raw(`SELECT COUNT(*) FROM duels WHERE item_type = 'scene' AND (left_id = ? OR right_id = ?)`, src, src).Scan(&left).Error)
	if left != 0 {
		t.Fatalf("%d duels left on the merged scene", left)
	}
	if f.rating(RankedScene, src).Duels != 0 {
		t.Fatal("the merged scene still has a rating")
	}
	d, xr, yr := glicko.Start(), glicko.Start(), glicko.Start()
	d, xr = glicko.Update(d, xr, glicko.Win)
	d, yr = glicko.Update(d, yr, glicko.Loss)
	xr, d = glicko.Update(xr, d, glicko.Draw)
	if got := f.rating(RankedScene, dst); got.Rating != d.Value || got.Deviation != d.Deviation || got.Duels != 3 || got.Wins != 1 || got.Losses != 1 || got.Ties != 1 {
		t.Fatalf("kept scene = %+v, want %+v", got, d)
	}
	if got := f.rating(RankedScene, x); got.Rating != xr.Value || f.rating(RankedScene, y).Rating != yr.Value {
		t.Fatalf("opponents not computed again: %+v", got)
	}
	hidden, err := f.repo.Hidden(f.userID, RankedScene, ids)
	f.must(err)
	if !hidden[dst] || hidden[src] || !hidden[y] {
		t.Fatalf("hidden = %v", hidden)
	}
	stored, err := f.repo.GetSession(f.userID, s.UUID)
	f.must(err)
	if !reflect.DeepEqual(stored.Items(), []uint{dst, x, y}) {
		t.Fatalf("session items = %v", stored.Items())
	}

	check := func(l *TierList, tier string, position int, manual bool) {
		t.Helper()
		items, err := lists.Items(l.ID)
		f.must(err)
		if len(items) != 1 || items[0].ItemID != dst || items[0].Tier() != tier || items[0].Position != position || items[0].Manual != manual {
			t.Fatalf("items = %+v", items)
		}
	}
	check(onlySrc, "s", 2, true)
	check(both, "a", 0, false)
	check(dstInTray, "a", 4, false)
}

func TestActorStudioAndMarkerMergesCarryRankings(t *testing.T) {
	f := newDuelFixture(t)
	suffix := uuid.NewString()[:8]
	src, other := Actor{Name: "Src " + suffix}, Actor{Name: "Other " + suffix}
	stSrc, stOther := Studio{Name: "Src " + suffix}, Studio{Name: "Other " + suffix}
	for _, v := range []any{&src, &other, &stSrc, &stOther} {
		f.must(f.db.Create(v).Error)
	}
	t.Cleanup(func() {
		f.db.Unscoped().Delete(&Actor{}, []uint{src.ID, other.ID})
		f.db.Unscoped().Delete(&Studio{}, []uint{stSrc.ID, stOther.ID})
	})
	f.duel(f.session(RankedActor, src.ID, other.ID), src.ID, other.ID, DuelLeft)
	f.duel(f.session(RankedStudio, stSrc.ID, stOther.ID), stSrc.ID, stOther.ID, DuelLeft)
	if _, _, err := (&ActorRepositoryImpl{DB: f.db}).Merge(&f.base.actor, &src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (&StudioRepositoryImpl{DB: f.db}).Merge(&f.base.studio, &stSrc); err != nil {
		t.Fatal(err)
	}
	if r := f.rating(RankedActor, f.base.actor.ID); r.Wins != 1 || f.rating(RankedActor, src.ID).Duels != 0 {
		t.Fatalf("actor rating = %+v", r)
	}
	if r := f.rating(RankedStudio, f.base.studio.ID); r.Wins != 1 {
		t.Fatalf("studio rating = %+v", r)
	}

	scene := f.scenes(1)[0]
	markers := make([]UserSceneMarker, 3)
	for i := range markers {
		markers[i] = UserSceneMarker{UserID: f.userID, SceneID: scene, Timestamp: i}
		f.must(f.db.Create(&markers[i]).Error)
	}
	f.duel(f.session(RankedMarker, markers[0].ID, markers[2].ID), markers[0].ID, markers[2].ID, DuelLeft)
	f.must(NewMarkerRepository(f.db).ApplyMarkerDedup([]MarkerDedupMerge{{KeepID: markers[1].ID, RemoveIDs: []uint{markers[0].ID}}}))
	if r := f.rating(RankedMarker, markers[1].ID); r.Wins != 1 {
		t.Fatalf("kept marker = %+v", r)
	}
	// A deleted item is forgotten, its opponent keeps the duel
	f.must(NewMarkerRepository(f.db).Delete(markers[1].ID))
	if f.rating(RankedMarker, markers[1].ID).Duels != 0 || f.rating(RankedMarker, markers[2].ID).Duels != 1 {
		t.Fatal("wrong ratings after the deletion of a marker")
	}
	f.must(f.db.Transaction(func(tx *gorm.DB) error { return replayDuels(tx, f.userID, RankedMarker, nil) }))
	if f.rating(RankedMarker, markers[1].ID).Duels != 0 {
		t.Fatal("a replay brought a deleted marker back")
	}
}

func TestDuelPools(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(5)
	for i, id := range ids[:4] {
		f.must(f.db.Create(&UserSceneLike{UserID: f.userID, SceneID: id}).Error)
		f.must(f.db.Create(&UserSceneRating{UserID: f.userID, SceneID: id, Rating: []float64{2, 5, 3, 4}[i]}).Error)
		f.must(f.db.Create(&SceneActor{SceneID: id, ActorID: f.base.actor.ID}).Error)
		f.must(f.db.Create(&UserSceneWatch{UserID: f.userID, SceneID: id}).Error)
	}
	f.must(f.db.Exec(`UPDATE scenes SET studio_id = ? WHERE id = ANY(?)`, f.base.studio.ID, uintsToInt64Array(ids[:2])).Error)
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[3]).Error)
	pool := func(itemType string, p ItemPool, limit int, scenes ...uint) ([]uint, int64) {
		t.Helper()
		got, total, err := f.repo.PoolItems(PoolQuery{UserID: f.userID, ItemType: itemType, Pool: p, Limit: limit, SceneIDs: scenes})
		if err != nil {
			t.Fatalf("%s %+v: %v", itemType, p, err)
		}
		return got, total
	}
	if got, total := pool(RankedScene, ItemPool{Source: PoolLiked}, 2); len(got) != 2 || total != 3 {
		t.Fatalf("liked = %v of %d (the trashed one left out)", got, total)
	}
	if got, _ := pool(RankedScene, ItemPool{Source: PoolLiked, Order: PoolOrderTop}, 10); !reflect.DeepEqual(got, []uint{ids[1], ids[2], ids[0]}) {
		t.Fatalf("best rated first = %v", got)
	}
	if got, _ := pool(RankedScene, ItemPool{Source: PoolSavedSearch}, 10, ids[4], ids[0], ids[3], ids[2]); !reflect.DeepEqual(got, []uint{ids[4], ids[0], ids[2]}) {
		t.Fatalf("saved search order = %v", got)
	}
	if got, _ := pool(RankedActor, ItemPool{Source: PoolWatched}, 10); !reflect.DeepEqual(got, []uint{f.base.actor.ID}) {
		t.Fatalf("actors watched = %v", got)
	}
	if got, _ := pool(RankedStudio, ItemPool{Source: PoolWatched}, 10); !reflect.DeepEqual(got, []uint{f.base.studio.ID}) {
		t.Fatalf("studios watched = %v", got)
	}
	// Every source of every type is valid SQL, in every order
	for itemType, sources := range poolSources {
		for source := range sources {
			for _, order := range []string{PoolOrderRecent, PoolOrderTop, PoolOrderRandom} {
				pool(itemType, ItemPool{Source: source, ID: f.base.actor.ID, Order: order, Scope: PoolScopeTray}, 5, ids...)
			}
		}
		if _, err := f.repo.ItemCards(f.userID, itemType, []uint{1, 2}, true); err != nil {
			t.Fatalf("%s cards: %v", itemType, err)
		}
	}

	// The clip of an actor is one of their live scenes with a preview
	f.must(f.db.Exec(`UPDATE scenes SET preview_video_path = 'x', view_count = id WHERE id = ANY(?)`, uintsToInt64Array(ids)).Error)
	cards, err := f.repo.ItemCards(f.userID, RankedActor, []uint{f.base.actor.ID}, true)
	f.must(err)
	if c := cards[f.base.actor.ID]; c.SceneID != ids[2] || !c.HasPreview || c.UUID != f.base.actor.UUID.String() {
		t.Fatalf("actor card = %+v", c)
	}
}

func TestDuelCopyGroups(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(5)
	group := func(status string, members ...DuplicateGroupMember) {
		g := DuplicateGroup{Status: status}
		f.must(f.db.Create(&g).Error)
		t.Cleanup(func() { f.db.Exec(`DELETE FROM duplicate_groups WHERE id = ?`, g.ID) })
		for i := range members {
			members[i].GroupID = g.ID
			f.must(f.db.Create(&members[i]).Error)
		}
	}
	// 0 and 1 are both copies of 2; 3 only shares a part with it
	group("unresolved",
		DuplicateGroupMember{SceneID: ids[0], RefSceneID: &ids[2], Relation: DuplicateRelationIdentical},
		DuplicateGroupMember{SceneID: ids[1], RefSceneID: &ids[2], Relation: DuplicateRelationIdentical},
		DuplicateGroupMember{SceneID: ids[2], Relation: DuplicateRelationUnknown},
		DuplicateGroupMember{SceneID: ids[3], RefSceneID: &ids[2], Relation: DuplicateRelationPartial})
	got, err := f.repo.CopyGroups([]uint{ids[0], ids[1], ids[3], ids[4]})
	f.must(err)
	if len(got) != 2 || got[ids[0]] == 0 || got[ids[0]] != got[ids[1]] {
		t.Fatalf("copies = %v", got)
	}
}

func TestDuelRankingAndRatings(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(4)
	s := f.session(RankedScene, ids...)
	for i := 0; i < 6; i++ {
		f.duel(s, ids[0], ids[1], DuelLeft)
		f.duel(s, ids[2], ids[1], DuelLeft)
	}
	f.duel(s, ids[3], ids[2], DuelLeft)
	rel := Reliability{MinDuels: 5, MaxDeviation: 240}
	rows, err := f.repo.Ranking(f.userID, RankedScene, nil, rel, false, 0, 10)
	f.must(err)
	if len(rows) != 4 || rows[0].Total != 4 || rows[0].ReliableTotal != 3 || rows[3].ItemID != ids[3] || rows[3].Rank != nil || *rows[2].Rank != 3 || rows[2].ItemID != ids[1] {
		t.Fatalf("ranking = %+v", rows)
	}
	if one, err := f.repo.RankOf(f.userID, RankedScene, ids[1], rel); err != nil || one == nil || *one.Rank != 3 || one.ReliableTotal != 3 {
		t.Fatalf("rank = %+v, %v", one, err)
	}
	// A trashed scene leaves the ranking and comes back
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, rows[0].ItemID).Error)
	if one, _ := f.repo.RankOf(f.userID, RankedScene, ids[1], rel); one == nil || *one.Rank != 2 {
		t.Fatalf("rank without the trashed one = %+v", one)
	}
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NULL WHERE id = ?`, rows[0].ItemID).Error)
	if one, _ := f.repo.RankOf(f.userID, RankedScene, ids[1], rel); *one.Rank != 3 {
		t.Fatal("the restored scene did not come back")
	}

	// Ratings are only set where they are still what the preview showed
	f.must(f.db.Create(&UserSceneRating{UserID: f.userID, SceneID: ids[1], Rating: 2}).Error)
	f.must(f.db.Create(&UserSceneRating{UserID: f.userID, SceneID: ids[2], Rating: 3.5}).Error)
	applied, err := f.repo.ApplyRatings(f.userID, RankedScene, []RatingChange{
		{ItemID: ids[0], Rating: 5}, {ItemID: ids[1], Rating: 1}, {ItemID: ids[2], Rating: 4.5, Expected: 3.5}})
	f.must(err)
	stars, err := f.repo.StarRatings(f.userID, RankedScene, ids)
	f.must(err)
	if !reflect.DeepEqual(applied, []uint{ids[0], ids[2]}) || stars[ids[0]] != 5 || stars[ids[1]] != 2 || stars[ids[2]] != 4.5 {
		t.Fatalf("applied %v, ratings %v", applied, stars)
	}
}
