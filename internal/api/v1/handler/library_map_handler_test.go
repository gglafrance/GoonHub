package handler

import (
	"net/http"
	"net/url"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/together"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

type libraryMapTestEnv struct {
	router  *gin.Engine
	repo    *mocks.MockLibraryMapRepository
	privacy *mocks.MockPrivacyRepository
	lobbies *fakeLibraryMapLobbies
	allowed fakeUserPermissions
}

type fakeUserPermissions map[string]bool

func (p fakeUserPermissions) UserHasPermission(_ uint, permission string) bool { return p[permission] }

type fakeLibraryMapLobbies struct{ created []together.CreateInput }

func (l *fakeLibraryMapLobbies) CreateLobby(_ together.Actor, in together.CreateInput) (*together.Summary, error) {
	l.created = append(l.created, in)
	return &together.Summary{}, nil
}

func newLibraryMapTestEnv(t *testing.T, settings string, permissions ...string) *libraryMapTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	e := &libraryMapTestEnv{repo: mocks.NewMockLibraryMapRepository(ctrl), privacy: mocks.NewMockPrivacyRepository(ctrl),
		lobbies: &fakeLibraryMapLobbies{}, allowed: fakeUserPermissions{}}
	e.repo.EXPECT().GetSettings().Return(&data.LibraryMapSettings{Settings: []byte(settings)}, nil).AnyTimes()
	social := mocks.NewMockSocialRepository(ctrl)
	svc := core.NewLibraryMapService(e.repo, social, core.NewPrivacyService(e.privacy, social, zap.NewNop()), nil, zap.NewNop())
	h := NewLibraryMapHandler(svc, e.allowed)
	h.Lobbies = e.lobbies

	access := core.NewUserAccess(1, "user", false, permissions...)
	e.router = gin.New()
	e.router.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: access.UserID, Role: access.Role, Username: "alice"})
		middleware.SetAccess(c, access)
		c.Next()
	})
	// same shape as routes.go
	e.router.GET("/library-map", h.Map)
	e.router.GET("/library-map/status", h.Status)
	e.router.GET("/library-map/scenes", h.Scenes)
	e.router.GET("/library-map/expedition", h.Expedition)
	e.router.GET("/library-map/expedition/summary", h.ExpeditionSummary)
	e.router.GET("/library-map/compare", h.Compare)
	e.router.POST("/library-map/together", h.Together)
	e.router.PUT("/admin/library-map/settings", h.UpdateSettings)
	return e
}

func TestLibraryMapFoldersNeedPermissions(t *testing.T) {
	in := "in=" + url.QueryEscape("folder:1:private")
	for _, permissions := range [][]string{{}, {core.PermFilesViewPaths}, {core.PermExplorerAccess}} {
		e := newLibraryMapTestEnv(t, `{}`, permissions...)
		// no expectation on the repository: nothing may be read
		for _, path := range []string{
			"/library-map?by=folders", "/library-map?by=tags&" + in, "/library-map/scenes?" + in, "/library-map/scenes?in=files:1:private",
			"/library-map/expedition?pick=folders", "/library-map/expedition?" + in, "/library-map/compare?user_id=2&by=folders",
		} {
			if w, _ := doAliasRequest(t, e.router, http.MethodGet, path, ""); w.Code != http.StatusForbidden {
				t.Errorf("%v %s: %d", permissions, path, w.Code)
			}
		}
		if w, _ := doAliasRequest(t, e.router, http.MethodPost, "/library-map/together", `{"user_id":2,"in":["folder:1:private"]}`); w.Code != http.StatusForbidden {
			t.Errorf("%v together: %d", permissions, w.Code)
		}
	}
	e := newLibraryMapTestEnv(t, `{}`, core.PermFilesViewPaths, core.PermExplorerAccess)
	e.repo.EXPECT().Total(gomock.Any(), gomock.Any(), gomock.Any()).Return(data.LibraryMapCount{Scenes: 3, Duration: 30}, nil)
	e.repo.EXPECT().Zones(gomock.Any(), data.LibraryMapByFolder, gomock.Any(), gomock.Any()).Return([]data.LibraryMapZoneCount{{Key: "1", Scenes: 3, Duration: 30}}, nil)
	e.repo.EXPECT().Watched(gomock.Any(), uint(1), gomock.Any()).Return(nil, nil)
	e.repo.EXPECT().ZoneInfo(gomock.Any(), data.LibraryMapByFolder, []string{"1"}).Return(map[string]data.LibraryMapZoneInfo{"1": {Name: "Videos"}}, nil).AnyTimes()
	w, body := doAliasRequest(t, e.router, http.MethodGet, "/library-map?by=folders", "")
	if w.Code != http.StatusOK {
		t.Fatalf("folders: %d %s", w.Code, w.Body)
	}
	zone := body["zones"].([]any)[0].(map[string]any)
	if zone["ref"] != "folder:1:" || zone["name"] != "Videos" || zone["watched"] != 0.0 || body["overlaps"] != false || body["others"] != nil {
		t.Errorf("body = %v", body)
	}
}

