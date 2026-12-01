package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

type appearanceTestEnv struct {
	router       *gin.Engine
	settingsRepo *mocks.MockUserSettingsRepository
	appearRepo   *mocks.MockInstanceAppearanceRepository
	bus          *core.EventBus
}

// newAppearanceTestRouter serves the settings and appearance routes for user 1 with the given
// permissions.
func newAppearanceTestRouter(t *testing.T, perms ...string) *appearanceTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	settingsRepo := mocks.NewMockUserSettingsRepository(ctrl)
	appearRepo := mocks.NewMockInstanceAppearanceRepository(ctrl)
	bus := core.NewEventBus(zap.NewNop())
	h := NewSettingsHandler(core.NewSettingsService(settingsRepo, mocks.NewMockUserRepository(ctrl), zap.NewNop()), 100)
	h.Appearance = core.NewAppearanceService(appearRepo, bus, zap.NewNop())

	r := gin.New()
	r.GET("/appearance", h.GetInstanceAppearance)
	authed := r.Group("")
	authed.Use(func(c *gin.Context) {
		c.Set("user", &core.UserPayload{UserID: 1})
		middleware.SetAccess(c, core.NewUserAccess(1, "user", false, perms...))
		c.Next()
	})
	authed.GET("/settings", h.GetSettings)
	authed.PUT("/settings", h.UpdateAllSettings)
	authed.PATCH("/settings", h.PatchSettings)
	authed.GET("/settings/appearance", h.GetMyAppearance)
	authed.PUT("/admin/appearance", middleware.RequirePermission(core.PermAppearanceManageDefault), h.UpdateInstanceAppearance)
	return &appearanceTestEnv{router: r, settingsRepo: settingsRepo, appearRepo: appearRepo, bus: bus}
}

func (e *appearanceTestEnv) do(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	e.router.ServeHTTP(w, req)
	return w
}

func decodeAppearance(t *testing.T, w *httptest.ResponseRecorder) data.AppearanceView {
	t.Helper()
	var body struct {
		Appearance *data.AppearanceView `json:"appearance"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Appearance == nil {
		t.Fatalf("no appearance in %s (%v)", w.Body.String(), err)
	}
	return *body.Appearance
}

func TestGetSettings_IncludesAppearance(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceCustomize)
	stored := existingSettings()
	stored.Theme = core.ThemeOLED
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil)
	env.appearRepo.EXPECT().Get().Return(&data.InstanceAppearance{Theme: core.ThemeGraphite, AccentColor: "#5b7cff"}, nil)

	w := env.do(http.MethodGet, "/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	got := decodeAppearance(t, w)
	want := data.AppearanceView{Theme: core.ThemeOLED, AccentColor: "#5b7cff", DefaultTheme: core.ThemeGraphite, DefaultAccentColor: "#5b7cff"}
	if got != want {
		t.Fatalf("appearance = %+v, want %+v", got, want)
	}
	if !strings.Contains(w.Body.String(), `"theme":"oled"`) {
		t.Fatalf("stored theme missing: %s", w.Body.String())
	}
}

func TestGetSettings_AppearanceWithoutPermissionIsTheDefault(t *testing.T) {
	env := newAppearanceTestRouter(t)
	stored := existingSettings()
	stored.Theme, stored.AccentColor = core.ThemeOLED, "#ff4d8d"
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil)
	env.appearRepo.EXPECT().Get().Return(nil, nil)

	got := decodeAppearance(t, env.do(http.MethodGet, "/settings", ""))
	if got.Theme != core.DefaultAppearanceTheme || got.AccentColor != core.DefaultAccentColor {
		t.Fatalf("appearance = %+v", got)
	}
}

func TestPatchSettings_Appearance(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceCustomize)
	subID, events := env.bus.SubscribeUser(1)
	defer env.bus.Unsubscribe(subID)
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(existingSettings(), nil)
	var saved *data.UserSettings
	env.settingsRepo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(s *data.UserSettings) error {
		saved = s
		return nil
	})
	env.appearRepo.EXPECT().Get().Return(nil, nil)

	w := env.do(http.MethodPatch, "/settings", `{"theme": "ember", "accent_color": "#FF4D8D"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if saved.Theme != core.ThemeEmber || saved.AccentColor != "#ff4d8d" || saved.GridDensity != "large" {
		t.Fatalf("saved = %+v", saved)
	}
	if got := decodeAppearance(t, w); got.Theme != core.ThemeEmber || got.AccentColor != "#ff4d8d" {
		t.Fatalf("appearance = %+v", got)
	}
	select {
	case ev := <-events:
		if ev.Type != core.AppearanceChangedEvent || ev.UserID != 1 {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no settings:appearance event")
	}
}

func TestPatchSettings_AppearanceReset(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceCustomize)
	stored := existingSettings()
	stored.Theme, stored.AccentColor = core.ThemeOLED, "#ff4d8d"
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil)
	var saved *data.UserSettings
	env.settingsRepo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(s *data.UserSettings) error {
		saved = s
		return nil
	})
	env.appearRepo.EXPECT().Get().Return(nil, nil)

	w := env.do(http.MethodPatch, "/settings", `{"theme": "", "accent_color": ""}`)
	if w.Code != http.StatusOK || saved.Theme != "" || saved.AccentColor != "" {
		t.Fatalf("got %d %+v: %s", w.Code, saved, w.Body.String())
	}
}

