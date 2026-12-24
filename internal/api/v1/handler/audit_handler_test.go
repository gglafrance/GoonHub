package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func auditHandlerRouter(t *testing.T, repo *mocks.MockAuditRepository, perms ...string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := core.NewAuditService(repo, config.AuditConfig{Enabled: true, RetentionDays: 365, ExportMaxRows: 10}, nil, zap.NewNop())
	h := NewAuditHandler(svc, 100)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 9, Username: "bob"})
		middleware.SetAccess(c, core.NewUserAccess(9, "user", false, perms...))
		c.Next()
	})
	r.GET("/audit", h.List)
	r.GET("/audit/facets", h.Facets)
	r.GET("/audit/export", h.Export)
	r.GET("/audit/:id", h.Get)
	return r
}

func auditGet(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestAuditListScopes(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockAuditRepository(ctrl)

	// no audit permission
	if w := auditGet(auditHandlerRouter(t, repo), "/audit"); w.Code != http.StatusForbidden {
		t.Fatalf("no permission: %d", w.Code)
	}

	// own scope: the actor filter is forced to the caller, whatever is asked
	repo.EXPECT().List(gomock.Any(), gomock.Any(), 1, 50).DoAndReturn(
		func(_ any, f data.AuditFilter, _, _ int) ([]data.AuditEntry, int64, error) {
			if f.ActorUserID == nil || *f.ActorUserID != 9 || f.Category != "trash" || !f.FailuresOnly {
				t.Errorf("own filter %+v", f)
			}
			if f.Until == nil || !f.Until.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) {
				t.Errorf("until date not inclusive: %v", f.Until)
			}
			return []data.AuditEntry{{ID: 1, Action: "scene.trash", ResourceType: "scene", ResourceID: "4", ResourceLabel: "Old"}}, 1, nil
		})
	repo.EXPECT().ResourceRefs(gomock.Any(), "scene", []string{"4"}).Return(map[string]data.AuditResourceRef{"4": {Label: "New", Path: "/watch/4"}}, nil)
	w := auditGet(auditHandlerRouter(t, repo, core.PermAuditViewOwn), "/audit?actor_id=1&category=trash&failures=true&until=2026-12-01")
	if w.Code != http.StatusOK {
		t.Fatalf("own list: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Scope string `json:"scope"`
		Data  []struct {
			ResourcePath         string `json:"resource_path"`
			ResourceExists       *bool  `json:"resource_exists"`
			ResourceCurrentLabel string `json:"resource_current_label"`
			ActionLabel          string `json:"action_label"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Scope != "own" || len(resp.Data) != 1 || resp.Data[0].ResourcePath != "/watch/4" ||
		resp.Data[0].ResourceExists == nil || !*resp.Data[0].ResourceExists || resp.Data[0].ResourceCurrentLabel != "New" || resp.Data[0].ActionLabel == "" {
		t.Fatalf("own list response %s", w.Body.String())
	}

	// all scope: the actor filter is the asked one
	repo.EXPECT().List(gomock.Any(), gomock.Any(), 2, 10).DoAndReturn(
		func(_ any, f data.AuditFilter, _, _ int) ([]data.AuditEntry, int64, error) {
			if f.ActorUserID == nil || *f.ActorUserID != 1 {
				t.Errorf("all filter %+v", f)
			}
			return nil, 0, nil
		})
	if w := auditGet(auditHandlerRouter(t, repo, core.PermAuditView), "/audit?actor_id=1&page=2&limit=10"); w.Code != http.StatusOK {
		t.Fatalf("all list: %d", w.Code)
	}

	// bad parameters
	for _, q := range []string{"since=yesterday", "severity=loud", "actor_id=x", "actor_kind=robot"} {
		if w := auditGet(auditHandlerRouter(t, repo, core.PermAuditView), "/audit?"+q); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
}

func TestAuditGetOwnScopeHidesOthers(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockAuditRepository(ctrl)
	other := uint(3)
	repo.EXPECT().Get(gomock.Any(), uint64(5)).Return(&data.AuditEntry{ID: 5, ActorUserID: &other}, nil).Times(2)
	if w := auditGet(auditHandlerRouter(t, repo, core.PermAuditViewOwn), "/audit/5"); w.Code != http.StatusNotFound {
		t.Fatalf("other user's entry in own scope: %d", w.Code)
	}
	if w := auditGet(auditHandlerRouter(t, repo, core.PermAuditView), "/audit/5"); w.Code != http.StatusOK {
		t.Fatalf("all scope: %d", w.Code)
	}
}

func TestAuditFacets(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockAuditRepository(ctrl)
	repo.EXPECT().Actors(gomock.Any()).Return([]data.AuditActorOption{{UserID: 1, Username: "admin"}}, nil)
	w := auditGet(auditHandlerRouter(t, repo, core.PermAuditView, core.PermAuditExport), "/audit/facets")
	var resp auditFacetsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Scope != "all" || len(resp.Actors) != 1 || !resp.CanExport || len(resp.Actions) == 0 || resp.Retention != 365 {
		t.Fatalf("facets %+v", resp)
	}
	// own scope: no actor list (no Actors call expected)
	w = auditGet(auditHandlerRouter(t, repo, core.PermAuditViewOwn), "/audit/facets")
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Scope != "own" || len(resp.Actors) != 0 || resp.CanExport {
		t.Fatalf("own facets %+v", resp)
	}
}

func TestAuditExport(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockAuditRepository(ctrl)
	repo.EXPECT().Iterate(gomock.Any(), gomock.Any(), 1000, 10, gomock.Any()).DoAndReturn(
		func(_ any, f data.AuditFilter, _, _ int, fn func([]data.AuditEntry) error) error {
			if f.ActorUserID == nil || *f.ActorUserID != 9 {
				t.Errorf("export not scoped: %+v", f)
			}
			return fn([]data.AuditEntry{{ID: 1, Action: "tag.create", Details: data.AuditDetails{}}})
		})
	w := auditGet(auditHandlerRouter(t, repo, core.PermAuditViewOwn, core.PermAuditExport), "/audit/export")
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") ||
		!strings.Contains(w.Header().Get("Content-Disposition"), "goonhub-audit-") {
		t.Fatalf("export headers: %d %v", w.Code, w.Header())
	}
	if lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n"); len(lines) != 2 {
		t.Fatalf("export body %q", w.Body.String())
	}
}
