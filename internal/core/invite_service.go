package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// EventInviteRedeemed is published when an account is created through an invite
// (docs/INVITES.md): broadcast (users with invites:manage_all receive it, and the bus
// consumers such as webhooks), and sent to the inviter when they lack invites:manage_all.
// Data: invite_id, user_id, username, role, inviter_id, inviter_username.
const EventInviteRedeemed = "invite:redeemed"

// Invite limits that do not depend on the configuration.
const (
	inviteCodeBytes     = 32 // 256 bits of entropy, 43 base64url characters
	inviteCodePrefixLen = 6  // shown in the lists to tell the invites apart
	InviteNoteMaxLength = 200
	// The largest values accepted even with invites:bypass_limits.
	inviteMaxUsesCap   = 1_000_000
	inviteMaxExpiryCap = 10 * 365 * 24 * time.Hour
	inviteMinExpiry    = time.Minute
	UsernameMinLength  = 3
	UsernameMaxLength  = 64
)

// InviteStatus is the state of an invite.
type InviteStatus string

const (
	InviteStatusActive  InviteStatus = "active"
	InviteStatusRevoked InviteStatus = "revoked"
	InviteStatusExpired InviteStatus = "expired"
	InviteStatusUsedUp  InviteStatus = "used_up"
	// InviteStatusInvalid: its role was deleted.
	InviteStatusInvalid InviteStatus = "invalid"
)

// inviteStatus returns the state of an invite at now (revoked first, then used up, expired,
// invalid).
func inviteStatus(inv *data.Invite, now time.Time) InviteStatus {
	switch {
	case inv.RevokedAt != nil:
		return InviteStatusRevoked
	case inv.MaxUses != nil && inv.Uses >= *inv.MaxUses:
		return InviteStatusUsedUp
	case inv.ExpiresAt != nil && !inv.ExpiresAt.After(now):
		return InviteStatusExpired
	case inv.Role == nil:
		return InviteStatusInvalid
	}
	return InviteStatusActive
}

// InviteFriender makes the inviter and the new account friends (SocialService).
type InviteFriender interface {
	BefriendOnInvite(ctx context.Context, inviterID, inviteeID uint) error
}

// InviteService manages the invitation links to create accounts (docs/INVITES.md).
type InviteService struct {
	repo     data.InviteRepository
	rbac     *RBACService
	social   InviteFriender
	eventBus *EventBus
	cfg      config.InvitesConfig
	logger   *zap.Logger
	now      func() time.Time
}

func NewInviteService(repo data.InviteRepository, rbac *RBACService, social InviteFriender, eventBus *EventBus, cfg config.InvitesConfig, logger *zap.Logger) *InviteService {
	return &InviteService{
		repo:     repo,
		rbac:     rbac,
		social:   social,
		eventBus: eventBus,
		cfg:      cfg,
		logger:   logger.With(zap.String("service", "invites")),
		now:      time.Now,
	}
}

// Enabled reports whether invites can be created and used (invites.enabled).
func (s *InviteService) Enabled() bool { return s.cfg.Enabled }

// newInviteCode returns a random code and its hash.
func newInviteCode() (code, hash string, err error) {
	b := make([]byte, inviteCodeBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("failed to generate invite code: %w", err)
	}
	code = base64.RawURLEncoding.EncodeToString(b)
	return code, hashInviteCode(code), nil
}

func hashInviteCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// validInviteCode tells whether a code has the shape of a generated one (checked before any
// database lookup).
func validInviteCode(code string) bool {
	if len(code) != base64.RawURLEncoding.EncodedLen(inviteCodeBytes) {
		return false
	}
	for _, c := range code {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// ValidateUsername checks a username chosen at sign-up: 3 to 64 characters, letters, digits,
// dot, dash and underscore only (also safe in the /u/<username> profile URLs).
func ValidateUsername(username string) error {
	n := utf8.RuneCountInString(username)
	if n < UsernameMinLength || n > UsernameMaxLength {
		return apperrors.NewValidationErrorWithField("username", fmt.Sprintf("username must be %d to %d characters", UsernameMinLength, UsernameMaxLength))
	}
	for _, c := range username {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '.' && c != '-' && c != '_' {
			return apperrors.NewValidationErrorWithField("username", "username can only contain letters, digits, dots, dashes and underscores")
		}
	}
	return nil
}

// InviteRoleOption is a role an actor can give through an invite.
type InviteRoleOption struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// InvitePermissionOption is a permission an invite can override; CanAllow is false for those
// the actor does not hold (deny only).
type InvitePermissionOption struct {
	Name        string `json:"name"`
	Group       string `json:"group"`
	Description string `json:"description"`
	CanAllow    bool   `json:"can_allow"`
}

// InviteOptions is what an actor may do with invites (the create form and the panel).
type InviteOptions struct {
	Enabled             bool                     `json:"enabled"`
	CanCreate           bool                     `json:"can_create"`
	CanManageAll        bool                     `json:"can_manage_all"`
	CanGrantRoles       bool                     `json:"can_grant_roles"`
	CanGrantPermissions bool                     `json:"can_grant_permissions"`
	BypassLimits        bool                     `json:"bypass_limits"`
	CanAutoFriend       bool                     `json:"can_auto_friend"`
	DefaultRole         string                   `json:"default_role"`
	Roles               []InviteRoleOption       `json:"roles"`
	Permissions         []InvitePermissionOption `json:"permissions"`
	// Seconds; 0 = never (default) or no limit (max)
	DefaultExpirySeconds int64 `json:"default_expiry_seconds"`
	MaxExpirySeconds     int64 `json:"max_expiry_seconds"`
	// 0 = no limit
	MaxUses          int   `json:"max_uses"`
	MaxActivePerUser int   `json:"max_active_per_user"`
	ActiveCount      int64 `json:"active_count"`
}

// Options returns what the actor may do with invites.
func (s *InviteService) Options(ctx context.Context, actor *UserAccess) (*InviteOptions, error) {
	if actor == nil {
		return nil, errNoActor()
	}
	opts := &InviteOptions{
		Enabled:              s.cfg.Enabled,
		CanCreate:            actor.Has(PermInvitesCreate),
		CanManageAll:         actor.Has(PermInvitesManageAll),
		CanGrantRoles:        actor.Has(PermInvitesGrantRoles),
		CanGrantPermissions:  actor.Has(PermInvitesGrantPerms),
		BypassLimits:         actor.Has(PermInvitesNoLimits),
		CanAutoFriend:        actor.Has(PermSocialUse),
		DefaultRole:          s.cfg.DefaultRole,
		Roles:                []InviteRoleOption{},
		Permissions:          []InvitePermissionOption{},
		DefaultExpirySeconds: int64(s.cfg.DefaultExpiry / time.Second),
		MaxExpirySeconds:     int64(s.cfg.MaxExpiry / time.Second),
		MaxUses:              s.cfg.MaxUses,
		MaxActivePerUser:     s.cfg.MaxActivePerUser,
	}
	if !opts.CanCreate {
		return opts, nil
	}
	for _, r := range s.rbac.GrantableRoles(actor) {
		if opts.CanGrantRoles || r.Name == s.cfg.DefaultRole {
			opts.Roles = append(opts.Roles, InviteRoleOption{Name: r.Name, Description: r.Description})
		}
	}
	if opts.CanGrantPermissions {
		for _, p := range s.rbac.ListPermissions() {
			opts.Permissions = append(opts.Permissions, InvitePermissionOption{Name: p.Name, Group: p.Group, Description: p.Description, CanAllow: actor.Has(p.Name)})
		}
	}
	n, err := s.repo.CountActiveByCreator(ctx, actor.UserID, s.now())
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count invites", err)
	}
	opts.ActiveCount = n
	return opts, nil
}

// CreateInviteInput describes a new invite. Role "" gives the default role; MaxUses nil =
// unlimited; ExpiresIn nil = never; AutoFriend nil = true.
type CreateInviteInput struct {
	Role        string
	Permissions []data.InvitePermission
	MaxUses     *int
	ExpiresIn   *time.Duration
	Note        string
	Username    string
	AutoFriend  *bool
}

// CreatedInvite is a new invite with its code (only returned now: the server keeps a hash).
type CreatedInvite struct {
	Invite InviteView
	Code   string
}

// Create creates an invite. The role and permission overrides follow the delegation rules
// (docs/RBAC.md): a non-superuser actor only gives a role within their permissions and only
// allows permissions they hold. The configured limits apply without invites:bypass_limits.
func (s *InviteService) Create(ctx context.Context, actor *UserAccess, in CreateInviteInput) (*CreatedInvite, error) {
	if actor == nil {
		return nil, errNoActor()
	}
	if !s.cfg.Enabled {
		return nil, apperrors.ErrInvitesDisabled()
	}
	if !actor.Has(PermInvitesCreate) {
		return nil, apperrors.NewForbiddenError("you cannot create invites")
	}
	bypass := actor.Has(PermInvitesNoLimits)

	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = s.cfg.DefaultRole
	}
	if role != s.cfg.DefaultRole && !actor.Has(PermInvitesGrantRoles) {
		return nil, apperrors.NewForbiddenError("you can only invite with the default role " + s.cfg.DefaultRole)
	}
	if !s.rbac.RoleExists(role) {
		return nil, apperrors.NewValidationErrorWithField("role", fmt.Sprintf("unknown role %q", role))
	}
	if err := s.rbac.CheckAssignableRole(actor, role); err != nil {
		return nil, err
	}

	perms, err := s.validatePermissions(actor, in.Permissions)
	if err != nil {
		return nil, err
	}

	if in.MaxUses == nil {
		if s.cfg.MaxUses > 0 && !bypass {
			return nil, apperrors.NewValidationErrorWithField("max_uses", fmt.Sprintf("an invite can be used at most %d times", s.cfg.MaxUses))
		}
	} else {
		n := *in.MaxUses
		if n < 1 || n > inviteMaxUsesCap {
			return nil, apperrors.NewValidationErrorWithField("max_uses", "the number of uses must be at least 1")
		}
		if s.cfg.MaxUses > 0 && n > s.cfg.MaxUses && !bypass {
			return nil, apperrors.NewValidationErrorWithField("max_uses", fmt.Sprintf("an invite can be used at most %d times", s.cfg.MaxUses))
		}
	}

	now := s.now()
	var expiresAt *time.Time
	if in.ExpiresIn == nil {
		if s.cfg.MaxExpiry > 0 && !bypass {
			return nil, apperrors.NewValidationErrorWithField("expires_in", "an invite must expire within "+formatInviteDuration(s.cfg.MaxExpiry))
		}
	} else {
		d := *in.ExpiresIn
		if d < inviteMinExpiry || d > inviteMaxExpiryCap {
			return nil, apperrors.NewValidationErrorWithField("expires_in", "the expiry must be between one minute and ten years")
		}
		if s.cfg.MaxExpiry > 0 && d > s.cfg.MaxExpiry && !bypass {
			return nil, apperrors.NewValidationErrorWithField("expires_in", "an invite must expire within "+formatInviteDuration(s.cfg.MaxExpiry))
		}
		at := now.Add(d)
		expiresAt = &at
	}

	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > InviteNoteMaxLength {
		return nil, apperrors.NewValidationErrorWithField("note", fmt.Sprintf("the note must be at most %d characters", InviteNoteMaxLength))
	}

	username := strings.TrimSpace(in.Username)
	if username != "" {
		if err := ValidateUsername(username); err != nil {
			return nil, err
		}
		if in.MaxUses == nil || *in.MaxUses != 1 {
			return nil, apperrors.NewValidationErrorWithField("username", "a preset username needs a single-use invite")
		}
		taken, err := s.repo.UsernameTaken(ctx, username)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to check the username", err)
		}
		if taken {
			return nil, apperrors.ErrUsernameTaken()
		}
	}

	autoFriend := in.AutoFriend == nil || *in.AutoFriend
	if !actor.Has(PermSocialUse) {
		autoFriend = false
	}

	if s.cfg.MaxActivePerUser > 0 && !bypass {
		n, err := s.repo.CountActiveByCreator(ctx, actor.UserID, now)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to count invites", err)
		}
		if n >= int64(s.cfg.MaxActivePerUser) {
			return nil, apperrors.ErrTooManyInvites(s.cfg.MaxActivePerUser)
		}
	}

	code, hash, err := newInviteCode()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to generate the invite code", err)
	}
	inv := &data.Invite{
		CodeHash:    hash,
		CodePrefix:  code[:inviteCodePrefixLen],
		CreatedBy:   actor.UserID,
		Role:        &role,
		Permissions: perms,
		MaxUses:     in.MaxUses,
		ExpiresAt:   expiresAt,
		Note:        optionalString(note),
		Username:    optionalString(username),
		AutoFriend:  autoFriend,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.Create(ctx, inv); err != nil {
		return nil, apperrors.NewInternalError("failed to create the invite", err)
	}
	s.logger.Info("Invite created", zap.Uint("invite_id", inv.ID), zap.Uint("by", actor.UserID), zap.String("role", role))

	creator := ""
	if card, err := s.repo.UserCard(ctx, actor.UserID); err == nil {
		creator = card.Username
	}
	view := s.view(&data.InviteRow{Invite: *inv, CreatorUsername: creator}, nil, now)
	return &CreatedInvite{Invite: view, Code: code}, nil
}

