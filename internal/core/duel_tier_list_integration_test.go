package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
)

// Duels and tier lists through their services, against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database).

type duelServices struct {
	*feedFixture
	duels    *DuelService
	lists    *TierListService
	duelRepo *data.DuelRepositoryImpl
	bus      *EventBus
}

func newDuelServices(t *testing.T) *duelServices {
	f := newFeedFixture(t)
	repo, lists := data.NewDuelRepository(f.db), data.NewTierListRepository(f.db)
	tags := data.NewTagRepository(f.db)
	playlists := NewPlaylistService(data.NewPlaylistRepository(f.db), data.NewSceneRepository(f.db), tags, data.NewSocialRepository(f.db), config.PlaylistsConfig{}, zap.NewNop())
	pools := NewRankedPools(repo, lists, playlists, data.NewSavedSearchRepository(f.db), nil, tags)
	bus := NewEventBus(zap.NewNop())
	defaults := data.DefaultDuelSettings()
	t.Cleanup(func() { _ = repo.SaveSettings(&defaults) })
	return &duelServices{feedFixture: f, duelRepo: repo, bus: bus,
		duels: NewDuelService(repo, pools, zap.NewNop()), lists: NewTierListService(lists, repo, pools, playlists, bus, zap.NewNop())}
}

var duelUserPerms = []string{PermScenesView, PermDuelsUse, PermTierListsView, PermTierListsCreate, PermTierListsShare, PermPlaylistsCreate, PermPlaylistsPublic}

func (f *duelServices) access(t *testing.T, name string, extra ...string) *UserAccess {
	return NewUserAccess(f.user(t, name).ID, "user", false, append(append([]string{}, duelUserPerms...), extra...)...)
}

