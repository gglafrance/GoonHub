package core

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// memInviteRepo is an in-memory InviteRepository; Redeem is atomic under its mutex like the
// row lock of the real repository.
type memInviteRepo struct {
	mu          sync.Mutex
	nextID      uint
	invites     map[uint]*data.Invite
	users       map[string]uint // username -> id (existing accounts)
	usernames   map[uint]string
	redemptions []data.InviteRedemption
	overrides   map[uint]data.InvitePermissions
	roles       map[uint]string
}

func newMemInviteRepo() *memInviteRepo {
	return &memInviteRepo{
		nextID:    1,
		invites:   map[uint]*data.Invite{},
		users:     map[string]uint{"root": 1, "viewer": 2, "kid": 3, "mod": 10, "taken": 50},
		usernames: map[uint]string{1: "root", 2: "viewer", 3: "kid", 10: "mod", 50: "taken"},
		overrides: map[uint]data.InvitePermissions{},
		roles:     map[uint]string{},
	}
}

func (r *memInviteRepo) Create(_ context.Context, inv *data.Invite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv.ID = r.nextID
	r.nextID++
	cp := *inv
	r.invites[inv.ID] = &cp
	return nil
}

func (r *memInviteRepo) GetByID(_ context.Context, id uint) (*data.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv, ok := r.invites[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *inv
	return &cp, nil
}

func (r *memInviteRepo) GetByCodeHash(_ context.Context, hash string) (*data.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, inv := range r.invites {
		if inv.CodeHash == hash {
			cp := *inv
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memInviteRepo) List(_ context.Context, f data.InviteListFilter) ([]data.InviteRow, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.InviteRow
	for _, inv := range r.invites {
		if f.CreatedBy != nil && inv.CreatedBy != *f.CreatedBy {
			continue
		}
		out = append(out, data.InviteRow{Invite: *inv, CreatorUsername: r.usernames[inv.CreatedBy]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, int64(len(out)), nil
}

func (r *memInviteRepo) ListAccounts(_ context.Context, ids []uint) ([]data.InviteAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	want := map[uint]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []data.InviteAccount
	for _, rd := range r.redemptions {
		if rd.InviteID != nil && want[*rd.InviteID] {
			out = append(out, data.InviteAccount{InviteID: *rd.InviteID, UserID: rd.UserID, Username: r.usernames[rd.UserID]})
		}
	}
	return out, nil
}

func (r *memInviteRepo) CountActiveByCreator(_ context.Context, userID uint, now time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, inv := range r.invites {
		if inv.CreatedBy == userID && inviteStatus(inv, now) == InviteStatusActive {
			n++
		}
	}
	return n, nil
}

func (r *memInviteRepo) Revoke(_ context.Context, id, by uint, at time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv, ok := r.invites[id]
	if !ok || inv.RevokedAt != nil {
		return false, nil
	}
	inv.RevokedAt, inv.RevokedBy = &at, &by
	return true, nil
}

func (r *memInviteRepo) Delete(_ context.Context, id uint) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.invites[id]
	delete(r.invites, id)
	for i := range r.redemptions {
		if r.redemptions[i].InviteID != nil && *r.redemptions[i].InviteID == id {
			r.redemptions[i].InviteID = nil
		}
	}
	return ok, nil
}

func (r *memInviteRepo) Redeem(_ context.Context, in data.RedeemInviteInput) (*data.User, *data.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv, ok := r.invites[in.InviteID]
	if !ok {
		return nil, nil, data.ErrInviteNotFound
	}
	switch {
	case inv.RevokedAt != nil:
		return nil, nil, data.ErrInviteRevoked
	case inv.MaxUses != nil && inv.Uses >= *inv.MaxUses:
		return nil, nil, data.ErrInviteUsedUp
	case inv.ExpiresAt != nil && !inv.ExpiresAt.After(in.Now):
		return nil, nil, data.ErrInviteExpired
	case inv.Role == nil:
		return nil, nil, data.ErrInviteNoRole
	}
	if _, taken := r.users[in.Username]; taken {
		return nil, nil, data.ErrUsernameTaken
	}
	id := uint(1000 + len(r.redemptions))
	r.users[in.Username] = id
	r.usernames[id] = in.Username
	r.roles[id] = *inv.Role
	r.overrides[id] = inv.Permissions
	inv.Uses++
	inviteID, inviter := inv.ID, inv.CreatedBy
	r.redemptions = append(r.redemptions, data.InviteRedemption{UserID: id, InviteID: &inviteID, InviterID: &inviter, CreatedAt: in.Now})
	cp := *inv
	return &data.User{ID: id, Username: in.Username, Password: in.PasswordHash, Role: *inv.Role}, &cp, nil
}

func (r *memInviteRepo) InvitedBy(_ context.Context, ids []uint) ([]data.InvitedBy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	want := map[uint]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []data.InvitedBy
	for _, rd := range r.redemptions {
		if want[rd.UserID] {
			out = append(out, data.InvitedBy{UserID: rd.UserID, InviteID: rd.InviteID, InviterID: rd.InviterID, InviterUsername: r.usernames[*rd.InviterID]})
		}
	}
	return out, nil
}

func (r *memInviteRepo) UsernameTaken(_ context.Context, username string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.users[username]
	return ok, nil
}

func (r *memInviteRepo) UserCard(_ context.Context, id uint) (*data.SocialUser, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, ok := r.usernames[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &data.SocialUser{ID: id, Username: name, DisplayName: "Display " + name}, nil
}

// fakeFriender records the friendships made on invite.
type fakeFriender struct {
	mu    sync.Mutex
	pairs [][2]uint
}

func (f *fakeFriender) BefriendOnInvite(_ context.Context, inviterID, inviteeID uint) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pairs = append(f.pairs, [2]uint{inviterID, inviteeID})
	return nil
}

// Invite permission IDs added to the RBAC fixture.
const (
	fxInvCreate uint = iota + 100
	fxInvManageAll
	fxInvGrantRoles
	fxInvGrantPerms
	fxInvNoLimits
	fxSocialUse
)

type inviteFixture struct {
	rbacFx  *rbacFixture
	rbac    *RBACService
	repo    *memInviteRepo
	friends *fakeFriender
	bus     *EventBus
	svc     *InviteService
	now     time.Time
}

func defaultInvitesConfig() config.InvitesConfig {
	return config.InvitesConfig{
		Enabled:          true,
		DefaultRole:      "user",
		DefaultExpiry:    7 * 24 * time.Hour,
		MaxExpiry:        30 * 24 * time.Hour,
		MaxUses:          25,
		MaxActivePerUser: 20,
	}
}

// newInviteFixture: the RBAC fixture (roles admin, user, moderator, nofile, child) plus the
// invite permissions; user 10 is a moderator. The user role grants scenes:view and
// files:view_size; moderator scenes:view and scenes:upload.
func newInviteFixture(t *testing.T, cfg config.InvitesConfig) *inviteFixture {
	t.Helper()
	f := newRBACFixture(t)
	f.perms = append(f.perms,
		data.Permission{ID: fxInvCreate, Name: PermInvitesCreate},
		data.Permission{ID: fxInvManageAll, Name: PermInvitesManageAll},
		data.Permission{ID: fxInvGrantRoles, Name: PermInvitesGrantRoles},
		data.Permission{ID: fxInvGrantPerms, Name: PermInvitesGrantPerms},
		data.Permission{ID: fxInvNoLimits, Name: PermInvitesNoLimits},
		data.Permission{ID: fxSocialUse, Name: PermSocialUse},
	)
	f.users[10] = &data.User{ID: 10, Username: "mod", Role: "moderator"}
	// moderators can invite and use the social features
	f.graph.Settings = append(f.graph.Settings,
		data.RolePermission{RoleID: fxModerator, PermissionID: fxInvCreate, Effect: data.PermissionEffectAllow},
		data.RolePermission{RoleID: fxModerator, PermissionID: fxSocialUse, Effect: data.PermissionEffectAllow},
	)
	rbac := f.service(t)
	repo := newMemInviteRepo()
	friends := &fakeFriender{}
	bus := NewEventBus(zap.NewNop())
	svc := NewInviteService(repo, rbac, friends, bus, cfg, zap.NewNop())
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	return &inviteFixture{rbacFx: f, rbac: rbac, repo: repo, friends: friends, bus: bus, svc: svc, now: now}
}

// modActor is the moderator (user 10) with the given extra permissions.
func modActor(extra ...string) *UserAccess {
	perms := append([]string{PermScenesView, PermScenesUpload, PermInvitesCreate, PermSocialUse}, extra...)
	return NewUserAccess(10, "moderator", false, perms...)
}

func durPtr(d time.Duration) *time.Duration { return &d }

// validCreate is an input within the default limits.
func validCreate() CreateInviteInput {
	return CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(24 * time.Hour)}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got nil", code)
	}
	if got := apperrors.GetCode(err); got != code {
		t.Fatalf("want error code %s, got %s (%v)", code, got, err)
	}
}

func TestInviteCreate_DefaultRoleAndCode(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	// a role without files:view_size for the moderator: give "user" needs files:view_size
	actor := modActor(PermFilesViewSize)
	created, err := fx.svc.Create(context.Background(), actor, validCreate())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !validInviteCode(created.Code) {
		t.Fatalf("code %q has not the expected shape", created.Code)
	}
	if created.Invite.Role == nil || *created.Invite.Role != "user" {
		t.Fatalf("role = %v, want the default role user", created.Invite.Role)
	}
	stored, _ := fx.repo.GetByID(context.Background(), created.Invite.ID)
	if stored.CodeHash != hashInviteCode(created.Code) || stored.CodeHash == created.Code {
		t.Fatal("the code must be stored hashed")
	}
	if stored.CodePrefix != created.Code[:inviteCodePrefixLen] || created.Invite.CodePrefix != stored.CodePrefix {
		t.Fatalf("prefix = %q", stored.CodePrefix)
	}
	if created.Invite.Status != InviteStatusActive || created.Invite.CreatedBy.Username != "mod" {
		t.Fatalf("view = %+v", created.Invite)
	}
	if !stored.AutoFriend {
		t.Fatal("auto friend must default to true")
	}
	if !stored.ExpiresAt.Equal(fx.now.Add(24 * time.Hour)) {
		t.Fatalf("expires at %v", stored.ExpiresAt)
	}
}

// TestInviteCreate_Delegation: the role and the overrides of an invite follow the delegation
// rules (docs/RBAC.md).
func TestInviteCreate_Delegation(t *testing.T) {
	allow, deny := data.PermissionEffectAllow, data.PermissionEffectDeny
	tests := []struct {
		name  string
		actor *UserAccess
		in    func() CreateInviteInput
		code  string // "" = accepted
	}{
		{"default role granting more than the actor", modActor(), validCreate, apperrors.CodeForbidden},
		{"other role without invites:grant_roles", modActor(), func() CreateInviteInput {
			in := validCreate()
			in.Role = "moderator"
			return in
		}, apperrors.CodeForbidden},
		{"role within the actor with invites:grant_roles", modActor(PermInvitesGrantRoles), func() CreateInviteInput {
			in := validCreate()
			in.Role = "moderator"
			return in
		}, ""},
		{"role granting nothing", modActor(PermInvitesGrantRoles), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			return in
		}, ""},
		{"superuser role", modActor(PermInvitesGrantRoles), func() CreateInviteInput {
			in := validCreate()
			in.Role = "admin"
			return in
		}, apperrors.CodeForbidden},
		{"unknown role", modActor(PermInvitesGrantRoles), func() CreateInviteInput {
			in := validCreate()
			in.Role = "ghost"
			return in
		}, apperrors.CodeValidation},
		{"overrides without invites:grant_permissions", modActor(PermInvitesGrantRoles), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesView, Effect: allow}}
			return in
		}, apperrors.CodeForbidden},
		{"allow a held permission", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesView, Effect: allow}}
			return in
		}, ""},
		{"allow a permission the actor lacks", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesEdit, Effect: allow}}
			return in
		}, apperrors.CodeForbidden},
		{"deny a permission the actor lacks", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesEdit, Effect: deny}}
			return in
		}, ""},
		{"unknown permission", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: "nope:nope", Effect: deny}}
			return in
		}, apperrors.CodeValidation},
		{"permission listed twice", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesView, Effect: deny}, {Permission: PermScenesView, Effect: allow}}
			return in
		}, apperrors.CodeValidation},
		{"invalid effect", modActor(PermInvitesGrantRoles, PermInvitesGrantPerms), func() CreateInviteInput {
			in := validCreate()
			in.Role = "nofile"
			in.Permissions = []data.InvitePermission{{Permission: PermScenesView, Effect: "maybe"}}
			return in
		}, apperrors.CodeValidation},
		{"superuser actor gives the superuser role", NewUserAccess(1, "admin", true), func() CreateInviteInput {
			in := validCreate()
			in.Role = "admin"
			return in
		}, ""},
		{"without invites:create", NewUserAccess(2, "user", false, PermScenesView, PermFilesViewSize), validCreate, apperrors.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newInviteFixture(t, defaultInvitesConfig())
			_, err := fx.svc.Create(context.Background(), tt.actor, tt.in())
			if tt.code == "" {
				if err != nil {
					t.Fatalf("want accepted, got %v", err)
				}
				return
			}
			wantCode(t, err, tt.code)
		})
	}
}

