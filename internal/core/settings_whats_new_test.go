package core

import (
	"testing"

	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestWithWhatsNewAutoOpen(t *testing.T) {
	on, off := true, false
	for _, tt := range []struct {
		name    string
		current bool
		in      *bool
		want    bool
	}{
		{"nil keeps on", true, nil, true},
		{"nil keeps off", false, nil, false},
		{"turn off", true, &off, false},
		{"turn on", false, &on, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			settings := &data.UserSettings{WhatsNewAutoOpen: tt.current}
			if err := WithWhatsNewAutoOpen(tt.in)(settings); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if settings.WhatsNewAutoOpen != tt.want {
				t.Fatalf("got %v, want %v", settings.WhatsNewAutoOpen, tt.want)
			}
		})
	}
}

func TestGetSettings_WhatsNewAutoOpenDefaultsOn(t *testing.T) {
	svc, settingsRepo, _ := newTestSettingsService(t)
	settingsRepo.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)
	settings, err := svc.GetSettings(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !settings.WhatsNewAutoOpen {
		t.Fatal("expected the What's new window to open on its own by default")
	}
}

// The first save of the homepage layout or of the parsing rules creates the row with the
// defaults: the booleans that are on by default stay on.
func TestFirstSave_KeepsBooleanDefaults(t *testing.T) {
	for _, save := range []struct {
		name string
		run  func(*SettingsService) error
	}{
		{"homepage", func(s *SettingsService) error {
			_, err := s.UpdateHomepageConfig(1, data.DefaultHomepageConfig())
			return err
		}},
		{"parsing rules", func(s *SettingsService) error {
			_, err := s.UpdateParsingRules(1, data.DefaultParsingRulesSettings())
			return err
		}},
	} {
		t.Run(save.name, func(t *testing.T) {
			svc, settingsRepo, _ := newTestSettingsService(t)
			settingsRepo.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)
			var saved *data.UserSettings
			settingsRepo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(s *data.UserSettings) error {
				saved = s
				return nil
			})
			if err := save.run(svc); err != nil {
				t.Fatalf("save: %v", err)
			}
			if saved == nil || !saved.WhatsNewAutoOpen || !saved.AmbientGlow || !saved.PlayerGestures {
				t.Fatalf("new row lost its defaults: %+v", saved)
			}
		})
	}
}
