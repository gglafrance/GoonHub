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

// Integration test of migration 000146 (tracklists: shared passages, state and runs of the
// fingerprint analyses): up, down, up. It migrates the database down and up again, so it needs
// a disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration146SceneSegments(t *testing.T) {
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

	const version = 146
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	to := func(v uint) {
		t.Helper()
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	tables := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN
			('segment_settings', 'scene_segments', 'scene_compilation_flags', 'fingerprint_analysis_states', 'fingerprint_analysis_runs')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	to(prev)
	scenes := make([]int64, 2)
	for i, path := range []string{"/m/146a.mp4", "/m/146b.mp4"} {
		if err := db.QueryRow(`INSERT INTO scenes (title, stored_path, size) VALUES ('migration-146', $1, 10) RETURNING id`, path).Scan(&scenes[i]); err != nil {
			t.Fatalf("insert scene: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE title = 'migration-146'`) })

	to(version)
	if n := tables(); n != 5 {
		t.Fatalf("%d tables after the migration", n)
	}
	// Nothing is analyzed nor started by the migration
	var rows int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM fingerprint_analysis_states) + (SELECT COUNT(*) FROM fingerprint_analysis_runs)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d states and runs, %v", rows, err)
	}
	const insert = `INSERT INTO scene_segments (scene_a_id, scene_b_id, a_start, a_end, b_start, b_end, match_type, confidence) VALUES ($1, $2, 0, $3, 5, 15, $4, 0.9)`
	if _, err := db.Exec(insert, scenes[0], scenes[1], 10, "both"); err != nil {
		t.Fatalf("insert passage: %v", err)
	}
	for name, args := range map[string][]any{
		"unordered pair": {scenes[1], scenes[0], 10, "both"},
		"same scene":     {scenes[0], scenes[0], 10, "both"},
		"empty range":    {scenes[0], scenes[1], 0, "both"},
		"unknown type":   {scenes[0], scenes[1], 10, "smell"},
	} {
		if _, err := db.Exec(insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := db.Exec(`INSERT INTO segment_settings (id) VALUES (2)`); err == nil {
		t.Error("a second settings row was accepted")
	}
	// Passages go with their scene
	if _, err := db.Exec(`DELETE FROM scenes WHERE id = $1`, scenes[1]); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM scene_segments`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d passages left after their scene, %v", rows, err)
	}

	to(prev)
	if n := tables(); n != 0 {
		t.Fatalf("%d tables left after the down migration", n)
	}
	to(version)
	if n := tables(); n != 5 {
		t.Fatalf("%d tables after migrating up again", n)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
