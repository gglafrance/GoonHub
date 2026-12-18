package core

import (
	"testing"

	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestWithAmbientGlow(t *testing.T) {
	on, off := true, false
	tests := []struct {
		name    string
		current bool
		in      *bool
		want    bool
	}{
		{"nil keeps on", true, nil, true},
		{"nil keeps off", false, nil, false},
		{"turn off", true, &off, false},
		{"turn on", false, &on, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := &data.UserSettings{AmbientGlow: tt.current}
			if err := WithAmbientGlow(tt.in)(settings); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if settings.AmbientGlow != tt.want {
				t.Fatalf("got %v, want %v", settings.AmbientGlow, tt.want)
			}
		})
	}
}

func TestGetSettings_AmbientGlowDefaultsOn(t *testing.T) {
	svc, settingsRepo, _ := newTestSettingsService(t)
	settingsRepo.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)

	settings, err := svc.GetSettings(1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !settings.AmbientGlow {
		t.Fatal("expected the ambient glow on by default")
	}
}

// A first update creates the row with the glow on, or off when that update turns it off.
func TestUpdateSettings_NewRowAmbientGlow(t *testing.T) {
	on, off := true, false
	for _, tt := range []struct {
		name string
		opt  SettingsOption
		want bool
	}{
		{"other setting", WithScrubber(&on), true},
		{"glow off", WithAmbientGlow(&off), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, settingsRepo, _ := newTestSettingsService(t)
			settingsRepo.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)
			var saved *data.UserSettings
			settingsRepo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(s *data.UserSettings) error {
				saved = s
				return nil
			}).AnyTimes()
			if _, err := svc.UpdateSettings(1, tt.opt); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if saved == nil || saved.AmbientGlow != tt.want {
				t.Fatalf("unexpected new row: %+v", saved)
			}
		})
	}
}
