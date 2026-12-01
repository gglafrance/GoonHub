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

// Integration test of migration 000115 (smart playlists): up, down, up on a disposable database
// (GOONHUB_TEST_MIGRATION_POSTGRES_DSN). Existing playlists have no rules; going down deletes
// the smart playlists and keeps the others.
func TestMigration115SmartPlaylists(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(115)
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

	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}
	var userID, plainID int64
	if err := db.QueryRow(`INSERT INTO users (username, password) VALUES ('mig115', 'x') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Logf("cleanup user: %v", err)
		}
	})
	if err := db.QueryRow(`INSERT INTO playlists (user_id, name) VALUES ($1, 'plain') RETURNING id`, userID).Scan(&plainID); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}

	if err := m.Migrate(115); err != nil {
		t.Fatalf("migrate to 115: %v", err)
	}
	var hasRules bool
	var seed int64
	if err := db.QueryRow(`SELECT smart_filters IS NOT NULL, smart_seed FROM playlists WHERE id = $1`, plainID).Scan(&hasRules, &seed); err != nil || hasRules || seed != 0 {
		t.Fatalf("existing playlist: rules %v seed %d, %v", hasRules, seed, err)
	}
	if _, err := db.Exec(`INSERT INTO playlists (user_id, name, kind, smart_filters, smart_limit, smart_seed)
		VALUES ($1, 'smart', 'smart', '{"query":"x","sort":"random"}', 20, 7)`, userID); err != nil {
		t.Fatalf("insert smart playlist: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO playlists (user_id, name, kind) VALUES ($1, 'bad', 'smart')`, userID); err == nil {
		t.Fatal("a smart playlist needs rules")
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM playlists WHERE user_id = $1`, userID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("playlists after down = %d, %v (the smart one goes)", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'playlists' AND column_name LIKE 'smart_%'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("smart columns after down: %d, %v", count, err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
