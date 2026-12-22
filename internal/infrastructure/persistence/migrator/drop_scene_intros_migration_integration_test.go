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

// Integration test of migration 000153 (skip intro removed): up, down, up. It migrates the
// database down and up again, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration153DropSceneIntros(t *testing.T) {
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

	const version = 153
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	check := func(when string, want int, query string) {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s: got %d, want %d (%s)", when, n, want, query)
		}
	}
	const objects = `SELECT (SELECT COUNT(*) FROM information_schema.tables WHERE table_name IN ('intro_settings', 'intros', 'scene_intro_ranges'))
		+ (SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'user_settings' AND column_name = 'skip_intro_mode')`
	const permissions = `SELECT COUNT(*) FROM permissions WHERE name LIKE 'intros:%'`

	to(prev)
	check("before", 4, objects)
	var scene, intro int64
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path, size) VALUES ('migration-153', '/m/153.mp4', 10) RETURNING id`).Scan(&scene); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM scenes WHERE title = 'migration-153'`)
		_, _ = db.Exec(`DELETE FROM fingerprint_analysis_runs WHERE kind = 'segments'`)
	})
	if err := db.QueryRow(`INSERT INTO intros (kind, length, match_type, reference_scene_id) VALUES ('intro', 10, 'both', $1) RETURNING id`, scene).Scan(&intro); err != nil {
		t.Fatalf("insert intro: %v", err)
	}
	exec(`INSERT INTO scene_intro_ranges (scene_id, kind, source, intro_id, start_seconds, end_seconds) VALUES ($1, 'intro', 'auto', $2, 0, 10)`, scene, intro)
	exec(`INSERT INTO fingerprint_analysis_states (kind, scene_id, status) VALUES ('intros', $1, 'done'), ('segments', $1, 'done')`, scene)
	exec(`INSERT INTO fingerprint_analysis_runs (kind, status, scope) VALUES ('intros', 'completed', 'all'), ('segments', 'completed', 'all')
		ON CONFLICT (kind) DO NOTHING`)
	exec(`INSERT INTO permissions (name, description) VALUES ('intros:view', ''), ('intros:manage', '') ON CONFLICT (name) DO NOTHING`)
	exec(`INSERT INTO role_permissions (role_id, permission_id) SELECT r.id, p.id FROM roles r, permissions p
		WHERE r.name = 'user' AND p.name = 'intros:view' ON CONFLICT DO NOTHING`)

	to(version)
	check("after", 0, objects)
	check("after", 0, permissions)
	check("after", 0, `SELECT COUNT(*) FROM fingerprint_analysis_states WHERE kind = 'intros'`)
	check("after", 0, `SELECT COUNT(*) FROM fingerprint_analysis_runs WHERE kind = 'intros'`)
	check("the tracklists are kept", 1, `SELECT COUNT(*) FROM fingerprint_analysis_states WHERE kind = 'segments'`)
	check("the tracklists are kept", 1, `SELECT COUNT(*) FROM fingerprint_analysis_runs WHERE kind = 'segments'`)
	check("the scene is kept", 1, `SELECT COUNT(*) FROM scenes WHERE title = 'migration-153'`)

	to(prev)
	check("down", 4, objects)
	check("down", 1, `SELECT COUNT(*) FROM intro_settings`)
	check("down", 0, `SELECT (SELECT COUNT(*) FROM intros) + (SELECT COUNT(*) FROM scene_intro_ranges)`)
	to(version)
	check("up again", 0, objects)
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
