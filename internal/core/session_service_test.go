package core

import (
	"context"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const testUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0"

// testClock is a settable clock for the session service.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeSessionRBAC applies the delegation rule on superuser accounts.
type fakeSessionRBAC struct {
	superRoles []string
}

func (f fakeSessionRBAC) CheckManageableUser(actor *UserAccess, target *data.User, _ bool) error {
	if actor.Superuser {
		return nil
	}
	for _, r := range f.superRoles {
		if target.Role == r {
			return apperrors.NewForbiddenError("only a superuser can manage a superuser account")
		}
	}
	return nil
}

func (f fakeSessionRBAC) SuperuserRoleNames() []string { return f.superRoles }

type sessionFixture struct {
	auth     *AuthService
	sessions *SessionService
	repo     *mocks.MockSessionRepository
	revoked  *mocks.MockRevokedTokenRepository
	users    *mocks.MockUserRepository
	bus      *EventBus
	clock    *testClock
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	f := &sessionFixture{
		repo:    mocks.NewMockSessionRepository(ctrl),
		revoked: mocks.NewMockRevokedTokenRepository(ctrl),
		users:   mocks.NewMockUserRepository(ctrl),
		bus:     NewEventBus(zap.NewNop()),
		clock:   &testClock{now: time.Now()},
	}
	auth, err := NewAuthService(f.users, f.revoked, "01234567890123456789012345678901", 24*time.Hour, 5, 15*time.Minute, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	f.sessions = NewSessionService(f.repo, f.revoked, f.users, fakeSessionRBAC{superRoles: []string{"admin"}}, f.bus,
		SessionConfig{TouchInterval: 5 * time.Minute, CacheTTL: time.Minute, Retention: 24 * time.Hour}, zap.NewNop())
	f.sessions.now = f.clock.Now
	auth.SetSessions(f.sessions)
	f.auth = auth
	return f
}

// login signs alice in through the session tracking and returns the token and its session.
func (f *sessionFixture) login(t *testing.T, agents []string) (string, *data.UserSession) {
	t.Helper()
	user := &data.User{ID: 1, Username: "alice", Password: hashPassword(t, "correctpass"), Role: "user"}
	f.users.EXPECT().GetByUsername("alice").Return(user, nil)
	f.users.EXPECT().UpdateLastLogin(uint(1)).Return(nil)
	f.repo.EXPECT().ListUserAgents(gomock.Any(), uint(1)).Return(agents, nil)
	var created *data.UserSession
	f.repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, s *data.UserSession) error {
		s.ID = 10
		created = s
		return nil
	})
	token, _, err := f.auth.LoginFrom("alice", "correctpass", SessionClient{IP: "10.0.0.1", UserAgent: testUA})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return token, created
}

func nextEvent(t *testing.T, ch <-chan SceneEvent) SceneEvent {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(time.Second):
		t.Fatal("no event")
		return SceneEvent{}
	}
}

