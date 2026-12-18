package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration test of the sessions SQL against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a
// disposable database, see importTestDB).
func TestSessionRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	mk := func(name, role string) User {
		u := User{Username: "sess-" + name + "-" + suffix, Password: "x", Role: role}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		return u
	}
	alice, bob, root := mk("alice", "user"), mk("bob", "user"), mk("root", "admin")
	t.Cleanup(func() {
		if err := db.Where("username LIKE ?", "%-"+suffix).Delete(&User{}).Error; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	repo := NewSessionRepository(db)
	now := time.Now().UTC().Truncate(time.Microsecond)
	newSession := func(u User, ua string, lastSeen time.Time) *UserSession {
		s := &UserSession{PublicID: uuid.New(), UserID: u.ID, CreatedAt: now.Add(-time.Hour), LastSeenAt: lastSeen,
			ExpiresAt: now.Add(24 * time.Hour), IPAddress: "10.0.0.1", UserAgent: ua}
		if err := repo.Create(ctx, s); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if s.ID == 0 {
			t.Fatal("session ID not set")
		}
		return s
	}
	a1 := newSession(alice, "Firefox", now.Add(-10*time.Minute))
	a2 := newSession(alice, "Chrome", now.Add(-5*time.Minute))
	b1 := newSession(bob, "Safari", now.Add(-time.Minute))
	r1 := newSession(root, "Edge", now)

	got, err := repo.GetByPublicID(ctx, a1.PublicID)
	if err != nil || got.ID != a1.ID || got.UserID != alice.ID || got.Legacy || got.TokenHash != nil || got.RevokedAt != nil {
		t.Fatalf("get: %+v %v", got, err)
	}
	if _, err := repo.GetByPublicID(ctx, uuid.New()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown session: %v", err)
	}

	// legacy adoption: idempotent on the token hash
	hash := "ab" + uuid.NewString()
	legacy := &UserSession{PublicID: uuid.New(), UserID: alice.ID, TokenHash: &hash, CreatedAt: now.Add(-48 * time.Hour),
		LastSeenAt: now.Add(-20 * time.Minute), ExpiresAt: now.Add(300 * 24 * time.Hour), UserAgent: "Old"}
	adopted, err := repo.AdoptLegacy(ctx, legacy)
	if err != nil || !adopted.Legacy || adopted.PublicID != legacy.PublicID || adopted.TokenHash == nil || *adopted.TokenHash != hash {
		t.Fatalf("adopt: %+v %v", adopted, err)
	}
	again := *legacy
	again.PublicID = uuid.New()
	adopted2, err := repo.AdoptLegacy(ctx, &again)
	if err != nil || adopted2.ID != adopted.ID || adopted2.PublicID != legacy.PublicID {
		t.Fatalf("second adoption must return the first row: %+v %v", adopted2, err)
	}
	byHash, err := repo.GetByTokenHash(ctx, hash)
	if err != nil || byHash.ID != adopted.ID {
		t.Fatalf("by hash: %+v %v", byHash, err)
	}

	// active list of a user, most recent first
	list, total, err := repo.ListActive(ctx, SessionListFilter{UserID: alice.ID, Now: now})
	if err != nil || total != 3 || len(list) != 3 || list[0].ID != a2.ID || list[1].ID != a1.ID || list[2].ID != adopted.ID || list[0].Username != alice.Username {
		t.Fatalf("alice sessions: %d %+v %v", total, list, err)
	}
	limited, total, err := repo.ListActive(ctx, SessionListFilter{Limit: 2, Now: now})
	if err != nil || len(limited) != 2 || total < 5 {
		t.Fatalf("limited list: %d %d %v", len(limited), total, err)
	}

	agents, err := repo.ListUserAgents(ctx, alice.ID)
	if err != nil || len(agents) != 3 {
		t.Fatalf("agents: %v %v", agents, err)
	}

	// touch: never back in time, empty client fields keep the stored ones
	later := now.Add(time.Minute)
	if err := repo.Touch(ctx, []SessionTouch{
		{ID: a1.ID, At: later, IP: "10.0.0.2", UserAgent: "Firefox 2"},
		{ID: b1.ID, At: now.Add(-time.Hour)},
	}); err != nil {
		t.Fatalf("touch: %v", err)
	}
	got, _ = repo.GetByPublicID(ctx, a1.PublicID)
	if !got.LastSeenAt.Equal(later) || got.IPAddress != "10.0.0.2" || got.UserAgent != "Firefox 2" {
		t.Fatalf("touched a1: %+v", got)
	}
	got, _ = repo.GetByPublicID(ctx, b1.PublicID)
	if !got.LastSeenAt.Equal(b1.LastSeenAt) || got.IPAddress != "10.0.0.1" || got.UserAgent != "Safari" {
		t.Fatalf("b1 must not move back nor lose its client: %+v", got)
	}

	// revocation: one user except one session
	by := alice.ID
	revoked, err := repo.Revoke(ctx, SessionSelector{UserID: alice.ID, ExceptID: a2.ID}, "password_changed", &by, now)
	if err != nil || len(revoked) != 2 {
		t.Fatalf("revoke alice except a2: %+v %v", revoked, err)
	}
	got, _ = repo.GetByPublicID(ctx, a1.PublicID)
	if got.RevokedAt == nil || got.RevokedReason != "password_changed" || got.RevokedBy == nil || *got.RevokedBy != alice.ID {
		t.Fatalf("a1 revoked: %+v", got)
	}
	// already revoked sessions are not revoked again
	revoked, err = repo.Revoke(ctx, SessionSelector{IDs: []uint{a1.ID}}, "revoked", nil, now)
	if err != nil || len(revoked) != 0 {
		t.Fatalf("revoke again: %+v %v", revoked, err)
	}
	list, total, _ = repo.ListActive(ctx, SessionListFilter{UserID: alice.ID, Now: now})
	if total != 1 || list[0].ID != a2.ID {
		t.Fatalf("alice active after revoke: %+v", list)
	}

	// everyone except the superuser accounts and one session
	revoked, err = repo.Revoke(ctx, SessionSelector{All: true, ExceptID: a2.ID, ExceptRoles: []string{"admin"}}, "sign_out_everyone", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range revoked {
		if r.ID == r1.ID || r.ID == a2.ID {
			t.Fatalf("revoked a kept session: %+v", r)
		}
	}
	got, _ = repo.GetByPublicID(ctx, b1.PublicID)
	if got.RevokedAt == nil || got.RevokedBy != nil {
		t.Fatalf("b1 must be revoked by nobody: %+v", got)
	}
	got, _ = repo.GetByPublicID(ctx, r1.PublicID)
	if got.RevokedAt != nil {
		t.Fatalf("superuser session revoked: %+v", got)
	}
	if _, err := repo.Revoke(ctx, SessionSelector{}, "x", nil, now); err == nil {
		t.Fatal("a revocation without a selection must fail")
	}

	// cleanup: revoked before the cutoff (not the legacy one), expired before the cutoff
	expired := newSession(bob, "Old", now.Add(-72*time.Hour))
	if err := db.Model(&UserSession{}).Where("id = ?", expired.ID).Update("expires_at", now.Add(-48*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	n, err := repo.DeleteStale(ctx, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("deleted %d, want at least a1, b1 and the expired one", n)
	}
	for _, id := range []uuid.UUID{a1.PublicID, b1.PublicID, expired.PublicID} {
		if _, err := repo.GetByPublicID(ctx, id); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("session %s not deleted: %v", id, err)
		}
	}
	// the revoked legacy session stays until its token expires (else it could be adopted again)
	if _, err := repo.GetByTokenHash(ctx, hash); err != nil {
		t.Fatalf("revoked legacy session deleted: %v", err)
	}
	for _, id := range []uuid.UUID{a2.PublicID, r1.PublicID} {
		if _, err := repo.GetByPublicID(ctx, id); err != nil {
			t.Fatalf("active session %s deleted: %v", id, err)
		}
	}

	// deleting the user deletes their sessions
	if err := db.Delete(&User{}, bob.ID).Error; err != nil {
		t.Fatal(err)
	}
	list, _, _ = repo.ListActive(ctx, SessionListFilter{UserID: bob.ID, Now: now})
	if len(list) != 0 {
		t.Fatalf("sessions of a deleted user: %+v", list)
	}
}
