package migrator

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// Integration test of migration 000119 (What's new): existing settings rows get the window
// opening on its own, the read state and the announcements follow their user (cascade, set
// null), the checks refuse an empty title and an oversized body, and down/up round-trips. It
// migrates the database down and up again, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration119WhatsNew(t *testing.T) {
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

	const version = 119
	// the migration before (numbers are not contiguous while features are merged)
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}

	newUser := func(name string) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ($1, 'x', 'user') RETURNING id`, name).Scan(&id); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, id) })
		return id
	}
	reader := newUser("migration-119-reader")
	author := newUser("migration-119-author")
	if _, err := db.Exec(`INSERT INTO user_settings (user_id) VALUES ($1)`, reader); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate to %d: %v", version, err)
	}

	var autoOpen bool
	if err := db.QueryRow(`SELECT whats_new_auto_open FROM user_settings WHERE user_id = $1`, reader).Scan(&autoOpen); err != nil || !autoOpen {
		t.Fatalf("existing row: auto open %v, err %v", autoOpen, err)
	}

	var annID int64
	if err := db.QueryRow(`INSERT INTO announcements (title, body, author_id) VALUES ('Hello', 'Text', $1) RETURNING id`, author).Scan(&annID); err != nil {
		t.Fatalf("insert announcement: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO whats_new_reads (user_id, item_key) VALUES ($1, 'some-entry'), ($1, 'announcement:' || $2)`, reader, annID); err != nil {
		t.Fatalf("insert reads: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO whats_new_reads (user_id, item_key) VALUES ($1, 'some-entry')`, reader); err == nil {
		t.Fatal("expected the primary key to refuse a duplicate read")
	}
	if _, err := db.Exec(`INSERT INTO announcements (title) VALUES ('   ')`); err == nil {
		t.Fatal("expected chk_announcements_title to refuse a blank title")
	}
	if _, err := db.Exec(`INSERT INTO announcements (title, body) VALUES ('t', $1)`, strings.Repeat("x", 5001)); err == nil {
		t.Fatal("expected chk_announcements_body to refuse a long body")
	}

	// The author's account goes: the announcement stays without author
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, author); err != nil {
		t.Fatalf("delete author: %v", err)
	}
	var authorID sql.NullInt64
	if err := db.QueryRow(`SELECT author_id FROM announcements WHERE id = $1`, annID).Scan(&authorID); err != nil || authorID.Valid {
		t.Fatalf("author after delete: %v, err %v", authorID, err)
	}
	// The reader's account goes: its read state goes with it
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, reader); err != nil {
		t.Fatalf("delete reader: %v", err)
	}
	var reads int
	if err := db.QueryRow(`SELECT COUNT(*) FROM whats_new_reads WHERE user_id = $1`, reader).Scan(&reads); err != nil || reads != 0 {
		t.Fatalf("reads after delete: %d, err %v", reads, err)
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('announcements', 'whats_new_reads')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tables after down: %d, err %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_name = 'user_settings' AND column_name = 'whats_new_auto_open'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("column after down: %d, err %v", count, err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('announcements', 'whats_new_reads')`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("tables after up: %d, err %v", count, err)
	}
}
