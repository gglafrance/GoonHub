package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// sessionRouter serves the session routes for a signed-in user (payload and access set as
// the auth middleware does).
func sessionRouter(h *SessionHandler, payload *core.UserPayload, access *core.UserAccess) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", payload)
		middleware.SetAccess(c, access)
		c.Next()
	})
	r.GET("/auth/sessions", h.ListOwn)
	r.DELETE("/auth/sessions/:id", h.RevokeOwn)
	r.POST("/auth/sessions/revoke-others", h.RevokeOthers)
	r.GET("/admin/sessions", h.AdminList)
	r.POST("/admin/sessions/revoke-everyone", h.RevokeEveryone)
	return r
}

func TestSessionHandlers(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockSessionRepository(ctrl)
	svc := core.NewSessionService(repo, nil, nil, nil, nil, core.SessionConfig{}, zap.NewNop())
	h := NewSessionHandler(svc, true)

	current := uuid.New()
	other := uuid.New()
	now := time.Now()
	payload := &core.UserPayload{UserID: 1, Username: "alice", SessionID: current.String()}
	access := core.NewUserAccess(1, "user", false, core.PermSessionsViewOwn, core.PermSessionsRevokeOwn)
	r := sessionRouter(h, payload, access)

	rows := []data.UserSessionWithUser{
		{UserSession: data.UserSession{ID: 1, PublicID: current, UserID: 1, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
			UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Gecko/20100101 Firefox/133.0", IPAddress: "10.0.0.1"}, Username: "alice"},
		{UserSession: data.UserSession{ID: 2, PublicID: other, UserID: 1, LastSeenAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), Legacy: true}, Username: "alice"},
	}
	repo.EXPECT().ListActive(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, f data.SessionListFilter) ([]data.UserSessionWithUser, int64, error) {
		if f.UserID != 1 || f.Limit != 0 {
			t.Errorf("own list filter: %+v", f)
		}
		return rows, 2, nil
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/sessions", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	var list struct {
		Sessions []map[string]any `json:"sessions"`
		Current  string           `json:"current_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Sessions) != 2 || list.Current != current.String() || list.Sessions[0]["current"] != true ||
		list.Sessions[0]["device"] != "Firefox on Linux" || list.Sessions[1]["legacy"] != true || list.Sessions[1]["current"] != false {
		t.Fatalf("list: %s", w.Body.String())
	}
	if _, ok := list.Sessions[0]["username"]; ok {
		t.Fatalf("own list carries no username: %s", w.Body.String())
	}

	// revoking another device keeps the cookie
	repo.EXPECT().GetByPublicID(gomock.Any(), other).Return(&rows[1].UserSession, nil)
	repo.EXPECT().Revoke(gomock.Any(), data.SessionSelector{IDs: []uint{2}}, core.SessionRevokeByUser, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 2, PublicID: other, UserID: 1}}, nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/auth/sessions/"+other.String(), nil))
	if w.Code != http.StatusOK || strings.Contains(w.Header().Get("Set-Cookie"), AuthCookieName) {
		t.Fatalf("revoke other: %d %s %q", w.Code, w.Body.String(), w.Header().Get("Set-Cookie"))
	}

	// revoking the current one clears the cookie
	repo.EXPECT().GetByPublicID(gomock.Any(), current).Return(&rows[0].UserSession, nil)
	repo.EXPECT().Revoke(gomock.Any(), gomock.Any(), core.SessionRevokeByUser, gomock.Any(), gomock.Any()).
		Return([]data.RevokedSession{{ID: 1, PublicID: current, UserID: 1}}, nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/auth/sessions/"+current.String(), nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Set-Cookie"), AuthCookieName+"=;") {
		t.Fatalf("revoke current: %d %s %q", w.Code, w.Body.String(), w.Header().Get("Set-Cookie"))
	}

	// an unknown session is 404
	unknown := uuid.New()
	repo.EXPECT().GetByPublicID(gomock.Any(), unknown).Return(nil, gorm.ErrRecordNotFound)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/auth/sessions/"+unknown.String(), nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown session: %d %s", w.Code, w.Body.String())
	}

	// revoke-everyone needs the confirmation
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/sessions/revoke-everyone", strings.NewReader(`{}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("revoke everyone without confirmation: %d", w.Code)
	}

	// admin list: bad user_id refused
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/sessions?user_id=abc", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad user_id: %d", w.Code)
	}
	repo.EXPECT().ListActive(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, f data.SessionListFilter) ([]data.UserSessionWithUser, int64, error) {
		if f.UserID != 3 || f.Limit != 1000 {
			t.Errorf("admin list filter: %+v", f)
		}
		return rows[:1], 1, nil
	})
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/sessions?user_id=3&limit=5000", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"username":"alice"`) || !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatalf("admin list: %d %s", w.Code, w.Body.String())
	}
}
