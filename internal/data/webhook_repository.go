package data

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// WebhookRepository stores the webhooks and their delivery log (docs/WEBHOOKS.md).
type WebhookRepository interface {
	List(ctx context.Context) ([]Webhook, error)
	// Get returns one webhook (gorm.ErrRecordNotFound when unknown).
	Get(ctx context.Context, id uint) (*Webhook, error)
	Count(ctx context.Context) (int64, error)
	Create(ctx context.Context, w *Webhook) error
	// Update saves the editable fields (name, URL, enabled, events, filters, mention,
	// username, avatar, digest window) and the disabled state.
	Update(ctx context.Context, w *Webhook) error
	Delete(ctx context.Context, id uint) error
	// RecordResult updates the health of a webhook after a delivery: the last success or
	// failure time and the consecutive failures (reset by a success). Returns the count.
	RecordResult(ctx context.Context, id uint, success bool, at time.Time) (int, error)
	// Disable turns a webhook off with the reason shown to the admins.
	Disable(ctx context.Context, id uint, reason string, at time.Time) error
	// AddDelivery logs a delivery and keeps only the last keep deliveries of the webhook.
	AddDelivery(ctx context.Context, d *WebhookDelivery, keep int) error
	// ListDeliveries returns the last deliveries of a webhook, newest first.
	ListDeliveries(ctx context.Context, webhookID uint, limit int) ([]WebhookDelivery, error)
}

type WebhookRepositoryImpl struct {
	DB *gorm.DB
}

func NewWebhookRepository(db *gorm.DB) *WebhookRepositoryImpl {
	return &WebhookRepositoryImpl{DB: db}
}

func (r *WebhookRepositoryImpl) List(ctx context.Context) ([]Webhook, error) {
	var rows []Webhook
	if err := r.DB.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to list webhooks: %w", err)
	}
	return rows, nil
}

func (r *WebhookRepositoryImpl) Get(ctx context.Context, id uint) (*Webhook, error) {
	var w Webhook
	if err := r.DB.WithContext(ctx).Where("id = ?", id).Take(&w).Error; err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *WebhookRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.DB.WithContext(ctx).Model(&Webhook{}).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("failed to count webhooks: %w", err)
	}
	return n, nil
}

func (r *WebhookRepositoryImpl) Create(ctx context.Context, w *Webhook) error {
	if w.Kind == "" {
		w.Kind = WebhookKindDiscord
	}
	if err := r.DB.WithContext(ctx).Create(w).Error; err != nil {
		return fmt.Errorf("failed to create the webhook: %w", err)
	}
	return nil
}

func (r *WebhookRepositoryImpl) Update(ctx context.Context, w *Webhook) error {
	w.UpdatedAt = time.Now()
	res := r.DB.WithContext(ctx).Model(&Webhook{}).Where("id = ?", w.ID).Updates(map[string]any{
		"name":                 w.Name,
		"url":                  w.URL,
		"enabled":              w.Enabled,
		"events":               w.Events,
		"filters":              w.Filters,
		"mention":              w.Mention,
		"username":             w.Username,
		"avatar_url":           w.AvatarURL,
		"digest_minutes":       w.DigestMinutes,
		"image_mode":           w.ImageMode,
		"disabled_reason":      w.DisabledReason,
		"disabled_at":          w.DisabledAt,
		"consecutive_failures": w.ConsecutiveFailures,
		"updated_at":           w.UpdatedAt,
	})
	if res.Error != nil {
		return fmt.Errorf("failed to update the webhook: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *WebhookRepositoryImpl) Delete(ctx context.Context, id uint) error {
	res := r.DB.WithContext(ctx).Where("id = ?", id).Delete(&Webhook{})
	if res.Error != nil {
		return fmt.Errorf("failed to delete the webhook: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *WebhookRepositoryImpl) RecordResult(ctx context.Context, id uint, success bool, at time.Time) (int, error) {
	var failures int
	var err error
	if success {
		err = r.DB.WithContext(ctx).Raw(
			`UPDATE webhooks SET last_success_at = ?, consecutive_failures = 0 WHERE id = ? RETURNING consecutive_failures`,
			at, id).Scan(&failures).Error
	} else {
		err = r.DB.WithContext(ctx).Raw(
			`UPDATE webhooks SET last_failure_at = ?, consecutive_failures = consecutive_failures + 1 WHERE id = ? RETURNING consecutive_failures`,
			at, id).Scan(&failures).Error
	}
	if err != nil {
		return 0, fmt.Errorf("failed to record the webhook result: %w", err)
	}
	return failures, nil
}

func (r *WebhookRepositoryImpl) Disable(ctx context.Context, id uint, reason string, at time.Time) error {
	if err := r.DB.WithContext(ctx).Model(&Webhook{}).Where("id = ?", id).Updates(map[string]any{
		"enabled":         false,
		"disabled_reason": reason,
		"disabled_at":     at,
	}).Error; err != nil {
		return fmt.Errorf("failed to disable the webhook: %w", err)
	}
	return nil
}

func (r *WebhookRepositoryImpl) AddDelivery(ctx context.Context, d *WebhookDelivery, keep int) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(d).Error; err != nil {
			return fmt.Errorf("failed to log the delivery: %w", err)
		}
		if keep <= 0 {
			return nil
		}
		if err := tx.Exec(`DELETE FROM webhook_deliveries WHERE webhook_id = ? AND id < (
			SELECT MIN(id) FROM (SELECT id FROM webhook_deliveries WHERE webhook_id = ? ORDER BY id DESC LIMIT ?) last
		)`, d.WebhookID, d.WebhookID, keep).Error; err != nil {
			return fmt.Errorf("failed to prune the delivery log: %w", err)
		}
		return nil
	})
}

func (r *WebhookRepositoryImpl) ListDeliveries(ctx context.Context, webhookID uint, limit int) ([]WebhookDelivery, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []WebhookDelivery
	if err := r.DB.WithContext(ctx).Where("webhook_id = ?", webhookID).Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to list the deliveries: %w", err)
	}
	return rows, nil
}
