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

// swipeMatchMigration is the version of the Swipe Match migration (docs/SWIPE_MATCH.md).
const swipeMatchMigration = 149

// Integration test of the Swipe Match migration: up, checks and cascades, down with a swipe
// invitation in the messages, up again. It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationSwipeMatch(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(swipeMatchMigration)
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
	step := func(v uint) {
		t.Helper()
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	refused := func(what, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := db.QueryRow(q, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return v
	}
	const tables = `SELECT COUNT(*) FROM pg_tables WHERE schemaname = 'public' AND tablename LIKE 'swipe\_%'`

	step(prev)
	if n := count(tables); n != 0 {
		t.Fatalf("%d swipe tables before the migration", n)
	}
	step(swipeMatchMigration)
	if n := count(tables); n != 6 {
		t.Fatalf("%d swipe tables, want 6", n)
	}

	a := id(`INSERT INTO users (username, password, role) VALUES ('swipe-migration-a', 'x', 'user') RETURNING id`)
	b := id(`INSERT INTO users (username, password, role) VALUES ('swipe-migration-b', 'x', 'user') RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, a, b) })
	scene := id(`INSERT INTO scenes (title, stored_path) VALUES ('sm', '/swipe-migration/a.mp4') RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, scene) })

	exec(`INSERT INTO swipe_settings DEFAULT VALUES`)
	refused("a second settings row", `INSERT INTO swipe_settings (id) VALUES (2)`)
	refused("a default deck above the maximum", `UPDATE swipe_settings SET default_deck_size = max_deck_size + 1`)
	exec(`DELETE FROM swipe_settings`)
	s := id(`INSERT INTO swipe_sessions (uuid, creator_id, name, expires_at) VALUES (gen_random_uuid(), $1, 's', NOW()) RETURNING id`, a)
	refused("an unknown rule", `UPDATE swipe_sessions SET rule = 'nope' WHERE id = $1`, s)
	refused("an ended session without a date", `UPDATE swipe_sessions SET status = 'ended' WHERE id = $1`, s)
	exec(`INSERT INTO swipe_participants (session_id, user_id, status, seed) VALUES ($1, $2, 'joined', 1), ($1, $3, 'joined', 2)`, s, a, b)
	refused("a vote outside the deck", `INSERT INTO swipe_votes (session_id, scene_id, user_id, vote) VALUES ($1, $2, $3, 1)`, s, scene, a)
	exec(`INSERT INTO swipe_cards (session_id, scene_id) VALUES ($1, $2)`, s, scene)
	exec(`INSERT INTO swipe_votes (session_id, scene_id, user_id, vote) VALUES ($1, $2, $3, 1), ($1, $2, $4, 0)`, s, scene, a, b)
	refused("a second vote on the card", `INSERT INTO swipe_votes (session_id, scene_id, user_id, vote) VALUES ($1, $2, $3, 2)`, s, scene, a)
	refused("an unknown vote", `UPDATE swipe_votes SET vote = 3 WHERE user_id = $1`, a)
	exec(`INSERT INTO swipe_matches (session_id, scene_id) VALUES ($1, $2)`, s, scene)
	refused("a second match of the scene", `INSERT INTO swipe_matches (session_id, scene_id) VALUES ($1, $2)`, s, scene)

	// A deleted account leaves the session, its vote stays without a name
	exec(`DELETE FROM users WHERE id = $1`, b)
	if n := count(`SELECT COUNT(*) FROM swipe_votes WHERE session_id = $1 AND user_id IS NULL AND vote = 0`, s); n != 1 {
		t.Errorf("votes of the deleted account = %d, want 1", n)
	}
	// A deleted scene takes its card, votes and match
	exec(`DELETE FROM scenes WHERE id = $1`, scene)
	if n := count(`SELECT (SELECT COUNT(*) FROM swipe_cards WHERE session_id = $1) + (SELECT COUNT(*) FROM swipe_votes WHERE session_id = $1) + (SELECT COUNT(*) FROM swipe_matches WHERE session_id = $1)`, s); n != 0 {
		t.Errorf("%d rows left of a deleted scene", n)
	}

	conv := id(`INSERT INTO conversations DEFAULT VALUES RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM conversations WHERE id = $1`, conv) })
	msg := id(`INSERT INTO messages (conversation_id, sender_id, body, attachment_kind, attachment_swipe_uuid) VALUES ($1, $2, 'come', 'swipe', gen_random_uuid()) RETURNING id`, conv, a)
	refused("an unknown attachment", `UPDATE messages SET attachment_kind = 'nope' WHERE id = $1`, msg)

	step(prev)
	if n := count(tables); n != 0 {
		t.Fatalf("%d swipe tables after the down migration", n)
	}
	if n := count(`SELECT COUNT(*) FROM messages WHERE id = $1 AND attachment_kind IS NULL AND body = 'come'`, msg); n != 1 {
		t.Error("the message was not kept without its card")
	}
	refused("a swipe card after the down migration", `UPDATE messages SET attachment_kind = 'swipe' WHERE id = $1`, msg)
	step(swipeMatchMigration)
	if n := count(tables); n != 6 {
		t.Fatalf("%d swipe tables after migrating up again", n)
	}
}
