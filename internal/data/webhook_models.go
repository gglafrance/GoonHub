package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Webhook delivery statuses (docs/WEBHOOKS.md).
const (
	WebhookDeliverySuccess = "success"
	WebhookDeliveryFailed  = "failed"

	WebhookKindDiscord = "discord"
)

// WebhookEventFilter narrows one event type of a webhook. Each event type supports some of
// the fields (core webhook event catalog); zero values do not filter.
type WebhookEventFilter struct {
	// OnlyFailures keeps the failed occurrences (failed scans, failed requests)
	OnlyFailures bool `json:"only_failures,omitempty"`
	// MinCount sends only when the count (digest total, deleted scenes...) reaches it
	MinCount int `json:"min_count,omitempty"`
	// MinSeverity keeps the events of at least this severity (info, notice, warning, critical)
	MinSeverity string `json:"min_severity,omitempty"`
	// Actions and Categories pick the audit actions (audit.action)
	Actions    []string `json:"actions,omitempty"`
	Categories []string `json:"categories,omitempty"`
	// Types pick the live events (bus.event); "scan:*" matches a prefix
	Types []string `json:"types,omitempty"`
}

// WebhookEventList is the JSONB array of the selected event types.
type WebhookEventList []string

func (l WebhookEventList) Value() (driver.Value, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(l))
}

func (l *WebhookEventList) Scan(value any) error {
	raw, err := jsonBytes(value)
	if err != nil {
		return err
	}
	out := WebhookEventList{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return err
		}
	}
	*l = out
	return nil
}

// WebhookFilters maps an event type to its filter (JSONB object).
type WebhookFilters map[string]WebhookEventFilter

func (f WebhookFilters) Value() (driver.Value, error) {
	if f == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(map[string]WebhookEventFilter(f))
}

func (f *WebhookFilters) Scan(value any) error {
	raw, err := jsonBytes(value)
	if err != nil {
		return err
	}
	out := WebhookFilters{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return err
		}
	}
	*f = out
	return nil
}

func jsonBytes(value any) ([]byte, error) {
	switch v := value.(type) {
	case nil:
		return nil, nil
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	}
	return nil, errors.New("expected JSON bytes")
}

// Webhook is a Discord channel notified of a set of events. URL is a secret: it never
// leaves the server (json:"-").
type Webhook struct {
	ID            uint             `gorm:"primaryKey" json:"id"`
	Name          string           `gorm:"size:100;not null" json:"name"`
	Kind          string           `gorm:"size:16;not null" json:"kind"`
	URL           string           `gorm:"column:url;not null" json:"-"`
	Enabled       bool             `gorm:"not null" json:"enabled"`
	Events        WebhookEventList `gorm:"type:jsonb;not null" json:"events"`
	Filters       WebhookFilters   `gorm:"type:jsonb;not null" json:"filters"`
	Mention       string           `gorm:"size:100;not null" json:"mention"`
	Username      string           `gorm:"size:80;not null" json:"username"`
	AvatarURL     string           `gorm:"column:avatar_url;size:500;not null" json:"avatar_url"`
	DigestMinutes int              `gorm:"not null" json:"digest_minutes"`
	// ImageMode: images attached to the messages, "off", "thumbnail" or "large"
	ImageMode           string     `gorm:"size:16;not null;default:off" json:"image_mode"`
	CreatedBy           *uint      `json:"created_by"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	DisabledReason      string     `gorm:"size:255;not null" json:"disabled_reason"`
	DisabledAt          *time.Time `json:"disabled_at"`
	ConsecutiveFailures int        `gorm:"not null" json:"consecutive_failures"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
}

func (Webhook) TableName() string { return "webhooks" }

// WebhookDelivery is one message sent (or not) to a webhook.
type WebhookDelivery struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	WebhookID  uint      `gorm:"not null" json:"webhook_id"`
	EventType  string    `gorm:"size:100;not null" json:"event_type"`
	Title      string    `gorm:"size:255;not null" json:"title"`
	Status     string    `gorm:"size:16;not null" json:"status"`
	HTTPStatus *int      `gorm:"column:http_status" json:"http_status"`
	Attempts   int       `gorm:"not null" json:"attempts"`
	Error      string    `gorm:"size:500;not null" json:"error"`
	DurationMS int       `gorm:"column:duration_ms;not null" json:"duration_ms"`
	Test       bool      `gorm:"not null" json:"test"`
	CreatedAt  time.Time `json:"created_at"`
}

func (WebhookDelivery) TableName() string { return "webhook_deliveries" }
