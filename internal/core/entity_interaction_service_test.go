package core

import (
	"errors"
	"reflect"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

// The interactions of actors and studios behave the same: the same scenario runs on both.
func TestEntityInteractionServices(t *testing.T) {
	type service interface {
		SetRating(userID, id uint, rating float64) error
		ClearRating(userID, id uint) error
		GetRating(userID, id uint) (float64, error)
		ToggleLike(userID, id uint) (bool, error)
		IsLiked(userID, id uint) (bool, error)
	}
	type recorder interface {
		UpsertRating(userID, id, rating any) *gomock.Call
		DeleteRating(userID, id any) *gomock.Call
		GetRating(userID, id any) *gomock.Call
		SetLike(userID, id any) *gomock.Call
		DeleteLike(userID, id any) *gomock.Call
		IsLiked(userID, id any) *gomock.Call
		GetAllInteractions(userID, id any) *gomock.Call
	}
	const user, id = uint(1), uint(9)
	dbErr := errors.New("db down")

	run := func(t *testing.T, kind string, s service, e recorder, logs *observer.ObservedLogs, rated any, getAll func() (float64, bool, error)) {
		// failed checks the error text and the logged line of a failure
		failed := func(err error, text, log string) {
			t.Helper()
			if err == nil || err.Error() != text+": db down" || !errors.Is(err, dbErr) {
				t.Errorf("error %v, want %q", err, text)
			}
			entries := logs.TakeAll()
			fields := map[string]any{"userID": uint64(user), kind + "ID": uint64(id), "error": "db down"}
			if len(entries) != 1 || entries[0].Level != zap.ErrorLevel || entries[0].Message != log || !reflect.DeepEqual(entries[0].ContextMap(), fields) {
				t.Errorf("logs %v, want %q %v", entries, log, fields)
			}
		}

		for rating, want := range map[float64]string{
			0: "rating must be between 0.5 and 5.0", 0.4: "rating must be between 0.5 and 5.0",
			5.1: "rating must be between 0.5 and 5.0", 2.3: "rating must be in 0.5 increments",
		} {
			if err := s.SetRating(user, id, rating); err == nil || err.Error() != want {
				t.Errorf("rating %v: %v", rating, err)
			}
		}
		for _, rating := range []float64{0.5, 3.5, 5} {
			e.UpsertRating(user, id, rating).Return(nil)
			if err := s.SetRating(user, id, rating); err != nil {
				t.Errorf("rating %v: %v", rating, err)
			}
		}
		e.UpsertRating(user, id, 4.0).Return(dbErr)
		failed(s.SetRating(user, id, 4), "failed to set rating", "failed to set "+kind+" rating")

		e.DeleteRating(user, id).Return(nil)
		if err := s.ClearRating(user, id); err != nil {
			t.Error(err)
		}
		e.DeleteRating(user, id).Return(dbErr)
		failed(s.ClearRating(user, id), "failed to clear rating", "failed to clear "+kind+" rating")

		e.GetRating(user, id).Return(rated, nil)
		if r, err := s.GetRating(user, id); r != 3.5 || err != nil {
			t.Errorf("rating: %v %v", r, err)
		}
		e.GetRating(user, id).Return(nil, gorm.ErrRecordNotFound)
		if r, err := s.GetRating(user, id); r != 0 || err != nil {
			t.Errorf("without rating: %v %v", r, err)
		}
		e.GetRating(user, id).Return(nil, dbErr)
		_, err := s.GetRating(user, id)
		failed(err, "failed to get rating", "failed to get "+kind+" rating")

		e.IsLiked(user, id).Return(false, nil)
		e.SetLike(user, id).Return(nil)
		if liked, err := s.ToggleLike(user, id); !liked || err != nil {
			t.Errorf("like: %v %v", liked, err)
		}
		e.IsLiked(user, id).Return(true, nil)
		e.DeleteLike(user, id).Return(nil)
		if liked, err := s.ToggleLike(user, id); liked || err != nil {
			t.Errorf("unlike: %v %v", liked, err)
		}
		e.IsLiked(user, id).Return(false, dbErr).Times(2)
		_, err = s.ToggleLike(user, id)
		failed(err, "failed to check like status", "failed to check "+kind+" like status")
		_, err = s.IsLiked(user, id)
		failed(err, "failed to check like status", "failed to check "+kind+" like status")
		e.IsLiked(user, id).Return(false, nil)
		e.SetLike(user, id).Return(dbErr)
		_, err = s.ToggleLike(user, id)
		failed(err, "failed to like "+kind, "failed to like "+kind)
		e.IsLiked(user, id).Return(true, nil)
		e.DeleteLike(user, id).Return(dbErr)
		_, err = s.ToggleLike(user, id)
		failed(err, "failed to unlike "+kind, "failed to unlike "+kind)
		e.IsLiked(user, id).Return(true, nil)
		if liked, err := s.IsLiked(user, id); !liked || err != nil {
			t.Errorf("is liked: %v %v", liked, err)
		}

		if rating, liked, err := getAll(); rating != 2.5 || !liked || err != nil {
			t.Errorf("all interactions: %v %v %v", rating, liked, err)
		}
		_, _, err = getAll()
		failed(err, "failed to get interactions", "failed to get "+kind+" interactions")
	}

	t.Run("actor", func(t *testing.T) {
		repo := mocks.NewMockActorInteractionRepository(gomock.NewController(t))
		log, logs := observer.New(zap.InfoLevel)
		s := NewActorInteractionService(repo, zap.New(log))
		gomock.InOrder(
			repo.EXPECT().GetAllInteractions(user, id).Return(&data.ActorInteractions{Rating: 2.5, Liked: true}, nil),
			repo.EXPECT().GetAllInteractions(user, id).Return(nil, dbErr),
		)
		run(t, "actor", s, repo.EXPECT(), logs, &data.UserActorRating{Rating: 3.5}, func() (float64, bool, error) {
			all, err := s.GetAllInteractions(user, id)
			if err != nil {
				return 0, false, err
			}
			return all.Rating, all.Liked, nil
		})
	})
	t.Run("studio", func(t *testing.T) {
		repo := mocks.NewMockStudioInteractionRepository(gomock.NewController(t))
		log, logs := observer.New(zap.InfoLevel)
		s := NewStudioInteractionService(repo, zap.New(log))
		gomock.InOrder(
			repo.EXPECT().GetAllInteractions(user, id).Return(&data.StudioInteractions{Rating: 2.5, Liked: true}, nil),
			repo.EXPECT().GetAllInteractions(user, id).Return(nil, dbErr),
		)
		run(t, "studio", s, repo.EXPECT(), logs, &data.UserStudioRating{Rating: 3.5}, func() (float64, bool, error) {
			all, err := s.GetAllInteractions(user, id)
			if err != nil {
				return 0, false, err
			}
			return all.Rating, all.Liked, nil
		})
	})
}