func TestLibraryMapRequests(t *testing.T) {
	e := newLibraryMapTestEnv(t, `{}`)
	for path, code := range map[string]int{
		"/library-map?by=nope": 400, "/library-map?in=tag:x": 400, "/library-map?size=weight": 400, "/library-map?by=tags&in=tag:1": 400,
		"/library-map/scenes?in=nope": 400, "/library-map/expedition?pick=nope": 400,
		"/library-map/expedition/summary": 400, "/library-map/expedition/summary?ids=1,x": 400,
		"/library-map/expedition/summary?ids=1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21": 400,
		"/library-map/compare": 400, "/library-map/compare?user_id=1": 400,
	} {
		if w, _ := doAliasRequest(t, e.router, http.MethodGet, path, ""); w.Code != code {
			t.Errorf("%s: %d, want %d", path, w.Code, code)
		}
	}

	e = newLibraryMapTestEnv(t, `{"enabled": false}`)
	if w, body := doAliasRequest(t, e.router, http.MethodGet, "/library-map", ""); w.Code != http.StatusForbidden || body["code"] != "LIBRARY_MAP_DISABLED" {
		t.Errorf("while off: %d %v", w.Code, body)
	}
	if w, body := doAliasRequest(t, e.router, http.MethodGet, "/library-map/status", ""); w.Code != http.StatusOK || body["enabled"] != false {
		t.Errorf("status while off: %d %v", w.Code, body)
	}
	// fields absent from the body keep their value
	e.repo.EXPECT().SaveSettings(gomock.Any(), uint(1)).Return(nil)
	w, body := doAliasRequest(t, e.router, http.MethodPut, "/admin/library-map/settings", `{"max_zones": 50}`)
	if s, _ := body["settings"].(map[string]any); w.Code != http.StatusOK || s["max_zones"] != 50.0 || s["enabled"] != false || s["watched_min_seconds"] != 30.0 {
		t.Errorf("settings: %d %v", w.Code, body)
	}
	if w, _ := doAliasRequest(t, e.router, http.MethodPut, "/admin/library-map/settings", `{"max_zones": 1}`); w.Code != http.StatusBadRequest {
		t.Errorf("invalid settings: %d", w.Code)
	}
}

func TestLibraryMapTogether(t *testing.T) {
	const body = `{"user_id":2,"in":[],"count":3}`
	e := newLibraryMapTestEnv(t, `{}`)
	e.privacy.EXPECT().AudiencesFor(gomock.Any(), []uint{2}, core.PrivacyExploration).Return(map[uint]string{}, nil)
	if w, out := doAliasRequest(t, e.router, http.MethodPost, "/library-map/together", body); w.Code != http.StatusForbidden || out["code"] != "PRIVACY_RESTRICTED" {
		t.Errorf("not shared: %d %v", w.Code, out)
	}

	e = newLibraryMapTestEnv(t, `{}`)
	e.privacy.EXPECT().AudiencesFor(gomock.Any(), []uint{2}, core.PrivacyExploration).Return(map[uint]string{2: "public"}, nil).AnyTimes()
	e.repo.EXPECT().Total(gomock.Any(), gomock.Any(), gomock.Nil()).Return(data.LibraryMapCount{Scenes: 100}, nil).AnyTimes()
	e.repo.EXPECT().Watched(gomock.Any(), uint(1), gomock.Any()).Return(nil, nil).AnyTimes()
	e.repo.EXPECT().Watched(gomock.Any(), uint(2), gomock.Any()).Return([]data.LibraryMapWatch{{SceneID: 5}}, nil).AnyTimes()
	e.repo.EXPECT().Draw(gomock.Any(), gomock.Any(), []int64{5}, 3).Return([]uint{7, 8, 9}, nil).AnyTimes()
	// a friend who may not join rooms
	if w, out := doAliasRequest(t, e.router, http.MethodPost, "/library-map/together", body); w.Code != http.StatusForbidden || out["code"] != "FRIEND_CANNOT_JOIN" {
		t.Errorf("friend without rooms: %d %v", w.Code, out)
	}
	e.allowed[core.PermTogetherUse] = true
	w, _ := doAliasRequest(t, e.router, http.MethodPost, "/library-map/together", body)
	if w.Code != http.StatusCreated || len(e.lobbies.created) != 1 {
		t.Fatalf("room: %d %s", w.Code, w.Body)
	}
	if in := e.lobbies.created[0]; in.Visibility != data.LobbyVisibilityPrivate || len(in.Items) != 3 || in.Items[0].SceneID != 7 {
		t.Errorf("room = %+v", in)
	}
}
