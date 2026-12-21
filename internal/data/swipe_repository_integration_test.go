package data

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// The Swipe Match repository alone (the sessions themselves are tested with the service,
// internal/swipe/service_integration_test.go).

func swipeUsers(t *testing.T, db *gorm.DB, base string, n int) []User {
	t.Helper()
	users := make([]User, n)
	for i := range users {
		users[i] = User{Username: fmt.Sprintf("swipe-%s-%d", base, i), Password: "x", Role: "user"}
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("username LIKE ?", "swipe-"+base+"-%").Delete(&User{}) })
	return users
}

func swipeScenes(t *testing.T, db *gorm.DB, base string, durations ...int) []uint {
	t.Helper()
	ids := make([]uint, len(durations))
	for i, d := range durations {
		s := Scene{Title: fmt.Sprintf("s%d", i), StoredPath: fmt.Sprintf("/import-test/%s/%d.mp4", base, i), Duration: d,
			ThumbnailPath: "x", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
		ids[i] = s.ID
	}
	return ids
}

func TestSwipeRepository_DeletedAccount(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	base := f.user.Username[len("import-test-"):]
	repo := NewSwipeRepository(db)
	users := swipeUsers(t, db, base, 3)
	scenes := swipeScenes(t, db, base, 100, 100)
	now := time.Now()
	s := &SwipeSession{CreatorID: users[0].ID, Name: "x", Rule: SwipeRuleAll, Source: SwipeSource{Kind: SwipeSourceLibrary}, ExpiresAt: now.Add(time.Hour)}
	var members []SwipeParticipant
	for _, u := range users {
		members = append(members, SwipeParticipant{UserID: u.ID, Status: SwipeMemberJoined, Seed: 1, InvitedAt: now, JoinedAt: &now})
	}
	if err := repo.Create(s, members, scenes, 5, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Vote(s.ID, users[2].ID, scenes[0], SwipeVoteNo, now); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&users[2]).Error; err != nil {
		t.Fatalf("delete the account: %v", err)
	}
	// The refusal of the deleted account stays: it must not turn into a match
	for i, want := range []bool{false, true} {
		var res *SwipeVoteResult
		for _, u := range users[:2] {
			var err error
			if res, err = repo.Vote(s.ID, u.ID, scenes[i], SwipeVoteYes, now); err != nil {
				t.Fatal(err)
			}
		}
		if res.NewMatch != want {
			t.Errorf("scene %d: match = %v, want %v", i, res.NewMatch, want)
		}
	}
	if err := db.Delete(&users[1]).Error; err != nil {
		t.Fatal(err)
	}
	over, err := repo.EndDue(now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(over, func(x SwipeSession) bool {
		return x.ID == s.ID && x.EndReason != nil && *x.EndReason == SwipeEndAlone && x.Source.Kind == SwipeSourceLibrary
	}) {
		t.Fatalf("a session with one account left was not closed: %+v", over)
	}
	// Deleting the creator deletes the session
	if err := db.Delete(&users[0]).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(s.UUID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("session of a deleted account: %v", err)
	}
}

func TestSwipeRepository_Pool(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	base := f.user.Username[len("import-test-"):]
	repo := NewSwipeRepository(db)
	scenes := swipeScenes(t, db, base, 30, 100, 100, 900, 100)
	if err := db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id = ?", scenes[4]).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO user_scene_watches (user_id, scene_id, watched_at) VALUES (?, ?, NOW())", f.user.ID, scenes[2]).Error; err != nil {
		t.Fatal(err)
	}
	q := SwipePoolQuery{MinDuration: 60, MaxDuration: 600, UnwatchedBy: []uint{f.user.ID}}
	got, err := repo.FilterScenes([]uint{scenes[4], scenes[3], scenes[2], scenes[1], scenes[1], scenes[0]}, q)
	if err != nil || !slices.Equal(got, []uint{scenes[1]}) {
		t.Fatalf("filtered = %v, %v", got, err)
	}
	// More than there is: the fallback reads them all, each once
	all, err := repo.RandomScenes(SwipePoolQuery{MinDuration: 60}, 5000)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint]bool{}
	for _, id := range all {
		if seen[id] {
			t.Fatalf("scene %d drawn twice", id)
		}
		seen[id] = true
	}
	if !seen[scenes[1]] || !seen[scenes[3]] || seen[scenes[0]] || seen[scenes[4]] {
		t.Fatalf("drawn: %v", all)
	}
	few, err := repo.RandomScenes(SwipePoolQuery{Exclude: []uint{scenes[1]}}, 2)
	if err != nil || len(few) != 2 || slices.Contains(few, scenes[1]) {
		t.Fatalf("few = %v, %v", few, err)
	}
	rows, err := repo.SceneRows(scenes)
	if err != nil || len(rows) != 4 {
		t.Fatalf("cards = %v, %v", rows, err)
	}
}

func TestSwipeRepository_Settings(t *testing.T) {
	db := importTestDB(t)
	repo := NewSwipeRepository(db)
	before, err := repo.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM swipe_settings") })
	def := DefaultSwipeSettings()
	if before.MaxDeckSize != def.MaxDeckSize || !before.Enabled {
		t.Fatalf("settings before any change = %+v", before)
	}
	def.Enabled, def.RetentionDays, def.DefaultMinDuration = false, 0, 0
	for range 2 {
		if err := repo.SaveSettings(&def); err != nil {
			t.Fatal(err)
		}
	}
	after, err := repo.GetSettings()
	if err != nil || after.Enabled || after.RetentionDays != 0 || after.DefaultMinDuration != 0 {
		t.Fatalf("saved zero values = %+v, %v", after, err)
	}
}
