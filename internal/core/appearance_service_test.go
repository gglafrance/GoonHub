package core

import (
	"errors"
	"os"
	"regexp"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func newAppearanceTestService(t *testing.T) (*AppearanceService, *mocks.MockInstanceAppearanceRepository, *EventBus) {
	t.Helper()
	repo := mocks.NewMockInstanceAppearanceRepository(gomock.NewController(t))
	bus := NewEventBus(zap.NewNop())
	return NewAppearanceService(repo, bus, zap.NewNop()), repo, bus
}

func customizer(perms ...string) *UserAccess {
	return NewUserAccess(1, "user", false, append([]string{PermAppearanceCustomize}, perms...)...)
}

func TestNormalizeAccentColor(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"#ff4d4d", "#ff4d4d", true},
		{"#FF4D4D", "#ff4d4d", true},
		{"FF4D4D", "#ff4d4d", true},
		{"  #12ab9F ", "#12ab9f", true},
		{"", "", false},
		{"#fff", "", false},
		{"#ff4d4d4d", "", false},
		{"#gg0000", "", false},
		{"red", "", false},
		{"##ff4d4d", "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizeAccentColor(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("NormalizeAccentColor(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestAppearanceCatalog(t *testing.T) {
	if !IsAppearanceTheme(DefaultAppearanceTheme) || IsAppearanceTheme("") || IsAppearanceTheme("light") {
		t.Fatal("theme check")
	}
	if !IsAccentPreset(DefaultAccentColor) || IsAccentPreset("#123456") {
		t.Fatal("preset check")
	}
	for _, p := range AccentPresets {
		if c, ok := NormalizeAccentColor(p); !ok || c != p {
			t.Fatalf("preset %q is not a normalized color", p)
		}
	}
}

// The frontend holds the colors of the themes and presets (web/app/utils/themes.ts): both
// catalogs must list the same ids and colors, in the same order.
func TestAppearanceCatalog_MatchesFrontend(t *testing.T) {
	src, err := os.ReadFile("../../web/app/utils/themes.ts")
	if err != nil {
		t.Fatalf("read themes.ts: %v", err)
	}
	var themes []string
	for _, m := range regexp.MustCompile(`(?m)^\s+id: '([a-z0-9-]+)',\s*// theme$`).FindAllStringSubmatch(string(src), -1) {
		themes = append(themes, m[1])
	}
	if !equalStrings(themes, AppearanceThemes) {
		t.Fatalf("themes.ts themes = %v, want %v", themes, AppearanceThemes)
	}
	var presets []string
	for _, m := range regexp.MustCompile(`(?m)^\s+\{ id: '[a-z]+', name: '[A-Za-z]+', color: '(#[0-9a-f]{6})' \},$`).FindAllStringSubmatch(string(src), -1) {
		presets = append(presets, m[1])
	}
	if !equalStrings(presets, AccentPresets) {
		t.Fatalf("themes.ts accent presets = %v, want %v", presets, AccentPresets)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestAppearanceService_DefaultWithoutRow(t *testing.T) {
	svc, repo, _ := newAppearanceTestService(t)
	// read once, then from memory
	repo.EXPECT().Get().Return(nil, nil).Times(1)
	for i := 0; i < 2; i++ {
		def, err := svc.Default()
		if err != nil || def != BuiltinAppearanceDefault() {
			t.Fatalf("default = %+v, %v", def, err)
		}
	}
}

func TestAppearanceService_DefaultSanitizesStoredRow(t *testing.T) {
	svc, repo, _ := newAppearanceTestService(t)
	repo.EXPECT().Get().Return(&data.InstanceAppearance{ID: 1, Theme: "removed-theme", AccentColor: "#2DD4BF"}, nil)
	def, err := svc.Default()
	if err != nil {
		t.Fatal(err)
	}
	if def.Theme != DefaultAppearanceTheme || def.AccentColor != "#2dd4bf" {
		t.Fatalf("default = %+v", def)
	}
}

func TestAppearanceService_DefaultReadError(t *testing.T) {
	svc, repo, _ := newAppearanceTestService(t)
	repo.EXPECT().Get().Return(nil, errors.New("db down"))
	if _, err := svc.Default(); err == nil {
		t.Fatal("expected an error")
	}
	// errors are not cached
	repo.EXPECT().Get().Return(&data.InstanceAppearance{Theme: ThemeOLED, AccentColor: "#5b7cff"}, nil)
	if def, err := svc.Default(); err != nil || def.Theme != ThemeOLED {
		t.Fatalf("default = %+v, %v", def, err)
	}
}

func TestAppearanceService_SetDefault(t *testing.T) {
	svc, repo, bus := newAppearanceTestService(t)
	subID, events := bus.Subscribe()
	defer bus.Unsubscribe(subID)

	repo.EXPECT().Get().Return(nil, nil)
	if _, err := svc.Default(); err != nil {
		t.Fatal(err)
	}

	by := uint(7)
	repo.EXPECT().Save(ThemeEmber, "#ffb020", &by).Return(nil)
	def, err := svc.SetDefault(ThemeEmber, "#FFB020", 7)
	if err != nil {
		t.Fatal(err)
	}
	if def.Theme != ThemeEmber || def.AccentColor != "#ffb020" {
		t.Fatalf("set default = %+v", def)
	}

	select {
	case ev := <-events:
		d, _ := ev.Data.(map[string]any)
		if ev.Type != AppearanceDefaultEvent || ev.UserID != 0 || d["theme"] != ThemeEmber || d["accent_color"] != "#ffb020" {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}

	// the cache was dropped: the next read sees the new row
	repo.EXPECT().Get().Return(&data.InstanceAppearance{Theme: ThemeEmber, AccentColor: "#ffb020"}, nil)
	if got, err := svc.Default(); err != nil || got != def {
		t.Fatalf("default after set = %+v, %v", got, err)
	}
}

func TestAppearanceService_SetDefaultValidation(t *testing.T) {
	svc, _, _ := newAppearanceTestService(t)
	for _, tt := range []struct{ theme, accent string }{
		{"", "#ff4d4d"},
		{"light", "#ff4d4d"},
		{ThemeOLED, ""},
		{ThemeOLED, "#fff"},
	} {
		if _, err := svc.SetDefault(tt.theme, tt.accent, 1); !apperrors.IsValidation(err) {
			t.Errorf("SetDefault(%q, %q) = %v, want a validation error", tt.theme, tt.accent, err)
		}
	}
}

func TestAppearanceService_SetDefaultSaveError(t *testing.T) {
	svc, repo, _ := newAppearanceTestService(t)
	repo.EXPECT().Save(ThemeOLED, DefaultAccentColor, gomock.Any()).Return(errors.New("db down"))
	if _, err := svc.SetDefault(ThemeOLED, DefaultAccentColor, 0); err == nil {
		t.Fatal("expected an error")
	}
}

func TestResolveAppearance(t *testing.T) {
	def := AppearanceDefault{Theme: ThemeGraphite, AccentColor: "#5b7cff"}
	tests := []struct {
		name          string
		theme, accent string
		access        *UserAccess
		wantTheme     string
		wantAccent    string
	}{
		{"nothing stored follows the default", "", "", customizer(), ThemeGraphite, "#5b7cff"},
		{"own choice", ThemeOLED, "#ff4d8d", customizer(), ThemeOLED, "#ff4d8d"},
		{"without customize the default", ThemeOLED, "#ff4d8d", NewUserAccess(1, "user", false, PermScenesView), ThemeGraphite, "#5b7cff"},
		{"no access the default", ThemeOLED, "#ff4d8d", nil, ThemeGraphite, "#5b7cff"},
		{"custom color without custom_accent", ThemeOLED, "#123456", customizer(), ThemeOLED, "#5b7cff"},
		{"custom color with custom_accent", ThemeOLED, "#123456", customizer(PermAppearanceCustomAccent), ThemeOLED, "#123456"},
		{"unknown theme falls back alone", "removed", "#ff4d8d", customizer(), ThemeGraphite, "#ff4d8d"},
		{"superuser", ThemeContrast, "#abcdef", NewUserAccess(1, "admin", true), ThemeContrast, "#abcdef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := ResolveAppearance(tt.theme, tt.accent, def, tt.access)
			if v.Theme != tt.wantTheme || v.AccentColor != tt.wantAccent {
				t.Fatalf("got %s %s, want %s %s", v.Theme, v.AccentColor, tt.wantTheme, tt.wantAccent)
			}
			if v.DefaultTheme != def.Theme || v.DefaultAccentColor != def.AccentColor {
				t.Fatalf("default = %s %s", v.DefaultTheme, v.DefaultAccentColor)
			}
		})
	}
}

func TestAppearanceService_View(t *testing.T) {
	svc, repo, _ := newAppearanceTestService(t)
	repo.EXPECT().Get().Return(nil, nil)
	v, err := svc.View(&data.UserSettings{Theme: ThemeOLED}, customizer())
	if err != nil || v.Theme != ThemeOLED || v.AccentColor != DefaultAccentColor {
		t.Fatalf("view = %+v, %v", v, err)
	}
	v, err = svc.View(nil, customizer())
	if err != nil || v.Theme != DefaultAppearanceTheme {
		t.Fatalf("view without settings = %+v, %v", v, err)
	}
}

func TestCheckAppearanceChange(t *testing.T) {
	s := func(v string) *string { return &v }
	tests := []struct {
		name      string
		theme     *string
		accent    *string
		access    *UserAccess
		forbidden bool
	}{
		{"no change needs nothing", nil, nil, nil, false},
		{"theme without customize", s(ThemeOLED), nil, NewUserAccess(1, "user", false), true},
		{"reset without customize", s(""), s(""), NewUserAccess(1, "user", false), true},
		{"theme with customize", s(ThemeOLED), nil, customizer(), false},
		{"preset with customize", nil, s("#FF4D8D"), customizer(), false},
		{"custom color without custom_accent", nil, s("#123456"), customizer(), true},
		{"custom color with custom_accent", nil, s("#123456"), customizer(PermAppearanceCustomAccent), false},
		{"custom_accent alone is not enough", nil, s("#123456"), NewUserAccess(1, "user", false, PermAppearanceCustomAccent), true},
		{"malformed color is left to validation", nil, s("nope"), customizer(), false},
		{"reset accent with customize", nil, s(""), customizer(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckAppearanceChange(tt.theme, tt.accent, tt.access)
			if tt.forbidden != apperrors.IsForbidden(err) || (!tt.forbidden && err != nil) {
				t.Fatalf("err = %v, forbidden %v", err, tt.forbidden)
			}
		})
	}
}

func TestWithAppearance(t *testing.T) {
	s := func(v string) *string { return &v }
	settings := &data.UserSettings{Theme: ThemeOLED, AccentColor: "#ff4d8d"}
	if err := WithAppearance(nil, nil)(settings); err != nil || settings.Theme != ThemeOLED || settings.AccentColor != "#ff4d8d" {
		t.Fatalf("nil keeps: %+v, %v", settings, err)
	}
	if err := WithAppearance(s(ThemeEmber), s("#ABCDEF"))(settings); err != nil || settings.Theme != ThemeEmber || settings.AccentColor != "#abcdef" {
		t.Fatalf("set: %+v, %v", settings, err)
	}
	if err := WithAppearance(s(""), s(""))(settings); err != nil || settings.Theme != "" || settings.AccentColor != "" {
		t.Fatalf("reset: %+v, %v", settings, err)
	}
	if err := WithAppearance(s("light"), nil)(settings); !apperrors.IsValidation(err) {
		t.Fatalf("unknown theme: %v", err)
	}
	if err := WithAppearance(nil, s("#fff"))(settings); !apperrors.IsValidation(err) {
		t.Fatalf("short color: %v", err)
	}
}
