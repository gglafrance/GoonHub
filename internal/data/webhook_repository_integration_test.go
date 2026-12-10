package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration test of the webhooks against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a
// disposable database, see importTestDB): CRUD with the JSON columns, health counters,
// disable, delivery log pruning and the cascade.
func TestWebhookRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	repo := NewWebhookRepository(db)
	u := User{Username: "webhook-" + uuid.NewString()[:8], Password: "x", Role: "user"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, u.ID) })

	w := &Webhook{
		Name: "admins", URL: "https://discord.com/api/webhooks/1/secret", Enabled: true,
		Events:  WebhookEventList{"scan.finished", "audit.action"},
		Filters: WebhookFilters{"audit.action": {Categories: []string{"trash"}, MinSeverity: "warning"}, "scan.finished": {OnlyFailures: true}},
		Mention: "<@&123456789012>", DigestMinutes: 15, ImageMode: "thumbnail", CreatedBy: &u.ID,
	}
	if err := repo.Create(ctx, w); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM webhooks WHERE id = ?`, w.ID) })
	if w.ID == 0 || w.Kind != WebhookKindDiscord {
		t.Fatalf("created %+v", w)
	}

	got, err := repo.Get(ctx, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != w.URL || len(got.Events) != 2 || got.Filters["audit.action"].MinSeverity != "warning" ||
		got.Filters["audit.action"].Categories[0] != "trash" || !got.Filters["scan.finished"].OnlyFailures || got.DigestMinutes != 15 || got.ImageMode != "thumbnail" {
		t.Fatalf("round trip %+v", got)
	}

	got.Name, got.Events, got.Filters, got.ImageMode = "renamed", WebhookEventList{"scan.started"}, nil, "large"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got, _ = repo.Get(ctx, w.ID); got.Name != "renamed" || len(got.Events) != 1 || len(got.Filters) != 0 || got.ImageMode != "large" {
		t.Fatalf("after update %+v", got)
	}
	if err := repo.Update(ctx, &Webhook{ID: 999999999, DigestMinutes: 10}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("update unknown: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	for i, want := range []int{1, 2} {
		n, err := repo.RecordResult(ctx, w.ID, false, now.Add(time.Duration(i)*time.Second))
		if err != nil || n != want {
			t.Fatalf("failure %d: %d, %v", i, n, err)
		}
	}
	if n, err := repo.RecordResult(ctx, w.ID, true, now); err != nil || n != 0 {
		t.Fatalf("success: %d, %v", n, err)
	}
	if err := repo.Disable(ctx, w.ID, "gone", now); err != nil {
		t.Fatal(err)
	}
	if got, _ = repo.Get(ctx, w.ID); got.Enabled || got.DisabledReason != "gone" || got.DisabledAt == nil || got.LastSuccessAt == nil || got.LastFailureAt == nil {
		t.Fatalf("after disable %+v", got)
	}

	// the delivery log keeps the last 3
	for i := 0; i < 5; i++ {
		status := 204
		d := &WebhookDelivery{WebhookID: w.ID, EventType: "scan.started", Title: "t", Status: WebhookDeliverySuccess, HTTPStatus: &status, Attempts: 1, CreatedAt: now}
		if err := repo.AddDelivery(ctx, d, 3); err != nil {
			t.Fatal(err)
		}
	}
	list, err := repo.ListDeliveries(ctx, w.ID, 50)
	if err != nil || len(list) != 3 || list[0].ID < list[1].ID || list[0].HTTPStatus == nil || *list[0].HTTPStatus != 204 {
		t.Fatalf("deliveries %+v, %v", list, err)
	}
	if n, err := repo.Count(ctx); err != nil || n < 1 {
		t.Fatalf("count %d, %v", n, err)
	}

	// the creator's account deleted: the webhook stays
	if err := db.Exec(`DELETE FROM users WHERE id = ?`, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got, err = repo.Get(ctx, w.ID); err != nil || got.CreatedBy != nil {
		t.Fatalf("after creator deletion %+v, %v", got, err)
	}

	// deleting the webhook deletes its log
	if err := repo.Delete(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	var left int64
	db.Model(&WebhookDelivery{}).Where("webhook_id = ?", w.ID).Count(&left)
	if left != 0 {
		t.Fatalf("deliveries left %d", left)
	}
	if err := repo.Delete(ctx, w.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}
