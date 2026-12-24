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

// qbittorrentMigration is the version of the qBittorrent integration migration.
const qbittorrentMigration = 125

// Integration test of migration 000125 (qbittorrent_settings, torrents, torrent_files): up,
// down, up again, the singleton row, the constraints and the cascades. It migrates the
// database down and up, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration125QBittorrent(t *testing.T) {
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

	tables := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('qbittorrent_settings', 'torrents', 'torrent_files')`).Scan(&n); err != nil {
			t.Fatalf("check: %v", err)
		}
		return n
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up: %v", err)
	}
	if tables() != 3 {
		t.Fatal("tables missing after up")
	}
	prev, err := source.Prev(qbittorrentMigration)
	if err != nil {
		t.Fatalf("previous migration: %v", err)
	}
	if err := m.Migrate(prev); err != nil {
		t.Fatalf("down: %v", err)
	}
	if tables() != 0 {
		t.Fatal("tables still there after down")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up again: %v", err)
	}
	if tables() != 3 {
		t.Fatal("tables missing after up again")
	}

	var enabled bool
	var poll int
	var category, mappings string
	if err := db.QueryRow(`SELECT enabled, poll_interval_ms, default_category, path_mappings::text FROM qbittorrent_settings WHERE id = 1`).Scan(&enabled, &poll, &category, &mappings); err != nil {
		t.Fatalf("settings row: %v", err)
	}
	if enabled || poll != 2000 || category != "goonhub" || mappings != "[]" {
		t.Fatalf("settings defaults: %v %d %q %q", enabled, poll, category, mappings)
	}
	mustFail := func(what, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err == nil {
			t.Fatalf("%s: expected an error", what)
		}
	}
	mustFail("second settings row", `INSERT INTO qbittorrent_settings (id) VALUES (2)`)
	mustFail("poll interval", `UPDATE qbittorrent_settings SET poll_interval_ms = 10`)
	mustFail("mappings type", `UPDATE qbittorrent_settings SET path_mappings = '{}'::jsonb`)

	var tid int64
	if err := db.QueryRow(`INSERT INTO torrents (torrent_id, name) VALUES ('mig125aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'm') RETURNING id`).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM torrents WHERE id = $1`, tid) })
	mustFail("duplicate torrent id", `INSERT INTO torrents (torrent_id) VALUES ('mig125aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`)
	mustFail("progress range", `UPDATE torrents SET progress = 2 WHERE id = $1`, tid)
	if _, err := db.Exec(`INSERT INTO torrent_files (torrent_id, file_index, path, size) VALUES ($1, 0, 'm/a.mp4', 10)`, tid); err != nil {
		t.Fatal(err)
	}
	mustFail("duplicate file index", `INSERT INTO torrent_files (torrent_id, file_index, path) VALUES ($1, 0, 'x')`, tid)
	mustFail("link method", `UPDATE torrent_files SET link_method = 'guess' WHERE torrent_id = $1`, tid)
	if _, err := db.Exec(`DELETE FROM torrents WHERE id = $1`, tid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM torrent_files WHERE torrent_id = $1`, tid).Scan(&n); err != nil || n != 0 {
		t.Fatalf("cascade: %d %v", n, err)
	}
}
