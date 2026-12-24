package handler

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// liveAccess is the access of the users, changed while their streams are open.
type liveAccess struct {
	mu    sync.Mutex
	users map[uint]*core.UserAccess
}

func (a *liveAccess) ResolveUser(userID uint) (*core.UserAccess, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if u, ok := a.users[userID]; ok {
		return u, nil
	}
	return nil, apperrors.NewNotFoundError("user", userID)
}

func (a *liveAccess) set(userID uint, access *core.UserAccess) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if access == nil {
		delete(a.users, userID)
	} else {
		a.users[userID] = access
	}
}

// streamPresence tells when a stream is ready for events and when it is over.
type streamPresence struct{ opened, closed chan uint }

func (p *streamPresence) Connect(userID uint)    { p.opened <- userID }
func (p *streamPresence) Disconnect(userID uint) { p.closed <- userID }

// streamSessions revokes the watched session when revoked is closed.
type streamSessions struct {
	revoked  chan struct{}
	released chan struct{}
}

func (s *streamSessions) Watch(string) (<-chan struct{}, func()) {
	return s.revoked, func() { s.released <- struct{}{} }
}

type sseLab struct {
	bus      *core.EventBus
	access   *liveAccess
	presence *streamPresence
	sessions *streamSessions
	server   *httptest.Server
	token    string
}

func newSSELab(t *testing.T) *sseLab {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	users, revoked := mocks.NewMockUserRepository(ctrl), mocks.NewMockRevokedTokenRepository(ctrl)
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	users.EXPECT().GetByUsername("bob").Return(&data.User{ID: 7, Username: "bob", Password: string(hash), Role: "user"}, nil)
	users.EXPECT().UpdateLastLogin(uint(7)).Return(nil)
	revoked.EXPECT().IsRevoked(gomock.Any()).Return(false, nil).AnyTimes()
	auth, err := core.NewAuthService(users, revoked, "01234567890123456789012345678901", time.Hour, 5, time.Minute, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	l := &sseLab{
		bus:      core.NewEventBus(zap.NewNop()),
		access:   &liveAccess{users: map[uint]*core.UserAccess{7: core.NewUserAccess(7, "user", false, core.PermScenesView)}},
		presence: &streamPresence{opened: make(chan uint, 1), closed: make(chan uint, 1)},
		sessions: &streamSessions{revoked: make(chan struct{}), released: make(chan struct{}, 1)},
	}
	if l.token, _, err = auth.Login("bob", "pw"); err != nil {
		t.Fatal(err)
	}
	h := NewSSEHandler(l.bus, auth, nil, l.access, zap.NewNop())
	h.SetPresence(l.presence)
	h.SetSessions(l.sessions)
	r := gin.New()
	r.GET("/events", h.Stream)
	l.server = httptest.NewServer(r)
	t.Cleanup(l.server.Close)
	return l
}

func (l *sseLab) get(t *testing.T, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, l.server.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: AuthCookieName, Value: token})
	}
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

// open starts a stream, ready for the events published from now on.
func (l *sseLab) open(t *testing.T) *bufio.Reader {
	t.Helper()
	res := l.get(t, l.token)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("stream = %d %v", res.StatusCode, res.Header)
	}
	if id := <-l.presence.opened; id != 7 {
		t.Fatalf("the user %d is online, want 7", id)
	}
	body := bufio.NewReader(res.Body)
	if first := readSSE(t, body); first != ": connected" {
		t.Fatalf("first message = %q", first)
	}
	return body
}

// readSSE reads the next message of a stream ("" at its end).
func readSSE(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err == io.EOF {
			return strings.Join(lines, "\n")
		}
		if err != nil {
			t.Fatalf("read the stream: %v", err)
		}
		if line = strings.TrimRight(line, "\n"); line == "" {
			return strings.Join(lines, "\n")
		}
		lines = append(lines, line)
	}
}

func TestSSEStream_RefusedWithoutAValidSession(t *testing.T) {
	l := newSSELab(t)
	check := func(name, token, message string) {
		t.Helper()
		res := l.get(t, token)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), message) {
			t.Errorf("%s: %d %s", name, res.StatusCode, body)
		}
	}
	check("no cookie", "", "authentication required")
	check("another token", "v2.local.nothing", "invalid token")
	l.access.set(7, nil)
	check("deleted user", l.token, "invalid token")
}

// A stream gets the events its user may see, with the permissions of the moment, and nothing
// personal to somebody else.
func TestSSEStream_Events(t *testing.T) {
	l := newSSELab(t)
	body := l.open(t)
	retry := core.SceneEvent{Type: "scene:retry_scheduled", SceneID: 3, Data: map[string]any{"job_id": "j", "secret": "x"}}

	l.bus.Publish(retry) // jobs:view_status is missing
	l.bus.PublishToUser(8, core.SceneEvent{Type: "social:request", Data: map[string]any{"for": "somebody else"}})
	l.bus.Publish(core.SceneEvent{Type: "social:request", Data: map[string]any{"for": "everybody"}})
	l.bus.PublishToUser(7, core.SceneEvent{Type: "social:request", Data: map[string]any{"for": "bob"}})
	if got, want := readSSE(t, body), "event: social:request\ndata: {\"type\":\"social:request\",\"scene_id\":0,\"data\":{\"for\":\"bob\"}}"; got != want {
		t.Fatalf("first event = %s\nwant %s", got, want)
	}
	l.access.set(7, core.NewUserAccess(7, "user", false, core.PermJobsViewStatus))
	l.bus.Publish(retry)
	if got, want := readSSE(t, body), "event: scene:retry_scheduled\ndata: {\"type\":\"scene:retry_scheduled\",\"scene_id\":3,\"data\":{\"job_id\":\"j\"}}"; got != want {
		t.Fatalf("with the permission = %s\nwant %s", got, want)
	}
}

func TestSSEStream_ClosedByTheServer(t *testing.T) {
	for name, end := range map[string]func(*sseLab){
		"session revoked": func(l *sseLab) { close(l.sessions.revoked) },
		"user deleted": func(l *sseLab) {
			l.access.set(7, nil)
			l.bus.Publish(core.SceneEvent{Type: "scene:completed", SceneID: 3})
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := newSSELab(t)
			body := l.open(t)
			end(l)
			if rest := readSSE(t, body); rest != "" {
				t.Fatalf("sent after the end: %q", rest)
			}
			if id := <-l.presence.closed; id != 7 {
				t.Fatalf("offline: %d", id)
			}
			<-l.sessions.released
		})
	}
}
