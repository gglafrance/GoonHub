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

// torrentOpsMigration is the version of the torrent ops migration (health, disk guard,
// throttling settings).
const torrentOpsMigration = 128

// Integration test of migration 000128 (torrent_ops_settings): up, down, up again, the
// singleton row and its constraints. Needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration128TorrentOps(t *testing.T) {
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
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'torrent_ops_settings'`).Scan(&n); err != nil {
			t.Fatalf("check: %v", err)
		}
		return n == 1
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up: %v", err)
	}
	if !exists() {
		t.Fatal("table missing after up")
	}
	prev, err := source.Prev(torrentOpsMigration)
	if err != nil {
		t.Fatalf("previous migration: %v", err)
	}
	if err := m.Migrate(prev); err != nil {
		t.Fatalf("down: %v", err)
	}
	if exists() {
		t.Fatal("table still there after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up again: %v", err)
	}
	if !exists() {
		t.Fatal("table missing after up again")
	}

	var settings string
	var engaged bool
	if err := db.QueryRow(`SELECT settings::text, throttle_engaged FROM torrent_ops_settings WHERE id = 1`).Scan(&settings, &engaged); err != nil {
		t.Fatalf("settings row: %v", err)
	}
	if settings != "{}" || engaged {
		t.Fatalf("defaults: %q %v", settings, engaged)
	}
	mustFail := func(what, q string) {
		t.Helper()
		if _, err := db.Exec(q); err == nil {
			t.Fatalf("%s: expected an error", what)
		}
	}
	mustFail("second row", `INSERT INTO torrent_ops_settings (id) VALUES (2)`)
	mustFail("settings type", `UPDATE torrent_ops_settings SET settings = '[]'::jsonb`)
}
