package migrator

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// userSessionsMigration is the version of the user_sessions migration.
const userSessionsMigration = 121

// Integration test of migration 000121 (user_sessions): up, down, up again, the unique
// public ID and token hash, and the cascades. It migrates the database down and up, so it
// needs a disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration121UserSessions(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer m.Close()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	exists := func() bool {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'user_sessions'`).Scan(&n); err != nil {
			t.Fatalf("check: %v", err)
		}
		return n > 0
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up: %v", err)
	}
	if !exists() {
		t.Fatal("user_sessions missing after up")
	}
	prev, err := source.Prev(userSessionsMigration)
	if err != nil {
		t.Fatalf("previous migration: %v", err)
	}
	if err := m.Migrate(prev); err != nil {
		t.Fatalf("down: %v", err)
	}
	if exists() {
		t.Fatal("user_sessions still there after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up again: %v", err)
	}
	if !exists() {
		t.Fatal("user_sessions missing after up again")
	}

	var alice, admin int64
	if err := db.QueryRow(`INSERT INTO users (username, password) VALUES ('mig121-a', 'x') RETURNING id`).Scan(&alice); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (username, password) VALUES ('mig121-b', 'x') RETURNING id`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE username LIKE 'mig121-%'`); err != nil {
			t.Logf("cleanup: %v", err)
		}
	})
	insert := func(publicID string, tokenHash any) error {
		_, err := db.Exec(`INSERT INTO user_sessions (public_id, user_id, token_hash, expires_at)
			VALUES ($1, $2, $3, NOW() + INTERVAL '1 day')`, publicID, alice, tokenHash)
		return err
	}
	if err := insert("6f1c6d3e-4b7a-4f3e-9c55-000000000001", nil); err != nil {
		t.Fatal(err)
	}
	// several sessions without a token hash, a token hash only once, a public ID only once
	if err := insert("6f1c6d3e-4b7a-4f3e-9c55-000000000002", nil); err != nil {
		t.Fatalf("second session without hash: %v", err)
	}
	if err := insert("6f1c6d3e-4b7a-4f3e-9c55-000000000003", "hash-1"); err != nil {
		t.Fatal(err)
	}
	if err := insert("6f1c6d3e-4b7a-4f3e-9c55-000000000004", "hash-1"); err == nil {
		t.Fatal("duplicate token hash accepted")
	}
	if err := insert("6f1c6d3e-4b7a-4f3e-9c55-000000000001", nil); err == nil {
		t.Fatal("duplicate public ID accepted")
	}
	var legacy bool
	var lastSeen, ip, ua, reason string
	if err := db.QueryRow(`SELECT legacy, last_seen_at::text, ip_address, user_agent, revoked_reason FROM user_sessions
		WHERE public_id = '6f1c6d3e-4b7a-4f3e-9c55-000000000001'`).Scan(&legacy, &lastSeen, &ip, &ua, &reason); err != nil {
		t.Fatal(err)
	}
	if legacy || lastSeen == "" || ip != "" || ua != "" || reason != "" {
		t.Fatalf("defaults: %v %q %q %q %q", legacy, lastSeen, ip, ua, reason)
	}

	// the revoking user deleted: revoked_by set to NULL; the owner deleted: sessions deleted
	if _, err := db.Exec(`UPDATE user_sessions SET revoked_at = NOW(), revoked_by = $1 WHERE user_id = $2`, admin, alice); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, admin); err != nil {
		t.Fatal(err)
	}
	var withBy int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_sessions WHERE user_id = $1 AND revoked_by IS NOT NULL`, alice).Scan(&withBy); err != nil || withBy != 0 {
		t.Fatalf("revoked_by not cleared: %d %v", withBy, err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, alice); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_sessions WHERE user_id = $1`, alice).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sessions not cascaded: %d %v", n, err)
	}
}
