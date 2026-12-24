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

// duelsMigration is the version of the duels and tier lists migration (docs/DUELS.md).
const duelsMigration = 150

// Integration test of the duels and tier lists migration: up, down (with a shared tier list), up
// again; checks, triggers of the deleted items, cascade of the account. It needs a disposable
// database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationDuelsTierLists(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(duelsMigration)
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

	count := func(query string, args ...any) (n int) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	id := func(query string, args ...any) (n int64) {
		t.Helper()
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	tables := func() int {
		return count(`SELECT COUNT(*) FROM pg_tables WHERE tablename IN
			('duel_ratings', 'duel_sessions', 'duels', 'duel_hidden_items', 'tier_lists', 'tier_list_items', 'duel_settings')`)
	}
	triggers := func() int { return count(`SELECT COUNT(*) FROM pg_trigger WHERE tgname LIKE 'trg_%_forget_ranked'`) }
	step := func(v uint, wantTables, wantTriggers int) {
		t.Helper()
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
		if n, tr := tables(), triggers(); n != wantTables || tr != wantTriggers {
			t.Fatalf("at %d: %d tables and %d triggers, want %d and %d", v, n, tr, wantTables, wantTriggers)
		}
	}

	step(prev, 0, 0)
	step(duelsMigration, 7, 4)

	userID := id(`INSERT INTO users (username, password, role) VALUES ('duels-migration', 'x', 'user') RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	otherID := id(`INSERT INTO users (username, password, role) VALUES ('duels-migration-2', 'x', 'user') RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, otherID) })
	const listSQL = `INSERT INTO tier_lists (uuid, user_id, item_type, name, tiers) VALUES (gen_random_uuid(), $1, $2, 'List', '[]') RETURNING id`
	listID := id(listSQL, userID, "actor")
	conversation := id(`INSERT INTO conversations (direct_low_id, direct_high_id) VALUES (LEAST($1::bigint, $2::bigint), GREATEST($1::bigint, $2::bigint)) RETURNING id`, userID, otherID)
	messageID := id(`INSERT INTO messages (conversation_id, sender_id, body, attachment_kind, attachment_tier_list_id) VALUES ($1, $2, 'look', 'tier_list', $3) RETURNING id`, conversation, userID, listID)

	// The down migration keeps the message, without its share
	step(prev, 0, 0)
	if count(`SELECT COUNT(*) FROM messages WHERE id = $1 AND attachment_kind IS NULL`, messageID) != 1 {
		t.Fatal("the message of a shared list was not kept")
	}
	step(duelsMigration, 7, 4)
	if count(`SELECT COUNT(*) FROM duel_settings WHERE duels_enabled AND tier_lists_enabled AND max_items_per_list = 500`) != 1 {
		t.Fatal("wrong default settings")
	}

	for name, query := range map[string]string{
		"an unknown type":           `INSERT INTO duel_ratings (user_id, item_type, item_id, rating, deviation, last_duel_at) VALUES ($1, 'tag', 1, 1500, 100, NOW())`,
		"a wrong duel count":        `INSERT INTO duel_ratings (user_id, item_type, item_id, rating, deviation, duels, last_duel_at) VALUES ($1, 'actor', 1, 1500, 100, 2, NOW())`,
		"an item against itself":    `INSERT INTO duels (user_id, item_type, client_id, left_id, right_id, result, left_rating, left_deviation, right_rating, right_deviation) VALUES ($1, 'actor', gen_random_uuid(), 1, 1, 'tie', 1, 1, 1, 1)`,
		"a bracket without entries": `INSERT INTO duel_sessions (uuid, user_id, item_type, mode, pool, item_ids) VALUES (gen_random_uuid(), $1, 'actor', 'bracket', '{}', '{}')`,
		"an unknown audience":       `INSERT INTO tier_lists (uuid, user_id, item_type, name, tiers, visibility) VALUES (gen_random_uuid(), $1, 'actor', 'x', '[]', 'everyone')`,
		"a blank name":              `INSERT INTO tier_lists (uuid, user_id, item_type, name, tiers) VALUES (gen_random_uuid(), $1, 'actor', ' ', '[]')`,
	} {
		if _, err := db.Exec(query, userID); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	// A deleted actor is forgotten, but only as an actor
	actorID := id(`INSERT INTO actors (uuid, name) VALUES (gen_random_uuid(), 'duels migration') RETURNING id`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM actors WHERE id = $1`, actorID) })
	for _, itemType := range []string{"actor", "studio"} {
		exec(`INSERT INTO duel_ratings (user_id, item_type, item_id, rating, deviation, last_duel_at) VALUES ($1, $2, $3, 1500, 100, NOW())`, userID, itemType, actorID)
		exec(`INSERT INTO duel_hidden_items (user_id, item_type, item_id) VALUES ($1, $2, $3)`, userID, itemType, actorID)
		exec(`INSERT INTO tier_list_items (tier_list_id, item_id) VALUES ($1, $2)`, id(listSQL, userID, itemType), actorID)
	}
	exec(`DELETE FROM actors WHERE id = $1`, actorID)
	left := func() int {
		return count(`SELECT (SELECT COUNT(*) FROM duel_ratings WHERE user_id = $1) + (SELECT COUNT(*) FROM duel_hidden_items WHERE user_id = $1)
			+ (SELECT COUNT(*) FROM tier_list_items i JOIN tier_lists l ON l.id = i.tier_list_id WHERE l.user_id = $1)`, userID)
	}
	if n := left(); n != 3 {
		t.Fatalf("%d rows left, want those of the studio (3)", n)
	}
	exec(`DELETE FROM users WHERE id = $1`, userID)
	if n := left(); n != 0 {
		t.Fatalf("%d rows left after the account", n)
	}
}
