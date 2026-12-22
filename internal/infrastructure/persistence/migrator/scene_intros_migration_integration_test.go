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

// Integration test of migration 000147 (skip intro): up, down, up. It migrates the database down and up again, so it needs
// a disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration147SceneIntros(t *testing.T) {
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

	const version = 147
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
	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const tables = `SELECT (SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('intro_settings', 'intros', 'scene_intro_ranges'))
		+ (SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'user_settings' AND column_name = 'skip_intro_mode')`

	to(prev)
	var scene int64
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path, size) VALUES ('migration-147', '/m/147.mp4', 10) RETURNING id`).Scan(&scene); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE title = 'migration-147'`) })
	to(version)
	if n := count(tables); n != 4 {
		t.Fatalf("%d objects after the migration", n)
	}
	var intro int64
	if err := db.QueryRow(`INSERT INTO intros (kind, length, match_type, reference_scene_id) VALUES ('intro', 10, 'both', $1) RETURNING id`, scene).Scan(&intro); err != nil {
		t.Fatalf("insert intro: %v", err)
	}
	const insert = `INSERT INTO scene_intro_ranges (scene_id, kind, source, intro_id, start_seconds, end_seconds, removed) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	for name, args := range map[string][]any{
		"automatic without intro": {scene, "intro", "auto", nil, 0, 10, false},
		"manual with intro":       {scene, "intro", "manual", intro, 0, 10, false},
		"automatic removed":       {scene, "intro", "auto", intro, 0, 10, true},
		"empty range":             {scene, "intro", "auto", intro, 10, 10, false},
		"unknown kind":            {scene, "middle", "auto", intro, 0, 10, false},
	} {
		if _, err := db.Exec(insert, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, args := range [][]any{
		{scene, "intro", "auto", intro, 0, 10, false},
		{scene, "intro", "manual", nil, 0, 0, true},
		{scene, "outro", "manual", nil, 50, 60, false},
	} {
		if _, err := db.Exec(insert, args...); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := db.Exec(`INSERT INTO fingerprint_analysis_states (kind, scene_id, status) VALUES ('intros', $1, 'done'), ('segments', $1, 'done')`, scene); err != nil {
		t.Fatal(err)
	}
	to(prev)
	if n := count(tables); n != 0 {
		t.Fatalf("%d objects left after the down migration", n)
	}
	if n := count(`SELECT COUNT(*) FROM fingerprint_analysis_states`); n != 1 {
		t.Errorf("%d states after the down migration, want the one of the tracklists", n)
	}
	to(version)
	if n := count(tables); n != 4 {
		t.Fatalf("%d objects after migrating up again", n)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
