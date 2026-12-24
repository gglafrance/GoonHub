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

// auditLogMigration is the version of the audit log migration (docs/AUDIT_LOG.md).
const auditLogMigration = 122

// Integration test of the audit log migration: up, down, up again, the checks and the account
// deletion (the entries stay, the actor link is cleared). It needs a disposable database of
// its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationAuditLog(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(auditLogMigration)
	if err != nil {
		t.Fatalf("previous migration: %v", err)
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

	hasTable := func() bool {
		var ok bool
		if err := db.QueryRow(`SELECT to_regclass('public.audit_log') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("check table: %v", err)
		}
		return ok
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}

	step(prev)
	if hasTable() {
		t.Fatal("audit_log exists before the migration")
	}
	step(auditLogMigration)
	if !hasTable() {
		t.Fatal("audit_log missing after the migration")
	}
	step(prev)
	if hasTable() {
		t.Fatal("audit_log kept by the down migration")
	}
	step(auditLogMigration)

	var userID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('audit-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })

	var entryID int64
	if err := db.QueryRow(`INSERT INTO audit_log (actor_user_id, actor_username, action, category) VALUES ($1, 'audit-migration', 'tag.create', 'tag') RETURNING id`, userID).Scan(&entryID); err != nil {
		t.Fatalf("insert entry: %v", err)
	}
	var details, severity, status, kind string
	if err := db.QueryRow(`SELECT details::text, severity, status, actor_kind FROM audit_log WHERE id = $1`, entryID).Scan(&details, &severity, &status, &kind); err != nil {
		t.Fatal(err)
	}
	if details != "{}" || severity != "info" || status != "success" || kind != "user" {
		t.Fatalf("defaults: %s %s %s %s", details, severity, status, kind)
	}

	for name, q := range map[string]string{
		"severity":   `INSERT INTO audit_log (action, category, severity) VALUES ('a', 'b', 'loud')`,
		"status":     `INSERT INTO audit_log (action, category, status) VALUES ('a', 'b', 'maybe')`,
		"actor_kind": `INSERT INTO audit_log (action, category, actor_kind) VALUES ('a', 'b', 'robot')`,
		"details":    `INSERT INTO audit_log (action, category, details) VALUES ('a', 'b', '[1]')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("invalid %s accepted", name)
		}
	}

	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var actor sql.NullInt64
	var name string
	if err := db.QueryRow(`SELECT actor_user_id, actor_username FROM audit_log WHERE id = $1`, entryID).Scan(&actor, &name); err != nil {
		t.Fatalf("entry after account deletion: %v", err)
	}
	if actor.Valid || name != "audit-migration" {
		t.Fatalf("after account deletion: actor %v, name %q", actor, name)
	}
	if _, err := db.Exec(`DELETE FROM audit_log WHERE id = $1`, entryID); err != nil {
		t.Fatal(err)
	}
}
