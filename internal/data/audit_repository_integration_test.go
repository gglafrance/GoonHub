package data

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the audit log against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a
// disposable database, see importTestDB): batch insert, filters, search, keyset iteration,
// retention purge, actors and resource references.
func TestAuditRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	u := User{Username: "audit-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	tag := Tag{Name: "audit-tag-" + suffix}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatalf("create tag: %v", err)
	}
	scene := Scene{Title: "Audit scene " + suffix, StoredPath: "/tmp/audit-" + suffix + ".mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	if err := db.Create(&scene).Error; err != nil {
		t.Fatalf("create scene: %v", err)
	}
	repo := NewAuditRepository(db)
	marker := "audit-it-" + suffix
	t.Cleanup(func() {
		db.Exec(`DELETE FROM audit_log WHERE request_id = ?`, marker)
		db.Exec(`DELETE FROM scenes WHERE id = ?`, scene.ID)
		db.Exec(`DELETE FROM tags WHERE id = ?`, tag.ID)
		db.Exec(`DELETE FROM users WHERE id = ?`, u.ID)
	})

	base := time.Now().UTC().Truncate(time.Second)
	status := 403
	entries := []AuditEntry{
		{CreatedAt: base.Add(-48 * time.Hour), ActorUserID: &u.ID, ActorUsername: u.Username, ActorKind: AuditActorUser, Action: "tag.delete", Category: "tag", Severity: AuditSeverityNotice, Status: AuditStatusSuccess, ResourceType: "tag", ResourceID: auditItoa(tag.ID), ResourceLabel: "old name", Summary: "Deleted a tag", Details: AuditDetails{"n": 1}, RequestID: marker},
		{CreatedAt: base.Add(-time.Hour), ActorUserID: &u.ID, ActorUsername: u.Username, ActorKind: AuditActorUser, Action: "trash.delete_permanent", Category: "trash", Severity: AuditSeverityCritical, Status: AuditStatusFailure, HTTPStatus: &status, ResourceType: "scene", ResourceID: auditItoa(scene.ID), Summary: "Permanently deleted 100%_sure", IP: "10.0.0.1", RequestID: marker},
		{CreatedAt: base, ActorKind: AuditActorSystem, Action: "trash.auto_purge", Category: "trash", Severity: AuditSeverityWarning, Status: AuditStatusSuccess, Summary: "Trash auto-purge", RequestID: marker},
	}
	if err := repo.InsertBatch(ctx, entries); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.ID == 0 {
			t.Fatal("IDs not set by InsertBatch")
		}
	}

	list := func(f AuditFilter) []AuditEntry {
		t.Helper()
		rows, total, err := repo.List(ctx, f, 1, 50)
		if err != nil {
			t.Fatal(err)
		}
		var mine []AuditEntry
		for _, r := range rows {
			if r.RequestID == marker {
				mine = append(mine, r)
			}
		}
		if total < int64(len(mine)) {
			t.Fatalf("total %d < rows %d", total, len(mine))
		}
		return mine
	}

	since := base.Add(-72 * time.Hour)
	all := list(AuditFilter{Since: &since})
	if len(all) != 3 || all[0].ID != entries[2].ID || all[2].ID != entries[0].ID {
		t.Fatalf("newest first: %+v", all)
	}
	if all[2].Details["n"] != float64(1) {
		t.Fatalf("details round trip: %+v", all[2].Details)
	}
	if got := list(AuditFilter{ActorUserID: &u.ID}); len(got) != 2 {
		t.Fatalf("actor filter: %d", len(got))
	}
	if got := list(AuditFilter{Category: "trash", FailuresOnly: true}); len(got) != 1 || got[0].HTTPStatus == nil || *got[0].HTTPStatus != 403 {
		t.Fatalf("failures filter: %+v", got)
	}
	if got := list(AuditFilter{Query: "100%_"}); len(got) != 1 {
		t.Fatalf("search with wildcards: %d", len(got))
	}
	if got := list(AuditFilter{Query: "100%x"}); len(got) != 0 {
		t.Fatalf("escaped wildcard matched: %d", len(got))
	}
	if got := list(AuditFilter{ResourceType: "scene", ResourceID: auditItoa(scene.ID)}); len(got) != 1 {
		t.Fatalf("resource filter: %d", len(got))
	}
	until := base.Add(-30 * time.Minute)
	if got := list(AuditFilter{Since: &since, Until: &until, ActorKind: AuditActorUser}); len(got) != 2 {
		t.Fatalf("date range: %d", len(got))
	}

	got, err := repo.Get(ctx, entries[1].ID)
	if err != nil || got.Action != "trash.delete_permanent" {
		t.Fatalf("get: %+v, %v", got, err)
	}

	// keyset iteration in batches of 1, at most 2 rows
	var seen []uint64
	if err := repo.Iterate(ctx, AuditFilter{Query: u.Username}, 1, 2, func(rows []AuditEntry) error {
		for _, r := range rows {
			seen = append(seen, r.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != entries[1].ID || seen[1] != entries[0].ID {
		t.Fatalf("iterate: %v", seen)
	}

	actors, err := repo.Actors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range actors {
		if a.UserID == u.ID && a.Username == u.Username {
			found = true
		}
	}
	if !found {
		t.Fatalf("actor missing: %+v", actors)
	}

	refs, err := repo.ResourceRefs(ctx, "tag", []string{auditItoa(tag.ID), "999999999", "x"})
	if err != nil || len(refs) != 1 || refs[auditItoa(tag.ID)].Label != tag.Name || refs[auditItoa(tag.ID)].Path == "" {
		t.Fatalf("tag refs: %+v, %v", refs, err)
	}
	refs, err = repo.ResourceRefs(ctx, "scene", []string{auditItoa(scene.ID)})
	if err != nil || refs[auditItoa(scene.ID)].Path != "/watch/"+auditItoa(scene.ID) {
		t.Fatalf("scene refs: %+v, %v", refs, err)
	}
	refs, err = repo.ResourceRefs(ctx, "user", []string{auditItoa(u.ID)})
	if err != nil || refs[auditItoa(u.ID)].Label != u.Username {
		t.Fatalf("user refs: %+v, %v", refs, err)
	}
	if refs, err := repo.ResourceRefs(ctx, "actor", []string{uuid.NewString(), "12345678"}); err != nil || len(refs) != 0 {
		t.Fatalf("actor refs: %+v, %v", refs, err)
	}
	if refs, err := repo.ResourceRefs(ctx, "unknown", []string{"1"}); err != nil || len(refs) != 0 {
		t.Fatalf("unknown type: %+v, %v", refs, err)
	}

	// account deleted: the entries stay, without the link to the account
	if err := db.Exec(`DELETE FROM users WHERE id = ?`, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := list(AuditFilter{Query: u.Username}); len(got) != 2 || got[0].ActorUserID != nil {
		t.Fatalf("after account deletion: %+v", got)
	}

	// retention purge: only the old entry
	n, err := repo.PurgeBefore(ctx, base.Add(-24*time.Hour), 1)
	if err != nil || n < 1 {
		t.Fatalf("purge: %d, %v", n, err)
	}
	if got := list(AuditFilter{Since: &since}); len(got) != 2 {
		t.Fatalf("after purge: %d", len(got))
	}
}

func auditItoa(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}
