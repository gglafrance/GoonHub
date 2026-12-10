package core

import (
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

func TestGetProgress_DedupesAndMaps(t *testing.T) {
	svc, repo, _ := newTestWatchHistoryService(t)
	repo.EXPECT().ListInProgress(uint(1), []uint{7, 9}).Return([]data.SceneWatchProgress{
		{SceneID: 7, LastPosition: 120, Duration: 600},
	}, nil)

	progress, err := svc.GetProgress(1, []uint{7, 0, 9, 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(progress) != 1 || progress[7] != (WatchProgress{LastPosition: 120, Duration: 600}) {
		t.Fatalf("progress = %#v", progress)
	}
}

func TestGetProgress_EmptySkipsTheRepository(t *testing.T) {
	svc, _, _ := newTestWatchHistoryService(t)
	progress, err := svc.GetProgress(1, nil)
	if err != nil || len(progress) != 0 {
		t.Fatalf("progress = %#v, err = %v", progress, err)
	}
}

func TestGetProgress_TooManyScenes(t *testing.T) {
	svc, _, _ := newTestWatchHistoryService(t)
	ids := make([]uint, MaxProgressSceneIDs+1)
	for i := range ids {
		ids[i] = uint(i + 1)
	}
	if _, err := svc.GetProgress(1, ids); !apperrors.IsValidation(err) {
		t.Fatalf("expected a validation error, got %v", err)
	}
}

func TestWithCardWatchProgress(t *testing.T) {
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
			settings := &data.UserSettings{CardWatchProgress: tt.current}
			if err := WithCardWatchProgress(tt.in)(settings); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if settings.CardWatchProgress != tt.want {
				t.Fatalf("got %v, want %v", settings.CardWatchProgress, tt.want)
			}
		})
	}
}

func TestDefaultSettings_CardWatchProgressOn(t *testing.T) {
	if !defaultUserSettings(1).CardWatchProgress {
		t.Fatal("expected the cards progress bar to be on by default")
	}
}
