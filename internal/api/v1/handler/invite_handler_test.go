package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

// inviteHandlerFixture wires an InviteHandler on a real InviteService and RBACService, with
// mocked repositories. The inviter is user 10 (role "inviter": scenes:view and
// invites:create); the default role "user" grants scenes:view.
type inviteHandlerFixture struct {
	repo     *mocks.MockInviteRepository
	userRepo *mocks.MockUserRepository
	handler  *InviteHandler
}

func newInviteHandlerFixture(t *testing.T, limiter *middleware.IPRateLimiter) *inviteHandlerFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	roleRepo := mocks.NewMockRoleRepository(ctrl)
	permRepo := mocks.NewMockPermissionRepository(ctrl)
	userRepo := mocks.NewMockUserRepository(ctrl)
	roleRepo.EXPECT().LoadGraph().Return(&data.RBACGraph{
		Roles: []data.Role{
			{ID: 1, Name: "admin", IsSuperuser: true},
			{ID: 2, Name: "user"},
			{ID: 3, Name: "inviter"},
		},
		Settings: []data.RolePermission{
			{RoleID: 2, PermissionID: 1, Effect: data.PermissionEffectAllow},
			{RoleID: 3, PermissionID: 1, Effect: data.PermissionEffectAllow},
			{RoleID: 3, PermissionID: 2, Effect: data.PermissionEffectAllow},
		},
	}, nil).AnyTimes()
	permRepo.EXPECT().List().Return([]data.Permission{
		{ID: 1, Name: core.PermScenesView},
		{ID: 2, Name: core.PermInvitesCreate},
		{ID: 3, Name: core.PermInvitesManageAll},
	}, nil).AnyTimes()
	permRepo.EXPECT().ListUserOverrides(gomock.Any()).Return(nil, nil).AnyTimes()
	userRepo.EXPECT().GetByID(uint(10)).Return(&data.User{ID: 10, Username: "inviter", Role: "inviter"}, nil).AnyTimes()
	rbac, err := core.NewRBACService(roleRepo, permRepo, userRepo, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	repo := mocks.NewMockInviteRepository(ctrl)
	cfg := config.InvitesConfig{Enabled: true, DefaultRole: "user", MaxUses: 25, MaxExpiry: 30 * 24 * time.Hour, MaxActivePerUser: 20}
	svc := core.NewInviteService(repo, rbac, nil, core.NewEventBus(zap.NewNop()), cfg, zap.NewNop())
	authService, err := core.NewAuthService(userRepo, mocks.NewMockRevokedTokenRepository(ctrl), strings.Repeat("k", 32), time.Hour, 5, time.Minute, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	auth := NewAuthHandlerWithConfig(authService, nil, time.Hour, false)
	if limiter == nil {
		limiter = middleware.NewIPRateLimiter(rate.Inf, 1)
	}
	return &inviteHandlerFixture{repo: repo, userRepo: userRepo, handler: NewInviteHandler(svc, auth, limiter, zap.NewNop(), 100)}
}

// router mounts the routes as routes.go does; the signed-in user is user 10 with perms.
func (f *inviteHandlerFixture) router(perms ...string) *gin.Engine {
	r := gin.New()
	h := f.handler
	public := r.Group("/invite-links", h.RateLimit())
	public.GET("/:code", h.Preview)
	public.POST("/:code/accept", h.Accept)
	protected := r.Group("")
	protected.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 10, Role: "inviter"})
		middleware.SetAccess(c, core.NewUserAccess(10, "inviter", false, perms...))
		c.Next()
	})
	inv := protected.Group("/invites", middleware.RequireAnyPermission(core.PermInvitesCreate, core.PermInvitesManageAll))
	inv.GET("", h.List)
	inv.GET("/options", h.Options)
	inv.POST("", middleware.RequirePermission(core.PermInvitesCreate), h.Create)
	inv.POST("/:id/revoke", h.Revoke)
	inv.DELETE("/:id", h.Delete)
	return r
}

func doInviteJSON(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func inviteErrorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", w.Body.String(), err)
	}
	return body.Code
}

// testInviteCode has the shape of a generated code (43 base64url characters).
var testInviteCode = strings.Repeat("A", 43)

func activeInvite() *data.Invite {
	role := "user"
	one := 1
	return &data.Invite{ID: 7, CreatedBy: 10, Role: &role, MaxUses: &one, AutoFriend: true, Permissions: data.InvitePermissions{}}
}

