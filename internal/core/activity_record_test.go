package core

import (
	"errors"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

var activityTestNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func newTestActivityService(t *testing.T) (*ActivityService, *mocks.MockActivityRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockActivityRepository(ctrl)
	svc := NewActivityService(repo, nil, nil, config.SocialConfig{ActivityCoalesceMinutes: 10}, zap.NewNop())
	svc.now = func() time.Time { return activityTestNow }
	return svc, repo
}

func TestActivity_NilServiceIsSafe(t *testing.T) {
	var s *ActivityService
	s.SceneLiked(1, 2)
	s.SceneUnliked(1, 2)
	s.SceneRated(1, 2, 4)
	s.RatingCleared(1, 2)
	s.SceneJizzed(1, 2)
	s.MarkerCreated(1, 2, 3)
	s.PlaylistVisibilityChanged(1, &data.Playlist{Visibility: "public"}, "")
	s.PlaylistItemsAdded(1, &data.Playlist{Visibility: "public"}, 2)
	s.ListCreated(1, data.ProfileList{ID: 1, Audience: "public"})
	s.Befriended(1, 2)
	s.Unfriended(1, 2)
	s.Followed(1, 2)
	s.Unfollowed(1, 2)
	s.LobbyOpened(1, 2, "u", "n")
	s.Start()
	s.Stop()
}

func TestActivity_RatingInsertedThenCoalesced(t *testing.T) {
	svc, repo := newTestActivityService(t)
	since := activityTestNow.Add(-10 * time.Minute)

	// First rating: nothing recent, inserted with its value
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneRated, uint(7), since).Return(nil, nil)
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, a *data.UserActivity) error {
		if a.Kind != data.ActivitySceneRated || a.SubjectID != 7 || a.SceneID == nil || *a.SceneID != 7 {
			t.Fatalf("inserted %+v", a)
		}
		if a.Payload.Rating == nil || *a.Payload.Rating != 3.5 {
			t.Fatalf("payload = %+v, want rating 3.5", a.Payload)
		}
		if !a.CreatedAt.Equal(activityTestNow) {
			t.Fatalf("created at %v", a.CreatedAt)
		}
		return nil
	})
	svc.SceneRated(1, 7, 3.5)

	// Rated again within the window: the same activity, last value, moved to now
	old := 3.5
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneRated, uint(7), since).
		Return(&data.UserActivity{ID: 40, Payload: data.ActivityPayload{Rating: &old}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(40), gomock.Any(), activityTestNow).DoAndReturn(func(_ any, _ uint, p data.ActivityPayload, _ time.Time) error {
		if p.Rating == nil || *p.Rating != 5 {
			t.Fatalf("payload = %+v, want rating 5", p)
		}
		return nil
	})
	svc.SceneRated(1, 7, 5)
}

func TestActivity_JizzCountsUpWithinWindow(t *testing.T) {
	svc, repo := newTestActivityService(t)
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(7), gomock.Any()).
		Return(&data.UserActivity{ID: 3, Payload: data.ActivityPayload{Count: 2}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(3), data.ActivityPayload{Count: 3}, activityTestNow).Return(nil)
	svc.SceneJizzed(1, 7)
}

func TestActivity_UndoWithinWindowAndRelationRemoval(t *testing.T) {
	svc, repo := newTestActivityService(t)
	// unlike: only the activity of the window
	repo.EXPECT().DeleteFor(gomock.Any(), uint(1), data.ActivitySceneLiked, uint(7), activityTestNow.Add(-10*time.Minute)).Return(int64(1), nil)
	svc.SceneUnliked(1, 7)
	// clear rating: the same
	repo.EXPECT().DeleteFor(gomock.Any(), uint(1), data.ActivitySceneRated, uint(7), activityTestNow.Add(-10*time.Minute)).Return(int64(0), nil)
	svc.RatingCleared(1, 7)
	// unfollow and unfriend: whatever their age
	repo.EXPECT().DeleteFor(gomock.Any(), uint(1), data.ActivityFollow, uint(2), time.Time{}).Return(int64(1), nil)
	svc.Unfollowed(1, 2)
	repo.EXPECT().DeleteFor(gomock.Any(), uint(1), data.ActivityFriendship, uint(2), time.Time{}).Return(int64(1), nil)
	repo.EXPECT().DeleteFor(gomock.Any(), uint(2), data.ActivityFriendship, uint(1), time.Time{}).Return(int64(1), nil)
	svc.Unfriended(1, 2)
}

func TestActivity_NoCoalescingWindow(t *testing.T) {
	svc, repo := newTestActivityService(t)
	svc.cfg.ActivityCoalesceMinutes = 0
	// a like is inserted without looking for a recent one; an unlike deletes nothing
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Return(nil)
	svc.SceneLiked(1, 7)
	svc.SceneUnliked(1, 7)
}

func TestActivity_FriendshipRecordedForBothUsers(t *testing.T) {
	svc, repo := newTestActivityService(t)
	var got [][2]uint
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(func(_ any, a *data.UserActivity) error {
		got = append(got, [2]uint{a.UserID, a.SubjectID})
		return nil
	})
	svc.Befriended(3, 4)
	if len(got) != 2 || got[0] != [2]uint{3, 4} || got[1] != [2]uint{4, 3} {
		t.Fatalf("inserted %v", got)
	}
	// self or empty: nothing
	svc.Befriended(3, 3)
	svc.Befriended(0, 3)
}

