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

// Integration test of migration 000124 (user_settings.playlist_view and
// app_settings.smart_playlist_max_items): existing rows get the player view, except the accounts
// that chose the table on the playlist page (compact); the cap is NULL (config value) and
// bounded; both columns go away on down and come back on up. It migrates the database down and
// up again, so it needs a disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration124PlaylistViews(t *testing.T) {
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

	const version = 124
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
		t.Cleanup(func() {
			if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, id); err != nil {
				t.Logf("cleanup user %d: %v", id, err)
			}
		})
		return id
	}
	gridUser := newUser("migration-124-grid")
	tableUser := newUser("migration-124-table")
	if _, err := db.Exec(`INSERT INTO user_settings (user_id) VALUES ($1)`, gridUser); err != nil {
		t.Fatalf("insert settings: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_settings (user_id, scene_list_view)
		VALUES ($1, '{"pages": {"playlist": "table", "search": "grid"}, "columns": ["title"]}'::jsonb)`, tableUser); err != nil {
		t.Fatalf("insert settings: %v", err)
	}
	// The singleton row may already exist (migration 038 inserts it)
	if _, err := db.Exec(`INSERT INTO app_settings (id, trash_retention_days) VALUES (1, 7) ON CONFLICT DO NOTHING`); err != nil {
		t.Fatalf("app settings: %v", err)
	}

	view := func(userID int64) string {
		t.Helper()
		var v string
		if err := db.QueryRow(`SELECT playlist_view FROM user_settings WHERE user_id = $1`, userID).Scan(&v); err != nil {
			t.Fatalf("select view: %v", err)
		}
		return v
	}
	capSetting := func() sql.NullInt64 {
		t.Helper()
		var v sql.NullInt64
		if err := db.QueryRow(`SELECT smart_playlist_max_items FROM app_settings WHERE id = 1`).Scan(&v); err != nil {
			t.Fatalf("select cap: %v", err)
		}
		return v
	}

	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate to %d: %v", version, err)
	}
	if got := view(gridUser); got != "player" {
		t.Fatalf("view of an existing row = %q, want player", got)
	}
	if got := view(tableUser); got != "compact" {
		t.Fatalf("view of a table user = %q, want compact", got)
	}
	if _, err := db.Exec(`UPDATE user_settings SET playlist_view = 'gallery' WHERE user_id = $1`, gridUser); err != nil {
		t.Fatalf("update view: %v", err)
	}
	if _, err := db.Exec(`UPDATE user_settings SET playlist_view = 'grid' WHERE user_id = $1`, gridUser); err == nil {
		t.Fatal("expected the check to refuse an unknown view")
	}
	if got := capSetting(); got.Valid {
		t.Fatalf("cap = %v, want NULL", got)
	}
	if _, err := db.Exec(`UPDATE app_settings SET smart_playlist_max_items = 5000 WHERE id = 1`); err != nil {
		t.Fatalf("set cap: %v", err)
	}
	for _, bad := range []int{0, -1, 100001} {
		if _, err := db.Exec(`UPDATE app_settings SET smart_playlist_max_items = $1 WHERE id = 1`, bad); err == nil {
			t.Fatalf("expected the check to refuse a cap of %d", bad)
		}
	}
	if got := capSetting(); !got.Valid || got.Int64 != 5000 {
		t.Fatalf("cap = %v, want 5000", got)
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
		WHERE (table_name = 'user_settings' AND column_name = 'playlist_view')
		   OR (table_name = 'app_settings' AND column_name = 'smart_playlist_max_items')`).Scan(&count); err != nil {
		t.Fatalf("column check: %v", err)
	}
	if count != 0 {
		t.Fatalf("%d columns still exist after down", count)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	if got := view(tableUser); got != "compact" {
		t.Fatalf("view after down and up = %q, want compact", got)
	}
	if got := capSetting(); got.Valid {
		t.Fatalf("cap after down and up = %v, want NULL", got)
	}
}
