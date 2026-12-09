package migrator

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// activityFeedMigration is the version of the friends activity feed migration
// (docs/ACTIVITY_FEED.md).
const activityFeedMigration = 133

// Integration test of the activity feed migration: up (with the one-time backfill of the last
// 30 days), the checks and cascades, down, up again. It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationActivityFeed(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(activityFeedMigration)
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

	hasTables := func() bool {
		var ok bool
		if err := db.QueryRow(`SELECT to_regclass('public.user_activities') IS NOT NULL AND to_regclass('public.user_feed_state') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("check tables: %v", err)
		}
		return ok
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}

	step(prev)
	if hasTables() {
		t.Fatal("activity tables exist before the migration")
	}

	// History to backfill: recent and old likes, a friendship, a follow, playlists
	var a, b, sceneID int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('activity-migration-a', 'x', 'user') RETURNING id`).Scan(&a); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('activity-migration-b', 'x', 'user') RETURNING id`).Scan(&b); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, a, b) })
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path) VALUES ('am', '/activity-migration/a.mp4') RETURNING id`).Scan(&sceneID); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID) })
	var oldScene int64
	if err := db.QueryRow(`INSERT INTO scenes (title, stored_path) VALUES ('am-old', '/activity-migration/b.mp4') RETURNING id`).Scan(&oldScene); err != nil {
		t.Fatalf("insert scene: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM scenes WHERE id = $1`, oldScene) })
	for _, q := range []string{
		`INSERT INTO user_scene_likes (user_id, scene_id, created_at) VALUES ($1, $2, NOW() - INTERVAL '2 days')`,
		`INSERT INTO user_scene_likes (user_id, scene_id, created_at) VALUES ($1, $2, NOW() - INTERVAL '60 days')`,
		`INSERT INTO user_scene_ratings (user_id, scene_id, rating, created_at, updated_at) VALUES ($1, $2, 4.5, NOW(), NOW() - INTERVAL '1 day')`,
		`INSERT INTO user_scene_jizz_events (user_id, scene_id, jizzed_at) VALUES ($1, $2, date_trunc('hour', NOW()) - INTERVAL '50 hours'), ($1, $2, date_trunc('hour', NOW()) - INTERVAL '50 hours' + INTERVAL '10 minutes')`,
		`INSERT INTO playlists (user_id, name, visibility) VALUES ($1, 'shared', 'friends'), ($1, 'mine', 'private')`,
	} {
		args := []any{a}
		switch {
		case strings.Contains(q, "60 days"):
			args = append(args, oldScene)
		case strings.Contains(q, "$2"):
			args = append(args, sceneID)
		}
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("insert history %q: %v", q, err)
		}
	}
	low, high := a, b
	if low > high {
		low, high = high, low
	}
	if _, err := db.Exec(`INSERT INTO user_friendships (user_low_id, user_high_id) VALUES ($1, $2)`, low, high); err != nil {
		t.Fatalf("insert friendship: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_follows (follower_id, followed_id) VALUES ($1, $2)`, b, a); err != nil {
		t.Fatalf("insert follow: %v", err)
	}

	step(activityFeedMigration)
	if !hasTables() {
		t.Fatal("activity tables missing after the migration")
	}
	count := func(where string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM user_activities WHERE `+where, args...).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}
	if n := count(`user_id = $1 AND kind = 'scene_liked' AND subject_id = $2`, a, sceneID); n != 1 {
		t.Errorf("recent like backfilled %d times, want 1", n)
	}
	if n := count(`user_id = $1 AND kind = 'scene_liked' AND subject_id = $2`, a, oldScene); n != 0 {
		t.Errorf("like older than 30 days backfilled")
	}
	if n := count(`user_id = $1 AND kind = 'scene_rated' AND (payload->>'rating')::numeric = 4.5`, a); n != 1 {
		t.Errorf("rating backfilled %d times, want 1 with its value", n)
	}
	if n := count(`user_id = $1 AND kind = 'scene_jizzed' AND (payload->>'count')::int = 2`, a); n != 1 {
		t.Errorf("O of one hour not grouped into one activity counting 2")
	}
	if n := count(`kind = 'friendship' AND user_id IN ($1, $2)`, a, b); n != 2 {
		t.Errorf("friendship rows = %d, want 2 (one per side)", n)
	}
	if n := count(`kind = 'follow' AND user_id = $1 AND subject_id = $2`, b, a); n != 1 {
		t.Errorf("follow not backfilled")
	}
	if n := count(`user_id = $1 AND kind = 'playlist_published'`, a); n != 1 {
		t.Errorf("playlists backfilled = %d, want 1 (the private one skipped)", n)
	}

	// Checks
	if _, err := db.Exec(`INSERT INTO user_activities (user_id, kind, subject_type, subject_id) VALUES ($1, 'nope', 'scene', 1)`, a); err == nil {
		t.Error("an unknown kind was accepted")
	}
	if _, err := db.Exec(`INSERT INTO user_activities (user_id, kind, subject_type, subject_id) VALUES ($1, 'follow', 'nope', 1)`, a); err == nil {
		t.Error("an unknown subject type was accepted")
	}
	if _, err := db.Exec(`INSERT INTO user_feed_state (user_id) VALUES ($1)`, b); err != nil {
		t.Fatalf("insert feed state: %v", err)
	}
	// Cascades: the scene takes its activities, the account takes its activities and state
	if _, err := db.Exec(`DELETE FROM scenes WHERE id = $1`, sceneID); err != nil {
		t.Fatalf("delete scene: %v", err)
	}
	if n := count(`scene_id = $1`, sceneID); n != 0 {
		t.Errorf("activities of a deleted scene left: %d", n)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, b); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if n := count(`user_id = $1`, b); n != 0 {
		t.Errorf("activities of a deleted account left: %d", n)
	}
	var states int
	if err := db.QueryRow(`SELECT COUNT(*) FROM user_feed_state WHERE user_id = $1`, b).Scan(&states); err != nil || states != 0 {
		t.Errorf("feed state of a deleted account left (%d, %v)", states, err)
	}

	step(prev)
	if hasTables() {
		t.Fatal("activity tables still exist after the down migration")
	}
	step(activityFeedMigration)
	if !hasTables() {
		t.Fatal("activity tables missing after migrating up again")
	}
}
