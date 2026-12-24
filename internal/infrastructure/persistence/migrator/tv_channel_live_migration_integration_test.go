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

// Integration test of the migration of the live side of the TV channels: a channel that existed
// has the chat and the reactions; up, down, up. It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationTVChannelLive(t *testing.T) {
	const version = 154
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
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM tv_channels WHERE name = 'live-migration'`)
		_ = db.Close()
	})
	if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	if err := m.Steps(-1); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	columns := func() (n int) {
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'tv_channels' AND column_name IN ('chat_enabled', 'reactions_enabled')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := columns(); n != 0 {
		t.Fatalf("%d columns left after the down migration", n)
	}
	if _, err := db.Exec(`INSERT INTO tv_channels (number, name, seed) VALUES (9998, 'live-migration', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate up again: %v", err)
	}
	var chat, reactions bool
	if err := db.QueryRow(`SELECT chat_enabled, reactions_enabled FROM tv_channels WHERE name = 'live-migration'`).Scan(&chat, &reactions); err != nil || !chat || !reactions {
		t.Fatalf("an existing channel: chat %v, reactions %v, %v", chat, reactions, err)
	}
}
