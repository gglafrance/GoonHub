package data

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestTierListRepository(t *testing.T) {
	f := newDuelFixture(t)
	repo := NewTierListRepository(f.db)
	ids := f.scenes(4)
	key := func(k string) *string { return &k }
	newList := func(name string) *TierList {
		return &TierList{UserID: f.userID, ItemType: RankedScene, Name: name, Visibility: "private", AutoBy: TierAutoByShare,
			Tiers: Tiers{{Key: "s", Name: "S", Share: 50}, {Key: "a", Name: "A", Share: 50}}}
	}
	l := newList("First")
	f.must(repo.Create(l, []TierListItem{
		{ItemID: ids[0], TierKey: key("a"), Position: 1}, {ItemID: ids[1], TierKey: key("a")},
		{ItemID: ids[2]}, {ItemID: ids[3], TierKey: key("s"), Manual: true}}, 2))

	order := func(items []TierListItem) []uint {
		out := make([]uint, len(items))
		for i, it := range items {
			out[i] = it.ItemID
		}
		return out
	}
	same := func(got []uint, want ...uint) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	items, err := repo.Items(l.ID)
	f.must(err)
	if !same(order(items), ids[3], ids[1], ids[0], ids[2]) {
		t.Fatalf("order = %v", order(items))
	}

	// The limit also holds for concurrent creations
	var wg sync.WaitGroup
	var mu sync.Mutex
	refused := 0
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := repo.Create(newList("Race"), nil, 2); errors.Is(err, ErrTierListLimit) {
				mu.Lock()
				refused++
				mu.Unlock()
			} else if err != nil {
				t.Errorf("create: %v", err)
			}
		}()
	}
	wg.Wait()
	if refused != 2 {
		t.Fatalf("%d creations refused, want 2", refused)
	}

	// A change bumps the version, nothing changed does not
	got, items, err := repo.Mutate(f.userID, l.UUID, func(l *TierList, items []TierListItem) ([]TierListItem, error) {
		items[1].TierKey = nil
		return items[:3], nil
	})
	f.must(err)
	if got.Version != 2 || len(items) != 3 {
		t.Fatalf("version %d, %d items", got.Version, len(items))
	}
	stored, err := repo.Items(l.ID)
	f.must(err)
	if !same(order(stored), ids[3], ids[0], ids[1]) {
		t.Fatalf("after the change = %v", order(stored))
	}
	if got, _, err = repo.Mutate(f.userID, l.UUID, func(_ *TierList, items []TierListItem) ([]TierListItem, error) { return items, nil }); err != nil || got.Version != 2 {
		t.Fatalf("unchanged: version %d, %v", got.Version, err)
	}

	// Trashed scenes are not counted nor previewed, and come back
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[3]).Error)
	p, err := repo.Previews(f.userID, []TierList{*l}, 1)
	f.must(err)
	if p[l.ID].Count != 2 || len(p[l.ID].Items) != 1 || p[l.ID].Items[0].ItemID != ids[0] {
		t.Fatalf("preview = %+v", p[l.ID])
	}
	// The items by tier are counted beyond the ones shown
	if c := p[l.ID].TierCounts; len(c) != 2 || c["a"] != 1 || c[""] != 1 {
		t.Fatalf("counts by tier = %v", c)
	}
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NULL WHERE id = ?`, ids[3]).Error)
	if p, _ = repo.Previews(f.userID, []TierList{*l}, 1); p[l.ID].Count != 3 {
		t.Fatalf("preview after the restore = %+v", p[l.ID])
	}
	// A deleted scene leaves for good
	f.must(f.db.Exec(`DELETE FROM scenes WHERE id = ?`, ids[3]).Error)
	if items, _ := repo.Items(l.ID); len(items) != 2 {
		t.Fatalf("%d items after the deletion", len(items))
	}
}

// Who sees a list, by audience and relation: the same answers as the privacy audiences.
func TestTierListAudiences(t *testing.T) {
	f := newDuelFixture(t)
	repo := NewTierListRepository(f.db)
	suffix := uuid.NewString()[:8]
	users := map[string]*User{}
	for _, name := range []string{"stranger", "follower", "mutual", "friend"} {
		u := &User{Username: "tier-" + name + "-" + suffix, Password: "x", Role: "user"}
		f.must(f.db.Create(u).Error)
		users[name] = u
		t.Cleanup(func() { f.db.Delete(u) })
	}
	follow := func(from, to uint) {
		f.must(f.db.Exec(`INSERT INTO user_follows (follower_id, followed_id) VALUES (?, ?)`, from, to).Error)
	}
	follow(users["follower"].ID, f.userID)
	follow(users["mutual"].ID, f.userID)
	follow(f.userID, users["mutual"].ID)
	f.must(f.db.Exec(`INSERT INTO user_friendships (user_low_id, user_high_id) VALUES (LEAST(?::bigint, ?::bigint), GREATEST(?::bigint, ?::bigint))`,
		f.userID, users["friend"].ID, f.userID, users["friend"].ID).Error)

	for visibility, allowed := range map[string]string{
		"private": "", "friends": "friend", "mutuals": "friend mutual", "followers": "friend mutual follower", "public": "friend mutual follower stranger",
	} {
		l := &TierList{UserID: f.userID, ItemType: RankedScene, Name: visibility, Visibility: visibility, AutoBy: TierAutoByShare, Tiers: Tiers{}}
		f.must(repo.Create(l, nil, 0))
		for name, u := range users {
			want := false
			for _, a := range strings.Fields(allowed) {
				want = want || a == name
			}
			if got, err := repo.VisibleTo(u.ID, l.ID); err != nil || got != want {
				t.Errorf("%s list for a %s: %v (%v), want %v", visibility, name, got, err, want)
			}
			rows, _, err := repo.List(TierListQuery{ViewerID: u.ID, OwnerID: f.userID, Limit: 50})
			f.must(err)
			listed := false
			for _, row := range rows {
				listed = listed || row.ID == l.ID
			}
			if listed != want {
				t.Errorf("%s list listed for a %s: %v, want %v", visibility, name, listed, want)
			}
		}
		if _, _, err := repo.Mutate(users["friend"].ID, l.UUID, func(_ *TierList, items []TierListItem) ([]TierListItem, error) { return items, nil }); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("a friend can change a %s list: %v", visibility, err)
		}
	}
	rows, _, err := repo.List(TierListQuery{ViewerID: users["stranger"].ID, OwnerID: f.userID, Related: true, Limit: 50})
	f.must(err)
	if len(rows) != 0 {
		t.Fatalf("lists of related people for a stranger = %d", len(rows))
	}
	mine, total, err := repo.List(TierListQuery{ViewerID: f.userID, Mine: true, Limit: 2})
	f.must(err)
	if len(mine) != 2 || total != 5 {
		t.Fatalf("mine = %d of %d", len(mine), total)
	}
}
