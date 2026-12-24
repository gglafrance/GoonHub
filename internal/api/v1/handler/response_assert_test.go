package handler

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

var errTestDB = errors.New("db down")

// wantAnswer sends a request and checks the exact status and body of the answer.
func wantAnswer(t *testing.T, r *gin.Engine, method, path, body string, status int, want string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != status || w.Body.String() != want {
		t.Errorf("%s %s %s:\n got %d %s\nwant %d %s", method, path, body, w.Code, w.Body.String(), status, want)
	}
}

// signedInRouter returns a router whose requests come from user 1, or from nobody when
// signedIn is false.
func signedInRouter(signedIn bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if signedIn {
		r.Use(func(c *gin.Context) { c.Set("user", &core.UserPayload{UserID: 1, Username: "u1", Role: "user"}) })
	}
	return r
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
