package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

type fakeAuditSink struct {
	mu      sync.Mutex
	records []core.AuditRecord
	labels  map[string]map[string]string
	lookups int
}

func (s *fakeAuditSink) Record(r core.AuditRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, r)
}

func (s *fakeAuditSink) Labels(typ string, ids []string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookups++
	out := map[string]string{}
	for _, id := range ids {
		if l, ok := s.labels[typ][id]; ok {
			out[id] = l
		}
	}
	return out
}

func auditTestRouter(sink *fakeAuditSink, opts AuditOptions, userID uint) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("/api/v1")
	g.Use(func(c *gin.Context) {
		if userID != 0 {
			c.Set("user", &core.UserPayload{UserID: userID, Username: "alice"})
		}
		c.Set("RequestID", "req-1")
		c.Next()
	})
	g.Use(Audit(sink, opts))
	g.DELETE("/admin/trash/:id", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	g.POST("/admin/trash/delete-bulk", func(c *gin.Context) {
		// the handler still reads the whole body
		b, _ := io.ReadAll(c.Request.Body)
		if !strings.Contains(string(b), "scene_ids") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "body lost"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	g.PUT("/admin/users/:id/role", func(c *gin.Context) {
		c.JSON(http.StatusForbidden, gin.H{"error": "cannot change a superuser"})
	})
	g.POST("/profiles/me/lists/:id", func(c *gin.Context) { c.Status(http.StatusCreated) })
	g.DELETE("/scenes/:id", func(c *gin.Context) {
		if c.Query("permanent") != "" {
			SetAuditAction(c, "trash.delete_permanent")
		}
		c.Status(http.StatusNoContent)
	})
	g.POST("/scenes/:id/like", func(c *gin.Context) { c.Status(http.StatusOK) })
	g.GET("/scenes/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func auditTestOptions() AuditOptions {
	return AuditOptions{
		Routes: map[string]AuditRoute{
			"DELETE /api/v1/admin/trash/:id":       {Action: "trash.delete_permanent", Resource: "scene", IDParam: "id"},
			"DELETE /api/v1/scenes/:id":            {Action: "scene.trash", Resource: "scene", IDParam: "id"},
			"POST /api/v1/admin/trash/delete-bulk": {Action: "trash.delete_bulk", Resource: "scene", IDsField: "scene_ids", Fields: []string{"reason", "password"}},
			"PUT /api/v1/admin/users/:id/role":     {Action: "user.role_change", Resource: "user", IDParam: "id", Fields: []string{"role"}},
		},
		Excluded: BuildAuditExclusions([]string{"post /api/v1/scenes/:id/like"}, nil, nil),
	}
}

func doAudit(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "test-agent")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAuditMiddlewareCatalogRoute(t *testing.T) {
	sink := &fakeAuditSink{labels: map[string]map[string]string{"scene": {"12": "My scene"}}}
	r := auditTestRouter(sink, auditTestOptions(), 7)
	if w := doAudit(r, http.MethodDelete, "/api/v1/admin/trash/12", ""); w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if len(sink.records) != 1 {
		t.Fatalf("records %d", len(sink.records))
	}
	rec := sink.records[0]
	if rec.Action != "trash.delete_permanent" || rec.ResourceType != "scene" || rec.ResourceID != "12" || rec.ResourceLabel != "My scene" {
		t.Fatalf("record %+v", rec)
	}
	if rec.ActorID == nil || *rec.ActorID != 7 || rec.ActorUsername != "alice" || rec.Failed || rec.HTTPStatus != 200 {
		t.Fatalf("actor/status %+v", rec)
	}
	if rec.HTTPRoute != "/api/v1/admin/trash/:id" || rec.RequestID != "req-1" || rec.UserAgent != "test-agent" {
		t.Fatalf("request info %+v", rec)
	}
}

// A handler names what it did when the route does two things.
func TestAuditMiddlewareActionOfTheHandler(t *testing.T) {
	sink := &fakeAuditSink{}
	r := auditTestRouter(sink, auditTestOptions(), 7)
	for query, want := range map[string]string{"": "scene.trash", "?permanent=1": "trash.delete_permanent"} {
		sink.records = nil
		doAudit(r, http.MethodDelete, "/api/v1/scenes/12"+query, "")
		if len(sink.records) != 1 || sink.records[0].Action != want || sink.records[0].ResourceID != "12" {
			t.Errorf("%q recorded as %+v, want %s", query, sink.records, want)
		}
	}
}

func TestAuditMiddlewareBodyIDsAndFields(t *testing.T) {
	sink := &fakeAuditSink{labels: map[string]map[string]string{"scene": {"1": "One", "2": "Two"}}}
	r := auditTestRouter(sink, auditTestOptions(), 7)
	w := doAudit(r, http.MethodPost, "/api/v1/admin/trash/delete-bulk", `{"scene_ids":[1,2,3],"reason":"dups","password":"x"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("handler did not get the body: %d %s", w.Code, w.Body.String())
	}
	rec := sink.records[0]
	if rec.ResourceID != "" || rec.Details["count"] != 3 {
		t.Fatalf("bulk record %+v", rec)
	}
	ids, _ := rec.Details["ids"].([]string)
	if len(ids) != 3 || ids[2] != "3" {
		t.Fatalf("ids %v", rec.Details["ids"])
	}
	labels, _ := rec.Details["labels"].([]string)
	if len(labels) != 2 || labels[0] != "1: One" {
		t.Fatalf("labels %v", rec.Details["labels"])
	}
	if rec.Details["reason"] != "dups" || !strings.HasSuffix(rec.Summary, "(3)") {
		t.Fatalf("fields/summary %+v", rec)
	}
	// the password field is passed to the sink, which redacts it (core.SanitizeAuditDetails)
	if _, ok := rec.Details["password"]; !ok {
		t.Fatal("listed field missing")
	}
}

func TestAuditMiddlewareFailureKeepsError(t *testing.T) {
	sink := &fakeAuditSink{}
	r := auditTestRouter(sink, auditTestOptions(), 7)
	doAudit(r, http.MethodPut, "/api/v1/admin/users/1/role", `{"role":"admin"}`)
	rec := sink.records[0]
	if !rec.Failed || rec.HTTPStatus != http.StatusForbidden || rec.Details["error"] != "cannot change a superuser" || rec.Details["role"] != "admin" {
		t.Fatalf("failure record %+v", rec)
	}
}

func TestAuditMiddlewareGenericExcludedAndReads(t *testing.T) {
	sink := &fakeAuditSink{}
	r := auditTestRouter(sink, auditTestOptions(), 7)
	doAudit(r, http.MethodPost, "/api/v1/scenes/3/like", "")
	doAudit(r, http.MethodGet, "/api/v1/scenes/3", "")
	if len(sink.records) != 0 {
		t.Fatalf("excluded or read route recorded: %+v", sink.records)
	}
	doAudit(r, http.MethodPost, "/api/v1/profiles/me/lists/9", "")
	if len(sink.records) != 1 {
		t.Fatalf("generic route not recorded")
	}
	rec := sink.records[0]
	if rec.Action != core.AuditActionAPICreate || rec.Category != "profiles" || rec.ResourceID != "9" || rec.Summary != "POST /api/v1/profiles/me/lists/:id" {
		t.Fatalf("generic record %+v", rec)
	}
	if sink.lookups != 0 {
		t.Fatal("labels looked up for a generic route")
	}
}

func TestBuildAuditExclusions(t *testing.T) {
	got := BuildAuditExclusions(
		[]string{"POST /a", "put  /b", "bad"},
		[]string{"POST /a"},
		[]string{"delete /c"},
	)
	if got["POST /a"] || !got["PUT /b"] || !got["DELETE /c"] || len(got) != 2 {
		t.Fatalf("exclusions %v", got)
	}
}

func TestGenericAuditCategory(t *testing.T) {
	cases := map[string]string{
		"/api/v1/admin/import/scenes":  "import",
		"/api/v1/saved-searches/:uuid": "saved_searches",
		"/api/v1":                      "api",
	}
	for route, want := range cases {
		if got := genericAuditCategory(route); got != want {
			t.Errorf("%s: %s, want %s", route, got, want)
		}
	}
}

type fakeLockout struct{ locked map[string]bool }

func (f *fakeLockout) IsLockedOut(u string) bool { return f.locked[u] }

func TestAuditLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	lockout := &fakeLockout{locked: map[string]bool{}}
	sink := &fakeAuditSink{}
	lookup := func(u string) (uint, string, bool) {
		if strings.EqualFold(u, "alice") {
			return 5, "alice", true
		}
		return 0, "", false
	}
	status := http.StatusOK
	lockAfter := ""
	r := gin.New()
	r.POST("/login", AuditLogin(sink, lockout, lookup, true), func(c *gin.Context) {
		b, _ := io.ReadAll(c.Request.Body)
		if !strings.Contains(string(b), "password") {
			t.Error("handler lost the body")
		}
		if lockAfter != "" {
			lockout.locked[lockAfter] = true
		}
		c.Status(status)
	})
	login := func(user string) core.AuditRecord {
		sink.records = nil
		doAudit(r, http.MethodPost, "/login", `{"username":"`+user+`","password":"secret"}`)
		if len(sink.records) != 1 {
			t.Fatalf("records %d", len(sink.records))
		}
		return sink.records[0]
	}

	rec := login("Alice")
	if rec.Action != core.AuditActionLogin || rec.ActorID == nil || *rec.ActorID != 5 || rec.ActorKind != data.AuditActorUser || rec.ActorUsername != "alice" {
		t.Fatalf("success %+v", rec)
	}
	for _, v := range rec.Details {
		if v == "secret" {
			t.Fatal("password recorded")
		}
	}

	status = http.StatusUnauthorized
	rec = login("bob")
	if rec.Action != core.AuditActionLoginFailed || !rec.Failed || rec.ActorID != nil || rec.Details["unknown_user"] != true {
		t.Fatalf("failure %+v", rec)
	}

	lockAfter = "alice"
	rec = login("alice")
	if rec.Action != core.AuditActionLockout || rec.ResourceID != "5" {
		t.Fatalf("lockout %+v", rec)
	}
	rec = login("alice")
	if rec.Action != core.AuditActionLoginBlocked {
		t.Fatalf("blocked %+v", rec)
	}

	status = http.StatusTooManyRequests
	sink.records = nil
	doAudit(r, http.MethodPost, "/login", `{"username":"x","password":"y"}`)
	if len(sink.records) != 0 {
		t.Fatal("rate-limited attempt recorded")
	}
}
