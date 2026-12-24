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

// Integration test of migration 000126 (torrent link feature): the link columns of
// torrent_files and their check, the settings singleton with its defaults, the deselection
// queue; down removes them and keeps the torrent files, up adds them back. Needs a disposable
// database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration126TorrentLink(t *testing.T) {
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

	const version = 126
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}
	var torrentID int64
	if err := db.QueryRow(`INSERT INTO torrents (torrent_id, name) VALUES ('mig126aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'm') RETURNING id`).Scan(&torrentID); err != nil {
		t.Fatalf("insert torrent: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM torrents WHERE id = $1`, torrentID) })
	if _, err := db.Exec(`INSERT INTO torrent_files (torrent_id, file_index, path, size) VALUES ($1, 0, 'a.mkv', 10)`, torrentID); err != nil {
		t.Fatalf("insert file: %v", err)
	}

	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate to %d: %v", version, err)
	}
	if _, err := db.Exec(`UPDATE torrent_files SET link_level = 'full', linked_path = '/x/a.mkv', link_checked_at = NOW() WHERE torrent_id = $1`, torrentID); err != nil {
		t.Fatalf("link columns: %v", err)
	}
	if _, err := db.Exec(`UPDATE torrent_files SET link_level = 'perfect' WHERE torrent_id = $1`, torrentID); err == nil {
		t.Fatal("expected the link_level check to refuse an unknown level")
	}
	var autoLink, autoImport bool
	var deletion, inheritance string
	var exts int
	if err := db.QueryRow(`SELECT auto_link, auto_import, deletion_sync, inheritance::text, cardinality(import_extensions) FROM torrent_link_settings WHERE id = 1`).
		Scan(&autoLink, &autoImport, &deletion, &inheritance, &exts); err != nil {
		t.Fatalf("settings row: %v", err)
	}
	if !autoLink || !autoImport || deletion != "deselect" || exts != 7 || inheritance == "" {
		t.Fatalf("settings defaults %v %v %s %d %s", autoLink, autoImport, deletion, exts, inheritance)
	}
	if _, err := db.Exec(`UPDATE torrent_link_settings SET deletion_sync = 'delete' WHERE id = 1`); err == nil {
		t.Fatal("expected the deletion_sync check to refuse 'delete'")
	}
	if _, err := db.Exec(`INSERT INTO torrent_link_settings (id) VALUES (2)`); err == nil {
		t.Fatal("expected the singleton check")
	}
	if _, err := db.Exec(`INSERT INTO torrent_deselect_queue (torrent_id, file_index, reason) VALUES ('h', 1, 'deleted')`); err != nil {
		t.Fatalf("queue: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO torrent_deselect_queue (torrent_id, file_index, reason) VALUES ('h', 1, 'trashed')`); err == nil {
		t.Fatal("expected the unique (torrent_id, file_index)")
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'torrent_files'
		AND column_name IN ('link_level', 'linked_path', 'link_checked_at')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("columns after down: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('torrent_link_settings', 'torrent_deselect_queue')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tables after down: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM torrent_files WHERE torrent_id = $1`, torrentID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("torrent files kept: %d %v", count, err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