func (f *duelServices) liked(t *testing.T, viewer *UserAccess, n int) []uint {
	t.Helper()
	ids := make([]uint, n)
	for i := range ids {
		ids[i] = f.scene(t, fmt.Sprintf("s%02d-%s", i, uuid.NewString()[:4])).ID
		if err := f.db.Create(&data.UserSceneLike{UserID: viewer.UserID, SceneID: ids[i]}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

func (f *duelServices) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := f.db.Exec(sql, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func hasCode(err error, code string) bool { return err != nil && apperrors.GetCode(err) == code }

// rank compares ids until each has a reliable place, the first ones the best. The outcomes are
// always the expected ones, which teaches little: the threshold is wider than the default.
func (f *duelServices) rank(t *testing.T, viewer *UserAccess, itemType string, ids []uint) {
	t.Helper()
	deviation := 250
	if _, err := f.duels.UpdateSettings(DuelSettingsUpdate{ReliableMaxDeviation: &deviation}); err != nil {
		t.Fatal(err)
	}
	items := make([]int64, len(ids))
	for i, id := range ids {
		items[i] = int64(id)
	}
	s := &data.DuelSession{UserID: viewer.UserID, ItemType: itemType, Mode: data.DuelModeEndless, Pool: data.ItemPool{Source: data.PoolLiked}, ItemIDs: items}
	if err := f.duelRepo.CreateSession(s, 100); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 3; round++ {
		for i := range ids {
			for j := i + 1; j < len(ids) && j <= i+3; j++ {
				if _, err := f.duelRepo.Record(data.DuelAnswer{UserID: viewer.UserID, ItemType: itemType, SessionUUID: s.UUID, ClientID: uuid.New(),
					LeftID: ids[i], RightID: ids[j], Result: data.DuelLeft}, nil); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestDuelSessionUntilExhausted(t *testing.T) {
	f := newDuelServices(t)
	viewer := f.access(t, "duelist")
	if _, err := f.duels.Start(viewer, DuelSessionInput{ItemType: data.RankedScene, Pool: data.ItemPool{Source: data.PoolLiked}}); !hasCode(err, "DUEL_POOL_TOO_SMALL") {
		t.Fatalf("empty pool: %v", err)
	}
	ids := f.liked(t, viewer, 5)
	view, err := f.duels.Start(viewer, DuelSessionInput{ItemType: data.RankedScene, Pool: data.ItemPool{Source: data.PoolLiked}})
	if err != nil {
		t.Fatal(err)
	}
	if view.Label != "Liked videos" || len(view.ItemIDs) != 5 || view.Progress.Percent != 0 {
		t.Fatalf("session = %+v", view)
	}
	id := view.UUID.String()
	answer := func(p DuelPair, result string) *DuelAnswered {
		t.Helper()
		out, err := f.duels.Answer(viewer, id, DuelAnswerInput{ClientID: uuid.New(), LeftID: p.Left.Card.ID, RightID: p.Right.Card.ID, Result: result})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	seen := map[pairKey]bool{}
	count := 0
	for {
		next, err := f.duels.Next(viewer, id, DuelNextInput{Count: 1})
		if err != nil {
			t.Fatal(err)
		}
		if next.Exhausted {
			break
		}
		p := next.Pairs[0]
		k := newPairKey(p.Left.Card.ID, p.Right.Card.ID)
		if seen[k] || p.Left.Card.Name == "" {
			t.Fatalf("pair %v", p)
		}
		seen[k] = true
		result := data.DuelTie
		if count == 0 {
			result = data.DuelSkip
		}
		answer(p, result)
		count++
	}
	if count != 10 {
		t.Fatalf("%d pairs of 5 items, want 10", count)
	}
	// Everything was compared: the pairs come again on demand, never the skipped one
	next, err := f.duels.Next(viewer, id, DuelNextInput{Count: 5, AllowRepeats: true})
	if err != nil || len(next.Pairs) != 5 || next.Session.Duels != 9 {
		t.Fatalf("repeats: %d pairs, %d duels, %v", len(next.Pairs), next.Session.Duels, err)
	}
	// "Never show again", undone, then a trashed scene and one restored
	hidden := next.Pairs[0].Left.Card.ID
	answer(next.Pairs[0], data.DuelHideLeft)
	if v, _ := f.duels.Session(viewer, id); v.Progress.Items != 4 {
		t.Fatalf("%d items once one is hidden", v.Progress.Items)
	}
	if cards, err := f.duels.Hidden(viewer, data.RankedScene); err != nil || len(cards) != 1 || cards[0].ID != hidden {
		t.Fatalf("hidden = %+v, %v", cards, err)
	}
	undone, err := f.duels.Undo(viewer, id, 0)
	if err != nil || undone.Result != data.DuelHideLeft || undone.Pair.Left.Card.ID != hidden || undone.Session.Progress.Items != 5 {
		t.Fatalf("undo = %+v, %v", undone, err)
	}
	f.exec(t, `UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[0])
	if v, _ := f.duels.Session(viewer, id); v.Progress.Items != 4 {
		t.Fatal("the trashed scene is still compared")
	}
	if _, err := f.duels.Answer(viewer, id, DuelAnswerInput{ClientID: uuid.New(), LeftID: ids[0], RightID: ids[1], Result: data.DuelLeft}); !hasCode(err, "DUEL_ITEM_GONE") {
		t.Fatalf("answer about a trashed scene: %v", err)
	}
	f.exec(t, `UPDATE scenes SET trashed_at = NULL WHERE id = ?`, ids[0])
	if v, _ := f.duels.Session(viewer, id); v.Progress.Items != 5 {
		t.Fatal("the restored scene did not come back")
	}

	// Nobody else reaches the session, nor an item outside of it
	other := f.access(t, "other")
	if _, err := f.duels.Next(other, id, DuelNextInput{}); !hasCode(err, "DUEL_SESSION_NOT_FOUND") {
		t.Fatalf("session of somebody else: %v", err)
	}
	if _, err := f.duels.Answer(viewer, id, DuelAnswerInput{ClientID: uuid.New(), LeftID: ids[0], RightID: 999999999, Result: data.DuelLeft}); !apperrors.IsValidation(err) {
		t.Fatalf("answer about an item of no pool: %v", err)
	}
	// Turned off on the instance
	off := false
	if _, err := f.duels.UpdateSettings(DuelSettingsUpdate{DuelsEnabled: &off}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.duels.Next(viewer, id, DuelNextInput{}); !hasCode(err, "DUELS_DISABLED") {
		t.Fatalf("duels turned off: %v", err)
	}
}

func TestDuelTournament(t *testing.T) {
	f := newDuelServices(t)
	viewer := f.access(t, "bracket")
	ids := f.liked(t, viewer, 9)
	in := DuelSessionInput{ItemType: data.RankedScene, Mode: data.DuelModeBracket, Pool: data.ItemPool{Source: data.PoolLiked}, Size: 16}
	if _, err := f.duels.Start(viewer, in); !hasCode(err, "DUEL_POOL_TOO_SMALL") {
		t.Fatalf("16 entrants out of 9: %v", err)
	}
	in.Size = 8
	view, err := f.duels.Start(viewer, in)
	if err != nil || len(view.Bracket.Entrants) != 8 {
		t.Fatalf("start: %+v, %v", view, err)
	}
	id := view.UUID.String()
	next := func() *DuelNext {
		t.Helper()
		n, err := f.duels.Next(viewer, id, DuelNextInput{Count: 3})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	left := func(n *DuelNext) error {
		p := n.Pairs[0]
		_, err := f.duels.Answer(viewer, id, DuelAnswerInput{ClientID: uuid.New(), LeftID: p.Left.Card.ID, RightID: p.Right.Card.ID, Result: data.DuelLeft})
		return err
	}
	first := next()
	if len(first.Pairs) != 1 || *first.Pairs[0].Match != 0 {
		t.Fatalf("first match = %+v", first.Pairs)
	}
	if err := left(first); err != nil {
		t.Fatal(err)
	}
	// The same match answered in another tab
	if err := left(first); !hasCode(err, "DUEL_MATCH_DECIDED") {
		t.Fatalf("a match decided twice: %v", err)
	}
	// An entrant of the next match is trashed: its opponent goes through
	second := next()
	f.exec(t, `UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, second.Pairs[0].Left.Card.ID)
	n := next()
	if *n.Pairs[0].Match != 2 || n.Session.Bracket.Winners[1] != second.Pairs[0].Right.Card.ID {
		t.Fatalf("walkover: match %d, winners %v", *n.Pairs[0].Match, n.Session.Bracket.Winners)
	}
	for len(n.Pairs) > 0 {
		if err := left(n); err != nil {
			t.Fatal(err)
		}
		n = next()
	}
	winner := n.Session.Bracket.Winners[6]
	if n.Session.FinishedAt == nil || !slices.Contains(ids, winner) || n.Exhausted {
		t.Fatalf("end = %+v", n.Session)
	}
	undone, err := f.duels.Undo(viewer, id, 0)
	if err != nil || undone.Session.FinishedAt != nil || undone.Session.Bracket.Winners[6] != 0 || *undone.Pair.Match != 6 {
		t.Fatalf("undo of the final = %+v, %v", undone, err)
	}
}

func placed(v *TierListView) map[uint]string {
	out := map[uint]string{}
	for _, it := range v.Items {
		out[it.ItemID] = it.Tier()
		if it.Manual {
			out[it.ItemID] += "!"
		}
	}
	return out
}

func TestTierListFromTheRanking(t *testing.T) {
	f := newDuelServices(t)
	viewer := f.access(t, "owner")
	ids := f.liked(t, viewer, 10)
	f.rank(t, viewer, data.RankedScene, ids[:9])
	subID, events := f.bus.SubscribeUser(viewer.UserID)
	defer f.bus.Unsubscribe(subID)

	view, err := f.lists.Create(viewer, TierListInput{ItemType: data.RankedScene, Name: " Best ", Pool: &data.ItemPool{Source: data.PoolLiked}, Fill: true})
	if err != nil {
		t.Fatal(err)
	}
	id := view.UUID.String()
	got := placed(view)
	if view.Name != "Best" || view.PoolLabel != "Liked videos" || got[ids[0]] != "s" || got[ids[8]] != "d" || got[ids[9]] != "" || len(got) != 10 {
		t.Fatalf("list = %+v", got)
	}
	if e := <-events; e.Type != TierListChangedEvent || e.UserID != viewer.UserID {
		t.Fatalf("event = %+v", e)
	}

	// The worst one by hand to S; one more liked scene, one less
	moved, err := f.lists.MoveItems(viewer, id, []uint{ids[8]}, "s", ids[0])
	if err != nil || moved.Items[0].ItemID != ids[8] || !moved.Items[0].Manual {
		t.Fatalf("move = %+v, %v", moved, err)
	}
	if _, err := f.lists.MoveItems(viewer, id, []uint{ids[8]}, "gone", 0); !apperrors.IsValidation(err) {
		t.Fatalf("move to an unknown tier: %v", err)
	}
	extra := f.scene(t, "extra").ID
	f.exec(t, `INSERT INTO user_scene_likes (user_id, scene_id) VALUES (?, ?)`, viewer.UserID, extra)
	f.exec(t, `DELETE FROM user_scene_likes WHERE user_id = ? AND scene_id = ?`, viewer.UserID, ids[9])
	preview, err := f.lists.Refresh(viewer, id, "")
	if err != nil {
		t.Fatal(err)
	}
	added, removed := 0, 0
	for _, m := range preview.Moves {
		if m.ItemID == ids[8] {
			t.Error("the preview moves the item placed by hand")
		}
		if m.Added {
			added++
		}
		if m.Removed {
			removed++
		}
	}
	if preview.Applied || added != 1 || removed != 1 || preview.Cards[extra].Name == "" {
		t.Fatalf("preview = %+v", preview)
	}
	if v, _ := f.lists.Get(viewer, id); len(v.Items) != 10 {
		t.Fatal("the preview changed the list")
	}
	// Something changed since: refused, nothing done
	f.exec(t, `DELETE FROM user_scene_likes WHERE user_id = ? AND scene_id = ?`, viewer.UserID, extra)
	if _, err := f.lists.Refresh(viewer, id, preview.Hash); !hasCode(err, "TIER_LIST_PLAN_CHANGED") {
		t.Fatalf("an old preview was applied: %v", err)
	}
	if preview, err = f.lists.Refresh(viewer, id, ""); err != nil {
		t.Fatal(err)
	}
	if applied, err := f.lists.Refresh(viewer, id, preview.Hash); err != nil || !applied.Applied {
		t.Fatalf("refresh = %+v, %v", applied, err)
	}
	v, _ := f.lists.Get(viewer, id)
	if got = placed(v); len(got) != 9 || got[ids[8]] != "s!" || v.RefreshedAt == nil {
		t.Fatalf("after the refresh = %v", got)
	}

	// A trashed scene keeps its place while it is away, also through a refresh
	before := got[ids[4]]
	f.exec(t, `UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[4])
	if v, _ = f.lists.Get(viewer, id); len(v.Items) != 8 || v.Unavailable != 1 {
		t.Fatalf("%d items, %d unavailable", len(v.Items), v.Unavailable)
	}
	if preview, err = f.lists.Refresh(viewer, id, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = f.lists.Refresh(viewer, id, preview.Hash); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `UPDATE scenes SET trashed_at = NULL WHERE id = ?`, ids[4])
	if v, _ = f.lists.Get(viewer, id); placed(v)[ids[4]] != before {
		t.Fatalf("the restored scene is in %q, was in %q", placed(v)[ids[4]], before)
	}

	// Tiers: an old version is refused, a removed tier empties in the tray
	tiers := v.Tiers[1:]
	if _, err := f.lists.Update(viewer, id, TierListUpdate{ExpectedVersion: v.Version - 1, Tiers: &tiers}); !hasCode(err, "TIER_LIST_VERSION_CONFLICT") {
		t.Fatalf("update of an old version: %v", err)
	}
	if v, err = f.lists.Update(viewer, id, TierListUpdate{ExpectedVersion: v.Version, Tiers: &tiers}); err != nil || placed(v)[ids[8]] != "" {
		t.Fatalf("without S = %v, %v", placed(v), err)
	}
	// Duels limited to the tray
	session, err := f.duels.Start(viewer, DuelSessionInput{ItemType: data.RankedScene, Pool: data.ItemPool{Source: data.PoolTierList, UUID: id, Scope: data.PoolScopeTray}})
	if err != nil || session.Label != "Best (not placed yet)" {
		t.Fatalf("duels of the tray: %+v, %v", session, err)
	}
	for _, sid := range session.Items() {
		if placed(v)[sid] != "" {
			t.Errorf("scene %d is placed but compared", sid)
		}
	}
	// A playlist from tiers, in their order
	p, err := f.lists.MakePlaylist(viewer, id, []string{"b", "a"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var scenes []uint
	f.db.Raw(`SELECT scene_id FROM playlist_scenes WHERE playlist_id = ? ORDER BY position`, p.ID).Scan(&scenes)
	var want []uint
	for _, it := range v.Items {
		if it.Tier() == "a" || it.Tier() == "b" {
			want = append(want, it.ItemID)
		}
	}
	if p.Name != "Best (A, B)" || !reflect.DeepEqual(scenes, want) || len(want) == 0 {
		t.Fatalf("playlist %q = %v, want %v", p.Name, scenes, want)
	}
	if _, err := f.lists.MakePlaylist(viewer, id, []string{"zzz"}, ""); !hasCode(err, "TIER_LIST_EMPTY_TIERS") {
		t.Fatalf("playlist of nothing: %v", err)
	}
}

// Two tabs moving items at once: no move is lost.
func TestTierListConcurrentMoves(t *testing.T) {
	f := newDuelServices(t)
	viewer := f.access(t, "tabs")
	ids := f.liked(t, viewer, 12)
	view, err := f.lists.Create(viewer, TierListInput{ItemType: data.RankedScene, Name: "Tabs", ItemIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, itemID := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.lists.MoveItems(viewer, view.UUID.String(), []uint{itemID}, []string{"s", "a", "b"}[i%3], 0); err != nil {
				t.Errorf("move: %v", err)
			}
		}()
	}
	wg.Wait()
	v, _ := f.lists.Get(viewer, view.UUID.String())
	for i, itemID := range ids {
		if want := []string{"s!", "a!", "b!"}[i%3]; placed(v)[itemID] != want {
			t.Errorf("item %d in %q, want %q", i, placed(v)[itemID], want)
		}
	}
	if v.Version != int64(1+len(ids)) {
		t.Errorf("version %d", v.Version)
	}
}

func TestTierListAccess(t *testing.T) {
	f := newDuelServices(t)
	owner, friend, stranger := f.access(t, "owner"), f.access(t, "friend"), f.access(t, "stranger")
	f.befriend(t, owner.UserID, friend.UserID)
	scene := f.scene(t, "marked")
	marker := func(userID uint, at int) uint {
		m := &data.UserSceneMarker{UserID: userID, SceneID: scene.ID, Timestamp: at, Label: fmt.Sprintf("m%d", at)}
		if err := f.db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	ownerMarker, friendMarker := marker(owner.UserID, 1), marker(friend.UserID, 2)
	f.exec(t, `UPDATE users SET share_markers = true WHERE id = ?`, friend.UserID)
	view, err := f.lists.Create(owner, TierListInput{ItemType: data.RankedMarker, Name: "Moments", Visibility: "friends",
		ItemIDs: []uint{ownerMarker, friendMarker}, Pool: &data.ItemPool{Source: data.PoolMine}})
	if err != nil {
		t.Fatal(err)
	}
	id := view.UUID.String()
	if _, err := f.lists.MoveItems(owner, id, []uint{ownerMarker, friendMarker}, "s", 0); err != nil {
		t.Fatal(err)
	}
	third := marker(owner.UserID, 3)
	if _, err := f.lists.AddItems(owner, id, []uint{third}, nil); err != nil {
		t.Fatal(err)
	}

	// The friend sees the list without the marker that is not shared with them, nor the tray,
	// the pool, what was placed by hand and the ratings
	v, err := f.lists.Get(friend, id)
	if err != nil || len(v.Items) != 1 || v.Items[0].ItemID != friendMarker || v.Mine || v.Pool != nil || v.PoolLabel != "" || v.Items[0].Manual || v.Unavailable != 0 {
		t.Fatalf("seen by the friend: %+v, %v", v, err)
	}
	// With their own stars and like, not those of the owner
	f.exec(t, `INSERT INTO user_scene_ratings (user_id, scene_id, rating) VALUES (?, ?, 5), (?, ?, 2)`, owner.UserID, scene.ID, friend.UserID, scene.ID)
	f.exec(t, `INSERT INTO user_scene_likes (user_id, scene_id) VALUES (?, ?)`, owner.UserID, scene.ID)
	if v, err := f.lists.Get(friend, id); err != nil || v.Items[0].Details.Stars != 2 || v.Items[0].Details.Liked {
		t.Fatalf("details for the friend: %+v, %v", v, err)
	}
	cards, total, err := f.lists.List(friend, data.TierListQuery{OwnerID: owner.UserID, Limit: 10}, 1)
	if err != nil || total != 1 || cards[0].Count != 1 || len(cards[0].TierCounts) != 1 || cards[0].TierCounts["s"] != 1 || cards[0].Pool != nil {
		t.Fatalf("listed for the friend: %+v, %v", cards, err)
	}
	// They change nothing, and only the owner's friends get in
	for name, try := range map[string]func(a *UserAccess) error{
		"move": func(a *UserAccess) error { _, err := f.lists.MoveItems(a, id, []uint{friendMarker}, "", 0); return err },
		"update": func(a *UserAccess) error {
			_, err := f.lists.Update(a, id, TierListUpdate{ExpectedVersion: v.Version})
			return err
		},
		"add":     func(a *UserAccess) error { _, err := f.lists.AddItems(a, id, []uint{friendMarker}, nil); return err },
		"refresh": func(a *UserAccess) error { _, err := f.lists.Refresh(a, id, ""); return err },
		"delete":  func(a *UserAccess) error { return f.lists.Delete(a, id) },
		"unpub":   func(a *UserAccess) error { return f.lists.Unpublish(a, id) },
	} {
		if err := try(friend); !hasCode(err, "TIER_LIST_NOT_FOUND") {
			t.Errorf("%s by a friend: %v", name, err)
		}
	}
	blind := NewUserAccess(friend.UserID, "user", false, PermScenesView, PermTierListsCreate)
	for name, a := range map[string]*UserAccess{"a stranger": stranger, "a friend without tier_lists:view": blind} {
		if _, err := f.lists.Get(a, id); !hasCode(err, "TIER_LIST_NOT_FOUND") {
			t.Errorf("read by %s: %v", name, err)
		}
	}
	for name, a := range map[string]*UserAccess{"a stranger": stranger, "a superuser": NewUserAccess(stranger.UserID, "admin", true)} {
		if _, err := f.duels.Start(a, DuelSessionInput{ItemType: data.RankedMarker, Pool: data.ItemPool{Source: data.PoolTierList, UUID: id}}); !hasCode(err, "POOL_SOURCE_NOT_FOUND") {
			t.Errorf("pool of %s: %v", name, err)
		}
	}
	// The markers of the others are not addable by their id
	if _, err := f.lists.Create(friend, TierListInput{ItemType: data.RankedMarker, Name: "x", ItemIDs: []uint{ownerMarker}}); !hasCode(err, "RANKED_ITEM_NOT_FOUND") {
		t.Errorf("a marker that is not shared was added: %v", err)
	}

	// A copy only holds what they see, private, without the pool
	copied, err := f.lists.Duplicate(friend, id, "")
	if err != nil || copied.Name != "Moments (copy)" || copied.Visibility != "private" || copied.Pool != nil || len(copied.Items) != 1 || !copied.Items[0].Manual {
		t.Fatalf("copy = %+v, %v", copied, err)
	}
	var stored int64
	f.db.Raw(`SELECT COUNT(*) FROM tier_list_items WHERE tier_list_id = ?`, copied.ID).Scan(&stored)
	if stored != 1 {
		t.Fatalf("the copy stores %d items", stored)
	}

	// Audiences need their permission; going back to private never does
	noShare := NewUserAccess(owner.UserID, "user", false, PermScenesView, PermTierListsView, PermTierListsCreate)
	set := func(a *UserAccess, visibility string) error {
		current, err := f.lists.Get(a, id)
		if err != nil {
			return err
		}
		_, err = f.lists.Update(a, id, TierListUpdate{ExpectedVersion: current.Version, Visibility: &visibility})
		return err
	}
	if err := set(owner, "public"); !hasCode(err, "TIER_LIST_PUBLISH_FORBIDDEN") {
		t.Errorf("published without the permission: %v", err)
	}
	if err := set(noShare, "followers"); !hasCode(err, "TIER_LIST_SHARE_FORBIDDEN") {
		t.Errorf("shared without the permission: %v", err)
	}
	if err := set(noShare, "private"); err != nil {
		t.Errorf("back to private: %v", err)
	}
	if _, err := f.lists.Get(friend, id); !hasCode(err, "TIER_LIST_NOT_FOUND") {
		t.Errorf("a private list read by a friend: %v", err)
	}
	publisher := NewUserAccess(owner.UserID, "moderator", false, append([]string{PermTierListsPublish}, duelUserPerms...)...)
	if err := set(publisher, "public"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lists.Get(stranger, id); err != nil {
		t.Errorf("a public list: %v", err)
	}
	if err := f.lists.Unpublish(NewUserAccess(stranger.UserID, "moderator", false, PermTierListsModerate), id); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.lists.Get(owner, id); v.Visibility != "private" {
		t.Errorf("visibility %q after the moderation", v.Visibility)
	}
}

func TestTierListLimitsAndComparison(t *testing.T) {
	f := newDuelServices(t)
	owner, friend := f.access(t, "a"), f.access(t, "b")
	f.befriend(t, owner.UserID, friend.UserID)
	ids := f.liked(t, owner, 12)
	limit, items := 1, 11
	if _, err := f.duels.UpdateSettings(DuelSettingsUpdate{MaxListsPerUser: &limit, MaxItemsPerList: &items}); err != nil {
		t.Fatal(err)
	}
	tooMany := 5001
	if _, err := f.duels.UpdateSettings(DuelSettingsUpdate{MaxPoolItems: &tooMany}); !apperrors.IsValidation(err) {
		t.Fatalf("a setting out of its bounds: %v", err)
	}
	if _, err := f.lists.Create(owner, TierListInput{ItemType: data.RankedScene, Name: "x", ItemIDs: ids}); !hasCode(err, "TIER_LIST_FULL") {
		t.Fatalf("too many items: %v", err)
	}
	mine, err := f.lists.Create(owner, TierListInput{ItemType: data.RankedScene, Name: "Mine", ItemIDs: ids[:4]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.lists.Create(owner, TierListInput{ItemType: data.RankedScene, Name: "Second"}); !hasCode(err, "TIER_LIST_LIMIT") {
		t.Fatalf("a list over the limit: %v", err)
	}
	// A pool fills what is left
	out, err := f.lists.AddItems(owner, mine.UUID.String(), nil, &data.ItemPool{Source: data.PoolLiked})
	if err != nil || len(out.Items) != 11 || out.Added != 7 {
		t.Fatalf("added %d of %d, %v", out.Added, len(out.Items), err)
	}
	if _, err := f.lists.AddItems(owner, mine.UUID.String(), []uint{ids[11], ids[0]}, nil); err != nil && !hasCode(err, "TIER_LIST_FULL") {
		t.Fatal(err)
	}

	two := data.Tiers{{Name: "Yes", Color: "#00FF00", Share: 50}, {Name: "No", Color: "#ff0000", Share: 50}}
	theirs, err := f.lists.Create(friend, TierListInput{ItemType: data.RankedScene, Name: "Theirs", Visibility: "friends", Tiers: two, ItemIDs: ids[:4]})
	if err != nil {
		t.Fatal(err)
	}
	move := func(a *UserAccess, l *TierListView, tier string, ids ...uint) {
		t.Helper()
		if _, err := f.lists.MoveItems(a, l.UUID.String(), ids, tier, 0); err != nil {
			t.Fatal(err)
		}
	}
	yes, no := theirs.Tiers[0].Key, theirs.Tiers[1].Key
	move(owner, mine, "s", ids[0], ids[1])
	move(owner, mine, "b", ids[2])
	move(friend, theirs, yes, ids[0], ids[2])
	move(friend, theirs, no, ids[1], ids[3])
	cmp, err := f.lists.Compare(owner, mine.UUID.String(), theirs.UUID.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Items) != 3 || cmp.Items[0].Card.ID != ids[1] || cmp.Items[0].Difference != -1 || cmp.Items[1].Card.ID != ids[2] || cmp.Items[1].Difference != 0.5 ||
		cmp.Agreement != 50 || cmp.OnlyMine != 0 || cmp.OnlyOther != 1 {
		t.Fatalf("comparison = %+v", cmp)
	}
	if _, err := f.lists.Compare(friend, theirs.UUID.String(), mine.UUID.String()); !hasCode(err, "TIER_LIST_NOT_FOUND") {
		t.Fatalf("compared with a private list: %v", err)
	}
}

func TestTierListSharedInAMessageAndProfile(t *testing.T) {
	f := newDuelServices(t)
	owner, friend := f.access(t, "a", PermMessagesUse), f.access(t, "b", PermMessagesUse)
	f.befriend(t, owner.UserID, friend.UserID)
	ids := f.liked(t, owner, 2)
	l, err := f.lists.Create(owner, TierListInput{ItemType: data.RankedScene, Name: "Shared", Visibility: "friends", ItemIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.lists.MoveItems(owner, l.UUID.String(), ids, "a", 0); err != nil {
		t.Fatal(err)
	}
	listID, err := f.lists.ShareableID(owner, l.UUID)
	if err != nil || listID != l.ID {
		t.Fatalf("shareable: %d, %v", listID, err)
	}
	kind := data.AttachmentTierList
	sender := owner.UserID
	msgs := []data.Message{{ID: 1, SenderID: &sender, AttachmentKind: &kind, AttachmentTierListID: &listID}}
	messages := &MessageService{logger: zap.NewNop()}
	messages.SetTierLists(f.lists)
	card := func(a *UserAccess) *AttachmentView {
		t.Helper()
		out, err := messages.resolveAttachments(context.Background(), msgs, a)
		if err != nil {
			t.Fatal(err)
		}
		return out[1]
	}
	if c := card(friend); !c.Available || c.TierList.Name != "Shared" || c.TierList.ItemCount != 2 {
		t.Fatalf("card = %+v", c)
	}
	if c := card(f.access(t, "stranger")); c.Available || c.Reason != ShareReasonPrivate || c.TierList != nil {
		t.Fatalf("card for a stranger = %+v", c)
	}
	for viewerID, want := range map[uint]int{owner.UserID: 1, friend.UserID: 1, f.user(t, "nobody").ID: 0} {
		if cards, total, err := f.lists.ProfileLists(owner.UserID, viewerID, 4); err != nil || len(cards) != want || int(total) != want {
			t.Errorf("profile for %d: %d lists, %v", viewerID, len(cards), err)
		}
	}
	if err := f.lists.Delete(owner, l.UUID.String()); err != nil {
		t.Fatal(err)
	}
	if c := card(friend); c.Available || c.Reason != ShareReasonNotFound {
		t.Fatalf("card of a deleted list = %+v", c)
	}
	if _, err := f.lists.ShareableID(owner, l.UUID); !hasCode(err, "TIER_LIST_NOT_FOUND") {
		t.Fatalf("deleted list: %v", err)
	}
	if err := f.lists.Delete(owner, l.UUID.String()); !hasCode(err, "TIER_LIST_NOT_FOUND") || errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("deleted twice: %v", err)
	}
}

func TestRankingToRatings(t *testing.T) {
	f := newDuelServices(t)
	viewer := f.access(t, "stars")
	ids := f.liked(t, viewer, 6)
	f.rank(t, viewer, data.RankedScene, ids)
	f.exec(t, `INSERT INTO user_scene_ratings (user_id, scene_id, rating) VALUES (?, ?, 1)`, viewer.UserID, ids[0])
	if _, err := f.duels.PreviewRatings(viewer, data.RankedMarker, RatingsInput{Min: 1, Max: 5}); !apperrors.IsValidation(err) {
		t.Fatalf("stars for markers: %v", err)
	}
	p, err := f.duels.PreviewRatings(viewer, data.RankedScene, RatingsInput{Min: 3, Max: 4})
	if err != nil || p.Ranked != 6 || p.KeptRated != 1 || len(p.Changes) != 5 || p.Changes[4].Rating != 3 || p.Changes[4].Card.ID != ids[5] {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if all, _ := f.duels.PreviewRatings(viewer, data.RankedScene, RatingsInput{Min: 3, Max: 4, Overwrite: true}); all.TotalChanges != 6 || all.Changes[0].Current != 1 || all.Changes[0].Rating != 4 {
		t.Fatalf("preview with overwrite = %+v", all)
	}
	stars, _ := f.duelRepo.StarRatings(viewer.UserID, data.RankedScene, ids)
	if len(stars) != 1 {
		t.Fatalf("the preview wrote ratings: %v", stars)
	}
	// One was rated meanwhile: it is left alone
	f.exec(t, `INSERT INTO user_scene_ratings (user_id, scene_id, rating) VALUES (?, ?, 0.5)`, viewer.UserID, ids[5])
	changes := make([]data.RatingChange, len(p.Changes))
	for i, c := range p.Changes {
		changes[i] = data.RatingChange{ItemID: c.Card.ID, Rating: c.Rating, Expected: c.Current}
	}
	applied, err := f.duels.ApplyRatings(viewer, data.RankedScene, changes)
	stars, _ = f.duelRepo.StarRatings(viewer.UserID, data.RankedScene, ids)
	if err != nil || applied != 4 || stars[ids[0]] != 1 || stars[ids[5]] != 0.5 || stars[ids[4]] != 3 {
		t.Fatalf("applied %d (%v): %v", applied, err, stars)
	}
	page, err := f.duels.Ranking(viewer, data.RankedScene, true, 1, 3)
	if err != nil || len(page.Items) != 3 || page.Total != 6 || page.Items[0].ItemID != ids[0] || *page.Items[0].Rank != 1 {
		t.Fatalf("ranking = %+v, %v", page, err)
	}
	if r, err := f.duels.Rank(viewer, data.RankedScene, ids[2]); err != nil || *r.Rank != 3 {
		t.Fatalf("rank = %+v, %v", r, err)
	}
	if r, err := f.duels.Rank(f.access(t, "fresh"), data.RankedScene, ids[2]); err != nil || r != nil {
		t.Fatalf("rank of somebody who never compared = %+v, %v", r, err)
	}
}
