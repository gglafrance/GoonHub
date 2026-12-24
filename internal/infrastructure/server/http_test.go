package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func testServer(t *testing.T, users *mocks.MockUserRepository, jobs *mocks.MockJobHistoryRepository, share *ShareServer) *Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	log := &logging.Logger{Logger: zap.NewNop()}
	cfg := &config.Config{Environment: "test"}
	cfg.Server.Port = freePort(t)
	cfg.Auth.AdminUsername, cfg.Auth.AdminPassword = "admin", "a long password"
	cfg.Shutdown.GracefulTimeout = 5 * time.Second
	router := gin.New()
	router.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "main") })
	return NewHTTPServer(router, log, cfg, nil, core.NewUserService(users, zap.NewNop()), nil, jobs, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, share, nil, nil, nil, nil)
}

// waitAnswer polls the URL until the server answers.
func waitAnswer(t *testing.T, url string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		resp, err := http.Get(url)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return string(body)
	}
	t.Fatalf("%s does not answer", url)
	return ""
}

// The server runs with every optional service missing, answers on both ports, and SIGTERM
// stops it cleanly: the running jobs are handed back and the listeners are closed.
func TestServerRunsUntilSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SIGTERM on Windows")
	}
	// The process survives a SIGTERM received before the server listens to the signals
	guard := make(chan os.Signal, 1)
	signal.Notify(guard, syscall.SIGTERM)
	defer signal.Stop(guard)

	ctrl := gomock.NewController(t)
	users := mocks.NewMockUserRepository(ctrl)
	users.EXPECT().Exists("admin").Return(true, nil)
	jobs := mocks.NewMockJobHistoryRepository(ctrl)
	jobs.EXPECT().MarkRunningAsInterrupted().Return(int64(2), nil)

	shareRouter := gin.New()
	shareRouter.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "share") })
	share := NewShareServer(shareRouter, freePort(t), &config.Config{}, &logging.Logger{Logger: zap.NewNop()})
	s := testServer(t, users, jobs, share)

	done := make(chan error, 1)
	go func() { done <- s.Start() }()
	mainURL, shareURL := "http://127.0.0.1:"+s.cfg.Server.Port+"/health", "http://127.0.0.1:"+share.port+"/health"
	if got := waitAnswer(t, mainURL); got != "main" {
		t.Errorf("main server answers %q", got)
	}
	if got := waitAnswer(t, shareURL); got != "share" {
		t.Errorf("share server answers %q", got)
	}

	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	timeout := time.After(10 * time.Second)
	for stopped := false; !stopped; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Start = %v", err)
			}
			stopped = true
		case <-tick.C:
			if err := self.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
		case <-timeout:
			t.Fatal("the server does not stop")
		}
	}
	for _, url := range []string{mainURL, shareURL} {
		if resp, err := http.Get(url); err == nil {
			resp.Body.Close()
			t.Errorf("%s still answers after the shutdown", url)
		}
	}
}

func TestServerStartFailsWithoutAdmin(t *testing.T) {
	ctrl := gomock.NewController(t)
	users := mocks.NewMockUserRepository(ctrl)
	users.EXPECT().Exists("admin").Return(false, errors.New("database is down"))
	s := testServer(t, users, mocks.NewMockJobHistoryRepository(ctrl), nil)
	err := s.Start()
	if err == nil || !strings.Contains(err.Error(), "failed to ensure admin user exists") || !strings.Contains(err.Error(), "database is down") {
		t.Fatalf("err = %v", err)
	}
	if s.srv != nil {
		t.Error("the server listens without an admin account")
	}
}

// Without a port there is no share server, and the main server runs without it.
func TestShareServerDisabled(t *testing.T) {
	s := NewShareServer(gin.New(), "", &config.Config{}, nil)
	if s != nil {
		t.Fatal("a share server without port")
	}
	s.Start()
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
