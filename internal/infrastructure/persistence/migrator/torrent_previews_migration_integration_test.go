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

// torrentPreviewsMigration is the version of the torrent previews migration.
const torrentPreviewsMigration = 127

// Integration test of migration 000127 (torrent_preview_settings, torrent_preview_states,
// torrent_peeks): up, down, up again, the settings row and its checks, the constraints and the
// cascades. Needs a disposable database: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration127TorrentPreviews(t *testing.T) {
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
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('torrent_preview_settings', 'torrent_preview_states', 'torrent_peeks')`).Scan(&n); err != nil {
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
	prev, err := source.Prev(torrentPreviewsMigration)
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

	var head, tail, frames, conc, cache int
	var exts string
	if err := db.QueryRow(`SELECT peek_head_mib, peek_tail_mib, peek_frames, max_concurrent_peeks, cache_max_mib, array_to_string(image_extensions, ',') FROM torrent_preview_settings WHERE id = 1`).
		Scan(&head, &tail, &frames, &conc, &cache, &exts); err != nil {
		t.Fatalf("settings row: %v", err)
	}
	if head != 32 || tail != 8 || frames != 6 || conc != 2 || cache != 2048 || exts == "" {
		t.Fatalf("settings defaults: %d %d %d %d %d %q", head, tail, frames, conc, cache, exts)
	}
	mustFail := func(what, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err == nil {
			t.Fatalf("%s: expected an error", what)
		}
	}
	mustFail("second settings row", `INSERT INTO torrent_preview_settings (id) VALUES (2)`)
	mustFail("head size", `UPDATE torrent_preview_settings SET peek_head_mib = 0`)
	mustFail("concurrency", `UPDATE torrent_preview_settings SET max_concurrent_peeks = 100`)

	var tid int64
	if err := db.QueryRow(`INSERT INTO torrents (torrent_id, name) VALUES ('mig127aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'p') RETURNING id`).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM torrents WHERE id = $1`, tid) })
	if _, err := db.Exec(`INSERT INTO torrent_preview_states (torrent_id, images_active, images_mode, saved_priorities) VALUES ($1, TRUE, 'fetch', '{"3": 0}')`, tid); err != nil {
		t.Fatal(err)
	}
	mustFail("images mode", `UPDATE torrent_preview_states SET images_mode = 'x' WHERE torrent_id = $1`, tid)
	mustFail("saved priorities type", `UPDATE torrent_preview_states SET saved_priorities = '[]' WHERE torrent_id = $1`, tid)
	if _, err := db.Exec(`INSERT INTO torrent_peeks (torrent_id, file_index, status) VALUES ($1, 2, 'queued')`, tid); err != nil {
		t.Fatal(err)
	}
	mustFail("duplicate peek", `INSERT INTO torrent_peeks (torrent_id, file_index) VALUES ($1, 2)`, tid)
	mustFail("peek status", `UPDATE torrent_peeks SET status = 'done' WHERE torrent_id = $1`, tid)
	if _, err := db.Exec(`DELETE FROM torrents WHERE id = $1`, tid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM torrent_peeks WHERE torrent_id = $1) + (SELECT COUNT(*) FROM torrent_preview_states WHERE torrent_id = $1)`, tid).Scan(&n); err != nil || n != 0 {
		t.Fatalf("cascade: %d %v", n, err)
	}
}
