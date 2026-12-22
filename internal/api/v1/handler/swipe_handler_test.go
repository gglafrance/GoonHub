package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/swipe"
)

type swipeAllowAll struct{}

func (swipeAllowAll) ResolveUser(uint) (*core.UserAccess, error) { return nil, nil }
func (swipeAllowAll) UserHasPermission(uint, string) bool        { return true }

func newSwipeTestRouter(t *testing.T, perms ...string) (*gin.Engine, *mocks.MockSwipeRepository, *core.EventBus) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repo := mocks.NewMockSwipeRepository(gomock.NewController(t))
	settings := data.DefaultSwipeSettings()
	repo.EXPECT().GetSettings().Return(&settings, nil).AnyTimes()
	bus := core.NewEventBus(zap.NewNop())
	h := NewSwipeHandler(swipe.NewService(repo, nil, nil, swipeAllowAll{}, bus, nil, zap.NewNop()))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 1, Username: "alice"})
		middleware.SetAccess(c, core.NewUserAccess(1, "user", false, perms...))
		c.Next()
	})
	h.RegisterSwipeRoutes(r.Group(""), middleware.RequirePermission)
	return r, repo, bus
}

func doSwipe(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestSwipeHandler_Permissions(t *testing.T) {
	id := uuid.NewString()
	for _, tt := range []struct {
		name, method, path string
		perms              []string
	}{
		{"no swipe:use", "GET", "/swipe/sessions", []string{core.PermScenesView}},
		{"no scenes:view", "GET", "/swipe/sessions/" + id + "/deck", []string{core.PermSwipeUse}},
		{"no swipe:create", "POST", "/swipe/sessions", []string{core.PermSwipeUse, core.PermScenesView}},
		{"no swipe:invite", "POST", "/swipe/sessions/" + id + "/participants", []string{core.PermSwipeUse, core.PermScenesView, core.PermSwipeCreate}},
		{"no swipe:configure", "PUT", "/admin/swipe-settings", []string{core.PermSwipeUse, core.PermScenesView, core.PermSwipeCreate, core.PermSwipeInvite}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, _ := newSwipeTestRouter(t, tt.perms...)
			if w := doSwipe(r, tt.method, tt.path, "{}"); w.Code != http.StatusForbidden {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestSwipeHandler_Vote(t *testing.T) {
	r, repo, bus := newSwipeTestRouter(t, core.PermSwipeUse, core.PermScenesView)
	id := uuid.New()
	path := "/swipe/sessions/" + id.String() + "/votes/7"
	now := time.Now()
	sess := &data.SwipeSession{ID: 5, UUID: id, CreatorID: 1, Status: data.SwipeSessionActive, ExpiresAt: now.Add(time.Hour)}
	repo.EXPECT().Get(id).Return(sess, nil).AnyTimes()
	repo.EXPECT().Member(uint(5), uint(1)).Return(&data.SwipeParticipant{Status: data.SwipeMemberJoined}, nil).AnyTimes()
	repo.EXPECT().Members([]uint{5}).Return(map[uint][]data.SwipeMember{5: {
		{UserID: 1, Status: data.SwipeMemberJoined}, {UserID: 2, Status: data.SwipeMemberJoined}, {UserID: 3, Status: data.SwipeMemberInvited}}}, nil).AnyTimes()
	repo.EXPECT().Progress([]uint{5}).Return(map[uint]data.SwipeProgress{5: {Total: 10, Voted: map[uint]int{1: 4}}}, nil).AnyTimes()

	for _, body := range []string{`{"vote":"maybe"}`, `{}`, `{"vote":0}`, `nope`} {
		if w := doSwipe(r, "PUT", path, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, w.Code)
		}
	}

	_, bob := bus.SubscribeUser(2)
	_, carol := bus.SubscribeUser(3)
	repo.EXPECT().Vote(uint(5), uint(1), uint(7), data.SwipeVoteNo, gomock.Any()).Return(&data.SwipeVoteResult{Changed: true}, nil)
	w := doSwipe(r, "PUT", path, `{"vote":"no"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	// bob learns that alice moved on by one card: not which one, not how she voted
	select {
	case ev := <-bob:
		raw, _ := json.Marshal(ev)
		want := `{"type":"swipe:progress","scene_id":0,"data":{"session_id":"` + id.String() + `","user_id":1,"voted":4,"total":10}}`
		if string(raw) != want {
			t.Errorf("event of a refusal = %s, want %s", raw, want)
		}
	case <-time.After(time.Second):
		t.Error("no progress event")
	}
	select {
	case ev := <-carol:
		t.Errorf("an invited user who has not joined got %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}

	repo.EXPECT().Vote(uint(5), uint(1), uint(7), data.SwipeVoteYes, gomock.Any()).Return(nil, data.ErrSwipeAlreadyVoted)
	if w := doSwipe(r, "PUT", path, `{"vote":"yes"}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "SWIPE_ALREADY_VOTED") {
		t.Errorf("other vote: %d %s", w.Code, w.Body.String())
	}
}

// swipe:* events are personal: delivered to their user only, a broadcast is dropped.
func TestSSESwipeEventsAreTargeted(t *testing.T) {
	owner := core.NewUserAccess(3, "user", false, core.PermSwipeUse)
	other := core.NewUserAccess(4, "admin", true)
	for _, kind := range []string{swipe.EventInvited, swipe.EventInvitations, swipe.EventMatch, swipe.EventProgress, swipe.EventSession, swipe.EventRemoved} {
		event := core.SceneEvent{Type: kind, UserID: 3, Data: map[string]any{"session_id": "x"}}
		if got, ok := eventForUser(event, owner); !ok || got.Data == nil {
			t.Errorf("%s: the user did not get their event with its data", kind)
		}
		if _, ok := eventForUser(event, other); ok {
			t.Errorf("%s: another user (even a superuser) got the event", kind)
		}
		if _, ok := eventForUser(core.SceneEvent{Type: kind}, other); ok {
			t.Errorf("%s: a broadcast was sent", kind)
		}
	}
}
