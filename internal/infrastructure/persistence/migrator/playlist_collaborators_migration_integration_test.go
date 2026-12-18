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

// Integration test of migration 000134 (collaborative playlists): the collaborators table and
// its checks, added_by on the items (existing rows NULL), items_version on the playlists
// (existing rows 0); down drops them, up again recreates them. It migrates the database down
// and up again, so it needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigration134PlaylistCollaborators(t *testing.T) {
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

	const version = 134
	prev, err := source.Prev(version)
	if err != nil {
		t.Fatalf("previous migration of %d: %v", version, err)
	}
	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}

	var owner, other int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('migration-134-owner', 'x', 'user') RETURNING id`).Scan(&owner); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('migration-134-other', 'x', 'user') RETURNING id`).Scan(&other); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, owner, other); err != nil {
			t.Logf("cleanup users: %v", err)
		}
	})
	var playlist, scene int64
	if err := db.QueryRow(`INSERT INTO playlists (uuid, user_id, name) VALUES (gen_random_uuid(), $1, 'm134') RETURNING id`, owner).Scan(&playlist); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path) VALUES ('m134', '/migration-134/a.mp4') RETURNING id`).Scan(&scene); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM scenes WHERE id = $1`, scene); err != nil {
			t.Logf("cleanup scene: %v", err)
		}
	})
	if _, err := db.Exec(`INSERT INTO playlist_scenes (playlist_id, scene_id, position) VALUES ($1, $2, 0)`, playlist, scene); err != nil {
		t.Fatalf("insert item: %v", err)
	}

	up := func() {
		t.Helper()
		if err := m.Migrate(version); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", version, err)
		}
	}
	check := func() {
		t.Helper()
		var addedBy sql.NullInt64
		var itemsVersion int64
		if err := db.QueryRow(`SELECT added_by FROM playlist_scenes WHERE playlist_id = $1`, playlist).Scan(&addedBy); err != nil {
			t.Fatalf("select added_by: %v", err)
		}
		if addedBy.Valid {
			t.Fatal("existing items must have no added_by")
		}
		if err := db.QueryRow(`SELECT items_version FROM playlists WHERE id = $1`, playlist).Scan(&itemsVersion); err != nil {
			t.Fatalf("select items_version: %v", err)
		}
		if itemsVersion != 0 {
			t.Fatalf("existing playlists start at version 0, got %d", itemsVersion)
		}
		if _, err := db.Exec(`INSERT INTO playlist_collaborators (playlist_id, user_id, invited_by) VALUES ($1, $2, $3)`, playlist, other, owner); err != nil {
			t.Fatalf("insert invitation: %v", err)
		}
		var role, status string
		if err := db.QueryRow(`SELECT role, status FROM playlist_collaborators WHERE playlist_id = $1 AND user_id = $2`, playlist, other).Scan(&role, &status); err != nil {
			t.Fatalf("select collaborator: %v", err)
		}
		if role != "editor" || status != "pending" {
			t.Fatalf("defaults: role %q status %q", role, status)
		}
		for _, bad := range []string{
			`UPDATE playlist_collaborators SET role = 'owner' WHERE user_id = $1`,
			`UPDATE playlist_collaborators SET status = 'accepted' WHERE user_id = $1`,
			`UPDATE playlist_collaborators SET status = 'left' WHERE user_id = $1`,
		} {
			if _, err := db.Exec(bad, other); err == nil {
				t.Fatalf("expected a check violation for %q", bad)
			}
		}
		if _, err := db.Exec(`UPDATE playlist_collaborators SET status = 'accepted', accepted_at = NOW() WHERE user_id = $1`, other); err != nil {
			t.Fatalf("accept: %v", err)
		}
		if _, err := db.Exec(`UPDATE playlist_scenes SET added_by = $1 WHERE playlist_id = $2`, other, playlist); err != nil {
			t.Fatalf("set added_by: %v", err)
		}
	}

	up()
	check()

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'playlist_collaborators'`).Scan(&count); err != nil {
		t.Fatalf("table check: %v", err)
	}
	if count != 0 {
		t.Fatal("playlist_collaborators still exists after down")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
		WHERE (table_name IN ('playlist_scenes', 'playlist_markers') AND column_name = 'added_by')
		   OR (table_name = 'playlists' AND column_name = 'items_version')`).Scan(&count); err != nil {
		t.Fatalf("column check: %v", err)
	}
	if count != 0 {
		t.Fatalf("%d columns left after down", count)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
	check()
}
