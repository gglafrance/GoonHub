package migrator

import (
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/lib/pq"
)

// discordWebhooksMigration is the version of the Discord webhooks migration (docs/WEBHOOKS.md).
const discordWebhooksMigration = 123

// Integration test of the webhooks migration: up, down, up again, the checks and the cascade
// of the delivery log. It needs a disposable database of its own:
// GOONHUB_TEST_MIGRATION_POSTGRES_DSN.
func TestMigrationDiscordWebhooks(t *testing.T) {
	dsn := os.Getenv("GOONHUB_TEST_MIGRATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("GOONHUB_TEST_MIGRATION_POSTGRES_DSN not set")
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		t.Fatalf("migration source: %v", err)
	}
	prev, err := source.Prev(discordWebhooksMigration)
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

	hasTables := func() (bool, bool) {
		var a, b bool
		if err := db.QueryRow(`SELECT to_regclass('public.webhooks') IS NOT NULL, to_regclass('public.webhook_deliveries') IS NOT NULL`).Scan(&a, &b); err != nil {
			t.Fatalf("check tables: %v", err)
		}
		return a, b
	}
	step := func(v uint) {
		if err := m.Migrate(v); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrate to %d: %v", v, err)
		}
	}

	step(prev)
	if a, b := hasTables(); a || b {
		t.Fatal("webhook tables exist before the migration")
	}
	step(discordWebhooksMigration)
	if a, b := hasTables(); !a || !b {
		t.Fatal("webhook tables missing after the migration")
	}
	step(prev)
	if a, b := hasTables(); a || b {
		t.Fatal("webhook tables kept by the down migration")
	}
	step(discordWebhooksMigration)

	var id int64
	if err := db.QueryRow(`INSERT INTO webhooks (name, url) VALUES ('w', 'https://discord.com/api/webhooks/1/x') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert webhook: %v", err)
	}
	var events, filters string
	var enabled bool
	var digest int
	if err := db.QueryRow(`SELECT events::text, filters::text, enabled, digest_minutes FROM webhooks WHERE id = $1`, id).Scan(&events, &filters, &enabled, &digest); err != nil {
		t.Fatal(err)
	}
	if events != "[]" || filters != "{}" || !enabled || digest != 10 {
		t.Fatalf("defaults: %s %s %v %d", events, filters, enabled, digest)
	}
	for name, q := range map[string]string{
		"kind":    `INSERT INTO webhooks (name, url, kind) VALUES ('w', 'u', 'slack')`,
		"events":  `INSERT INTO webhooks (name, url, events) VALUES ('w', 'u', '{}')`,
		"filters": `INSERT INTO webhooks (name, url, filters) VALUES ('w', 'u', '[]')`,
		"digest":  `INSERT INTO webhooks (name, url, digest_minutes) VALUES ('w', 'u', 0)`,
		"status":  `INSERT INTO webhook_deliveries (webhook_id, event_type, status) VALUES (` + strconv.FormatInt(id, 10) + `, 'e', 'maybe')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("invalid %s accepted", name)
		}
	}
	if _, err := db.Exec(`INSERT INTO webhook_deliveries (webhook_id, event_type, status) VALUES ($1, 'scan.started', 'success')`, id); err != nil {
		t.Fatalf("insert delivery: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM webhooks WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM webhook_deliveries WHERE webhook_id = $1`, id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("deliveries after the webhook deletion: %d, %v", n, err)
	}
}