// validatePermissions checks the overrides of an invite: invites:grant_permissions, known
// catalog permissions, once each, allow only for permissions the actor holds.
func (s *InviteService) validatePermissions(actor *UserAccess, in []data.InvitePermission) (data.InvitePermissions, error) {
	out := data.InvitePermissions{}
	if len(in) == 0 {
		return out, nil
	}
	if !actor.Has(PermInvitesGrantPerms) {
		return nil, apperrors.NewForbiddenError("you cannot add permissions to an invite")
	}
	catalog := catalogIndex()
	seen := make(map[string]bool, len(in))
	for _, p := range in {
		if _, ok := catalog[p.Permission]; !ok || DeprecatedPermissions[p.Permission] {
			return nil, apperrors.NewValidationErrorWithField("permissions", fmt.Sprintf("unknown permission %q", p.Permission))
		}
		if seen[p.Permission] {
			return nil, apperrors.NewValidationErrorWithField("permissions", fmt.Sprintf("permission %q is listed twice", p.Permission))
		}
		seen[p.Permission] = true
		switch p.Effect {
		case data.PermissionEffectAllow:
			if !actor.Has(p.Permission) {
				return nil, apperrors.NewForbiddenError(fmt.Sprintf("you cannot allow %s: you do not have it", p.Permission))
			}
		case data.PermissionEffectDeny:
		default:
			return nil, apperrors.NewValidationErrorWithField("permissions", fmt.Sprintf("invalid effect %q", p.Effect))
		}
		out = append(out, data.InvitePermission{Permission: p.Permission, Effect: p.Effect})
	}
	return out, nil
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// formatInviteDuration prints a limit for the error messages ("30 days", "12 hours").
func formatInviteDuration(d time.Duration) string {
	if d >= 24*time.Hour && d%(24*time.Hour) == 0 {
		days := int(d / (24 * time.Hour))
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	return d.String()
}

// InviteUserRef is a user referenced by an invite.
type InviteUserRef struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// InviteAccountView is an account created through an invite.
type InviteAccountView struct {
	UserID    uint      `json:"user_id"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
}

// InviteView is an invite as listed by the management API (never the code nor its hash).
type InviteView struct {
	ID          uint                    `json:"id"`
	CodePrefix  string                  `json:"code_prefix"`
	CreatedBy   InviteUserRef           `json:"created_by"`
	Role        *string                 `json:"role"`
	Permissions []data.InvitePermission `json:"permissions"`
	MaxUses     *int                    `json:"max_uses"`
	Uses        int                     `json:"uses"`
	ExpiresAt   *time.Time              `json:"expires_at"`
	Note        *string                 `json:"note"`
	Username    *string                 `json:"username"`
	AutoFriend  bool                    `json:"auto_friend"`
	RevokedAt   *time.Time              `json:"revoked_at"`
	RevokedBy   *InviteUserRef          `json:"revoked_by"`
	CreatedAt   time.Time               `json:"created_at"`
	Status      InviteStatus            `json:"status"`
	Accounts    []InviteAccountView     `json:"accounts"`
}

func (s *InviteService) view(row *data.InviteRow, accounts []InviteAccountView, now time.Time) InviteView {
	inv := &row.Invite
	perms := []data.InvitePermission(inv.Permissions)
	if perms == nil {
		perms = []data.InvitePermission{}
	}
	if accounts == nil {
		accounts = []InviteAccountView{}
	}
	v := InviteView{
		ID:          inv.ID,
		CodePrefix:  inv.CodePrefix,
		CreatedBy:   InviteUserRef{ID: inv.CreatedBy, Username: row.CreatorUsername},
		Role:        inv.Role,
		Permissions: perms,
		MaxUses:     inv.MaxUses,
		Uses:        inv.Uses,
		ExpiresAt:   inv.ExpiresAt,
		Note:        inv.Note,
		Username:    inv.Username,
		AutoFriend:  inv.AutoFriend,
		RevokedAt:   inv.RevokedAt,
		CreatedAt:   inv.CreatedAt,
		Status:      inviteStatus(inv, now),
		Accounts:    accounts,
	}
	if inv.RevokedBy != nil {
		v.RevokedBy = &InviteUserRef{ID: *inv.RevokedBy, Username: row.RevokedByUsername}
	}
	return v
}

// InviteScope selects whose invites a list shows.
type InviteScope string

const (
	InviteScopeMine InviteScope = "mine"
	InviteScopeAll  InviteScope = "all"
)

// InvitePage is a page of invites.
type InvitePage struct {
	Invites []InviteView
	Total   int64
}

// List lists the actor's invites (scope mine) or everyone's (scope all, invites:manage_all),
// most recent first, with the accounts created through each.
func (s *InviteService) List(ctx context.Context, actor *UserAccess, scope InviteScope, page, limit int) (*InvitePage, error) {
	if actor == nil {
		return nil, errNoActor()
	}
	filter := data.InviteListFilter{Page: page, Limit: limit}
	switch scope {
	case InviteScopeAll:
		if !actor.Has(PermInvitesManageAll) {
			return nil, apperrors.NewForbiddenError("you can only see your own invites")
		}
	case InviteScopeMine, "":
		id := actor.UserID
		filter.CreatedBy = &id
	default:
		return nil, apperrors.NewValidationErrorWithField("scope", "scope must be mine or all")
	}
	rows, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list invites", err)
	}
	ids := make([]uint, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	accounts, err := s.repo.ListAccounts(ctx, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the accounts of invites", err)
	}
	byInvite := make(map[uint][]InviteAccountView, len(rows))
	for _, a := range accounts {
		byInvite[a.InviteID] = append(byInvite[a.InviteID], InviteAccountView{UserID: a.UserID, Username: a.Username, CreatedAt: a.CreatedAt})
	}
	now := s.now()
	out := &InvitePage{Invites: make([]InviteView, len(rows)), Total: total}
	for i := range rows {
		out.Invites[i] = s.view(&rows[i], byInvite[rows[i].ID], now)
	}
	return out, nil
}

// manageable returns an invite the actor may revoke or delete: their own (with
// invites:create) or any (invites:manage_all). Others' invites are reported as not found.
func (s *InviteService) manageable(ctx context.Context, actor *UserAccess, id uint) (*data.Invite, error) {
	if actor == nil {
		return nil, errNoActor()
	}
	inv, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("invite", id)
		}
		return nil, apperrors.NewInternalError("failed to load the invite", err)
	}
	own := inv.CreatedBy == actor.UserID && actor.Has(PermInvitesCreate)
	if !own && !actor.Has(PermInvitesManageAll) {
		return nil, apperrors.NewNotFoundError("invite", id)
	}
	return inv, nil
}

// Revoke revokes an invite (idempotent): it can no longer be used, the accounts already
// created stay.
func (s *InviteService) Revoke(ctx context.Context, actor *UserAccess, id uint) error {
	inv, err := s.manageable(ctx, actor, id)
	if err != nil {
		return err
	}
	if inv.RevokedAt != nil {
		return nil
	}
	if _, err := s.repo.Revoke(ctx, id, actor.UserID, s.now()); err != nil {
		return apperrors.NewInternalError("failed to revoke the invite", err)
	}
	s.logger.Info("Invite revoked", zap.Uint("invite_id", id), zap.Uint("by", actor.UserID))
	return nil
}

// Delete deletes an invite. The accounts created through it stay and keep who invited them.
func (s *InviteService) Delete(ctx context.Context, actor *UserAccess, id uint) error {
	if _, err := s.manageable(ctx, actor, id); err != nil {
		return err
	}
	if _, err := s.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternalError("failed to delete the invite", err)
	}
	s.logger.Info("Invite deleted", zap.Uint("invite_id", id), zap.Uint("by", actor.UserID))
	return nil
}

// PasswordPolicy is the password policy shown by the sign-up page (ValidatePassword).
type PasswordPolicy struct {
	MinLength     int  `json:"min_length"`
	MaxLength     int  `json:"max_length"`
	RequiresUpper bool `json:"requires_upper"`
	RequiresLower bool `json:"requires_lower"`
	RequiresDigit bool `json:"requires_digit"`
}

// CurrentPasswordPolicy returns the policy enforced by ValidatePassword.
func CurrentPasswordPolicy() PasswordPolicy {
	return PasswordPolicy{MinLength: MinPasswordLength, MaxLength: MaxPasswordLength, RequiresUpper: true, RequiresLower: true, RequiresDigit: true}
}

// InvitePreview is what the public invite page shows.
type InvitePreview struct {
	Inviter        InviteInviter  `json:"inviter"`
	Username       *string        `json:"username"`
	ExpiresAt      *time.Time     `json:"expires_at"`
	AutoFriend     bool           `json:"auto_friend"`
	PasswordPolicy PasswordPolicy `json:"password_policy"`
	UsernameMin    int            `json:"username_min_length"`
	UsernameMax    int            `json:"username_max_length"`
}

// InviteInviter is who invited, as the public page shows them.
type InviteInviter struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

// usable loads the invite of a code and checks that it can be used now, with its creator's
// current access (they may still invite, and still give its role and permissions).
func (s *InviteService) usable(ctx context.Context, code string) (*data.Invite, *UserAccess, error) {
	if !s.cfg.Enabled {
		return nil, nil, apperrors.ErrInvitesDisabled()
	}
	if !validInviteCode(code) {
		return nil, nil, apperrors.ErrInviteInvalid(false)
	}
	inv, err := s.repo.GetByCodeHash(ctx, hashInviteCode(code))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, apperrors.ErrInviteInvalid(false)
		}
		return nil, nil, apperrors.NewInternalError("failed to load the invite", err)
	}
	if err := statusError(inviteStatus(inv, s.now())); err != nil {
		return nil, nil, err
	}
	inviter, err := s.rbac.ResolveUser(inv.CreatedBy)
	if err != nil {
		if apperrors.IsNotFound(err) {
			return nil, nil, apperrors.ErrInviteInvalid(true)
		}
		return nil, nil, err
	}
	if !s.creatorMayStillGive(inviter, inv) {
		return nil, nil, apperrors.ErrInviteInvalid(true)
	}
	return inv, inviter, nil
}

// creatorMayStillGive re-checks the delegation with the creator's current permissions: an
// invite stops working when its creator lost invites:create or what it gives.
func (s *InviteService) creatorMayStillGive(inviter *UserAccess, inv *data.Invite) bool {
	if !inviter.Has(PermInvitesCreate) || inv.Role == nil {
		return false
	}
	if err := s.rbac.CheckAssignableRole(inviter, *inv.Role); err != nil {
		return false
	}
	for _, p := range inv.Permissions {
		if p.Effect == data.PermissionEffectAllow && !inviter.Has(p.Permission) {
			return false
		}
	}
	return true
}

// statusError maps a state that cannot be used to its error.
func statusError(st InviteStatus) error {
	switch st {
	case InviteStatusRevoked:
		return apperrors.ErrInviteRevoked()
	case InviteStatusUsedUp:
		return apperrors.ErrInviteUsedUp()
	case InviteStatusExpired:
		return apperrors.ErrInviteExpired()
	case InviteStatusInvalid:
		return apperrors.ErrInviteInvalid(true)
	}
	return nil
}

// Preview returns what the public page shows about a usable invite.
func (s *InviteService) Preview(ctx context.Context, code string) (*InvitePreview, error) {
	inv, _, err := s.usable(ctx, code)
	if err != nil {
		return nil, err
	}
	card, err := s.repo.UserCard(ctx, inv.CreatedBy)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrInviteInvalid(true)
		}
		return nil, apperrors.NewInternalError("failed to load the inviter", err)
	}
	return &InvitePreview{
		Inviter:        InviteInviter{Username: card.Username, DisplayName: card.DisplayName},
		Username:       inv.Username,
		ExpiresAt:      inv.ExpiresAt,
		AutoFriend:     inv.AutoFriend,
		PasswordPolicy: CurrentPasswordPolicy(),
		UsernameMin:    UsernameMinLength,
		UsernameMax:    UsernameMaxLength,
	}, nil
}

// Accept creates an account through an invite (the username is the preset one when the invite
// has it), records the redemption, makes the inviter and the new user friends when the
// invite says so, and publishes EventInviteRedeemed. The caller opens the session.
func (s *InviteService) Accept(ctx context.Context, code, username, password string) (*data.User, error) {
	inv, inviter, err := s.usable(ctx, code)
	if err != nil {
		return nil, err
	}
	if inv.Username != nil {
		username = *inv.Username
	}
	username = strings.TrimSpace(username)
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return nil, apperrors.NewValidationErrorWithField("password", err.Error())
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to hash the password", err)
	}

	user, redeemed, err := s.repo.Redeem(ctx, data.RedeemInviteInput{InviteID: inv.ID, Username: username, PasswordHash: string(hash), Now: s.now()})
	if err != nil {
		switch {
		case errors.Is(err, data.ErrInviteNotFound):
			return nil, apperrors.ErrInviteInvalid(false)
		case errors.Is(err, data.ErrInviteRevoked):
			return nil, apperrors.ErrInviteRevoked()
		case errors.Is(err, data.ErrInviteUsedUp):
			return nil, apperrors.ErrInviteUsedUp()
		case errors.Is(err, data.ErrInviteExpired):
			return nil, apperrors.ErrInviteExpired()
		case errors.Is(err, data.ErrInviteNoRole):
			return nil, apperrors.ErrInviteInvalid(true)
		case errors.Is(err, data.ErrUsernameTaken):
			return nil, apperrors.ErrUsernameTaken()
		}
		return nil, apperrors.NewInternalError("failed to create the account", err)
	}
	s.logger.Info("Account created through an invite", zap.Uint("user_id", user.ID), zap.String("username", user.Username), zap.Uint("invite_id", redeemed.ID), zap.Uint("inviter_id", redeemed.CreatedBy))

	if redeemed.AutoFriend && s.social != nil {
		if err := s.social.BefriendOnInvite(ctx, redeemed.CreatedBy, user.ID); err != nil {
			s.logger.Warn("Failed to make the inviter and the new account friends", zap.Uint("user_id", user.ID), zap.Error(err))
		}
	}
	s.publishRedeemed(ctx, redeemed, user, inviter)
	return user, nil
}

func (s *InviteService) publishRedeemed(ctx context.Context, inv *data.Invite, user *data.User, inviter *UserAccess) {
	if s.eventBus == nil {
		return
	}
	inviterName := ""
	if card, err := s.repo.UserCard(ctx, inv.CreatedBy); err == nil {
		inviterName = card.Username
	}
	payload := map[string]any{
		"invite_id":        inv.ID,
		"user_id":          user.ID,
		"username":         user.Username,
		"role":             user.Role,
		"inviter_id":       inv.CreatedBy,
		"inviter_username": inviterName,
	}
	s.eventBus.Publish(SceneEvent{Type: EventInviteRedeemed, Data: payload})
	if inviter != nil && !inviter.Has(PermInvitesManageAll) {
		personal := make(map[string]any, len(payload))
		for k, v := range payload {
			personal[k] = v
		}
		s.eventBus.PublishToUser(inv.CreatedBy, SceneEvent{Type: EventInviteRedeemed, Data: personal})
	}
}

// InvitedBy returns who invited each of the given accounts (absent: no invite).
func (s *InviteService) InvitedBy(ctx context.Context, userIDs []uint) (map[uint]data.InvitedBy, error) {
	rows, err := s.repo.InvitedBy(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uint]data.InvitedBy, len(rows))
	for _, r := range rows {
		out[r.UserID] = r
	}
	return out, nil
}
