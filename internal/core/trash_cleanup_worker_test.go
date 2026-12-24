package core

import (
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"testing"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func TestTrashCleanupWorker_UsesRetentionFromSettings(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockSceneRepository(ctrl)
	settings := mocks.NewMockAppSettingsRepository(ctrl)
	settings.EXPECT().Get().Return(&data.AppSettingsRecord{TrashRetentionDays: 30}, nil)
	repo.EXPECT().GetExpiredTrashScenes(30).Return(nil, nil)

	w := NewTrashCleanupWorker(&SceneService{Repo: repo, logger: zap.NewNop()}, repo, settings, zap.NewNop())
	w.cleanup()
}

func TestTrashCleanupWorker_SkipsRetentionBelowOneDay(t *testing.T) {
	for _, days := range []int{0, -1} {
		ctrl := gomock.NewController(t)
		repo := mocks.NewMockSceneRepository(ctrl)
		settings := mocks.NewMockAppSettingsRepository(ctrl)
		settings.EXPECT().Get().Return(&data.AppSettingsRecord{TrashRetentionDays: days}, nil)
		// No GetExpiredTrashScenes nor HardDelete expected: the trash is left alone

		w := NewTrashCleanupWorker(&SceneService{Repo: repo, logger: zap.NewNop()}, repo, settings, zap.NewNop())
		w.cleanup()
		ctrl.Finish()
	}
}

func TestTrashCleanupWorker_StopsBeforeDeletingWhenStopped(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockSceneRepository(ctrl)
	repo.EXPECT().GetExpiredTrashScenes(defaultTrashRetentionDays).Return([]data.Scene{{ID: 1}, {ID: 2}}, nil)
	// Stopped: no HardDelete expected

	w := NewTrashCleanupWorker(&SceneService{Repo: repo, logger: zap.NewNop()}, repo, nil, zap.NewNop())
	w.Stop()
	w.cleanup()
}

func TestTrashCleanupWorker_StartStop(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockSceneRepository(ctrl)
	repo.EXPECT().GetExpiredTrashScenes(defaultTrashRetentionDays).Return(nil, nil)

	w := NewTrashCleanupWorker(&SceneService{Repo: repo, logger: zap.NewNop()}, repo, nil, zap.NewNop())
	w.Start()
	w.Start() // second start is a no-op
	w.Stop()
	w.Stop() // idempotent
}

func TestTrashCleanupWorker_StopWithoutStart(t *testing.T) {
	w := NewTrashCleanupWorker(nil, nil, nil, zap.NewNop())
	w.Stop()
}
