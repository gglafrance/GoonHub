package data

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration test of the What's new read state and announcements against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database, see importTestDB).
func TestWhatsNewRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	newUser := func(prefix string) User {
		u := User{Username: prefix + uuid.NewString()[:8], Password: "x", Role: "user"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, u.ID) })
		return u
	}
	reader := newUser("wn-reader-")
	author := newUser("wn-author-")
	repo := NewWhatsNewRepository(db)

	created, err := repo.UserCreatedAt(ctx, reader.ID)
	if err != nil || created.IsZero() || time.Since(created) > time.Hour {
		t.Fatalf("created at: %v, err %v", created, err)
	}
	if _, err := repo.UserCreatedAt(ctx, 0); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown user: %v", err)
	}

	// Read state: insert, duplicates ignored, per user
	keys, err := repo.ReadKeys(ctx, reader.ID)
	if err != nil || len(keys) != 0 {
		t.Fatalf("no reads: %v, err %v", keys, err)
	}
	if err := repo.MarkRead(ctx, reader.ID, []string{"b-entry", "a-entry", "b-entry"}); err != nil {
		t.Fatalf("mark: %v", err)
	}
	if err := repo.MarkRead(ctx, reader.ID, []string{"a-entry"}); err != nil {
		t.Fatalf("mark again: %v", err)
	}
	if err := repo.MarkRead(ctx, reader.ID, nil); err != nil {
		t.Fatalf("mark nothing: %v", err)
	}
	keys, err = repo.ReadKeys(ctx, reader.ID)
	if err != nil || !reflect.DeepEqual(keys, []string{"a-entry", "b-entry"}) {
		t.Fatalf("reads: %v, err %v", keys, err)
	}
	if keys, _ := repo.ReadKeys(ctx, author.ID); len(keys) != 0 {
		t.Fatalf("reads of another user: %v", keys)
	}

	// Announcements: create, author name, list order, update, delete with read state
	authorID := author.ID
	first := &Announcement{Title: "First", Body: "One", AuthorID: &authorID}
	if err := repo.CreateAnnouncement(ctx, first); err != nil || first.ID == 0 {
		t.Fatalf("create: %+v, err %v", first, err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM announcements WHERE id = ?`, first.ID) })
	second := &Announcement{Title: "Second"}
	if err := repo.CreateAnnouncement(ctx, second); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM announcements WHERE id = ?`, second.ID) })

	got, err := repo.GetAnnouncement(ctx, first.ID)
	if err != nil || got.Title != "First" || got.Body != "One" || got.AuthorName != author.Username || got.AuthorID == nil || *got.AuthorID != author.ID {
		t.Fatalf("get: %+v, err %v", got, err)
	}
	list, err := repo.ListAnnouncements(ctx, 1000)
	if err != nil || len(list) < 2 {
		t.Fatalf("list: %v, err %v", list, err)
	}
	pos := map[uint]int{}
	for i, a := range list {
		pos[a.ID] = i
	}
	if pos[second.ID] > pos[first.ID] {
		t.Fatalf("newest first expected: %+v", list)
	}
	if list[pos[second.ID]].AuthorName != "" {
		t.Fatalf("announcement without author: %+v", list[pos[second.ID]])
	}
	if limited, _ := repo.ListAnnouncements(ctx, 1); len(limited) != 1 {
		t.Fatalf("limit: %d", len(limited))
	}

	if err := repo.UpdateAnnouncement(ctx, first.ID, "First!", "Two"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = repo.GetAnnouncement(ctx, first.ID)
	if got.Title != "First!" || got.Body != "Two" || !got.UpdatedAt.After(got.CreatedAt) {
		t.Fatalf("after update: %+v", got)
	}
	if err := repo.UpdateAnnouncement(ctx, 0, "x", ""); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("update unknown: %v", err)
	}

	if err := repo.MarkRead(ctx, reader.ID, []string{AnnouncementKey(first.ID)}); err != nil {
		t.Fatalf("mark announcement: %v", err)
	}
	if err := repo.DeleteAnnouncement(ctx, first.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.GetAnnouncement(ctx, first.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("get deleted: %v", err)
	}
	keys, _ = repo.ReadKeys(ctx, reader.ID)
	if !reflect.DeepEqual(keys, []string{"a-entry", "b-entry"}) {
		t.Fatalf("read state of the deleted announcement kept: %v", keys)
	}
	if err := repo.DeleteAnnouncement(ctx, first.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

func TestAnnouncementKey(t *testing.T) {
	if got := AnnouncementKey(12); got != "announcement:12" {
		t.Fatal(got)
	}
}
