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

// pmvMigration is the version of the PMV generator migration (docs/PMV.md).
const pmvMigration = 151

// Integration test of the PMV migration: up, down, up again; the settings row, the checks, a
// track kept while a project uses it, and the cascade of the account. It needs a disposable
// database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationPMV(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(pmvMigration)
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

	tables := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public'
			AND table_name IN ('pmv_settings', 'pmv_tracks', 'pmv_projects')`).Scan(&n); err != nil {
			t.Fatalf("check tables: %v", err)
		}
		return n
	}
	for _, step := range []struct {
		version uint
		want    int
	}{{prev, 0}, {pmvMigration, 3}, {prev, 0}, {pmvMigration, 3}} {
		if err := m.Migrate(step.version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", step.version, err)
		}
		if got := tables(); got != step.want {
			t.Fatalf("at %d: %d PMV tables, want %d", step.version, got, step.want)
		}
	}

	var enabled bool
	if err := db.QueryRow(`SELECT enabled FROM pmv_settings`).Scan(&enabled); err != nil || !enabled {
		t.Fatalf("settings row: %v %v", enabled, err)
	}
	refused := func(what, query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err == nil {
			t.Errorf("%s: accepted", what)
		}
	}
	refused("second settings row", `INSERT INTO pmv_settings (id) VALUES (2)`)
	refused("no limit of size", `UPDATE pmv_settings SET max_track_mb = 0`)

	var userID, trackID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('pmv-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	if err := db.QueryRow(`INSERT INTO pmv_tracks (uuid, user_id, name, filename, duration, analysis, rhythm)
		VALUES (gen_random_uuid(), $1, 'Song', 'x.m4a', 10, '{}', '{}') RETURNING id`, userID).Scan(&trackID); err != nil {
		t.Fatalf("insert track: %v", err)
	}
	insert := `INSERT INTO pmv_projects (uuid, user_id, track_id, name, visibility) VALUES (gen_random_uuid(), $1, $2, $3, $4)`
	if _, err := db.Exec(insert, userID, trackID, "Mine", "friends"); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	refused("unknown audience", insert, userID, trackID, "Mine", "everyone")
	refused("empty name", insert, userID, trackID, "  ", "private")
	refused("track used by a project", `DELETE FROM pmv_tracks WHERE id = $1`, trackID)
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("the account should take its tracks and projects with it: %v", err)
	}
	var left int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM pmv_projects) + (SELECT COUNT(*) FROM pmv_tracks)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows left, %v", left, err)
	}
}
