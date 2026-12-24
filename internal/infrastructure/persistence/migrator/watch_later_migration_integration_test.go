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

// watchLaterMigration is the version of the watch later migration (docs/WATCH_LATER.md).
const watchLaterMigration = 116

// Integration test of the watch later migration: up, down, up again; one reference per row,
// each scene or marker once per user, the settings columns with their defaults and check, and
// the cascades (scene, marker, account). It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationWatchLater(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(watchLaterMigration)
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
		if err := db.QueryRow(`SELECT to_regclass('public.watch_later_items') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("check table: %v", err)
		}
		return ok
	}
	hasSettingsColumn := func() bool {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
			WHERE table_name = 'user_settings' AND column_name IN ('watch_later_auto_remove', 'watch_later_add_position')`).Scan(&n); err != nil {
			t.Fatalf("check columns: %v", err)
		}
		return n == 2
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}

	step(prev)
	if hasTable() || hasSettingsColumn() {
		t.Fatal("watch later schema exists before the migration")
	}
	step(watchLaterMigration)
	if !hasTable() || !hasSettingsColumn() {
		t.Fatal("watch later schema missing after the migration")
	}

	var userID, sceneID, markerID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('watch-later-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path) VALUES ('wl', '/watch-later-migration/a.mp4') RETURNING id`).Scan(&sceneID); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID) })
	if err := db.QueryRow(`INSERT INTO user_scene_markers (user_id, scene_id, timestamp) VALUES ($1, $2, 5) RETURNING id`, userID, sceneID).Scan(&markerID); err != nil {
		t.Fatalf("insert marker: %v", err)
	}

	// Settings defaults and check
	if _, err := db.Exec(`INSERT INTO user_settings (user_id, homepage_config, parsing_rules, sort_preferences, scene_card_config, scene_list_view)
		VALUES ($1, '{}', '{}', '{}', '{}', '{}')`, userID); err != nil {
		t.Fatalf("insert settings: %v", err)
	}
	var autoRemove bool
	var position string
	if err := db.QueryRow(`SELECT watch_later_auto_remove, watch_later_add_position FROM user_settings WHERE user_id = $1`, userID).Scan(&autoRemove, &position); err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !autoRemove || position != "bottom" {
		t.Fatalf("defaults = %v %q", autoRemove, position)
	}
	if _, err := db.Exec(`UPDATE user_settings SET watch_later_add_position = 'middle' WHERE user_id = $1`, userID); err == nil {
		t.Fatal("an unknown add position was accepted")
	}

	insert := func(scene, marker any) error {
		_, err := db.Exec(`INSERT INTO watch_later_items (user_id, scene_id, marker_id, position) VALUES ($1, $2, $3, 0)`, userID, scene, marker)
		return err
	}
	if err := insert(nil, nil); err == nil {
		t.Fatal("a row without scene nor marker was accepted")
	}
	if err := insert(sceneID, markerID); err == nil {
		t.Fatal("a row with both a scene and a marker was accepted")
	}
	if err := insert(sceneID, nil); err != nil {
		t.Fatalf("insert scene item: %v", err)
	}
	if err := insert(sceneID, nil); err == nil {
		t.Fatal("the same scene was queued twice")
	}
	if err := insert(nil, markerID); err != nil {
		t.Fatalf("insert marker item: %v", err)
	}
	if err := insert(nil, markerID); err == nil {
		t.Fatal("the same marker was queued twice")
	}

	count := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM watch_later_items WHERE user_id = $1`, userID).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}
	// A deleted marker leaves the queue
	if _, err := db.Exec(`DELETE FROM user_scene_markers WHERE id = $1`, markerID); err != nil {
		t.Fatalf("delete marker: %v", err)
	}
	if n := count(); n != 1 {
		t.Fatalf("items after the marker deletion = %d", n)
	}

	step(prev)
	if hasTable() || hasSettingsColumn() {
		t.Fatal("watch later schema kept by the down migration")
	}
	step(watchLaterMigration)
	if !hasTable() || !hasSettingsColumn() {
		t.Fatal("watch later schema missing after migrating up again")
	}

	// A deleted scene, then the account, take their items with them
	if err := insert(sceneID, nil); err != nil {
		t.Fatalf("insert after up again: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID); err != nil {
		t.Fatalf("delete scene: %v", err)
	}
	if n := count(); n != 0 {
		t.Fatalf("items after the scene deletion = %d", n)
	}
	var otherScene int64
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path) VALUES ('wl2', '/watch-later-migration/b.mp4') RETURNING id`).Scan(&otherScene); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, otherScene) })
	if err := insert(otherScene, nil); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if n := count(); n != 0 {
		t.Fatalf("items after the account deletion = %d", n)
	}
}