func TestSessionLoginCreatesSessionAndEvent(t *testing.T) {
	f := newSessionFixture(t)
	_, events := f.bus.Subscribe()

	token, created := f.login(t, []string{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148 Safari/604.1"})
	if created.UserID != 1 || created.IPAddress != "10.0.0.1" || created.UserAgent != testUA || created.PublicID == uuid.Nil {
		t.Fatalf("created session: %+v", created)
	}
	e := nextEvent(t, events)
	data := e.Data.(map[string]any)
	if e.Type != EventSessionCreated || data["new_device"] != true || data["device"] != "Firefox on Windows" || data["user_id"] != uint(1) {
		t.Fatalf("event: %+v", e)
	}

	// the token carries the session; the cached state answers without a query
	payload, err := f.auth.ValidateRequest(context.Background(), token, SessionClient{IP: "10.0.0.1", UserAgent: testUA})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if payload.SessionID != created.PublicID.String() {
		t.Fatalf("sid %q, want %s", payload.SessionID, created.PublicID)
	}
}

func TestSessionLoginKnownDevice(t *testing.T) {
	f := newSessionFixture(t)
	_, events := f.bus.Subscribe()
	f.login(t, []string{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:120.0) Gecko/20100101 Firefox/120.0"})
	if e := nextEvent(t, events); e.Data.(map[string]any)["new_device"] != false {
		t.Fatalf("same browser and system is not a new device: %+v", e)
	}
}

func TestSessionLastSeenThrottled(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	client := SessionClient{IP: "10.0.0.2", UserAgent: testUA}

	// within the touch interval: nothing queued, nothing written
	for i := 0; i < 5; i++ {
		if _, err := f.auth.ValidateRequest(context.Background(), token, client); err != nil {
			t.Fatal(err)
		}
	}
	f.sessions.Flush(context.Background())

	// past it (and past the cache TTL: the state is read again once)
	f.clock.Advance(6 * time.Minute)
	stored := *created
	f.repo.EXPECT().GetByPublicID(gomock.Any(), created.PublicID).Return(&stored, nil)
	for i := 0; i < 3; i++ {
		if _, err := f.auth.ValidateRequest(context.Background(), token, client); err != nil {
			t.Fatal(err)
		}
	}
	f.repo.EXPECT().Touch(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, touches []data.SessionTouch) error {
		if len(touches) != 1 || touches[0].ID != 10 || touches[0].IP != "10.0.0.2" || !touches[0].At.Equal(f.clock.Now()) {
			t.Errorf("touches: %+v", touches)
		}
		return nil
	})
	f.sessions.Flush(context.Background())
	// nothing left to save
	f.sessions.Flush(context.Background())
}

func TestSessionLastSeenShownBeforeSave(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	f.clock.Advance(30 * time.Second)
	if _, err := f.auth.ValidateRequest(context.Background(), token, SessionClient{}); err != nil {
		t.Fatal(err)
	}
	row := data.UserSessionWithUser{UserSession: *created, Username: "alice"}
	f.repo.EXPECT().ListActive(gomock.Any(), gomock.Any()).Return([]data.UserSessionWithUser{row}, int64(1), nil)
	views, err := f.sessions.ListOwn(context.Background(), 1, created.PublicID.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || !views[0].Current || !views[0].LastSeenAt.Equal(f.clock.Now()) || views[0].Label != "Firefox on Windows" || views[0].Username != "" {
		t.Fatalf("views: %+v", views)
	}
}

func TestSessionRevokeRejectsAndClosesConnections(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	_, events := f.bus.Subscribe()

	payload, err := f.auth.ValidateToken(token)
	if err != nil {
		t.Fatal(err)
	}
	closed, release := f.sessions.Watch(payload.SessionID)
	defer release()

	stored := *created
	f.repo.EXPECT().GetByPublicID(gomock.Any(), created.PublicID).Return(&stored, nil)
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{IDs: []uint{10}}, SessionRevokeByUser, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 10, PublicID: created.PublicID, UserID: 1}}, nil)
	if err := f.sessions.RevokeOwn(context.Background(), 1, payload.SessionID); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	select {
	case <-closed:
	default:
		t.Fatal("live connections of the revoked session not closed")
	}
	e := nextEvent(t, events)
	if e.Type != EventSessionRevoked || e.Data.(map[string]any)["reason"] != SessionRevokeByUser {
		t.Fatalf("event: %+v", e)
	}
	// refused on the next request, from memory (no query expected)
	if _, err := f.auth.ValidateToken(token); err == nil {
		t.Fatal("revoked session accepted")
	}
	// a connection opened afterwards is closed at once
	again, rel := f.sessions.Watch(payload.SessionID)
	defer rel()
	select {
	case <-again:
	default:
		t.Fatal("watch of a revoked session not closed")
	}
}