func TestActivity_PlaylistOnlyWhenSharedBeyondOwner(t *testing.T) {
	svc, repo := newTestActivityService(t)
	p := &data.Playlist{ID: 5, UUID: uuid.New(), Name: "Mix", Visibility: "friends"}

	// private -> friends: published once
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivityPlaylistPublished, uint(5), gomock.Any()).Return(nil, nil)
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, a *data.UserActivity) error {
		if a.Payload.Title != "Mix" || a.Payload.UUID != p.UUID.String() || a.SceneID != nil {
			t.Fatalf("inserted %+v", a)
		}
		return nil
	})
	svc.PlaylistVisibilityChanged(1, p, "private")

	// friends -> public: already shared, nothing
	svc.PlaylistVisibilityChanged(1, &data.Playlist{ID: 5, Visibility: "public"}, "friends")
	// created private: nothing
	svc.PlaylistVisibilityChanged(1, &data.Playlist{ID: 6, Visibility: "private"}, "")
	// items added to a private playlist: nothing
	svc.PlaylistItemsAdded(1, &data.Playlist{ID: 6, Visibility: "private"}, 3)

	// items added to a shared playlist add up
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivityPlaylistUpdated, uint(5), gomock.Any()).
		Return(&data.UserActivity{ID: 9, Payload: data.ActivityPayload{Added: 2}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(9), gomock.Any(), activityTestNow).DoAndReturn(func(_ any, _ uint, pl data.ActivityPayload, _ time.Time) error {
		if pl.Added != 5 {
			t.Fatalf("added = %d, want 5", pl.Added)
		}
		return nil
	})
	svc.PlaylistItemsAdded(1, p, 3)
}

func TestActivity_PrivateListNotRecorded(t *testing.T) {
	svc, repo := newTestActivityService(t)
	svc.ListCreated(1, data.ProfileList{ID: 3, Audience: "private"})
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Return(nil)
	svc.ListCreated(1, data.ProfileList{ID: 4, Audience: "public", Title: "Best"})
}

func TestActivity_WriteErrorsAreSwallowed(t *testing.T) {
	svc, repo := newTestActivityService(t)
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Return(errors.New("db down"))
	svc.MarkerCreated(1, 2, 3)
	repo.EXPECT().Recent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("db down"))
	svc.SceneLiked(1, 2)
}

func TestActivity_CleanupDeletesInBatches(t *testing.T) {
	svc, repo := newTestActivityService(t)
	svc.cfg.ActivityRetentionDays = 90
	before := activityTestNow.Add(-90 * 24 * time.Hour)
	gomock.InOrder(
		repo.EXPECT().DeleteOlderThan(gomock.Any(), before, activityCleanupBatch).Return(int64(activityCleanupBatch), nil),
		repo.EXPECT().DeleteOlderThan(gomock.Any(), before, activityCleanupBatch).Return(int64(12), nil),
	)
	if n := svc.Cleanup(t.Context()); n != activityCleanupBatch+12 {
		t.Fatalf("deleted %d", n)
	}
	svc.cfg.ActivityRetentionDays = 0
	if n := svc.Cleanup(t.Context()); n != 0 {
		t.Fatalf("retention 0 deleted %d", n)
	}
}

// "O all" of a mosaic: one activity per scene (coalesced like a single O), one push for all.
func TestActivity_ScenesJizzedOnePush(t *testing.T) {
	svc, repo := newTestActivityService(t)
	// scene 7 already has an O in the window, 8 and 9 are new
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(7), gomock.Any()).
		Return(&data.UserActivity{ID: 3, Payload: data.ActivityPayload{Count: 1}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(3), data.ActivityPayload{Count: 2}, activityTestNow).Return(nil)
	for _, id := range []uint{8, 9} {
		repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, id, gomock.Any()).Return(nil, nil)
	}
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(func(_ any, a *data.UserActivity) error {
		if a.Kind != data.ActivitySceneJizzed || a.Payload.Count != 1 {
			t.Fatalf("inserted %+v", a)
		}
		return nil
	})
	for len(svc.pushes) > 0 {
		<-svc.pushes
	}
	svc.ScenesJizzed(1, []uint{7, 8, 9})
	if n := len(svc.pushes); n != 1 {
		t.Fatalf("pushes = %d, want 1", n)
	}
	// nothing new (all coalesced): no push
	<-svc.pushes
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(7), gomock.Any()).
		Return(&data.UserActivity{ID: 3, Payload: data.ActivityPayload{Count: 2}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(3), data.ActivityPayload{Count: 3}, activityTestNow).Return(nil)
	svc.ScenesJizzed(1, []uint{7})
	if n := len(svc.pushes); n != 0 {
		t.Fatalf("pushes after a coalesced O = %d", n)
	}
	var nilSvc *ActivityService
	nilSvc.ScenesJizzed(1, []uint{1})
	nilSvc.JizzUndone(1, 1)
}

// Undo of one O: the count of the window's activity goes down (its time kept), or it goes.
func TestActivity_JizzUndone(t *testing.T) {
	svc, repo := newTestActivityService(t)
	at := activityTestNow.Add(-2 * time.Minute)
	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(7), gomock.Any()).
		Return(&data.UserActivity{ID: 3, CreatedAt: at, Payload: data.ActivityPayload{Count: 3}}, nil)
	repo.EXPECT().Touch(gomock.Any(), uint(3), data.ActivityPayload{Count: 2}, at).Return(nil)
	svc.JizzUndone(1, 7)

	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(8), gomock.Any()).
		Return(&data.UserActivity{ID: 4, CreatedAt: at, Payload: data.ActivityPayload{Count: 1}}, nil)
	repo.EXPECT().DeleteFor(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(8), at).Return(int64(1), nil)
	svc.JizzUndone(1, 8)

	repo.EXPECT().Recent(gomock.Any(), uint(1), data.ActivitySceneJizzed, uint(9), gomock.Any()).Return(nil, nil)
	svc.JizzUndone(1, 9)
}
