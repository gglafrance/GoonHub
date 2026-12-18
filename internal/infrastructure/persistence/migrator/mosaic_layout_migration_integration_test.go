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

// mosaicLayoutMigration is the version of the mosaic layout migration (docs/MOSAIC.md).
const mosaicLayoutMigration = 137

// Integration test of the mosaic layout migration: up, down, up again; a mosaic saved before it
// gets the smart layout, only smart and grid are accepted. It needs a disposable database of
// its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationUserMosaicsLayout(t *testing.T) {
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
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	hasColumn := func() bool {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
			WHERE table_name = 'user_mosaics' AND column_name = 'layout'`).Scan(&n); err != nil {
			t.Fatalf("check column: %v", err)
		}
		return n == 1
	}

	step(mosaicMigration)
	if hasColumn() {
		t.Fatal("layout exists before the migration")
	}
	var userID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('mosaic-layout-migration', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	const id = "6f1d8a4e-2222-4c2b-9d3e-000000000137"
	if _, err := db.Exec(`INSERT INTO user_mosaics (uuid, user_id, name) VALUES ($1, $2, 'Before')`, id, userID); err != nil {
		t.Fatalf("insert mosaic: %v", err)
	}

	step(mosaicLayoutMigration)
	if !hasColumn() {
		t.Fatal("layout missing after the migration")
	}
	var layout string
	if err := db.QueryRow(`SELECT layout FROM user_mosaics WHERE uuid = $1`, id).Scan(&layout); err != nil {
		t.Fatalf("read layout: %v", err)
	}
	if layout != "smart" {
		t.Fatalf("layout of an older mosaic = %q", layout)
	}
	if _, err := db.Exec(`UPDATE user_mosaics SET layout = 'grid' WHERE uuid = $1`, id); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if _, err := db.Exec(`UPDATE user_mosaics SET layout = 'spiral' WHERE uuid = $1`, id); err == nil {
		t.Fatal("an unknown layout was accepted")
	}

	step(mosaicMigration)
	if hasColumn() {
		t.Fatal("layout left after the down migration")
	}
	step(mosaicLayoutMigration)
	if !hasColumn() {
		t.Fatal("layout missing after migrating up again")
	}
}
