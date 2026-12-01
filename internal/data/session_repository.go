package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// UserSession is a signed-in device: one row per issued session token (docs/SESSIONS.md).
type UserSession struct {
	ID       uint      `gorm:"primaryKey"`
	PublicID uuid.UUID `gorm:"column:public_id;type:uuid;not null"`
	UserID   uint      `gorm:"column:user_id;not null"`
	// TokenHash is only set for the tokens issued before the sessions existed (adopted)
	TokenHash     *string    `gorm:"column:token_hash"`
	Legacy        bool       `gorm:"column:legacy;not null;default:false"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	LastSeenAt    time.Time  `gorm:"column:last_seen_at"`
	ExpiresAt     time.Time  `gorm:"column:expires_at"`
	IPAddress     string     `gorm:"column:ip_address"`
	UserAgent     string     `gorm:"column:user_agent"`
	Country       string     `gorm:"column:country"`
	RevokedAt     *time.Time `gorm:"column:revoked_at"`
	RevokedReason string     `gorm:"column:revoked_reason"`
	RevokedBy     *uint      `gorm:"column:revoked_by"`
}

func (UserSession) TableName() string { return "user_sessions" }

// UserSessionWithUser is a session with its owner's username (admin list).
type UserSessionWithUser struct {
	UserSession
	Username string `gorm:"column:username"`
}

// SessionTouch is the last activity of a session to save.
type SessionTouch struct {
	ID        uint
	At        time.Time
	IP        string
	UserAgent string
}

// RevokedSession is a session that a revocation has just revoked.
type RevokedSession struct {
	ID       uint      `gorm:"column:id"`
	PublicID uuid.UUID `gorm:"column:public_id"`
	UserID   uint      `gorm:"column:user_id"`
}

// SessionSelector chooses the active sessions a revocation applies to. At least one of IDs,
// UserID or All must be set.
type SessionSelector struct {
	// IDs: these sessions
	IDs []uint
	// UserID: the sessions of this user
	UserID uint
	// All: every session
	All bool
	// ExceptID keeps this session (0 = none)
	ExceptID uint
	// ExceptRoles keeps the sessions of the users holding one of these roles
	ExceptRoles []string
}

// SessionListFilter selects the active sessions to list.
type SessionListFilter struct {
	// UserID: the sessions of one user (0 = every user)
	UserID uint
	// Limit caps the number of rows (0 = no limit)
	Limit int
	// Now: sessions expiring before it are not active
	Now time.Time
}

// SessionRepository stores the sessions (user_sessions).
type SessionRepository interface {
	// Create inserts a session (ID filled).
	Create(ctx context.Context, s *UserSession) error
	// AdoptLegacy inserts the session of a token issued before the sessions (TokenHash set),
	// unless a row already has its hash, and returns the stored row.
	AdoptLegacy(ctx context.Context, s *UserSession) (*UserSession, error)
	// GetByPublicID returns a session (gorm.ErrRecordNotFound when there is none).
	GetByPublicID(ctx context.Context, publicID uuid.UUID) (*UserSession, error)
	// GetByTokenHash returns the adopted session of a legacy token (gorm.ErrRecordNotFound).
	GetByTokenHash(ctx context.Context, tokenHash string) (*UserSession, error)
	// ListActive lists the sessions not revoked nor expired, most recently seen first, and
	// counts them (without the limit).
	ListActive(ctx context.Context, filter SessionListFilter) ([]UserSessionWithUser, int64, error)
	// ListUserAgents returns the user agents of the stored sessions of a user (any state).
	ListUserAgents(ctx context.Context, userID uint) ([]string, error)
	// Touch saves the last activity of sessions (one statement); last_seen_at never moves
	// back, an empty IP or user agent keeps the stored one.
	Touch(ctx context.Context, touches []SessionTouch) error
	// Revoke revokes the active sessions chosen by the selector and returns them.
	Revoke(ctx context.Context, sel SessionSelector, reason string, by *uint, at time.Time) ([]RevokedSession, error)
	// DeleteStale deletes the sessions expired before cutoff and those revoked before cutoff
	// (except revoked legacy sessions, kept until their token expires: deleting them would let
	// the token be adopted again).
	DeleteStale(ctx context.Context, cutoff time.Time) (int64, error)
}

type SessionRepositoryImpl struct {
	DB *gorm.DB
}

func NewSessionRepository(db *gorm.DB) *SessionRepositoryImpl {
	return &SessionRepositoryImpl{DB: db}
}

func (r *SessionRepositoryImpl) Create(ctx context.Context, s *UserSession) error {
	if err := r.DB.WithContext(ctx).Create(s).Error; err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	return nil
}

func (r *SessionRepositoryImpl) AdoptLegacy(ctx context.Context, s *UserSession) (*UserSession, error) {
	if s.TokenHash == nil || *s.TokenHash == "" {
		return nil, errors.New("legacy session without a token hash")
	}
	if err := r.DB.WithContext(ctx).Exec(`INSERT INTO user_sessions
		(public_id, user_id, token_hash, legacy, created_at, last_seen_at, expires_at, ip_address, user_agent, country)
		VALUES (?, ?, ?, true, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (token_hash) DO NOTHING`,
		s.PublicID, s.UserID, *s.TokenHash, s.CreatedAt, s.LastSeenAt, s.ExpiresAt, s.IPAddress, s.UserAgent, s.Country).Error; err != nil {
		return nil, fmt.Errorf("failed to adopt legacy session: %w", err)
	}
	return r.GetByTokenHash(ctx, *s.TokenHash)
}

func (r *SessionRepositoryImpl) GetByPublicID(ctx context.Context, publicID uuid.UUID) (*UserSession, error) {
	var s UserSession
	if err := r.DB.WithContext(ctx).Where("public_id = ?", publicID).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SessionRepositoryImpl) GetByTokenHash(ctx context.Context, tokenHash string) (*UserSession, error) {
	var s UserSession
	if err := r.DB.WithContext(ctx).Where("token_hash = ?", tokenHash).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SessionRepositoryImpl) ListActive(ctx context.Context, filter SessionListFilter) ([]UserSessionWithUser, int64, error) {
	where := "s.revoked_at IS NULL AND s.expires_at > ?"
	args := []any{filter.Now}
	if filter.UserID != 0 {
		where += " AND s.user_id = ?"
		args = append(args, filter.UserID)
	}
	var total int64
	if err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM user_sessions s WHERE `+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count sessions: %w", err)
	}
	query := `SELECT s.*, u.username FROM user_sessions s JOIN users u ON u.id = s.user_id
		WHERE ` + where + ` ORDER BY s.last_seen_at DESC, s.id DESC`
	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", filter.Limit)
	}
	var rows []UserSessionWithUser
	if err := r.DB.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list sessions: %w", err)
	}
	return rows, total, nil
}

