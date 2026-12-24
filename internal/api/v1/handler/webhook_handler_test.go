package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const handlerTestToken = "abcdefghijklmnopqrstuvwxyz0123456789WXYZ"

func webhookRouter(repo *mocks.MockWebhookRepository, perms ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := core.NewWebhookService(repo, config.WebhooksConfig{Enabled: true, MaxWebhooks: 5, DefaultDigestMinutes: 10}, nil, nil, zap.NewNop())
	h := NewWebhookHandler(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 2, Username: "admin"})
		middleware.SetAccess(c, core.NewUserAccess(2, "admin", false, perms...))
		c.Next()
	})
	r.GET("/webhooks", h.List)
	r.POST("/webhooks", h.Create)
	r.PUT("/webhooks/:id", h.Update)
	r.POST("/webhooks/preview", h.Preview)
	return r
}

func TestWebhookListNeverReturnsTheURL(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockWebhookRepository(ctrl)
	repo.EXPECT().List(gomock.Any()).Return([]data.Webhook{{
		ID: 1, Name: "admins", URL: "https://discord.com/api/webhooks/123456789012/" + handlerTestToken,
		Enabled: true, Events: data.WebhookEventList{"scan.finished"},
	}}, nil)
	w := httptest.NewRecorder()
	webhookRouter(repo, core.PermWebhooksView).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/webhooks", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, handlerTestToken[:12]) || !strings.Contains(body, `"url_masked"`) {
		t.Fatalf("URL leaked or not masked: %s", body)
	}
	var resp struct {
		CanManage bool `json:"can_manage"`
		Catalog   struct {
			Events []map[string]any `json:"events"`
		} `json:"catalog"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.CanManage || len(resp.Catalog.Events) == 0 {
		t.Fatalf("list response %+v", resp)
	}
}

func TestWebhookCreateValidatesAndSetsCreator(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockWebhookRepository(ctrl)
	r := webhookRouter(repo, core.PermWebhooksManage)

	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/webhooks", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	// not a Discord URL: refused before anything is stored
	if w := post(`{"name":"x","url":"https://example.com/hook","events":["scan.finished"]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad url: %d", w.Code)
	}

	repo.EXPECT().Count(gomock.Any()).Return(int64(0), nil)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, w *data.Webhook) error {
		if w.CreatedBy == nil || *w.CreatedBy != 2 || w.DigestMinutes != 10 {
			t.Errorf("created %+v", w)
		}
		w.ID = 7
		return nil
	})
	repo.EXPECT().List(gomock.Any()).Return(nil, nil)
	w := post(`{"name":"x","url":"https://discord.com/api/webhooks/123456789012/` + handlerTestToken + `","enabled":true,"events":["scan.finished"]}`)
	if w.Code != http.StatusCreated || strings.Contains(w.Body.String(), handlerTestToken[:12]) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
}

func TestWebhookPreviewAnswersThePayload(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockWebhookRepository(ctrl)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/preview", strings.NewReader(`{"event_type":"scenes.added","mention":"@here"}`))
	req.Header.Set("Content-Type", "application/json")
	webhookRouter(repo, core.PermWebhooksView).ServeHTTP(w, req)
	var p core.DiscordPayload
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if p.Content != "@here" || len(p.Embeds) != 1 || !strings.Contains(p.Embeds[0].Title, "new scenes") {
		t.Fatalf("payload %+v", p)
	}
}
