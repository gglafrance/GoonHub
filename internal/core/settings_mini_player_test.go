package core

import (
	"testing"

	"goonhub/internal/data"
)

func TestWithMiniPlayer(t *testing.T) {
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
			settings := &data.UserSettings{MiniPlayer: tt.current}
			if err := WithMiniPlayer(tt.in)(settings); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if settings.MiniPlayer != tt.want {
				t.Fatalf("got %v, want %v", settings.MiniPlayer, tt.want)
			}
		})
	}
}

func TestDefaultSettings_MiniPlayerOn(t *testing.T) {
	if !defaultUserSettings(1).MiniPlayer {
		t.Fatal("expected the mini-player to be on by default")
	}
}
