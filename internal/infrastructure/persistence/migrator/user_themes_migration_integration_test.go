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

// Integration test of migration 000120 (user themes): existing settings rows follow the instance
// default (empty theme and accent), the instance default row is created with Deep Space and Lava,
// the accent checks refuse malformed colors, and down removes it all. It migrates the database
// down and up again, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration120UserThemes(t *testing.T) {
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

	const version = 120
	// the migration before (numbers are not contiguous while features are merged)
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}

	var userID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('migration-120', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Logf("cleanup user %d: %v", userID, err)
		}
	})
	if _, err := db.Exec(`INSERT INTO user_settings (user_id) VALUES ($1)`, userID); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	stored := func() (string, string) {
		t.Helper()
		var theme, accent string
		if err := db.QueryRow(`SELECT theme, accent_color FROM user_settings WHERE user_id = $1`, userID).Scan(&theme, &accent); err != nil {
			t.Fatalf("select: %v", err)
		}
		return theme, accent
	}
	instanceDefault := func() (string, string) {
		t.Helper()
		var theme, accent string
		if err := db.QueryRow(`SELECT theme, accent_color FROM instance_appearance WHERE id = 1`).Scan(&theme, &accent); err != nil {
			t.Fatalf("select default: %v", err)
		}
		return theme, accent
	}

	if err := m.Migrate(version); err != nil {
		t.Fatalf("migrate to %d: %v", version, err)
	}
	if theme, accent := stored(); theme != "" || accent != "" {
		t.Fatalf("existing row: theme %q accent %q, want both empty", theme, accent)
	}
	if theme, accent := instanceDefault(); theme != "deep-space" || accent != "#ff4d4d" {
		t.Fatalf("instance default: %q %q", theme, accent)
	}
	if _, err := db.Exec(`UPDATE user_settings SET theme = 'oled', accent_color = '#5b7cff' WHERE user_id = $1`, userID); err != nil {
		t.Fatalf("update: %v", err)
	}
	for _, bad := range []string{"#5B7CFF", "5b7cff", "#fff", "red"} {
		if _, err := db.Exec(`UPDATE user_settings SET accent_color = $2 WHERE user_id = $1`, userID, bad); err == nil {
			t.Fatalf("expected the check to refuse %q", bad)
		}
	}
	if _, err := db.Exec(`UPDATE instance_appearance SET theme = '' WHERE id = 1`); err == nil {
		t.Fatal("expected an empty default theme to be refused")
	}
	if _, err := db.Exec(`INSERT INTO instance_appearance (id) VALUES (2)`); err == nil {
		t.Fatal("expected a second default row to be refused")
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_name = 'user_settings' AND column_name IN ('theme', 'accent_color')`).Scan(&count); err != nil {
		t.Fatalf("column check: %v", err)
	}
	if count != 0 {
		t.Fatal("theme columns still exist after down")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'instance_appearance'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("instance_appearance after down: %d, %v", count, err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	if theme, accent := stored(); theme != "" || accent != "" {
		t.Fatalf("after down and up: theme %q accent %q", theme, accent)
	}
	if theme, _ := instanceDefault(); theme != "deep-space" {
		t.Fatalf("instance default after down and up: %q", theme)
	}
}
