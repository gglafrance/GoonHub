package data

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the watch later queries (docs/WATCH_LATER.md), on the disposable import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN): add at the bottom and the top, skip and
// re-add, visibility (trashed scene, marker no longer shared), reorder with hidden items,
// watched items, removals, the size limit and concurrent adds.
func TestWatchLaterRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewWatchLaterRepository(db)
	suffix := uuid.NewString()[:8]
	userID := f.user.ID

	sharer := User{Username: "wl-sharer-" + suffix, Password: "x", Role: "user", ShareMarkers: true}
	if err := db.Create(&sharer).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { db.Delete(&sharer) })

	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	newScene := func(name string) *Scene {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Duration: 600, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	a, b, c, d := newScene("wl-a"), newScene("wl-b"), newScene("wl-c"), newScene("wl-d")

	end := 40
	own := &UserSceneMarker{UserID: userID, SceneID: a.ID, Timestamp: 10, EndTimestamp: &end, Label: "Kiss", Color: "#FF0000", ThumbnailPath: "own.webp"}
	shared := &UserSceneMarker{UserID: sharer.ID, SceneID: b.ID, Timestamp: 100, Label: "Hug", Color: "#FFFFFF"}
	for _, m := range []*UserSceneMarker{own, shared} {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("create marker: %v", err)
		}
	}
	t.Cleanup(func() {
		db.Where("user_id IN ?", []uint{userID, sharer.ID}).Delete(&UserSceneMarker{})
	})

	order := func(withMarkers bool) []string {
		t.Helper()
		rows, err := repo.List(userID, withMarkers)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		out := make([]string, len(rows))
		for i, row := range rows {
			switch {
			case row.MarkerID != nil && *row.MarkerID == own.ID:
				out[i] = "own"
			case row.MarkerID != nil && *row.MarkerID == shared.ID:
				out[i] = "shared"
			case row.SceneID == a.ID:
				out[i] = "a"
			case row.SceneID == b.ID:
				out[i] = "b"
			case row.SceneID == c.ID:
				out[i] = "c"
			case row.SceneID == d.ID:
				out[i] = "d"
			}
		}
		return out
	}
	expect := func(withMarkers bool, want ...string) {
		t.Helper()
		got := order(withMarkers)
		if len(got) != len(want) {
			t.Fatalf("queue = %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("queue = %v, want %v", got, want)
			}
		}
	}

	// Bottom, then top (the given order is kept at the top), duplicates skipped
	if n, err := repo.Add(userID, []WatchLaterRef{{SceneID: a.ID}, {SceneID: b.ID}, {SceneID: a.ID}}, false, 0); err != nil || n != 2 {
		t.Fatalf("add bottom = %d, %v", n, err)
	}
	if n, err := repo.Add(userID, []WatchLaterRef{{SceneID: c.ID}, {MarkerID: own.ID}, {SceneID: a.ID}}, true, 0); err != nil || n != 2 {
		t.Fatalf("add top = %d, %v", n, err)
	}
	if n, err := repo.Add(userID, []WatchLaterRef{{MarkerID: shared.ID}}, false, 0); err != nil || n != 1 {
		t.Fatalf("add shared marker = %d, %v", n, err)
	}
	expect(true, "c", "own", "a", "b", "shared")
	expect(false, "c", "a", "b")

	rows, err := repo.List(userID, true)
	if err != nil {
		t.Fatal(err)
	}
	if m := rows[1]; m.SceneID != a.ID || m.Timestamp == nil || *m.Timestamp != 10 || m.EndTimestamp == nil ||
		*m.EndTimestamp != 40 || m.Label != "Kiss" || m.Color != "#FF0000" || m.ThumbnailPath != "own.webp" ||
		m.MarkerUserID == nil || *m.MarkerUserID != userID || m.MarkerUpdatedAt == nil {
		t.Fatalf("marker row = %+v", m)
	}

	scenes, markers, err := repo.Refs(userID, true)
	if err != nil || len(scenes) != 3 || len(markers) != 2 || scenes[0] != c.ID || markers[0] != own.ID {
		t.Fatalf("refs = %v %v, %v", scenes, markers, err)
	}

	// Limit: 5 rows, one more is refused
	if _, err := repo.Add(userID, []WatchLaterRef{{SceneID: d.ID}}, false, 5); !errors.Is(err, ErrWatchLaterFull) {
		t.Fatalf("full queue: %v", err)
	}

	// Hidden: a trashed scene and a marker no longer shared (kept, not listed)
	now := time.Now()
	if err := db.Model(&Scene{}).Where("id = ?", b.ID).Update("trashed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&User{}).Where("id = ?", sharer.ID).Update("share_markers", false).Error; err != nil {
		t.Fatal(err)
	}
	expect(true, "c", "own", "a")

	// Reorder the visible items: the hidden ones follow, in their order
	byName := map[string]uint{}
	for _, row := range rows {
		switch {
		case row.MarkerID != nil && *row.MarkerID == own.ID:
			byName["own"] = row.ID
		case row.MarkerID != nil:
			byName["shared"] = row.ID
		case row.SceneID == a.ID:
			byName["a"] = row.ID
		case row.SceneID == b.ID:
			byName["b"] = row.ID
		case row.SceneID == c.ID:
			byName["c"] = row.ID
		}
	}
	if err := repo.Reorder(userID, []uint{byName["a"], byName["c"], byName["own"]}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	if err := db.Model(&Scene{}).Where("id = ?", b.ID).Update("trashed_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&User{}).Where("id = ?", sharer.ID).Update("share_markers", true).Error; err != nil {
		t.Fatal(err)
	}
	expect(true, "a", "c", "own", "b", "shared")

	// Another user's item IDs are ignored
	other := User{Username: "wl-other-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&other) })
	if n, err := repo.RemoveItems(other.ID, []uint{byName["a"]}); err != nil || n != 0 {
		t.Fatalf("remove another user's item = %d, %v", n, err)
	}

	// Watched: marked once, re-adding marks it unwatched, cleared with the watched items
	if n, err := repo.MarkWatched(userID, WatchLaterRef{SceneID: a.ID}, now); err != nil || n != 1 {
		t.Fatalf("mark watched = %d, %v", n, err)
	}
	if n, err := repo.MarkWatched(userID, WatchLaterRef{SceneID: a.ID}, now); err != nil || n != 0 {
		t.Fatalf("mark watched twice = %d, %v", n, err)
	}
	if n, err := repo.Add(userID, []WatchLaterRef{{SceneID: a.ID}}, false, 0); err != nil || n != 0 {
		t.Fatalf("re-add = %d, %v", n, err)
	}
	if rows, _ := repo.List(userID, false); rows[0].WatchedAt != nil {
		t.Fatalf("re-added item still watched: %+v", rows[0])
	}
	if _, err := repo.MarkWatched(userID, WatchLaterRef{MarkerID: own.ID}, now); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.ClearWatched(userID); err != nil || n != 1 {
		t.Fatalf("clear watched = %d, %v", n, err)
	}
	expect(true, "a", "c", "b", "shared")

	// Removals by scene and marker, then by item
	if n, err := repo.Remove(userID, []WatchLaterRef{{SceneID: c.ID}, {MarkerID: shared.ID}, {SceneID: d.ID}}); err != nil || n != 2 {
		t.Fatalf("remove = %d, %v", n, err)
	}
	if n, err := repo.RemoveItems(userID, []uint{byName["a"]}); err != nil || n != 1 {
		t.Fatalf("remove items = %d, %v", n, err)
	}
	expect(true, "b")

	// Filters used before adding
	if err := db.Model(&Scene{}).Where("id = ?", d.ID).Update("trashed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if live, err := repo.FilterLiveSceneIDs([]uint{d.ID, c.ID, c.ID}); err != nil || len(live) != 1 || live[0] != c.ID {
		t.Fatalf("live scenes = %v, %v", live, err)
	}
	if err := db.Model(&User{}).Where("id = ?", sharer.ID).Update("share_markers", false).Error; err != nil {
		t.Fatal(err)
	}
	if visible, err := repo.FilterVisibleMarkerIDs(userID, []uint{shared.ID, own.ID}); err != nil || len(visible) != 1 || visible[0] != own.ID {
		t.Fatalf("visible markers = %v, %v", visible, err)
	}

	// Concurrent adds: the limit and distinct positions hold
	if _, err := repo.Clear(userID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	refs := []WatchLaterRef{{SceneID: a.ID}, {SceneID: b.ID}, {SceneID: c.ID}, {MarkerID: own.ID}}
	for _, ref := range refs {
		wg.Add(1)
		go func(ref WatchLaterRef) {
			defer wg.Done()
			if _, err := repo.Add(userID, []WatchLaterRef{ref}, false, 3); err != nil && !errors.Is(err, ErrWatchLaterFull) {
				t.Errorf("concurrent add: %v", err)
			}
		}(ref)
	}
	wg.Wait()
	var positions []int
	if err := db.Model(&WatchLaterItem{}).Where("user_id = ?", userID).Order("position").Pluck("position", &positions).Error; err != nil {
		t.Fatal(err)
	}
	if len(positions) != 3 || positions[0] == positions[1] || positions[1] == positions[2] {
		t.Fatalf("positions after concurrent adds = %v", positions)
	}

	// The account deletion takes the queue with it (checked on the other user)
	if _, err := repo.Add(other.ID, []WatchLaterRef{{SceneID: a.ID}}, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&other).Error; err != nil {
		t.Fatal(err)
	}
	var left int64
	if err := db.Model(&WatchLaterItem{}).Where("user_id = ?", other.ID).Count(&left).Error; err != nil || left != 0 {
		t.Fatalf("items left after the account deletion = %d, %v", left, err)
	}
}