func (r *SessionRepositoryImpl) ListUserAgents(ctx context.Context, userID uint) ([]string, error) {
	var agents []string
	if err := r.DB.WithContext(ctx).Raw(`SELECT DISTINCT user_agent FROM user_sessions WHERE user_id = ?`, userID).
		Scan(&agents).Error; err != nil {
		return nil, fmt.Errorf("failed to list session user agents: %w", err)
	}
	return agents, nil
}

func (r *SessionRepositoryImpl) Touch(ctx context.Context, touches []SessionTouch) error {
	if len(touches) == 0 {
		return nil
	}
	ids := make(pq.Int64Array, 0, len(touches))
	ats := make(pq.StringArray, 0, len(touches))
	ips := make(pq.StringArray, 0, len(touches))
	uas := make(pq.StringArray, 0, len(touches))
	for _, t := range touches {
		ids = append(ids, int64(t.ID))
		ats = append(ats, t.At.UTC().Format(time.RFC3339Nano))
		ips = append(ips, t.IP)
		uas = append(uas, t.UserAgent)
	}
	if err := r.DB.WithContext(ctx).Exec(`UPDATE user_sessions s SET
			last_seen_at = GREATEST(s.last_seen_at, v.at),
			ip_address = CASE WHEN v.ip <> '' THEN v.ip ELSE s.ip_address END,
			user_agent = CASE WHEN v.ua <> '' THEN v.ua ELSE s.user_agent END
		FROM unnest(?::bigint[], ?::timestamptz[], ?::text[], ?::text[]) AS v(id, at, ip, ua)
		WHERE s.id = v.id`, ids, ats, ips, uas).Error; err != nil {
		return fmt.Errorf("failed to save session activity: %w", err)
	}
	return nil
}

func (r *SessionRepositoryImpl) Revoke(ctx context.Context, sel SessionSelector, reason string, by *uint, at time.Time) ([]RevokedSession, error) {
	if len(sel.IDs) == 0 && sel.UserID == 0 && !sel.All {
		return nil, errors.New("session revocation without a selection")
	}
	where := "s.revoked_at IS NULL AND s.expires_at > ?"
	args := []any{at}
	if len(sel.IDs) > 0 {
		ids := make(pq.Int64Array, len(sel.IDs))
		for i, id := range sel.IDs {
			ids[i] = int64(id)
		}
		where += " AND s.id = ANY(?)"
		args = append(args, ids)
	}
	if sel.UserID != 0 {
		where += " AND s.user_id = ?"
		args = append(args, sel.UserID)
	}
	if sel.ExceptID != 0 {
		where += " AND s.id <> ?"
		args = append(args, sel.ExceptID)
	}
	if len(sel.ExceptRoles) > 0 {
		where += " AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.role = ANY(?))"
		args = append(args, pq.StringArray(sel.ExceptRoles))
	}
	var rows []RevokedSession
	if err := r.DB.WithContext(ctx).Raw(`UPDATE user_sessions s SET revoked_at = ?, revoked_reason = ?, revoked_by = ?
		WHERE `+where+` RETURNING s.id, s.public_id, s.user_id`,
		append([]any{at, reason, by}, args...)...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to revoke sessions: %w", err)
	}
	return rows, nil
}

func (r *SessionRepositoryImpl) DeleteStale(ctx context.Context, cutoff time.Time) (int64, error) {
	res := r.DB.WithContext(ctx).Exec(`DELETE FROM user_sessions
		WHERE expires_at < ? OR (revoked_at < ? AND token_hash IS NULL)`, cutoff, cutoff)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to delete stale sessions: %w", res.Error)
	}
	return res.RowsAffected, nil
}