func TestSessionRevokeOwnOtherUsersSessionIsNotFound(t *testing.T) {
	f := newSessionFixture(t)
	other := &data.UserSession{ID: 3, PublicID: uuid.New(), UserID: 2, ExpiresAt: f.clock.Now().Add(time.Hour)}
	f.repo.EXPECT().GetByPublicID(gomock.Any(), other.PublicID).Return(other, nil)
	if err := f.sessions.RevokeOwn(context.Background(), 1, other.PublicID.String()); !apperrors.IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestSessionUnknownSIDRefusedAndCached(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	// the row disappears (deleted with SQL): after the cache TTL the token is refused, and the
	// refusal is cached too
	f.clock.Advance(2 * time.Minute)
	f.repo.EXPECT().GetByPublicID(gomock.Any(), created.PublicID).Return(nil, gorm.ErrRecordNotFound).Times(1)
	for i := 0; i < 3; i++ {
		if _, err := f.auth.ValidateToken(token); err == nil {
			t.Fatal("token of an unknown session accepted")
		}
	}
}

func TestSessionRevokedOutsideAPIAppliesAfterTTL(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	revokedAt := f.clock.Now()
	stored := *created
	stored.RevokedAt = &revokedAt
	f.clock.Advance(61 * time.Second)
	f.repo.EXPECT().GetByPublicID(gomock.Any(), created.PublicID).Return(&stored, nil)
	if _, err := f.auth.ValidateToken(token); err == nil {
		t.Fatal("session revoked in the database accepted after the cache TTL")
	}
}

// legacyToken issues a token without a session ID (before the session tracking).
func legacyToken(t *testing.T, f *sessionFixture) string {
	t.Helper()
	f.auth.sessions = nil
	defer func() { f.auth.sessions = f.sessions }()
	user := &data.User{ID: 1, Username: "alice", Role: "user"}
	token, err := f.auth.generateToken(user, SessionClient{})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestSessionLegacyTokenAdopted(t *testing.T) {
	f := newSessionFixture(t)
	token := legacyToken(t, f)
	hash := f.auth.hashToken(token)

	f.revoked.EXPECT().IsRevoked(hash).Return(false, nil)
	f.repo.EXPECT().GetByTokenHash(gomock.Any(), hash).Return(nil, gorm.ErrRecordNotFound)
	var adopted data.UserSession
	f.repo.EXPECT().AdoptLegacy(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, s *data.UserSession) (*data.UserSession, error) {
		if s.TokenHash == nil || *s.TokenHash != hash || !s.Legacy || s.UserID != 1 || s.IPAddress != "10.0.0.9" || s.UserAgent != testUA {
			t.Errorf("adopted: %+v", s)
		}
		adopted = *s
		adopted.ID = 42
		return &adopted, nil
	})

	payload, err := f.auth.ValidateRequest(context.Background(), token, SessionClient{IP: "10.0.0.9", UserAgent: testUA})
	if err != nil {
		t.Fatalf("legacy token refused: %v", err)
	}
	if payload.SessionID != adopted.PublicID.String() {
		t.Fatalf("sid %q, want %s", payload.SessionID, adopted.PublicID)
	}
	// cached: no more queries
	if _, err := f.auth.ValidateToken(token); err != nil {
		t.Fatal(err)
	}

	// revoking it (by its public ID) refuses the legacy token
	f.repo.EXPECT().Revoke(gomock.Any(), gomock.Any(), SessionRevokeByAdmin, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 42, PublicID: adopted.PublicID, UserID: 1}}, nil)
	f.users.EXPECT().GetByID(uint(1)).Return(&data.User{ID: 1, Role: "user"}, nil)
	f.repo.EXPECT().GetByPublicID(gomock.Any(), adopted.PublicID).Return(&adopted, nil)
	if err := f.sessions.AdminRevoke(context.Background(), NewUserAccess(9, "admin", true), adopted.PublicID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.ValidateToken(token); err == nil {
		t.Fatal("revoked legacy session accepted")
	}
}

func TestSessionLegacyTokenLoggedOutBefore(t *testing.T) {
	f := newSessionFixture(t)
	token := legacyToken(t, f)
	hash := f.auth.hashToken(token)
	f.revoked.EXPECT().IsRevoked(hash).Return(true, nil).Times(1)
	for i := 0; i < 2; i++ {
		if _, err := f.auth.ValidateToken(token); err == nil {
			t.Fatal("token in revoked_tokens accepted")
		}
	}
}

