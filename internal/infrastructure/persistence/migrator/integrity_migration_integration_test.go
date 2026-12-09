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

// Integration test of migration 000132 (integrity check: scene_integrity_checks, the integrity
// phase in pool_config, trigger_config, retry_config and job_phase_schedules): up, down, up.
// It migrates the database down and up again, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration132IntegrityChecks(t *testing.T) {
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

	const version = 132
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}

	// The sprites trigger is changed by the test: restored at the end
	var spritesTrigger string
	var spritesAfter sql.NullString
	if err := db.QueryRow(`SELECT trigger_type, after_phase FROM trigger_config WHERE phase = 'sprites'`).Scan(&spritesTrigger, &spritesAfter); err != nil {
		t.Fatalf("sprites trigger: %v", err)
	}

	var sceneID int64
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path, size) VALUES ('migration-132', '/m/132.mp4', 10) RETURNING id`).Scan(&sceneID); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID); err != nil {
			t.Logf("cleanup scene %d: %v", sceneID, err)
		}
	})

	up := func() {
		t.Helper()
		if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", version, err)
		}
		var trigger string
		if err := db.QueryRow(`SELECT trigger_type FROM trigger_config WHERE phase = 'integrity'`).Scan(&trigger); err != nil || trigger != "manual" {
			t.Fatalf("integrity trigger: %q, %v (must be manual: never queued automatically)", trigger, err)
		}
		var retries, priority int
		if err := db.QueryRow(`SELECT max_retries FROM retry_config WHERE phase = 'integrity'`).Scan(&retries); err != nil {
			t.Fatalf("integrity retry config: %v", err)
		}
		if err := db.QueryRow(`SELECT priority FROM job_phase_schedules WHERE phase = 'integrity'`).Scan(&priority); err != nil || priority != 5 {
			t.Fatalf("integrity schedule: %d, %v", priority, err)
		}
		if _, err := db.Exec(`INSERT INTO pool_config (id) VALUES (1) ON CONFLICT DO NOTHING`); err != nil {
			t.Fatalf("pool config row: %v", err)
		}
		var workers int
		if err := db.QueryRow(`SELECT integrity_workers FROM pool_config WHERE id = 1`).Scan(&workers); err != nil || workers != 1 {
			t.Fatalf("integrity workers: %d, %v", workers, err)
		}
		// A phase may run after the integrity check
		if _, err := db.Exec(`UPDATE trigger_config SET trigger_type = 'after_job', after_phase = 'integrity' WHERE phase = 'sprites'`); err != nil {
			t.Fatalf("after_phase integrity refused: %v", err)
		}
	}
	up()

	if _, err := db.Exec(`INSERT INTO scene_integrity_checks (scene_id, status, mode, error_count, summary, file_size)
		VALUES ($1, 'corrupt', 'quick', 3, 'moov atom not found', 10)`, sceneID); err != nil {
		t.Fatalf("insert result: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO scene_integrity_checks (scene_id, status, mode) VALUES ($1, 'ok', 'quick')`, sceneID); err == nil {
		t.Fatal("expected one result per scene")
	}
	if _, err := db.Exec(`UPDATE scene_integrity_checks SET status = 'broken' WHERE scene_id = $1`, sceneID); err == nil {
		t.Fatal("expected the status check to refuse an unknown status")
	}
	if _, err := db.Exec(`UPDATE scene_integrity_checks SET mode = 'deep' WHERE scene_id = $1`, sceneID); err == nil {
		t.Fatal("expected the mode check to refuse an unknown mode")
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'scene_integrity_checks'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("table still there after down: %d, %v", count, err)
	}
	var trigger string
	var after sql.NullString
	if err := db.QueryRow(`SELECT trigger_type, after_phase FROM trigger_config WHERE phase = 'sprites'`).Scan(&trigger, &after); err != nil || trigger != "manual" || after.Valid {
		t.Fatalf("sprites trigger after down: %q %v, %v", trigger, after, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM trigger_config WHERE phase = 'integrity'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("integrity trigger after down: %d, %v", count, err)
	}

	up()
	// Restore the sprites trigger for the other tests of the database
	if _, err := db.Exec(`UPDATE trigger_config SET trigger_type = $1, after_phase = $2 WHERE phase = 'sprites'`, spritesTrigger, spritesAfter); err != nil {
		t.Fatalf("restore sprites trigger: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
