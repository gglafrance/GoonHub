package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Audit log values (docs/AUDIT_LOG.md).
const (
	AuditActorUser      = "user"
	AuditActorSystem    = "system"
	AuditActorAnonymous = "anonymous"

	AuditStatusSuccess = "success"
	AuditStatusFailure = "failure"

	AuditSeverityInfo     = "info"
	AuditSeverityNotice   = "notice"
	AuditSeverityWarning  = "warning"
	AuditSeverityCritical = "critical"
)

// AuditDetails is the small JSON object of an audit entry (never secrets).
type AuditDetails map[string]any

// Value implements driver.Valuer (JSONB, always an object).
func (d AuditDetails) Value() (driver.Value, error) {
	if d == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(map[string]any(d))
}

// Scan implements sql.Scanner.
func (d *AuditDetails) Scan(value any) error {
	var raw []byte
	switch v := value.(type) {
	case nil:
		*d = AuditDetails{}
		return nil
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("failed to scan AuditDetails: expected []byte")
	}
	out := AuditDetails{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*d = out
	return nil
}

// AuditEntry is one row of audit_log.
type AuditEntry struct {
	ID            uint64       `gorm:"primaryKey" json:"id"`
	CreatedAt     time.Time    `gorm:"not null" json:"created_at"`
	ActorUserID   *uint        `json:"actor_user_id"`
	ActorUsername string       `gorm:"size:100;not null" json:"actor_username"`
	ActorKind     string       `gorm:"size:16;not null" json:"actor_kind"`
	Action        string       `gorm:"size:100;not null" json:"action"`
	Category      string       `gorm:"size:50;not null" json:"category"`
	Severity      string       `gorm:"size:16;not null" json:"severity"`
	Status        string       `gorm:"size:16;not null" json:"status"`
	ResourceType  string       `gorm:"size:50;not null" json:"resource_type"`
	ResourceID    string       `gorm:"size:100;not null" json:"resource_id"`
	ResourceLabel string       `gorm:"size:255;not null" json:"resource_label"`
	Summary       string       `gorm:"size:500;not null" json:"summary"`
	Details       AuditDetails `gorm:"type:jsonb;not null" json:"details"`
	HTTPMethod    string       `gorm:"column:http_method;size:10;not null" json:"http_method"`
	HTTPRoute     string       `gorm:"column:http_route;size:255;not null" json:"http_route"`
	HTTPStatus    *int         `gorm:"column:http_status" json:"http_status"`
	IP            string       `gorm:"column:ip;size:64;not null" json:"ip"`
	UserAgent     string       `gorm:"size:512;not null" json:"user_agent"`
	RequestID     string       `gorm:"size:64;not null" json:"request_id"`
}

func (AuditEntry) TableName() string { return "audit_log" }

// AuditFilter selects audit entries. Zero values do not filter.
type AuditFilter struct {
	ActorUserID  *uint
	ActorKind    string
	Action       string
	Category     string
	ResourceType string
	ResourceID   string
	Severity     string
	FailuresOnly bool
	Since        *time.Time
	Until        *time.Time
	// Query is matched (case-insensitive substring) on the summary, the resource label, the
	// actor username, the action and the IP
	Query string
}

// AuditActorOption is a user who appears in the audit log (the user filter).
type AuditActorOption struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
}

// AuditResourceRef is the current state of a resource an entry points to: its name and the
// app page showing it ("" when there is none).
type AuditResourceRef struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}