func TestInviteCreate_Limits(t *testing.T) {
	cfg := defaultInvitesConfig()
	cfg.MaxActivePerUser = 2
	actor := modActor(PermFilesViewSize)
	bypass := modActor(PermFilesViewSize, PermInvitesNoLimits)
	tests := []struct {
		name  string
		actor *UserAccess
		in    CreateInviteInput
		code  string
	}{
		{"unlimited uses", actor, CreateInviteInput{ExpiresIn: durPtr(time.Hour)}, apperrors.CodeValidation},
		{"too many uses", actor, CreateInviteInput{MaxUses: intPtr(26), ExpiresIn: durPtr(time.Hour)}, apperrors.CodeValidation},
		{"zero uses", bypass, CreateInviteInput{MaxUses: intPtr(0), ExpiresIn: durPtr(time.Hour)}, apperrors.CodeValidation},
		{"never expires", actor, CreateInviteInput{MaxUses: intPtr(1)}, apperrors.CodeValidation},
		{"expires too late", actor, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(31 * 24 * time.Hour)}, apperrors.CodeValidation},
		{"expires too soon", bypass, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(time.Second)}, apperrors.CodeValidation},
		{"bypass: unlimited and never", bypass, CreateInviteInput{}, ""},
		{"bypass: many uses, long expiry", bypass, CreateInviteInput{MaxUses: intPtr(500), ExpiresIn: durPtr(365 * 24 * time.Hour)}, ""},
		{"note too long", actor, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(time.Hour), Note: string(make([]rune, 201))}, apperrors.CodeValidation},
		{"preset username on a multi-use invite", actor, CreateInviteInput{MaxUses: intPtr(2), ExpiresIn: durPtr(time.Hour), Username: "newbie"}, apperrors.CodeValidation},
		{"preset username taken", actor, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(time.Hour), Username: "taken"}, apperrors.CodeUsernameTaken},
		{"preset username invalid", actor, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(time.Hour), Username: "a b"}, apperrors.CodeValidation},
		{"preset username", actor, CreateInviteInput{MaxUses: intPtr(1), ExpiresIn: durPtr(time.Hour), Username: "newbie"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newInviteFixture(t, cfg)
			_, err := fx.svc.Create(context.Background(), tt.actor, tt.in)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("want accepted, got %v", err)
				}
				return
			}
			wantCode(t, err, tt.code)
		})
	}

	t.Run("no limit configured", func(t *testing.T) {
		open := defaultInvitesConfig()
		open.MaxUses, open.MaxExpiry = 0, 0
		fx := newInviteFixture(t, open)
		if _, err := fx.svc.Create(context.Background(), actor, CreateInviteInput{}); err != nil {
			t.Fatalf("unlimited invite without limits configured: %v", err)
		}
	})

	t.Run("active invites per user", func(t *testing.T) {
		fx := newInviteFixture(t, cfg)
		ctx := context.Background()
		for i := 0; i < 2; i++ {
			if _, err := fx.svc.Create(ctx, actor, validCreate()); err != nil {
				t.Fatalf("create %d: %v", i, err)
			}
		}
		_, err := fx.svc.Create(ctx, actor, validCreate())
		wantCode(t, err, apperrors.CodeTooManyInvites)
		// a revoked invite no longer counts
		if err := fx.svc.Revoke(ctx, actor, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := fx.svc.Create(ctx, actor, validCreate()); err != nil {
			t.Fatalf("after a revoke: %v", err)
		}
		if _, err := fx.svc.Create(ctx, bypass, validCreate()); err != nil {
			t.Fatalf("bypass: %v", err)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		off := defaultInvitesConfig()
		off.Enabled = false
		fx := newInviteFixture(t, off)
		_, err := fx.svc.Create(context.Background(), actor, validCreate())
		wantCode(t, err, apperrors.CodeInvitesDisabled)
	})
}

func TestInviteCreate_AutoFriendNeedsSocialUse(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	noSocial := NewUserAccess(10, "moderator", false, PermScenesView, PermFilesViewSize, PermInvitesCreate)
	created, err := fx.svc.Create(context.Background(), noSocial, validCreate())
	if err != nil {
		t.Fatal(err)
	}
	if created.Invite.AutoFriend {
		t.Fatal("auto friend kept for an inviter without social:use")
	}
	in := validCreate()
	in.AutoFriend = boolPtr(false)
	created, err = fx.svc.Create(context.Background(), modActor(PermFilesViewSize), in)
	if err != nil || created.Invite.AutoFriend {
		t.Fatalf("auto friend off: %+v, %v", created, err)
	}
}

// createAsMod creates an invite as the moderator; the moderator role is given
// files:view_size so that it can give the default role "user".
func createAsMod(t *testing.T, fx *inviteFixture, in CreateInviteInput) *CreatedInvite {
	t.Helper()
	fx.rbacFx.mu.Lock()
	fx.rbacFx.graph.Settings = append(fx.rbacFx.graph.Settings, data.RolePermission{RoleID: fxModerator, PermissionID: fxSize, Effect: data.PermissionEffectAllow})
	fx.rbacFx.mu.Unlock()
	if err := fx.rbac.RefreshCache(); err != nil {
		t.Fatal(err)
	}
	created, err := fx.svc.Create(context.Background(), modActor(PermFilesViewSize, PermInvitesGrantRoles, PermInvitesGrantPerms), in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return created
}

const invitePassword = "SecurePass123"

func TestInviteAccept(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	ctx := context.Background()
	in := validCreate()
	in.Permissions = []data.InvitePermission{{Permission: PermScenesView, Effect: data.PermissionEffectAllow}, {Permission: PermScenesEdit, Effect: data.PermissionEffectDeny}}
	created := createAsMod(t, fx, in)

	id, ch := fx.bus.SubscribeUser(10)
	defer fx.bus.Unsubscribe(id)

	preview, err := fx.svc.Preview(ctx, created.Code)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.Inviter.Username != "mod" || preview.Inviter.DisplayName != "Display mod" || !preview.AutoFriend || preview.PasswordPolicy.MinLength != MinPasswordLength {
		t.Fatalf("preview = %+v", preview)
	}

	user, err := fx.svc.Accept(ctx, created.Code, "  newbie  ", invitePassword)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if user.Username != "newbie" || user.Role != "user" {
		t.Fatalf("user = %+v", user)
	}
	if got := fx.repo.overrides[user.ID]; len(got) != 2 {
		t.Fatalf("overrides = %+v", got)
	}
	if len(fx.friends.pairs) != 1 || fx.friends.pairs[0] != [2]uint{10, user.ID} {
		t.Fatalf("friendships = %+v", fx.friends.pairs)
	}
	// the inviter (without invites:manage_all) gets the broadcast filtered out by SSE but its own copy
	got := map[uint]int{}
	for len(ch) > 0 {
		ev := <-ch
		if ev.Type == EventInviteRedeemed {
			got[ev.UserID]++
			payload := ev.Data.(map[string]any)
			if payload["username"] != "newbie" || payload["inviter_username"] != "mod" {
				t.Fatalf("event data = %+v", payload)
			}
		}
	}
	if got[0] != 1 || got[10] != 1 {
		t.Fatalf("events (by target) = %+v, want one broadcast and one to the inviter", got)
	}

	// single use: used up now
	_, err = fx.svc.Preview(ctx, created.Code)
	wantCode(t, err, apperrors.CodeInviteUsedUp)
	_, err = fx.svc.Accept(ctx, created.Code, "other", invitePassword)
	wantCode(t, err, apperrors.CodeInviteUsedUp)

	page, err := fx.svc.List(ctx, modActor(), InviteScopeMine, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Invites) != 1 || page.Invites[0].Uses != 1 || page.Invites[0].Status != InviteStatusUsedUp || len(page.Invites[0].Accounts) != 1 || page.Invites[0].Accounts[0].Username != "newbie" {
		t.Fatalf("list = %+v", page.Invites)
	}
	by, err := fx.svc.InvitedBy(ctx, []uint{user.ID, 2})
	if err != nil || len(by) != 1 || by[user.ID].InviterUsername != "mod" {
		t.Fatalf("invited by = %+v, %v", by, err)
	}
}

func TestInviteAccept_States(t *testing.T) {
	ctx := context.Background()
	t.Run("invalid code shape", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		_, err := fx.svc.Preview(ctx, "short")
		wantCode(t, err, apperrors.CodeInviteInvalid)
		if apperrors.GetHTTPStatus(err) != 404 {
			t.Fatalf("status = %d", apperrors.GetHTTPStatus(err))
		}
	})
	t.Run("unknown code", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		code, _, _ := newInviteCode()
		_, err := fx.svc.Accept(ctx, code, "newbie", invitePassword)
		wantCode(t, err, apperrors.CodeInviteInvalid)
	})
	t.Run("expired", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		later := fx.now.Add(25 * time.Hour)
		fx.svc.now = func() time.Time { return later }
		_, err := fx.svc.Accept(ctx, created.Code, "newbie", invitePassword)
		wantCode(t, err, apperrors.CodeInviteExpired)
	})
	t.Run("revoked", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		if err := fx.svc.Revoke(ctx, modActor(), created.Invite.ID); err != nil {
			t.Fatal(err)
		}
		_, err := fx.svc.Preview(ctx, created.Code)
		wantCode(t, err, apperrors.CodeInviteRevoked)
	})
	t.Run("role deleted", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		fx.repo.mu.Lock()
		fx.repo.invites[created.Invite.ID].Role = nil
		fx.repo.mu.Unlock()
		_, err := fx.svc.Preview(ctx, created.Code)
		wantCode(t, err, apperrors.CodeInviteInvalid)
		if apperrors.GetHTTPStatus(err) != 410 {
			t.Fatalf("status = %d", apperrors.GetHTTPStatus(err))
		}
	})
	t.Run("inviter lost invites:create", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		fx.rbacFx.setOverrides(10, data.UserPermissionOverride{UserID: 10, PermissionID: fxInvCreate, Effect: data.PermissionEffectDeny})
		fx.rbac.InvalidateUser(10)
		_, err := fx.svc.Accept(ctx, created.Code, "newbie", invitePassword)
		wantCode(t, err, apperrors.CodeInviteInvalid)
	})
	t.Run("inviter lost what the role gives", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		fx.rbacFx.setOverrides(10, data.UserPermissionOverride{UserID: 10, PermissionID: fxSize, Effect: data.PermissionEffectDeny})
		fx.rbac.InvalidateUser(10)
		_, err := fx.svc.Accept(ctx, created.Code, "newbie", invitePassword)
		wantCode(t, err, apperrors.CodeInviteInvalid)
	})
	t.Run("disabled", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		fx.svc.cfg.Enabled = false
		_, err := fx.svc.Preview(ctx, created.Code)
		wantCode(t, err, apperrors.CodeInvitesDisabled)
	})
	t.Run("username taken, then free", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		_, err := fx.svc.Accept(ctx, created.Code, "taken", invitePassword)
		wantCode(t, err, apperrors.CodeUsernameTaken)
		// the use was not consumed
		if _, err := fx.svc.Accept(ctx, created.Code, "free", invitePassword); err != nil {
			t.Fatalf("second try: %v", err)
		}
	})
	t.Run("weak password and bad username", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		created := createAsMod(t, fx, validCreate())
		_, err := fx.svc.Accept(ctx, created.Code, "newbie", "short")
		wantCode(t, err, apperrors.CodeValidation)
		_, err = fx.svc.Accept(ctx, created.Code, "no/slash", invitePassword)
		wantCode(t, err, apperrors.CodeValidation)
	})
	t.Run("preset username wins", func(t *testing.T) {
		fx := newInviteFixture(t, defaultInvitesConfig())
		in := validCreate()
		in.Username = "chosen"
		in.AutoFriend = boolPtr(false)
		created := createAsMod(t, fx, in)
		user, err := fx.svc.Accept(ctx, created.Code, "ignored", invitePassword)
		if err != nil || user.Username != "chosen" {
			t.Fatalf("user = %+v, %v", user, err)
		}
		if len(fx.friends.pairs) != 0 {
			t.Fatal("friends made although the invite said no")
		}
	})
}

