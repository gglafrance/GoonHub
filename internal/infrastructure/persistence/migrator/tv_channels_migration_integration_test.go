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

// tvChannelsMigration is the version of the TV channels migration (docs/TV_CHANNELS.md).
const tvChannelsMigration = 148

// Integration test of the TV channels migration: up, down, up again; the settings row is empty
// (so the TV is off), numbers are unique per owner, a renamed role follows and a deleted one
// leaves, programmes go with their channel and lose a deleted scene. It needs a disposable
// database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationTVChannels(t *testing.T) {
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
	if err := m.Migrate(tvChannelsMigration); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	tables := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name LIKE 'tv\_%'`).Scan(&n); err != nil {
			t.Fatalf("count tables: %v", err)
		}
		return n
	}
	if n := tables(); n != 5 {
		t.Fatalf("%d tv tables after the migration, want 5", n)
	}
	if err := m.Steps(-1); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	if n := tables(); n != 0 {
		t.Fatalf("%d tv tables left after the down migration", n)
	}
	if err := m.Migrate(tvChannelsMigration); err != nil {
		t.Fatalf("migrate up again: %v", err)
	}

	exec := func(query string, args ...any) error {
		_, err := db.Exec(query, args...)
		return err
	}
	must := func(query string, args ...any) {
		t.Helper()
		if err := exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	refused := func(what, query string, args ...any) {
		t.Helper()
		if exec(query, args...) == nil {
			t.Fatalf("%s was accepted", what)
		}
	}
	var settings string
	if err := db.QueryRow(`SELECT settings::text FROM tv_settings`).Scan(&settings); err != nil || settings != "{}" {
		t.Fatalf("settings = %q, %v", settings, err)
	}
	refused("a second settings row", `INSERT INTO tv_settings (id) VALUES (2)`)

	var userID, sceneID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('tv-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO scenes (title, original_filename, stored_path) VALUES ('tv', 'tv.mp4', '/tv-migration.mp4') RETURNING id`).Scan(&sceneID); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM tv_channels`)
		_, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID)
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID)
		_, _ = db.Exec(`DELETE FROM roles WHERE name LIKE 'tv-migration%'`)
	})
	must(`INSERT INTO tv_channels (id, number, name, seed) VALUES (1, 1, 'One', 1)`)
	must(`INSERT INTO tv_channels (id, owner_user_id, number, name, seed) VALUES (2, $1, 1, 'Mine', 1)`, userID)
	refused("a number taken on the instance", `INSERT INTO tv_channels (number, name, seed) VALUES (1, 'Two', 1)`)
	refused("a number taken by the same owner", `INSERT INTO tv_channels (owner_user_id, number, name, seed) VALUES ($1, 1, 'Two', 1)`, userID)
	refused("an unknown audience", `UPDATE tv_channels SET audience = 'friends'`)
	refused("an empty name", `UPDATE tv_channels SET name = ' '`)

	must(`INSERT INTO roles (name, description) VALUES ('tv-migration', ''), ('tv-migration-gone', '')`)
	must(`INSERT INTO tv_channel_roles (channel_id, role_name) VALUES (1, 'tv-migration'), (1, 'tv-migration-gone')`)
	must(`UPDATE roles SET name = 'tv-migration-new' WHERE name = 'tv-migration'`)
	must(`DELETE FROM roles WHERE name = 'tv-migration-gone'`)
	var role string
	if err := db.QueryRow(`SELECT string_agg(role_name, ',') FROM tv_channel_roles`).Scan(&role); err != nil || role != "tv-migration-new" {
		t.Fatalf("roles = %q, %v", role, err)
	}

	must(`INSERT INTO tv_programmes (channel_id, scene_id, starts_at, ends_at) VALUES
		(1, $1, '2030-01-01 00:00Z', '2030-01-01 00:10Z'), (1, $1, '2030-01-01 00:10Z', '2030-01-01 00:20Z')`, sceneID)
	refused("two programmes at once", `INSERT INTO tv_programmes (channel_id, starts_at, ends_at) VALUES (1, '2030-01-01 00:10Z', '2030-01-01 00:20Z')`)
	refused("a programme ending before it starts", `INSERT INTO tv_programmes (channel_id, starts_at, ends_at) VALUES (1, '2030-01-02', '2030-01-01')`)
	// Moving the whole schedule goes through start times that are still taken
	must(`UPDATE tv_programmes SET starts_at = starts_at + interval '10 minutes', ends_at = ends_at + interval '10 minutes'`)
	must(`DELETE FROM scenes WHERE id = $1`, sceneID)
	var programmes, withScene int
	if err := db.QueryRow(`SELECT COUNT(*), COUNT(scene_id) FROM tv_programmes`).Scan(&programmes, &withScene); err != nil || programmes != 2 || withScene != 0 {
		t.Fatalf("programmes = %d (%d with a scene), %v", programmes, withScene, err)
	}
	must(`DELETE FROM tv_channels WHERE id = 1`)
	must(`DELETE FROM users WHERE id = $1`, userID)
	var left int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM tv_channels) + (SELECT COUNT(*) FROM tv_programmes) + (SELECT COUNT(*) FROM tv_channel_roles)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d rows left, %v", left, err)
	}
}