func TestPatchSettings_AppearanceRefused(t *testing.T) {
	tests := []struct {
		name  string
		perms []string
		body  string
		code  int
	}{
		{"theme without customize", nil, `{"theme": "oled"}`, http.StatusForbidden},
		{"reset without customize", nil, `{"accent_color": ""}`, http.StatusForbidden},
		{"custom color without custom_accent", []string{core.PermAppearanceCustomize}, `{"accent_color": "#123456"}`, http.StatusForbidden},
		{"unknown theme", []string{core.PermAppearanceCustomize}, `{"theme": "light"}`, http.StatusBadRequest},
		{"malformed color", []string{core.PermAppearanceCustomize, core.PermAppearanceCustomAccent}, `{"accent_color": "red"}`, http.StatusBadRequest},
		{"null theme", []string{core.PermAppearanceCustomize}, `{"theme": null}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// nothing is written (the stored settings may be read to tell an unchanged value)
			env := newAppearanceTestRouter(t, tt.perms...)
			stored := existingSettings()
			stored.Theme, stored.AccentColor = core.ThemeEmber, "#ff4d8d"
			env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil).AnyTimes()
			w := env.do(http.MethodPatch, "/settings", tt.body)
			if w.Code != tt.code {
				t.Fatalf("got %d, want %d: %s", w.Code, tt.code, w.Body.String())
			}
		})
	}
}

func TestPatchSettings_CustomAccentAllowed(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceCustomize, core.PermAppearanceCustomAccent)
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(existingSettings(), nil)
	env.settingsRepo.EXPECT().Upsert(gomock.Any()).Return(nil)
	env.appearRepo.EXPECT().Get().Return(nil, nil)

	w := env.do(http.MethodPatch, "/settings", `{"accent_color": "#123456"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if got := decodeAppearance(t, w); got.AccentColor != "#123456" {
		t.Fatalf("appearance = %+v", got)
	}
}

func TestUpdateAllSettings_AppearanceNeedsPermission(t *testing.T) {
	env := newAppearanceTestRouter(t)
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(existingSettings(), nil)
	w := env.do(http.MethodPut, "/settings", strings.Replace(fullPutBody, `"grid_density": "comfortable"`, `"grid_density": "comfortable", "theme": "oled"`, 1))
	if w.Code != http.StatusForbidden {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
}

// A client sending back the values it read is not refused for the unchanged theme and accent.
func TestPatchSettings_UnchangedAppearanceWithoutPermission(t *testing.T) {
	env := newAppearanceTestRouter(t)
	stored := existingSettings()
	stored.Theme, stored.AccentColor = core.ThemeOLED, "#123456"
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil).Times(2)
	env.settingsRepo.EXPECT().Upsert(gomock.Any()).Return(nil)
	env.appearRepo.EXPECT().Get().Return(nil, nil)

	w := env.do(http.MethodPatch, "/settings", `{"grid_density": "compact", "theme": "oled", "accent_color": "#123456"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	// still not applied: no appearance:customize
	if got := decodeAppearance(t, w); got.Theme != core.DefaultAppearanceTheme {
		t.Fatalf("appearance = %+v", got)
	}
}

func TestGetInstanceAppearance_Public(t *testing.T) {
	env := newAppearanceTestRouter(t)
	env.appearRepo.EXPECT().Get().Return(&data.InstanceAppearance{Theme: core.ThemeContrast, AccentColor: "#38bdf8"}, nil)
	w := env.do(http.MethodGet, "/appearance", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"theme":"contrast","accent_color":"#38bdf8"}` {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
}

func TestGetMyAppearance(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceCustomize)
	stored := existingSettings()
	stored.Theme = core.ThemeGraphite
	env.settingsRepo.EXPECT().GetByUserID(uint(1)).Return(stored, nil)
	env.appearRepo.EXPECT().Get().Return(nil, nil)
	w := env.do(http.MethodGet, "/settings/appearance", "")
	var got data.AppearanceView
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if got.Theme != core.ThemeGraphite || got.DefaultTheme != core.DefaultAppearanceTheme {
		t.Fatalf("appearance = %+v", got)
	}
}

func TestUpdateInstanceAppearance(t *testing.T) {
	env := newAppearanceTestRouter(t, core.PermAppearanceManageDefault)
	by := uint(1)
	env.appearRepo.EXPECT().Save(core.ThemeOLED, "#a78bfa", &by).Return(nil)
	w := env.do(http.MethodPut, "/admin/appearance", `{"theme": "oled", "accent_color": "#A78BFA"}`)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"theme":"oled","accent_color":"#a78bfa"}` {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateInstanceAppearance_Refused(t *testing.T) {
	tests := []struct {
		name  string
		perms []string
		body  string
		code  int
	}{
		{"without the permission", []string{core.PermAppearanceCustomize}, `{"theme": "oled", "accent_color": "#ff4d4d"}`, http.StatusForbidden},
		{"missing accent", []string{core.PermAppearanceManageDefault}, `{"theme": "oled"}`, http.StatusBadRequest},
		{"unknown theme", []string{core.PermAppearanceManageDefault}, `{"theme": "light", "accent_color": "#ff4d4d"}`, http.StatusBadRequest},
		{"malformed color", []string{core.PermAppearanceManageDefault}, `{"theme": "oled", "accent_color": "#ff4"}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newAppearanceTestRouter(t, tt.perms...)
			if w := env.do(http.MethodPut, "/admin/appearance", tt.body); w.Code != tt.code {
				t.Fatalf("got %d, want %d: %s", w.Code, tt.code, w.Body.String())
			}
		})
	}
}
