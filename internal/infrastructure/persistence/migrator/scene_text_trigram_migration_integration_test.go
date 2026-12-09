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

// Integration test of migration 000135 (pg_trgm indexes of the exact text search): the indexes
// are created (trigram GIN, partial on the live scenes), dropped on down and created again on
// up. It migrates the database down and up again, so it needs a disposable database of its
// own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration135SceneTextTrigramIndexes(t *testing.T) {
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

	const version = 135
	indexes := []string{
		"idx_scenes_title_trgm", "idx_scenes_original_filename_trgm", "idx_scenes_stored_path_trgm",
		"idx_scenes_description_trgm", "idx_scenes_studio_trgm", "idx_scene_alternative_titles_title_trgm",
	}
	count := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pg_indexes WHERE indexname = ANY($1)`, pqArray(indexes)).Scan(&n); err != nil {
			t.Fatalf("count indexes: %v", err)
		}
		return n
	}

	if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", version, err)
	}
	if got := count(); got != len(indexes) {
		t.Fatalf("after up: %d indexes, want %d", got, len(indexes))
	}
	// Trigram GIN indexes, partial on the live scenes like the queries
	var def string
	if err := db.QueryRow(`SELECT indexdef FROM pg_indexes WHERE indexname = 'idx_scenes_title_trgm'`).Scan(&def); err != nil {
		t.Fatalf("index definition: %v", err)
	}
	for _, want := range []string{"USING gin", "gin_trgm_ops", "deleted_at IS NULL", "trashed_at IS NULL"} {
		if !strings.Contains(def, want) {
			t.Fatalf("idx_scenes_title_trgm = %q, missing %q", def, want)
		}
	}

	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	if got := count(); got != 0 {
		t.Fatalf("after down: %d indexes left", got)
	}
	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate up again: %v", err)
	}
	if got := count(); got != len(indexes) {
		t.Fatalf("after up again: %d indexes, want %d", got, len(indexes))
	}
}

// pqArray formats strings as a PostgreSQL text array literal.
func pqArray(values []string) string {
	out := "{"
	for i, v := range values {
		if i > 0 {
			out += ","
		}
		out += `"` + v + `"`
	}
	return out + "}"
}
