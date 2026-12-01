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

// Integration test of migration 000114 (playlist sharing): up, down, up on a disposable
// database (GOONHUB_TEST_MIGRATION_POSTGRES_DSN). Existing visibilities keep their meaning; the
// audiences narrower than public become private going down.
func TestMigration114PlaylistSocial(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(114)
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

	if err := m.Migrate(prev); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate to %d: %v", prev, err)
	}

	var ownerID, friendID, publicID, privateID int64
	if err := db.QueryRow(`INSERT INTO users (username, password) VALUES ('mig114', 'x') RETURNING id`).Scan(&ownerID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO users (username, password) VALUES ('mig114-friend', 'x') RETURNING id`).Scan(&friendID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, ownerID, friendID); err != nil {
			t.Logf("cleanup users: %v", err)
		}
	})
	if err := db.QueryRow(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'pub', 'public') RETURNING id`, ownerID).Scan(&publicID); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'priv', 'private') RETURNING id`, ownerID).Scan(&privateID); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'x', 'friends')`, ownerID); err == nil {
		t.Fatal("friends is not a visibility before 114")
	}

	if err := m.Migrate(114); err != nil {
		t.Fatalf("migrate to 114: %v", err)
	}
	var vis string
	if err := db.QueryRow(`SELECT visibility FROM playlists WHERE id = $1`, publicID).Scan(&vis); err != nil || vis != "public" {
		t.Fatalf("public playlist = %q, %v", vis, err)
	}
	var friendsID int64
	if err := db.QueryRow(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'fr', 'friends') RETURNING id`, ownerID).Scan(&friendsID); err != nil {
		t.Fatalf("insert friends playlist: %v", err)
	}
	for _, v := range []string{"mutuals", "followers"} {
		if _, err := db.Exec(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, $2, $2)`, ownerID, v); err != nil {
			t.Fatalf("insert %s playlist: %v", v, err)
		}
	}
	if _, err := db.Exec(`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'x', 'unlisted')`, ownerID); err == nil {
		t.Fatal("an unknown visibility must be refused")
	}
	if _, err := db.Exec(`INSERT INTO playlist_user_shares (playlist_id, user_id) VALUES ($1, $2)`, privateID, friendID); err != nil {
		t.Fatalf("insert share: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO playlist_user_shares (playlist_id, user_id) VALUES ($1, $2)`, privateID, friendID); err == nil {
		t.Fatal("a playlist is shared with a user once")
	}

	if err := m.Migrate(prev); err != nil {
		t.Fatalf("migrate down to %d: %v", prev, err)
	}
	if err := db.QueryRow(`SELECT visibility FROM playlists WHERE id = $1`, friendsID).Scan(&vis); err != nil || vis != "private" {
		t.Fatalf("friends playlist after down = %q, %v", vis, err)
	}
	if err := db.QueryRow(`SELECT visibility FROM playlists WHERE id = $1`, publicID).Scan(&vis); err != nil || vis != "public" {
		t.Fatalf("public playlist after down = %q, %v", vis, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'playlist_user_shares'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("playlist_user_shares after down: %d, %v", count, err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}
}
