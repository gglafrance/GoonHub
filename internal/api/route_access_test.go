package api

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// routeAccessFile says who may call each route, in lines "METHOD /pattern access" (the format is
// at the top of the file). A new route, or a change of its permissions, needs a line there: the
// access is then reviewed with the change.
const routeAccessFile = "testdata/route_access.txt"

// Bodies of the refusals of the middleware (a handler refusing by itself answers otherwise).
const (
	bodyNotSignedIn  = `{"error":"Authentication required"}`
	bodyNotPermitted = `{"error":"Insufficient permissions"}`
)

func readRouteAccess(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(routeAccessFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			t.Fatalf("invalid line %q", line)
		}
		key := fields[0] + " " + fields[1]
		if _, twice := out[key]; twice {
			t.Errorf("%s is listed twice", key)
		}
		out[key] = strings.Join(fields[2:], " ")
	}
	return out
}

// routeProber calls the routes as users with chosen permissions, through the real
// authentication, permission resolution and guards.
type routeProber struct {
	engine *gin.Engine
	auth   *core.AuthService
	grants map[uint][]data.UserPermissionOverride
	ids    map[string]uint
	tokens map[string]string
}

func newRouteProber(t *testing.T) *routeProber {
	t.Helper()
	gin.SetMode(gin.TestMode)
	p := &routeProber{grants: map[uint][]data.UserPermissionOverride{}, ids: map[string]uint{}, tokens: map[string]string{}}
	ctrl := gomock.NewController(t)
	log := zap.NewNop()

	users := mocks.NewMockUserRepository(ctrl)
	users.EXPECT().UpdateLastLogin(gomock.Any()).Return(nil).AnyTimes()
	users.EXPECT().GetByID(gomock.Any()).DoAndReturn(func(id uint) (*data.User, error) {
		return &data.User{ID: id, Username: "someone", Role: "user"}, nil
	}).AnyTimes()
	revoked := mocks.NewMockRevokedTokenRepository(ctrl)
	revoked.EXPECT().IsRevoked(gomock.Any()).Return(false, nil).AnyTimes()
	auth, err := core.NewAuthService(users, revoked, "01234567890123456789012345678901", time.Hour, 5, time.Minute, log)
	if err != nil {
		t.Fatal(err)
	}
	p.auth = auth

	var catalog []data.Permission
	for i, c := range core.PermissionCatalog {
		catalog = append(catalog, data.Permission{ID: uint(i + 1), Name: c.Name})
		p.ids[c.Name] = uint(i + 1)
	}
	roles := mocks.NewMockRoleRepository(ctrl)
	roles.EXPECT().LoadGraph().Return(&data.RBACGraph{Roles: []data.Role{{ID: 1, Name: "user"}}}, nil).AnyTimes()
	perms := mocks.NewMockPermissionRepository(ctrl)
	perms.EXPECT().List().Return(catalog, nil).AnyTimes()
	perms.EXPECT().ListUserOverrides(gomock.Any()).DoAndReturn(func(id uint) ([]data.UserPermissionOverride, error) {
		return p.grants[id], nil
	}).AnyTimes()
	rbac, err := core.NewRBACService(roles, perms, users, log)
	if err != nil {
		t.Fatal(err)
	}

	p.engine = gin.New()
	p.engine.Use(func(c *gin.Context) {
		// A handler without its services panics: the guards let the request through
		defer func() {
			if recover() != nil {
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	})
	registerAllRoutes(p.engine, testRouteDeps{
		auth: auth, rbac: rbac, torrents: enabledTorrents(t, ctrl), pmv: core.NewPMVService(enabledPMV{}, nil, core.PMVOptions{}, log),
	})
	return p
}

// enabledPMV is the settings of a PMV generator that is on (when it is off, some of its routes
// answer 403 before they look at the permissions); nothing else of it is used.
type enabledPMV struct{ data.PMVRepository }

func (enabledPMV) GetSettings() (*data.PMVSettings, error) {
	return &data.PMVSettings{Enabled: true}, nil
}

// enabledTorrents is an integration that is on: when it is off, its routes answer 409 before
// they look at the permissions. No qBittorrent answers it.
func enabledTorrents(t *testing.T, ctrl *gomock.Controller) *core.TorrentIntegration {
	t.Helper()
	settings := mocks.NewMockQBittorrentSettingsRepository(ctrl)
	settings.EXPECT().Get().Return(&data.QBittorrentSettings{ID: 1, Enabled: true, BaseURL: "http://127.0.0.1:1",
		Username: "admin", PollIntervalMs: 60000}, nil).AnyTimes()
	paths := mocks.NewMockStoragePathRepository(ctrl)
	paths.EXPECT().List().Return(nil, nil).AnyTimes()
	torrents := mocks.NewMockTorrentRepository(ctrl)
	torrents.EXPECT().List(gomock.Any()).Return(nil, nil).AnyTimes()
	torrents.EXPECT().ListStructuredFiles().Return(nil, nil).AnyTimes()
	ti := core.NewTorrentIntegration(settings, paths, torrents, func(cfg qbittorrent.Config) qbittorrent.Client {
		return qbittorrent.NewHTTPClient(cfg)
	}, core.NewTorrentHooks(zap.NewNop()), nil, "", zap.NewNop())
	ti.Start()
	t.Cleanup(ti.Stop)
	if !ti.Enabled() {
		t.Fatal("the torrent integration is not enabled")
	}
	return ti
}

// token signs in a user with exactly these permissions.
func (p *routeProber) token(t *testing.T, perms []string) string {
	t.Helper()
	key := strings.Join(perms, " ")
	if tok, ok := p.tokens[key]; ok {
		return tok
	}
	id := uint(len(p.tokens) + 1)
	for _, name := range perms {
		permID, ok := p.ids[name]
		if !ok {
			t.Fatalf("%q is not a permission of the catalog", name)
		}
		p.grants[id] = append(p.grants[id], data.UserPermissionOverride{UserID: id, PermissionID: permID, Effect: data.PermissionEffectAllow})
	}
	tok, err := p.auth.StartSession(&data.User{ID: id, Username: "someone", Role: "user"}, core.SessionClient{})
	if err != nil {
		t.Fatal(err)
	}
	p.tokens[key] = tok
	return tok
}

// call answers the status and body of the route, signed in with the token when not empty.
func (p *routeProber) call(route, token string) (int, string) {
	method, pattern, _ := strings.Cut(route, " ")
	segments := strings.Split(pattern, "/")
	for i, s := range segments {
		if strings.HasPrefix(s, ":") || strings.HasPrefix(s, "*") {
			segments[i] = "1"
		}
	}
	req := httptest.NewRequest(method, strings.Join(segments, "/"), nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: middleware.AuthCookieName, Value: token})
	}
	w := httptest.NewRecorder()
	p.engine.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// refused reports whether the guards refuse a user with exactly these permissions.
func (p *routeProber) refused(t *testing.T, route string, perms []string) bool {
	t.Helper()
	code, body := p.call(route, p.token(t, perms))
	if code == http.StatusUnauthorized {
		t.Fatalf("%s: a signed-in user is not recognized: %s", route, body)
	}
	return code == http.StatusForbidden && body == bodyNotPermitted
}

// Every route needs exactly the access written in testdata/route_access.txt: without a
// session it is refused, the permissions listed are enough, and none of them can be missing.
func TestRouteAccess(t *testing.T) {
	want := readRouteAccess(t)
	p := newRouteProber(t)

	var all []string
	for _, c := range core.PermissionCatalog {
		all = append(all, c.Name)
	}
	without := func(names []string) []string {
		return slices.DeleteFunc(slices.Clone(all), func(n string) bool { return slices.Contains(names, n) })
	}

	seen := map[string]bool{}
	for _, ri := range p.engine.Routes() {
		route := ri.Method + " " + ri.Path
		seen[route] = true
		access, ok := want[route]
		if !ok {
			t.Errorf("%s has no line in %s: write who may call it", route, routeAccessFile)
			continue
		}
		code, body := p.call(route, "")
		anonymous := code == http.StatusUnauthorized && body == bodyNotSignedIn
		switch access {
		case "public":
			if anonymous {
				t.Errorf("%s asks for a session, listed as public", route)
			}
			continue
		case "worker":
			// A user session, even with every permission, is not a worker token
			if userCode, _ := p.call(route, p.token(t, all)); code < 400 || userCode < 400 || anonymous {
				t.Errorf("%s: %d without token, %d with a user session", route, code, userCode)
			}
			continue
		}
		if !anonymous {
			t.Errorf("%s without a session: %d %s", route, code, body)
			continue
		}
		if access == "signed-in" {
			if p.refused(t, route, nil) {
				t.Errorf("%s needs a permission, listed as signed-in", route)
			}
			continue
		}

		var groups [][]string
		for _, g := range strings.Split(access, " & ") {
			groups = append(groups, strings.Split(g, "|"))
		}
		for i, group := range groups {
			if !p.refused(t, route, without(group)) {
				t.Errorf("%s does not need %s", route, strings.Join(group, " or "))
			}
			for _, alternative := range group {
				enough := []string{alternative}
				for j, other := range groups {
					if j != i {
						enough = append(enough, other[0])
					}
				}
				slices.Sort(enough)
				if p.refused(t, route, enough) {
					t.Errorf("%s refuses %v, listed as enough", route, enough)
				}
			}
		}
	}
	for route := range want {
		if !seen[route] {
			t.Errorf("%s is in %s but is not a route", route, routeAccessFile)
		}
	}
}