func TestSessionLogoutRevokesSession(t *testing.T) {
	f := newSessionFixture(t)
	token, created := f.login(t, nil)
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{IDs: []uint{10}, UserID: 1}, SessionRevokeLogout, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 10, PublicID: created.PublicID, UserID: 1}}, nil)
	// a token with a session is not written to revoked_tokens
	if err := f.auth.RevokeToken(token, "user logout"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.ValidateToken(token); err == nil {
		t.Fatal("logged out session accepted")
	}
}

func TestSessionRevokeEveryoneKeepsSuperusersForNonSuperuser(t *testing.T) {
	f := newSessionFixture(t)
	_, created := f.login(t, nil)
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{All: true, ExceptID: 10, ExceptRoles: []string{"admin"}}, SessionRevokeEveryone, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 11, PublicID: uuid.New(), UserID: 2}, {ID: 12, PublicID: uuid.New(), UserID: 3}}, nil)
	n, err := f.sessions.RevokeEveryone(context.Background(), NewUserAccess(1, "moderator", false, PermSessionsRevokeEveryone), created.PublicID.String())
	if err != nil || n != 2 {
		t.Fatalf("revoke everyone: %d %v", n, err)
	}
	// a superuser signs out the superusers too
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{All: true, ExceptID: 10}, SessionRevokeEveryone, gomock.Any(), gomock.Any()).Return(nil, nil)
	if _, err := f.sessions.RevokeEveryone(context.Background(), NewUserAccess(1, "admin", true), created.PublicID.String()); err != nil {
		t.Fatal(err)
	}
}

func TestSessionAdminRevokeSuperuserAccountForbidden(t *testing.T) {
	f := newSessionFixture(t)
	target := &data.UserSession{ID: 5, PublicID: uuid.New(), UserID: 7, ExpiresAt: f.clock.Now().Add(time.Hour)}
	f.repo.EXPECT().GetByPublicID(gomock.Any(), target.PublicID).Return(target, nil)
	f.users.EXPECT().GetByID(uint(7)).Return(&data.User{ID: 7, Role: "admin"}, nil)
	err := f.sessions.AdminRevoke(context.Background(), NewUserAccess(1, "moderator", false, PermSessionsRevokeAll), target.PublicID.String())
	if !apperrors.IsForbidden(err) {
		t.Fatalf("want forbidden, got %v", err)
	}

	f.users.EXPECT().GetByID(uint(7)).Return(&data.User{ID: 7, Role: "admin"}, nil)
	if _, err := f.sessions.AdminRevokeUser(context.Background(), NewUserAccess(1, "moderator", false), 7, ""); !apperrors.IsForbidden(err) {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestSessionAdminRevokeUserKeepsOwnCurrentSession(t *testing.T) {
	f := newSessionFixture(t)
	_, created := f.login(t, nil)
	f.users.EXPECT().GetByID(uint(1)).Return(&data.User{ID: 1, Role: "user"}, nil)
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{UserID: 1, ExceptID: 10}, SessionRevokeByAdmin, gomock.Any(), gomock.Any()).Return(nil, nil)
	if _, err := f.sessions.AdminRevokeUser(context.Background(), NewUserAccess(1, "admin", true), 1, created.PublicID.String()); err != nil {
		t.Fatal(err)
	}
	// another user: every session
	f.users.EXPECT().GetByID(uint(2)).Return(&data.User{ID: 2, Role: "user"}, nil)
	f.repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{UserID: 2}, SessionRevokeByAdmin, gomock.Any(), gomock.Any()).Return(nil, nil)
	if _, err := f.sessions.AdminRevokeUser(context.Background(), NewUserAccess(1, "admin", true), 2, created.PublicID.String()); err != nil {
		t.Fatal(err)
	}
}

