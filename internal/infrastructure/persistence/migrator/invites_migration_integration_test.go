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

// invitesMigration is the version of the invites migration (docs/INVITES.md).
const invitesMigration = 118

// Integration test of the invites migration: up, down, up again, the checks (uses within
// max_uses, preset username only on a single-use invite), the role rename and deletion, and
// the cascades (inviter deleted: invites gone; invite deleted: redemption kept). It needs a
// disposable database of its own: GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationInvites(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(invitesMigration)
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
		if err := db.QueryRow(`SELECT to_regclass('public.invites') IS NOT NULL AND to_regclass('public.invite_redemptions') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatalf("check tables: %v", err)
		}
		return ok
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}
	exec := func(q string, args ...any) error {
		_, err := db.Exec(q, args...)
		return err
	}

	step(prev)
	if hasTables() {
		t.Fatal("invite tables exist before the migration")
	}
	step(invitesMigration)
	if !hasTables() {
		t.Fatal("invite tables missing after the migration")
	}
	step(prev)
	if hasTables() {
		t.Fatal("invite tables kept by the down migration")
	}
	step(invitesMigration)

	var inviter, invitee int64
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('invite-migration-owner', 'x', 'user') RETURNING id`).Scan(&inviter); err != nil {
		t.Fatalf("insert inviter: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO users (username, password, role) VALUES ('invite-migration-new', 'x', 'user') RETURNING id`).Scan(&invitee); err != nil {
		t.Fatalf("insert invitee: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, inviter, invitee)
		_, _ = db.Exec(`DELETE FROM roles WHERE name IN ('invite-mig-role', 'invite-mig-renamed')`)
	})
	if err := exec(`INSERT INTO roles (name, description) VALUES ('invite-mig-role', '')`); err != nil {
		t.Fatalf("insert role: %v", err)
	}

	var id int64
	if err := db.QueryRow(`INSERT INTO invites (code_hash, code_prefix, created_by, role, max_uses) VALUES ('mig-h1', 'abc', $1, 'invite-mig-role', 2) RETURNING id`, inviter).Scan(&id); err != nil {
		t.Fatalf("insert invite: %v", err)
	}
	var autoFriend bool
	var perms string
	if err := db.QueryRow(`SELECT auto_friend, permissions::text FROM invites WHERE id = $1`, id).Scan(&autoFriend, &perms); err != nil || !autoFriend || perms != "[]" {
		t.Fatalf("defaults: auto_friend %v, permissions %s, %v", autoFriend, perms, err)
	}
	if err := exec(`INSERT INTO invites (code_hash, code_prefix, created_by, role) VALUES ('mig-h1', 'abc', $1, 'user')`, inviter); err == nil {
		t.Fatal("a second invite with the same code hash was accepted")
	}
	if err := exec(`UPDATE invites SET uses = 3 WHERE id = $1`, id); err == nil {
		t.Fatal("uses above max_uses accepted")
	}
	if err := exec(`UPDATE invites SET max_uses = 0 WHERE id = $1`, id); err == nil {
		t.Fatal("max_uses 0 accepted")
	}
	if err := exec(`INSERT INTO invites (code_hash, code_prefix, created_by, role, username) VALUES ('mig-h2', 'abc', $1, 'user', 'preset')`, inviter); err == nil {
		t.Fatal("a preset username on an unlimited invite was accepted")
	}
	if err := exec(`INSERT INTO invites (code_hash, code_prefix, created_by, role, permissions) VALUES ('mig-h3', 'abc', $1, 'user', '{}')`, inviter); err == nil {
		t.Fatal("permissions that are not an array were accepted")
	}

	// the role follows a rename, and a deleted role leaves the invite without one
	if err := exec(`UPDATE roles SET name = 'invite-mig-renamed' WHERE name = 'invite-mig-role'`); err != nil {
		t.Fatalf("rename role: %v", err)
	}
	var role sql.NullString
	if err := db.QueryRow(`SELECT role FROM invites WHERE id = $1`, id).Scan(&role); err != nil || role.String != "invite-mig-renamed" {
		t.Fatalf("role after rename = %v, %v", role, err)
	}
	if err := exec(`DELETE FROM roles WHERE name = 'invite-mig-renamed'`); err != nil {
		t.Fatalf("delete role: %v", err)
	}
	if err := db.QueryRow(`SELECT role FROM invites WHERE id = $1`, id).Scan(&role); err != nil || role.Valid {
		t.Fatalf("role after delete = %v, %v", role, err)
	}

	// deleting the invite keeps the redemption and who invited
	if err := exec(`INSERT INTO invite_redemptions (user_id, invite_id, inviter_id) VALUES ($1, $2, $3)`, invitee, id, inviter); err != nil {
		t.Fatalf("insert redemption: %v", err)
	}
	if err := exec(`DELETE FROM invites WHERE id = $1`, id); err != nil {
		t.Fatalf("delete invite: %v", err)
	}
	var inviteID sql.NullInt64
	var inviterID sql.NullInt64
	if err := db.QueryRow(`SELECT invite_id, inviter_id FROM invite_redemptions WHERE user_id = $1`, invitee).Scan(&inviteID, &inviterID); err != nil || inviteID.Valid || inviterID.Int64 != inviter {
		t.Fatalf("redemption after invite delete: %v %v, %v", inviteID, inviterID, err)
	}

	// deleting the inviter removes their invites and keeps the redemption without inviter
	if err := exec(`INSERT INTO invites (code_hash, code_prefix, created_by, role) VALUES ('mig-h4', 'abc', $1, 'user')`, inviter); err != nil {
		t.Fatalf("insert invite: %v", err)
	}
	if err := exec(`DELETE FROM users WHERE id = $1`, inviter); err != nil {
		t.Fatalf("delete inviter: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM invites WHERE created_by = $1`, inviter).Scan(&n); err != nil || n != 0 {
		t.Fatalf("invites after the inviter deletion = %d, %v", n, err)
	}
	if err := db.QueryRow(`SELECT inviter_id FROM invite_redemptions WHERE user_id = $1`, invitee).Scan(&inviterID); err != nil || inviterID.Valid {
		t.Fatalf("inviter after deletion = %v, %v", inviterID, err)
	}
	// deleting the account removes its redemption
	if err := exec(`DELETE FROM users WHERE id = $1`, invitee); err != nil {
		t.Fatalf("delete invitee: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM invite_redemptions WHERE user_id = $1`, invitee).Scan(&n); err != nil || n != 0 {
		t.Fatalf("redemptions after the account deletion = %d, %v", n, err)
	}
}
