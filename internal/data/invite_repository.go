package data

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InvitePermission is a permission override given to the accounts created through an invite
// (by permission name: stable across databases; unknown names are skipped at redemption).
type InvitePermission struct {
	Permission string `json:"permission"`
	Effect     string `json:"effect"`
}

// InvitePermissions is the JSONB list of overrides of an invite.
type InvitePermissions []InvitePermission

// Value implements the driver.Valuer interface for JSONB storage (never null).
func (p InvitePermissions) Value() (driver.Value, error) {
	if p == nil {
		p = InvitePermissions{}
	}
	return json.Marshal([]InvitePermission(p))
}

// Scan implements the sql.Scanner interface for JSONB retrieval.
func (p *InvitePermissions) Scan(value any) error {
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	case nil:
		*p = InvitePermissions{}
		return nil
	default:
		return errors.New("failed to scan InvitePermissions: expected []byte")
	}
	var out []InvitePermission
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out == nil {
		out = []InvitePermission{}
	}
	*p = out
	return nil
}

// Invite is an invitation link to create accounts (docs/INVITES.md). Only the SHA-256 of its
// code is stored. Invites are immutable once created, except their revocation and use count.
type Invite struct {
	ID         uint `gorm:"primaryKey"`
	CodeHash   string
	CodePrefix string
	CreatedBy  uint
	// Role given to the accounts; nil once the role was deleted (the invite no longer works)
	Role        *string
	Permissions InvitePermissions `gorm:"type:jsonb;not null"`
	// MaxUses nil = unlimited
	MaxUses *int
	Uses    int
	// ExpiresAt nil = never
	ExpiresAt *time.Time
	Note      *string
	// Username preset for the (single) account created through the invite
	Username   *string
	AutoFriend bool
	RevokedAt  *time.Time
	RevokedBy  *uint
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (Invite) TableName() string { return "invites" }

// InviteRedemption records the account created through an invite and who invited it.
type InviteRedemption struct {
	UserID    uint `gorm:"primaryKey;autoIncrement:false"`
	InviteID  *uint
	InviterID *uint
	CreatedAt time.Time
}

func (InviteRedemption) TableName() string { return "invite_redemptions" }

// InviteRow is an invite with the usernames of its creator and of who revoked it.
type InviteRow struct {
	Invite
	CreatorUsername   string `gorm:"column:creator_username"`
	RevokedByUsername string `gorm:"column:revoked_by_username"`
}

// InviteAccount is an account created through an invite.
type InviteAccount struct {
	InviteID  uint      `gorm:"column:invite_id"`
	UserID    uint      `gorm:"column:user_id"`
	Username  string    `gorm:"column:username"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// InvitedBy tells who invited an account and through which invite (nil when deleted).
type InvitedBy struct {
	UserID          uint      `gorm:"column:user_id"`
	InviteID        *uint     `gorm:"column:invite_id"`
	InviterID       *uint     `gorm:"column:inviter_id"`
	InviterUsername string    `gorm:"column:inviter_username"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

// InviteListFilter selects the invites of a list: CreatedBy nil = every user's.
type InviteListFilter struct {
	CreatedBy *uint
	Page      int
	Limit     int
}

// RedeemInviteInput creates an account through an invite: the role and permission overrides
// are those of the invite row, read under lock.
type RedeemInviteInput struct {
	InviteID     uint
	Username     string
	PasswordHash string
	Now          time.Time
}

// Errors of InviteRepository.Redeem (checked on the locked invite row).
var (
	ErrInviteNotFound = errors.New("invite not found")
	ErrInviteRevoked  = errors.New("invite revoked")
	ErrInviteExpired  = errors.New("invite expired")
	ErrInviteUsedUp   = errors.New("invite used up")
	ErrInviteNoRole   = errors.New("the role of the invite no longer exists")
	ErrUsernameTaken  = errors.New("username already taken")
)

// InviteRepository stores the invites and their redemptions (docs/INVITES.md).
type InviteRepository interface {
	Create(ctx context.Context, invite *Invite) error
	// GetByID returns an invite (gorm.ErrRecordNotFound when unknown).
	GetByID(ctx context.Context, id uint) (*Invite, error)
	// GetByCodeHash returns the invite of a code hash (gorm.ErrRecordNotFound when unknown).
	GetByCodeHash(ctx context.Context, hash string) (*Invite, error)
	// List lists invites, most recent first, with their creator's username.
	List(ctx context.Context, filter InviteListFilter) ([]InviteRow, int64, error)
	// ListAccounts returns the accounts created through the given invites, oldest first.
	ListAccounts(ctx context.Context, inviteIDs []uint) ([]InviteAccount, error)
	// CountActiveByCreator counts the invites of a user still usable at now (not revoked,
	// not expired, not used up).
	CountActiveByCreator(ctx context.Context, userID uint, now time.Time) (int64, error)
	// Revoke revokes an invite; revoked is false when it already was (or is unknown).
	Revoke(ctx context.Context, id, by uint, at time.Time) (revoked bool, err error)
	// Delete deletes an invite (the accounts keep who invited them); false when unknown.
	Delete(ctx context.Context, id uint) (bool, error)
	// Redeem creates the account in one transaction: it locks the invite row, refuses it when
	// revoked, expired, used up or without a role (ErrInvite*), refuses a taken username
	// (ErrUsernameTaken), creates the user with the invite's role and permission overrides,
	// counts the use and records the redemption. Concurrent redemptions of the last use are
	// serialized by the lock: only one succeeds.
	Redeem(ctx context.Context, in RedeemInviteInput) (*User, *Invite, error)
	// InvitedBy returns who invited each of the given accounts (accounts without an invite are
	// absent).
	InvitedBy(ctx context.Context, userIDs []uint) ([]InvitedBy, error)
	// UsernameTaken reports whether an account has this username.
	UsernameTaken(ctx context.Context, username string) (bool, error)
	// UserCard returns the username and display name of a user (gorm.ErrRecordNotFound when
	// unknown).
	UserCard(ctx context.Context, userID uint) (*SocialUser, error)
}

type InviteRepositoryImpl struct {
	DB *gorm.DB
}

func NewInviteRepository(db *gorm.DB) *InviteRepositoryImpl {
	return &InviteRepositoryImpl{DB: db}
}

func (r *InviteRepositoryImpl) Create(ctx context.Context, invite *Invite) error {
	if invite.Permissions == nil {
		invite.Permissions = InvitePermissions{}
	}
	if err := r.DB.WithContext(ctx).Create(invite).Error; err != nil {
		return fmt.Errorf("failed to create invite: %w", err)
	}
	return nil
}

func (r *InviteRepositoryImpl) GetByID(ctx context.Context, id uint) (*Invite, error) {
	var inv Invite
	if err := r.DB.WithContext(ctx).Take(&inv, id).Error; err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *InviteRepositoryImpl) GetByCodeHash(ctx context.Context, hash string) (*Invite, error) {
	var inv Invite
	if err := r.DB.WithContext(ctx).Where("code_hash = ?", hash).Take(&inv).Error; err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *InviteRepositoryImpl) List(ctx context.Context, filter InviteListFilter) ([]InviteRow, int64, error) {
	base := r.DB.WithContext(ctx).Table("invites i")
	if filter.CreatedBy != nil {
		base = base.Where("i.created_by = ?", *filter.CreatedBy)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count invites: %w", err)
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	var rows []InviteRow
	q := r.DB.WithContext(ctx).Table("invites i").
		Select("i.*, COALESCE(c.username, '') AS creator_username, COALESCE(rb.username, '') AS revoked_by_username").
		Joins("LEFT JOIN users c ON c.id = i.created_by").
		Joins("LEFT JOIN users rb ON rb.id = i.revoked_by")
	if filter.CreatedBy != nil {
		q = q.Where("i.created_by = ?", *filter.CreatedBy)
	}
	if err := q.Order("i.created_at DESC, i.id DESC").Limit(limit).Offset((page - 1) * limit).Scan(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list invites: %w", err)
	}
	return rows, total, nil
}

func (r *InviteRepositoryImpl) ListAccounts(ctx context.Context, inviteIDs []uint) ([]InviteAccount, error) {
	if len(inviteIDs) == 0 {
		return nil, nil
	}
	var out []InviteAccount
	err := r.DB.WithContext(ctx).Raw(`SELECT ir.invite_id, ir.user_id, u.username, ir.created_at
		FROM invite_redemptions ir JOIN users u ON u.id = ir.user_id
		WHERE ir.invite_id IN ? ORDER BY ir.created_at, ir.user_id`, inviteIDs).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the accounts of invites: %w", err)
	}
	return out, nil
}

func (r *InviteRepositoryImpl) CountActiveByCreator(ctx context.Context, userID uint, now time.Time) (int64, error) {
	var n int64
	err := r.DB.WithContext(ctx).Model(&Invite{}).
		Where("created_by = ? AND revoked_at IS NULL", userID).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Where("max_uses IS NULL OR uses < max_uses").
		Where("role IS NOT NULL").
		Count(&n).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count active invites: %w", err)
	}
	return n, nil
}

func (r *InviteRepositoryImpl) Revoke(ctx context.Context, id, by uint, at time.Time) (bool, error) {
	res := r.DB.WithContext(ctx).Model(&Invite{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Updates(map[string]any{"revoked_at": at, "revoked_by": by, "updated_at": at})
	if res.Error != nil {
		return false, fmt.Errorf("failed to revoke invite: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *InviteRepositoryImpl) Delete(ctx context.Context, id uint) (bool, error) {
	res := r.DB.WithContext(ctx).Delete(&Invite{}, id)
	if res.Error != nil {
		return false, fmt.Errorf("failed to delete invite: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *InviteRepositoryImpl) Redeem(ctx context.Context, in RedeemInviteInput) (*User, *Invite, error) {
	var user *User
	var invite *Invite
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inv Invite
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&inv, in.InviteID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInviteNotFound
			}
			return fmt.Errorf("failed to lock invite: %w", err)
		}
		switch {
		case inv.RevokedAt != nil:
			return ErrInviteRevoked
		case inv.MaxUses != nil && inv.Uses >= *inv.MaxUses:
			return ErrInviteUsedUp
		case inv.ExpiresAt != nil && !inv.ExpiresAt.After(in.Now):
			return ErrInviteExpired
		case inv.Role == nil:
			return ErrInviteNoRole
		}

		var taken int64
		if err := tx.Model(&User{}).Where("username = ?", in.Username).Count(&taken).Error; err != nil {
			return fmt.Errorf("failed to check the username: %w", err)
		}
		if taken > 0 {
			return ErrUsernameTaken
		}
		u := &User{Username: in.Username, Password: in.PasswordHash, Role: *inv.Role}
		if err := tx.Create(u).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrUsernameTaken
			}
			return fmt.Errorf("failed to create user: %w", err)
		}

		if len(inv.Permissions) > 0 {
			names := make([]string, 0, len(inv.Permissions))
			for _, p := range inv.Permissions {
				names = append(names, p.Permission)
			}
			var perms []Permission
			if err := tx.Where("name IN ?", names).Find(&perms).Error; err != nil {
				return fmt.Errorf("failed to read permissions: %w", err)
			}
			ids := make(map[string]uint, len(perms))
			for _, p := range perms {
				ids[p.Name] = p.ID
			}
			rows := make([]UserPermissionOverride, 0, len(inv.Permissions))
			seen := make(map[uint]bool, len(inv.Permissions))
			for _, p := range inv.Permissions {
				id, ok := ids[p.Permission]
				if !ok || seen[id] {
					continue
				}
				seen[id] = true
				rows = append(rows, UserPermissionOverride{UserID: u.ID, PermissionID: id, Effect: p.Effect})
			}
			if len(rows) > 0 {
				if err := tx.Create(&rows).Error; err != nil {
					return fmt.Errorf("failed to save permission overrides: %w", err)
				}
			}
		}

		if err := tx.Model(&Invite{}).Where("id = ?", inv.ID).
			Updates(map[string]any{"uses": gorm.Expr("uses + 1"), "updated_at": in.Now}).Error; err != nil {
			return fmt.Errorf("failed to count the invite use: %w", err)
		}
		inviter := inv.CreatedBy
		inviteID := inv.ID
		if err := tx.Create(&InviteRedemption{UserID: u.ID, InviteID: &inviteID, InviterID: &inviter, CreatedAt: in.Now}).Error; err != nil {
			return fmt.Errorf("failed to record the redemption: %w", err)
		}
		inv.Uses++
		user = u
		invite = &inv
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return user, invite, nil
}

func (r *InviteRepositoryImpl) InvitedBy(ctx context.Context, userIDs []uint) ([]InvitedBy, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var out []InvitedBy
	err := r.DB.WithContext(ctx).Raw(`SELECT ir.user_id, ir.invite_id, ir.inviter_id, COALESCE(u.username, '') AS inviter_username, ir.created_at
		FROM invite_redemptions ir LEFT JOIN users u ON u.id = ir.inviter_id
		WHERE ir.user_id IN ?`, userIDs).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to read who invited the users: %w", err)
	}
	return out, nil
}

func (r *InviteRepositoryImpl) UserCard(ctx context.Context, userID uint) (*SocialUser, error) {
	var u SocialUser
	res := r.DB.WithContext(ctx).Raw(`SELECT `+socialUserColumns+`, u.created_at AS since FROM users u`+socialUserProfileJoin+` WHERE u.id = ?`, userID).Scan(&u)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &u, nil
}

func (r *InviteRepositoryImpl) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var n int64
	if err := r.DB.WithContext(ctx).Model(&User{}).Where("username = ?", username).Count(&n).Error; err != nil {
		return false, fmt.Errorf("failed to check the username: %w", err)
	}
	return n > 0, nil
}
