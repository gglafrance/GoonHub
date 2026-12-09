package data

import (
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the bulk O ("O all" of a mosaic, docs/MOSAIC.md) on the disposable import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN): one O per live scene in one transaction,
// dated events at the same time, trashed and deleted scenes left out, and the undo removing
// exactly those O (the older ones and the other user's stay).
func TestInteractionRepository_JizzBulk(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewInteractionRepository(db)
	userID := f.user.ID

	other := User{Username: f.user.Username + "-o", Password: "x", Role: "user"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { db.Delete(&other) })

	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	newScene := func(name string) *Scene {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	a, b, trashed := newScene("jb-a"), newScene("jb-b"), newScene("jb-trashed")
	if err := db.Model(&Scene{}).Where("id = ?", trashed.ID).Update("trashed_at", time.Now()).Error; err != nil {
		t.Fatalf("trash: %v", err)
	}
	t.Cleanup(func() {
		db.Where("user_id IN ?", []uint{userID, other.ID}).Delete(&UserSceneJizzEvent{})
		db.Where("user_id IN ?", []uint{userID, other.ID}).Delete(&UserSceneJizzed{})
	})

	// a already has 2 O (one dated earlier), the other user has one on a
	if _, err := repo.IncrementJizzed(userID, a.ID); err != nil {
		t.Fatalf("single O: %v", err)
	}
	if err := repo.SetJizzedCount(userID, a.ID, 2); err != nil {
		t.Fatalf("set count: %v", err)
	}
	if _, err := repo.IncrementJizzed(other.ID, a.ID); err != nil {
		t.Fatalf("other user's O: %v", err)
	}

	at := time.Now().UTC().Truncate(time.Microsecond)
	counts, err := repo.IncrementJizzedBulk(userID, []uint{a.ID, b.ID, trashed.ID, a.ID, 999999999}, at)
	if err != nil {
		t.Fatalf("bulk: %v", err)
	}
	if len(counts) != 2 || counts[a.ID] != 3 || counts[b.ID] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	var dated int64
	db.Model(&UserSceneJizzEvent{}).Where("user_id = ? AND jizzed_at = ?", userID, at).Count(&dated)
	if dated != 2 {
		t.Fatalf("dated O at the bulk time = %d, want 2", dated)
	}
	if n, _ := repo.GetJizzedCount(userID, trashed.ID); n != 0 {
		t.Fatalf("trashed scene got an O: %d", n)
	}

	// Undo: exactly the O of that time; a wrong time undoes nothing
	if counts, err := repo.UndoJizzedBulk(userID, []uint{a.ID, b.ID}, at.Add(time.Microsecond)); err != nil || len(counts) != 0 {
		t.Fatalf("undo at another time = %v %v", counts, err)
	}
	counts, err = repo.UndoJizzedBulk(userID, []uint{a.ID, b.ID, trashed.ID}, at)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if len(counts) != 2 || counts[a.ID] != 2 || counts[b.ID] != 0 {
		t.Fatalf("undo counts = %v", counts)
	}
	if n, _ := repo.GetJizzedCount(userID, b.ID); n != 0 {
		t.Fatalf("b count after undo = %d", n)
	}
	var row int64
	db.Model(&UserSceneJizzed{}).Where("user_id = ? AND scene_id = ?", userID, b.ID).Count(&row)
	if row != 0 {
		t.Fatal("the row of a count back to 0 was kept")
	}
	events, _ := repo.GetJizzEvents(userID, a.ID)
	if len(events) != 1 {
		t.Fatalf("a dated O after undo = %d, want the older one", len(events))
	}
	if n, _ := repo.GetJizzedCount(other.ID, a.ID); n != 1 {
		t.Fatalf("other user's count = %d", n)
	}
	// Undo again: nothing left to undo
	if counts, err := repo.UndoJizzedBulk(userID, []uint{a.ID}, at); err != nil || len(counts) != 0 {
		t.Fatalf("second undo = %v %v", counts, err)
	}
}
