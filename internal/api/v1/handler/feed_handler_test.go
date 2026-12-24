package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/api/middleware"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

func newFeedTestRouter(t *testing.T, access *core.UserAccess) (*gin.Engine, *mocks.MockActivityRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockActivityRepository(ctrl)
	privacy := core.NewPrivacyService(mocks.NewMockPrivacyRepository(ctrl), mocks.NewMockSocialRepository(ctrl), zap.NewNop())
	svc := core.NewActivityService(repo, privacy, core.NewEventBus(zap.NewNop()), config.SocialConfig{}, zap.NewNop())
	h := NewFeedHandler(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if access != nil {
			middleware.SetAccess(c, access)
		}
		c.Next()
	})
	r.GET("/feed", h.Feed)
	r.GET("/feed/people", h.People)
	r.GET("/feed/unread", h.Unread)
	r.POST("/feed/seen", h.Seen)
	return r, repo
}

func doFeed(r *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	r.ServeHTTP(w, req)
	return w
}

func TestFeedHandler_RefusesBadParameters(t *testing.T) {
	r, _ := newFeedTestRouter(t, core.NewUserAccess(1, "user", false, core.PermFeedView))
	for _, path := range []string{"/feed?user_id=abc", "/feed?user_id=0", "/feed?limit=-1", "/feed?limit=x", "/feed?kinds=nope", "/feed?cursor=%25%25"} {
		if w := doFeed(r, http.MethodGet, path); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", path, w.Code)
		}
	}
}

func TestFeedHandler_NeedsASignedInUser(t *testing.T) {
	r, _ := newFeedTestRouter(t, nil)
	for _, path := range []string{"/feed", "/feed/people", "/feed/unread"} {
		if w := doFeed(r, http.MethodGet, path); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", path, w.Code)
		}
	}
}

func TestFeedHandler_EmptyFeedWithoutPeople(t *testing.T) {
	r, repo := newFeedTestRouter(t, core.NewUserAccess(1, "user", false, core.PermFeedView, core.PermScenesView))
	repo.EXPECT().FeedActorIDs(gomock.Any(), uint(1)).Return([]uint{}, nil)
	w := doFeed(r, http.MethodGet, "/feed")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Items      []any   `json:"items"`
		NextCursor *string `json:"next_cursor"`
		HasPeople  bool    `json:"has_people"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if body.Items == nil || len(body.Items) != 0 || body.NextCursor != nil || body.HasPeople {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestFeedHandler_Seen(t *testing.T) {
	r, repo := newFeedTestRouter(t, core.NewUserAccess(4, "user", false, core.PermFeedView))
	repo.EXPECT().MarkSeen(gomock.Any(), uint(4), gomock.AssignableToTypeOf(time.Time{})).Return(nil)
	if w := doFeed(r, http.MethodPost, "/feed/seen"); w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestFeedHandler_People(t *testing.T) {
	r, repo := newFeedTestRouter(t, core.NewUserAccess(1, "user", false, core.PermFeedView))
	repo.EXPECT().FeedActorIDs(gomock.Any(), uint(1)).Return([]uint{2, 3}, nil)
	repo.EXPECT().Users(gomock.Any(), []uint{2, 3}).Return(map[uint]data.SocialUser{
		2: {ID: 2, Username: "zed"}, 3: {ID: 3, Username: "Alex"},
	}, nil)
	w := doFeed(r, http.MethodGet, "/feed/people")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var body struct {
		Users []struct {
			Username string `json:"username"`
		} `json:"users"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Users) != 2 || body.Users[0].Username != "Alex" {
		t.Fatalf("users = %+v (sorted by name)", body.Users)
	}
}
