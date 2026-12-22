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

// libraryMapMigration is the version of the library map migration (docs/LIBRARY_MAP.md).
const libraryMapMigration = 152

// Integration test of the library map migration: up, down, up again; one settings row, always an
// object, and names hidden by default for the existing accounts. It needs a disposable database
// of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationLibraryMap(t *testing.T) {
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

	step := func(v uint) {
		t.Helper()
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	objects := func() int {
		t.Helper()
		return count(`SELECT (SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'library_map_settings')
			+ (SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'user_settings' AND column_name = 'library_map_show_names')`)
	}

	// The migrations just before this one may live on other branches: go to the last one here
	step(libraryMapMigration)
	if err := m.Steps(-1); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := objects(); n != 0 {
		t.Fatalf("%d objects left after the down migration", n)
	}
	var userID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('library-map-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	if _, err := db.Exec(`INSERT INTO user_settings (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	step(libraryMapMigration)
	if n := objects(); n != 2 {
		t.Fatalf("%d objects after the migration, want 2", n)
	}
	if n := count(`SELECT COUNT(*) FROM user_settings WHERE library_map_show_names`); n != 0 {
		t.Errorf("%d accounts show the names by default", n)
	}
	if n := count(`SELECT COUNT(*) FROM library_map_settings WHERE id = 1 AND settings = '{}'::jsonb`); n != 1 {
		t.Errorf("%d default settings rows", n)
	}
	for _, query := range []string{
		`INSERT INTO library_map_settings (id) VALUES (2)`,
		`UPDATE library_map_settings SET settings = '[]'::jsonb`,
	} {
		if _, err := db.Exec(query); err == nil {
			t.Errorf("accepted: %s", query)
		}
	}
}