func TestSessionCleanup(t *testing.T) {
	f := newSessionFixture(t)
	f.repo.EXPECT().DeleteStale(gomock.Any(), f.clock.Now().Add(-24*time.Hour)).Return(int64(3), nil)
	f.revoked.EXPECT().CleanupExpired().Return(nil)
	f.sessions.Cleanup(context.Background())
}

// recordingRevoker records the session revocations of the password changes.
type recordingRevoker struct {
	userID uint
	keep   string
	reason string
	calls  int
}

func (r *recordingRevoker) RevokeUserSessions(_ context.Context, userID uint, keep, reason string, _ uint) (int, error) {
	r.userID, r.keep, r.reason = userID, keep, reason
	r.calls++
	return 1, nil
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	ctrl := gomock.NewController(t)
	userRepo := mocks.NewMockUserRepository(ctrl)
	svc := NewSettingsService(nil, userRepo, zap.NewNop())
	rec := &recordingRevoker{}
	svc.SetSessions(rec)
	userRepo.EXPECT().GetByID(uint(5)).Return(&data.User{ID: 5, Password: hashPassword(t, "oldpass")}, nil)
	userRepo.EXPECT().UpdatePassword(uint(5), gomock.Any()).Return(nil)
	if err := svc.ChangePassword(5, "oldpass", "newpass", "current-sid"); err != nil {
		t.Fatal(err)
	}
	if rec.calls != 1 || rec.userID != 5 || rec.keep != "current-sid" || rec.reason != SessionRevokePasswordChanged {
		t.Fatalf("revocation: %+v", rec)
	}
	// a wrong current password revokes nothing
	userRepo.EXPECT().GetByID(uint(5)).Return(&data.User{ID: 5, Password: hashPassword(t, "oldpass")}, nil)
	if err := svc.ChangePassword(5, "bad", "newpass", "current-sid"); err == nil || rec.calls != 1 {
		t.Fatalf("wrong password: %v, calls %d", err, rec.calls)
	}
}

func TestAdminResetPasswordRevokesSessions(t *testing.T) {
	svc, userRepo, _ := newTestAdminService(t)
	rec := &recordingRevoker{}
	svc.SetSessions(rec)
	userRepo.EXPECT().GetByID(uint(5)).Return(&data.User{ID: 5, Username: "bob", Role: "user"}, nil)
	userRepo.EXPECT().UpdatePassword(uint(5), gomock.Any()).Return(nil)
	if err := svc.ResetUserPasswordKeeping(testSuperActor, 5, "NewPass12345!", "actor-sid"); err != nil {
		t.Fatal(err)
	}
	// another user's reset signs all of their sessions out
	if rec.calls != 1 || rec.userID != 5 || rec.keep != "" || rec.reason != SessionRevokePasswordReset {
		t.Fatalf("revocation: %+v", rec)
	}
}

func TestParseUserAgent(t *testing.T) {
	cases := []struct {
		ua, label, kind string
	}{
		{testUA, "Firefox on Windows", DeviceDesktop},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", "Edge on Windows", DeviceDesktop},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Safari/605.1.15", "Safari on macOS", DeviceDesktop},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1", "Safari on iPhone", DeviceMobile},
		{"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/120.0 Mobile/15E148 Safari/604.1", "Chrome on iPad", DeviceTablet},
		{"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", "Chrome on Android", DeviceMobile},
		{"Mozilla/5.0 (Linux; Android 13; SM-X700) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/23.0 Chrome/115.0.0.0 Safari/537.36", "Samsung Internet on Android", DeviceTablet},
		{"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0", "Opera on Linux", DeviceDesktop},
		{"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome on ChromeOS", DeviceDesktop},
		{"curl/8.5.0", "curl", DeviceUnknown},
		{"", "Unknown device", DeviceUnknown},
		{"something odd", "Unknown device", DeviceUnknown},
	}
	for _, c := range cases {
		got := ParseUserAgent(c.ua)
		if got.Label != c.label || got.Type != c.kind {
			t.Errorf("ParseUserAgent(%q) = %q %q, want %q %q", c.ua, got.Label, got.Type, c.label, c.kind)
		}
	}
}