// TestInviteAccept_ConcurrentLastUses: many sign-ups at once on a 3-use invite create
// exactly 3 accounts (the repository serializes the redemptions).
func TestInviteAccept_ConcurrentLastUses(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	in := validCreate()
	in.MaxUses = intPtr(3)
	created := createAsMod(t, fx, in)

	const attempts = 12
	var ok, usedUp atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := fx.svc.Accept(context.Background(), created.Code, "racer"+string(rune('a'+i)), invitePassword)
			switch {
			case err == nil:
				ok.Add(1)
			case apperrors.GetCode(err) == apperrors.CodeInviteUsedUp:
				usedUp.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if ok.Load() != 3 || usedUp.Load() != attempts-3 {
		t.Fatalf("accepted %d, used up %d", ok.Load(), usedUp.Load())
	}
	inv, _ := fx.repo.GetByID(context.Background(), created.Invite.ID)
	if inv.Uses != 3 {
		t.Fatalf("uses = %d", inv.Uses)
	}
}

func TestInviteManagement_Ownership(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	ctx := context.Background()
	created := createAsMod(t, fx, validCreate())
	other := NewUserAccess(20, "moderator", false, PermInvitesCreate)
	manager := NewUserAccess(30, "user", false, PermInvitesManageAll)

	if err := fx.svc.Revoke(ctx, other, created.Invite.ID); !apperrors.IsNotFound(err) {
		t.Fatalf("revoke by another creator: %v", err)
	}
	if err := fx.svc.Delete(ctx, other, created.Invite.ID); !apperrors.IsNotFound(err) {
		t.Fatalf("delete by another creator: %v", err)
	}
	if _, err := fx.svc.List(ctx, other, InviteScopeAll, 1, 20); !apperrors.IsForbidden(err) {
		t.Fatalf("list all without invites:manage_all: %v", err)
	}
	page, err := fx.svc.List(ctx, other, InviteScopeMine, 1, 20)
	if err != nil || len(page.Invites) != 0 {
		t.Fatalf("other's own list = %+v, %v", page, err)
	}
	page, err = fx.svc.List(ctx, manager, InviteScopeAll, 1, 20)
	if err != nil || len(page.Invites) != 1 {
		t.Fatalf("manager list = %+v, %v", page, err)
	}
	if _, err := fx.svc.List(ctx, manager, "bogus", 1, 20); !apperrors.IsValidation(err) {
		t.Fatalf("bad scope: %v", err)
	}
	if err := fx.svc.Revoke(ctx, manager, created.Invite.ID); err != nil {
		t.Fatalf("revoke by a manager: %v", err)
	}
	// idempotent
	if err := fx.svc.Revoke(ctx, manager, created.Invite.ID); err != nil {
		t.Fatalf("revoke again: %v", err)
	}
	inv, _ := fx.repo.GetByID(ctx, created.Invite.ID)
	if inv.RevokedBy == nil || *inv.RevokedBy != 30 {
		t.Fatalf("revoked by = %v", inv.RevokedBy)
	}
	if err := fx.svc.Delete(ctx, manager, created.Invite.ID); err != nil {
		t.Fatalf("delete by a manager: %v", err)
	}
	if _, err := fx.repo.GetByID(ctx, created.Invite.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("invite still there: %v", err)
	}
	if err := fx.svc.Delete(ctx, manager, created.Invite.ID); !apperrors.IsNotFound(err) {
		t.Fatalf("delete unknown: %v", err)
	}
}

func TestInviteOptions(t *testing.T) {
	fx := newInviteFixture(t, defaultInvitesConfig())
	ctx := context.Background()

	opts, err := fx.svc.Options(ctx, modActor(PermFilesViewSize))
	if err != nil {
		t.Fatal(err)
	}
	if !opts.CanCreate || opts.CanGrantRoles || len(opts.Roles) != 1 || opts.Roles[0].Name != "user" || len(opts.Permissions) != 0 {
		t.Fatalf("plain inviter options = %+v", opts)
	}
	if opts.MaxUses != 25 || opts.MaxExpirySeconds != int64(30*24*time.Hour/time.Second) {
		t.Fatalf("limits = %+v", opts)
	}

	opts, err = fx.svc.Options(ctx, modActor(PermInvitesGrantRoles, PermInvitesGrantPerms))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, r := range opts.Roles {
		names[r.Name] = true
	}
	// user grants files:view_size (not held), child inherits it but nofile denies it
	if names["admin"] || names["user"] || !names["moderator"] || !names["nofile"] || !names["child"] {
		t.Fatalf("grantable roles = %+v", opts.Roles)
	}
	canAllow := map[string]bool{}
	for _, p := range opts.Permissions {
		canAllow[p.Name] = p.CanAllow
	}
	if !canAllow[PermScenesView] || canAllow[PermScenesEdit] {
		t.Fatalf("permissions = %+v", opts.Permissions)
	}

	opts, err = fx.svc.Options(ctx, NewUserAccess(2, "user", false, PermScenesView))
	if err != nil || opts.CanCreate || len(opts.Roles) != 0 {
		t.Fatalf("non-inviter options = %+v, %v", opts, err)
	}
}

func TestValidateUsername(t *testing.T) {
	for name, ok := range map[string]bool{
		"ab": false, "abc": true, "Jean.Luc_9-x": true, "émilie": true, "a b": false, "a/b": false,
		"x@y": false, string(make([]rune, 65)): false,
	} {
		if err := ValidateUsername(name); (err == nil) != ok {
			t.Errorf("ValidateUsername(%q) = %v, want ok=%v", name, err, ok)
		}
	}
}