func TestInviteHandler_Preview(t *testing.T) {
	f := newInviteHandlerFixture(t, nil)
	r := f.router()

	w := doInviteJSON(r, http.MethodGet, "/invite-links/not-a-code", "")
	if w.Code != http.StatusNotFound || inviteErrorCode(t, w) != apperrors.CodeInviteInvalid {
		t.Fatalf("bad shape: %d %s", w.Code, w.Body.String())
	}

	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	w = doInviteJSON(r, http.MethodGet, "/invite-links/"+testInviteCode, "")
	if w.Code != http.StatusNotFound || inviteErrorCode(t, w) != apperrors.CodeInviteInvalid {
		t.Fatalf("unknown: %d %s", w.Code, w.Body.String())
	}

	expired := activeInvite()
	past := time.Now().Add(-time.Hour)
	expired.ExpiresAt = &past
	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(expired, nil)
	w = doInviteJSON(r, http.MethodGet, "/invite-links/"+testInviteCode, "")
	if w.Code != http.StatusGone || inviteErrorCode(t, w) != apperrors.CodeInviteExpired {
		t.Fatalf("expired: %d %s", w.Code, w.Body.String())
	}

	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(activeInvite(), nil)
	f.repo.EXPECT().UserCard(gomock.Any(), uint(10)).Return(&data.SocialUser{ID: 10, Username: "inviter", DisplayName: "The Inviter"}, nil)
	w = doInviteJSON(r, http.MethodGet, "/invite-links/"+testInviteCode, "")
	if w.Code != http.StatusOK {
		t.Fatalf("active: %d %s", w.Code, w.Body.String())
	}
	var preview core.InvitePreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Inviter.Username != "inviter" || preview.Inviter.DisplayName != "The Inviter" || !preview.AutoFriend || preview.PasswordPolicy.MinLength != core.MinPasswordLength {
		t.Fatalf("preview = %+v", preview)
	}
	if strings.Contains(w.Body.String(), "hash") || strings.Contains(w.Body.String(), "role") {
		t.Fatalf("preview leaks invite internals: %s", w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the preview must not be cached")
	}
}

func TestInviteHandler_Accept(t *testing.T) {
	f := newInviteHandlerFixture(t, nil)
	r := f.router()

	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(activeInvite(), nil)
	f.repo.EXPECT().Redeem(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, in data.RedeemInviteInput) (*data.User, *data.Invite, error) {
		if in.InviteID != 7 || in.Username != "newbie" || in.PasswordHash == "" || in.PasswordHash == "SecurePass123" {
			t.Errorf("redeem input = %+v", in)
		}
		inv := activeInvite()
		inv.Uses = 1
		return &data.User{ID: 42, Username: in.Username, Role: "user"}, inv, nil
	})
	f.repo.EXPECT().UserCard(gomock.Any(), uint(10)).Return(&data.SocialUser{ID: 10, Username: "inviter"}, nil).AnyTimes()
	f.userRepo.EXPECT().UpdateLastLogin(uint(42)).Return(nil)
	w := doInviteJSON(r, http.MethodPost, "/invite-links/"+testInviteCode+"/accept", `{"username":"newbie","password":"SecurePass123"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("accept: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Set-Cookie"), AuthCookieName+"=") || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatalf("no session cookie: %q", w.Header().Get("Set-Cookie"))
	}
	if strings.Contains(w.Body.String(), "token") {
		t.Fatal("the token must only be in the cookie")
	}

	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(activeInvite(), nil)
	f.repo.EXPECT().Redeem(gomock.Any(), gomock.Any()).Return(nil, nil, data.ErrUsernameTaken)
	w = doInviteJSON(r, http.MethodPost, "/invite-links/"+testInviteCode+"/accept", `{"username":"taken","password":"SecurePass123"}`)
	if w.Code != http.StatusConflict || inviteErrorCode(t, w) != apperrors.CodeUsernameTaken {
		t.Fatalf("taken: %d %s", w.Code, w.Body.String())
	}

	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(activeInvite(), nil)
	w = doInviteJSON(r, http.MethodPost, "/invite-links/"+testInviteCode+"/accept", `{"username":"newbie","password":"weak"}`)
	if w.Code != http.StatusBadRequest || inviteErrorCode(t, w) != apperrors.CodeValidation {
		t.Fatalf("weak password: %d %s", w.Code, w.Body.String())
	}

	// the last use taken meanwhile: refused by the repository under its lock
	f.repo.EXPECT().GetByCodeHash(gomock.Any(), gomock.Any()).Return(activeInvite(), nil)
	f.repo.EXPECT().Redeem(gomock.Any(), gomock.Any()).Return(nil, nil, data.ErrInviteUsedUp)
	w = doInviteJSON(r, http.MethodPost, "/invite-links/"+testInviteCode+"/accept", `{"username":"late","password":"SecurePass123"}`)
	if w.Code != http.StatusGone || inviteErrorCode(t, w) != apperrors.CodeInviteUsedUp {
		t.Fatalf("used up: %d %s", w.Code, w.Body.String())
	}
}

func TestInviteHandler_PublicRateLimit(t *testing.T) {
	f := newInviteHandlerFixture(t, middleware.NewIPRateLimiter(rate.Every(time.Hour), 2))
	r := f.router()
	for i := 0; i < 2; i++ {
		if w := doInviteJSON(r, http.MethodGet, "/invite-links/x", ""); w.Code != http.StatusNotFound {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	if w := doInviteJSON(r, http.MethodGet, "/invite-links/x", ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("third request: %d", w.Code)
	}
}

func TestInviteHandler_Management(t *testing.T) {
	f := newInviteHandlerFixture(t, nil)

	// no invite permission at all
	if w := doInviteJSON(f.router(core.PermScenesView), http.MethodGet, "/invites", ""); w.Code != http.StatusForbidden {
		t.Fatalf("list without permission: %d", w.Code)
	}
	// manage_all only: cannot create
	if w := doInviteJSON(f.router(core.PermInvitesManageAll), http.MethodPost, "/invites", `{}`); w.Code != http.StatusForbidden {
		t.Fatalf("create without invites:create: %d", w.Code)
	}
	r := f.router(core.PermScenesView, core.PermInvitesCreate)
	if w := doInviteJSON(r, http.MethodGet, "/invites?scope=all", ""); w.Code != http.StatusForbidden {
		t.Fatalf("list all without invites:manage_all: %d", w.Code)
	}
	if w := doInviteJSON(r, http.MethodPost, "/invites", `{"max_uses":1,"expires_in":-5}`); w.Code != http.StatusBadRequest {
		t.Fatalf("negative expiry: %d", w.Code)
	}
	if w := doInviteJSON(r, http.MethodPost, "/invites/abc/revoke", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", w.Code)
	}

	f.repo.EXPECT().CountActiveByCreator(gomock.Any(), uint(10), gomock.Any()).Return(int64(0), nil)
	f.repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, inv *data.Invite) error {
		if inv.Role == nil || *inv.Role != "user" || inv.MaxUses == nil || *inv.MaxUses != 3 || inv.ExpiresAt == nil || inv.Note == nil || *inv.Note != "for Bob" {
			t.Errorf("created invite = %+v", inv)
		}
		inv.ID = 5
		return nil
	})
	f.repo.EXPECT().UserCard(gomock.Any(), uint(10)).Return(&data.SocialUser{ID: 10, Username: "inviter"}, nil)
	w := doInviteJSON(r, http.MethodPost, "/invites", `{"max_uses":3,"expires_in":86400,"note":" for Bob "}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Code   string          `json:"code"`
		Invite core.InviteView `json:"invite"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Code) != 43 || created.Invite.ID != 5 || created.Invite.CodePrefix != created.Code[:6] || created.Invite.Status != core.InviteStatusActive {
		t.Fatalf("created = %+v", created)
	}

	f.repo.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, filter data.InviteListFilter) ([]data.InviteRow, int64, error) {
		if filter.CreatedBy == nil || *filter.CreatedBy != 10 {
			t.Errorf("mine must filter on the user: %+v", filter)
		}
		return []data.InviteRow{{Invite: *activeInvite(), CreatorUsername: "inviter"}}, 1, nil
	})
	f.repo.EXPECT().ListAccounts(gomock.Any(), []uint{7}).Return([]data.InviteAccount{{InviteID: 7, UserID: 42, Username: "newbie"}}, nil)
	w = doInviteJSON(r, http.MethodGet, "/invites", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"newbie"`) || strings.Contains(w.Body.String(), "code_hash") {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}

	// someone else's invite is not found
	other := activeInvite()
	other.CreatedBy = 99
	f.repo.EXPECT().GetByID(gomock.Any(), uint(7)).Return(other, nil)
	if w := doInviteJSON(r, http.MethodDelete, "/invites/7", ""); w.Code != http.StatusNotFound {
		t.Fatalf("delete another's invite: %d", w.Code)
	}
}
