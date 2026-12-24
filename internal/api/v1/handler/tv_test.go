package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// tvRouter serves the TV routes to a user, on a mocked repository.
func tvRouter(t *testing.T, settings string, access *core.UserAccess) (*gin.Engine, *mocks.MockTVRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repo := mocks.NewMockTVRepository(gomock.NewController(t))
	repo.EXPECT().GetSettings().Return([]byte(settings), nil).AnyTimes()
	r := gin.New()
	r.Use(func(c *gin.Context) { middleware.SetAccess(c, access) })
	NewTVHandler(core.NewTVService(core.TVServiceDeps{Repo: repo})).RegisterRoutes(r.Group("/api/v1"))
	return r, repo
}

func tvCall(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestTVHandler_Off(t *testing.T) {
	r, _ := tvRouter(t, `{}`, core.NewUserAccess(5, "user", false, core.PermTVWatch, core.PermScenesView, core.PermTVPersonal))
	if w := tvCall(r, http.MethodGet, "/tv/status", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
	for _, call := range [][3]string{
		{http.MethodGet, "/tv/channels", ""}, {http.MethodGet, "/tv/channels/1", ""}, {http.MethodGet, "/tv/guide", ""},
		{http.MethodPost, "/tv/channels/1/heartbeat", `{"tab_id":"x"}`}, {http.MethodPost, "/tv/channels/1/watch", `{"scene_id":1}`},
		{http.MethodGet, "/tv/channels/1/chat", ""},
		{http.MethodGet, "/tv/personal/channels", ""}, {http.MethodPost, "/tv/personal/channels", `{"name":"x"}`},
	} {
		if w := tvCall(r, call[0], call[1], call[2]); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "TV_DISABLED") {
			t.Errorf("%s %s while off = %d %s", call[0], call[1], w.Code, w.Body)
		}
	}
}

func TestTVHandler_Permissions(t *testing.T) {
	r, _ := tvRouter(t, `{"enabled": true}`, core.NewUserAccess(5, "user", false, core.PermTVWatch))
	for _, call := range [][2]string{
		{http.MethodGet, "/tv/channels"}, // scenes:view is needed too
		{http.MethodGet, "/tv/personal/channels"}, {http.MethodGet, "/admin/tv/channels"}, {http.MethodDelete, "/admin/tv/channels/1"},
		{http.MethodGet, "/admin/tv/settings"}, {http.MethodPut, "/admin/tv/settings"}, {http.MethodPost, "/admin/tv/regenerate"},
	} {
		if w := tvCall(r, call[0], call[1], "{}"); w.Code != http.StatusForbidden {
			t.Errorf("%s %s = %d", call[0], call[1], w.Code)
		}
	}
	// Each manager permission opens its part only
	r, _ = tvRouter(t, `{}`, core.NewUserAccess(5, "user", false, core.PermTVManageSettings, core.PermScenesView))
	if w := tvCall(r, http.MethodGet, "/admin/tv/settings", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"horizon_hours":36`) {
		t.Fatalf("settings = %d %s", w.Code, w.Body)
	}
	if w := tvCall(r, http.MethodGet, "/admin/tv/channels", ""); w.Code != http.StatusForbidden {
		t.Fatalf("channels for a settings manager = %d", w.Code)
	}
}

// A gone scene shows its times only, and a viewer never gets the rules of a channel.
func TestTVHandler_Redaction(t *testing.T) {
	r, repo := tvRouter(t, `{"enabled": true}`, core.NewUserAccess(5, "user", false, core.PermTVWatch, core.PermScenesView))
	channel := data.TVChannel{ID: 1, Number: 4, Name: "One", Enabled: true, Audience: data.TVAudienceEveryone, Rules: data.TVRules{Filters: data.Filters{Query: "secretrule"}}}
	hidden := data.TVChannel{ID: 2, Number: 5, Name: "Hidden", Enabled: true, Audience: data.TVAudienceRoles, Roles: []string{"moderator"}}
	repo.EXPECT().ListAllChannels().Return([]data.TVChannel{channel, hidden}, nil).AnyTimes()
	scene := uint(77)
	row := data.TVProgrammeRow{TVProgramme: data.TVProgramme{ID: 1, ChannelID: 1, SceneID: &scene, StartsAt: time.Now().Add(-time.Minute), EndsAt: time.Now().Add(time.Hour)}}
	repo.EXPECT().NextProgrammes(gomock.Any(), gomock.Any(), gomock.Any()).Return([]data.TVProgrammeRow{row}, nil).AnyTimes()
	w := tvCall(r, http.MethodGet, "/tv/channels", "")
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `"kind":"unavailable"`) || strings.Contains(body, `"scene_id"`) ||
		strings.Contains(body, "secretrule") || strings.Contains(body, "Hidden") {
		t.Fatalf("channels = %d %s", w.Code, body)
	}
	if w := tvCall(r, http.MethodGet, "/tv/channels/1", ""); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"scene_id"`) {
		t.Fatalf("tune = %d %s", w.Code, w.Body)
	}
	if w := tvCall(r, http.MethodGet, "/tv/channels/2", ""); w.Code != http.StatusNotFound {
		t.Fatalf("a channel for others = %d", w.Code)
	}
	repo.EXPECT().GetChannel(uint(2)).Return(&hidden, nil).AnyTimes()
	if w := tvCall(r, http.MethodGet, "/tv/channels/2/logo", ""); w.Code == http.StatusOK {
		t.Fatal("the logo of a channel for others was served")
	}
}

func TestTVHandler_Chat(t *testing.T) {
	channel := data.TVChannel{ID: 1, Name: "One", Enabled: true, Audience: data.TVAudienceEveryone, ChatEnabled: true, ReactionsEnabled: true}
	hidden := data.TVChannel{ID: 2, Name: "Hidden", Enabled: true, Audience: data.TVAudienceRoles, Roles: []string{"moderator"}, ChatEnabled: true}
	router := func(perms ...string) *gin.Engine {
		r, repo := tvRouter(t, `{"enabled": true}`, core.NewUserAccess(5, "user", false, append(perms, core.PermTVWatch, core.PermScenesView)...))
		repo.EXPECT().ListAllChannels().Return([]data.TVChannel{channel, hidden}, nil).AnyTimes()
		return r
	}
	// Reading needs nothing more than watching; writing, reacting and moderating do
	r := router()
	if w := tvCall(r, http.MethodGet, "/tv/channels/1/chat", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"messages":[]`) {
		t.Fatalf("chat = %d %s", w.Code, w.Body)
	}
	for _, call := range [][2]string{
		{http.MethodPost, "/tv/channels/1/chat"}, {http.MethodPost, "/tv/channels/1/reactions"},
		{http.MethodPost, "/tv/channels/1/chat/1/reactions"}, {http.MethodDelete, "/admin/tv/channels/1/chat/1"},
	} {
		if w := tvCall(r, call[0], call[1], `{"text":"x","emoji":"🔥"}`); w.Code != http.StatusForbidden {
			t.Errorf("%s %s = %d", call[0], call[1], w.Code)
		}
	}
	r = router(core.PermTVChat, core.PermTVReact, core.PermTVModerateChat)
	for _, call := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/tv/channels/1/chat", `{"text":"hello"}`, http.StatusCreated},
		{http.MethodPost, "/tv/channels/1/chat", `{"text":" "}`, http.StatusBadRequest},
		{http.MethodPost, "/tv/channels/1/reactions", `{"emoji":"🔥"}`, http.StatusNoContent},
		{http.MethodPost, "/tv/channels/1/reactions", `{"emoji":"<b>"}`, http.StatusBadRequest},
		{http.MethodDelete, "/tv/channels/1/chat/12", "", http.StatusNotFound},
		{http.MethodDelete, "/tv/channels/1/chat/x", "", http.StatusNotFound},
		{http.MethodGet, "/tv/channels/2/chat", "", http.StatusNotFound},
		{http.MethodPost, "/tv/channels/2/chat", `{"text":"hello"}`, http.StatusNotFound},
		{http.MethodDelete, "/admin/tv/channels/2/chat/1", "", http.StatusNotFound},
	} {
		if w := tvCall(r, call.method, call.path, call.body); w.Code != call.want {
			t.Errorf("%s %s %s = %d %s", call.method, call.path, call.body, w.Code, w.Body)
		}
	}
}
