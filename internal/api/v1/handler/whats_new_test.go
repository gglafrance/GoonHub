package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/changelog"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newWhatsNewTestRouter(t *testing.T, access *core.UserAccess) (*gin.Engine, *mocks.MockWhatsNewRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockWhatsNewRepository(ctrl)
	settingsRepo := mocks.NewMockUserSettingsRepository(ctrl)
	settingsRepo.EXPECT().GetByUserID(gomock.Any()).Return(nil, gorm.ErrRecordNotFound).AnyTimes()
	h := NewSettingsHandler(core.NewSettingsService(settingsRepo, mocks.NewMockUserRepository(ctrl), zap.NewNop()), 100)
	cl, err := changelog.Load()
	if err != nil {
		t.Fatalf("changelog: %v", err)
	}
	h.WhatsNew = core.NewWhatsNewService(repo, settingsRepo, cl, core.NewEventBus(zap.NewNop()), zap.NewNop())

	r := gin.New()
	r.Use(func(c *gin.Context) {
		if access != nil {
			middleware.SetAccess(c, access)
		}
		c.Next()
	})
	r.GET("/whats-new", h.GetWhatsNew)
	r.GET("/whats-new/status", h.GetWhatsNewStatus)
	r.POST("/whats-new/read", h.MarkWhatsNewRead)
	r.GET("/announcements", h.ListAnnouncements)
	r.POST("/announcements", h.CreateAnnouncement)
	r.PUT("/announcements/:id", h.UpdateAnnouncement)
	r.DELETE("/announcements/:id", h.DeleteAnnouncement)
	return r, repo
}

func doWhatsNew(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

// An existing account (created long ago) sees the embedded entries; the history release never
// counts, so the unread count is the number of entries of the other releases it may see.
func TestWhatsNewHandler_GetAndStatus(t *testing.T) {
	r, repo := newWhatsNewTestRouter(t, core.NewUserAccess(1, "user", false, core.PermScenesView))
	repo.EXPECT().UserCreatedAt(gomock.Any(), uint(1)).Return(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), nil).AnyTimes()
	repo.EXPECT().ReadKeys(gomock.Any(), uint(1)).Return([]string{}, nil).AnyTimes()
	repo.EXPECT().ListAnnouncements(gomock.Any(), core.WhatsNewAnnouncementLimit).Return([]data.Announcement{}, nil).AnyTimes()

	w := doWhatsNew(r, http.MethodGet, "/whats-new", "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET: %d %s", w.Code, w.Body.String())
	}
	var v core.WhatsNewView
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if len(v.Releases) == 0 || !v.AutoOpen || v.Unread == 0 {
		t.Fatalf("unexpected view: %+v", v)
	}
	unread := 0
	for _, rel := range v.Releases {
		for _, e := range rel.Entries {
			if e.Unread {
				unread++
				if rel.History {
					t.Fatalf("history entry %s unread", e.ID)
				}
			}
			if e.ID == "audit-log" || e.ID == "announcements" {
				t.Fatalf("admin entry %s shown to a regular user", e.ID)
			}
		}
	}
	if unread != v.Unread {
		t.Fatalf("unread count %d, entries %d", v.Unread, unread)
	}
	if strings.Contains(w.Body.String(), "permissions") {
		t.Fatalf("permissions leaked: %s", w.Body.String())
	}

	w = doWhatsNew(r, http.MethodGet, "/whats-new/status", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"auto_open":true`) {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
}

func TestWhatsNewHandler_MarkRead(t *testing.T) {
	r, repo := newWhatsNewTestRouter(t, core.NewUserAccess(1, "user", false))
	repo.EXPECT().UserCreatedAt(gomock.Any(), uint(1)).Return(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), nil).AnyTimes()
	repo.EXPECT().ReadKeys(gomock.Any(), uint(1)).Return([]string{}, nil).AnyTimes()
	repo.EXPECT().ListAnnouncements(gomock.Any(), gomock.Any()).Return([]data.Announcement{}, nil).AnyTimes()
	repo.EXPECT().MarkRead(gomock.Any(), uint(1), []string{"whats-new-window"}).Return(nil)

	if w := doWhatsNew(r, http.MethodPost, "/whats-new/read", `not json`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad body: %d", w.Code)
	}
	if w := doWhatsNew(r, http.MethodPost, "/whats-new/read", `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty body: %d", w.Code)
	}
	w := doWhatsNew(r, http.MethodPost, "/whats-new/read", `{"keys": ["whats-new-window", "unknown"]}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"unread"`) {
		t.Fatalf("mark: %d %s", w.Code, w.Body.String())
	}
}

func TestWhatsNewHandler_Announcements(t *testing.T) {
	access := core.NewUserAccess(7, "editor", false, core.PermAnnouncementsPublish)
	r, repo := newWhatsNewTestRouter(t, access)
	author := uint(7)
	stored := data.Announcement{ID: 3, Title: "Hi", Body: "Body", AuthorID: &author, AuthorName: "ed"}

	if w := doWhatsNew(r, http.MethodPost, "/announcements", `{"title": "  "}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty title: %d %s", w.Code, w.Body.String())
	}

	repo.EXPECT().CreateAnnouncement(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, a *data.Announcement) error {
		if a.Title != "Hi" || a.AuthorID == nil || *a.AuthorID != 7 {
			t.Fatalf("created %+v", a)
		}
		a.ID = 3
		return nil
	})
	repo.EXPECT().MarkRead(gomock.Any(), uint(7), []string{"announcement:3"}).Return(nil)
	repo.EXPECT().GetAnnouncement(gomock.Any(), uint(3)).Return(&stored, nil).AnyTimes()
	w := doWhatsNew(r, http.MethodPost, "/announcements", `{"title": "Hi", "body": "Body"}`)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"can_edit":true`) || !strings.Contains(w.Body.String(), `"author":"ed"`) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}

	if w := doWhatsNew(r, http.MethodPut, "/announcements/abc", `{"title": "x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", w.Code)
	}
	repo.EXPECT().GetAnnouncement(gomock.Any(), uint(4)).Return(nil, gorm.ErrRecordNotFound)
	if w := doWhatsNew(r, http.MethodPut, "/announcements/4", `{"title": "x"}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown: %d %s", w.Code, w.Body.String())
	}
	other := uint(8)
	repo.EXPECT().GetAnnouncement(gomock.Any(), uint(5)).Return(&data.Announcement{ID: 5, Title: "x", AuthorID: &other}, nil)
	if w := doWhatsNew(r, http.MethodDelete, "/announcements/5", ""); w.Code != http.StatusForbidden {
		t.Fatalf("someone else's: %d %s", w.Code, w.Body.String())
	}

	repo.EXPECT().UpdateAnnouncement(gomock.Any(), uint(3), "Hello", "").Return(nil)
	if w := doWhatsNew(r, http.MethodPut, "/announcements/3", `{"title": "Hello"}`); w.Code != http.StatusOK {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}
	repo.EXPECT().DeleteAnnouncement(gomock.Any(), uint(3)).Return(nil)
	if w := doWhatsNew(r, http.MethodDelete, "/announcements/3", ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}

	repo.EXPECT().ListAnnouncements(gomock.Any(), core.AnnouncementManageLimit).Return([]data.Announcement{stored}, nil)
	if w := doWhatsNew(r, http.MethodGet, "/announcements", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"announcements":[`) {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
}
