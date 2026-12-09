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

// mosaicMigration is the version of the saved mosaics migration (docs/MOSAIC.md).
const mosaicMigration = 136

// Integration test of the saved mosaics migration: up, down, up again; defaults, checks, the
// unique UUID and the cascade of the account. It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationUserMosaics(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(mosaicMigration)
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

	hasTable := func() bool {
		var ok bool
		if err := db.QueryRow(`SELECT to_regclass('public.user_mosaics') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("check table: %v", err)
		}
		return ok
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}

	step(prev)
	if hasTable() {
		t.Fatal("user_mosaics exists before the migration")
	}
	step(mosaicMigration)
	if !hasTable() {
		t.Fatal("user_mosaics missing after the migration")
	}
	step(prev)
	if hasTable() {
		t.Fatal("user_mosaics left after the down migration")
	}
	step(mosaicMigration)
	if !hasTable() {
		t.Fatal("user_mosaics missing after migrating up again")
	}

	var userID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('mosaic-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })

	const id = "6f1d8a4e-1111-4c2b-9d3e-000000000136"
	if _, err := db.Exec(`INSERT INTO user_mosaics (uuid, user_id, name) VALUES ($1, $2, 'Evening')`, id, userID); err != nil {
		t.Fatalf("insert mosaic: %v", err)
	}
	var tiles string
	var master, focus int
	var version int64
	if err := db.QueryRow(`SELECT tiles::text, master_volume, focus_index, version FROM user_mosaics WHERE uuid = $1`, id).
		Scan(&tiles, &master, &focus, &version); err != nil {
		t.Fatalf("read mosaic: %v", err)
	}
	if tiles != "[]" || master != 100 || focus != -1 || version != 1 {
		t.Fatalf("defaults = %s %d %d %d", tiles, master, focus, version)
	}

	refused := map[string]string{
		"same uuid":     `INSERT INTO user_mosaics (uuid, user_id, name) VALUES ('` + id + `', $1, 'x')`,
		"blank name":    `INSERT INTO user_mosaics (uuid, user_id, name) VALUES (gen_random_uuid(), $1, '  ')`,
		"tiles object":  `INSERT INTO user_mosaics (uuid, user_id, name, tiles) VALUES (gen_random_uuid(), $1, 'x', '{}')`,
		"master volume": `INSERT INTO user_mosaics (uuid, user_id, name, master_volume) VALUES (gen_random_uuid(), $1, 'x', 101)`,
		"focus":         `INSERT INTO user_mosaics (uuid, user_id, name, focus_index) VALUES (gen_random_uuid(), $1, 'x', -2)`,
	}
	for name, query := range refused {
		if _, err := db.Exec(query, userID); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}

	// The mosaics leave with their account
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_mosaics WHERE uuid = $1`, id).Scan(&left); err != nil {
		t.Fatalf("count: %v", err)
	}
	if left != 0 {
		t.Fatal("the mosaic was not deleted with its account")
	}
}
