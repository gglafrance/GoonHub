package core

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/mocks"
)

func newJizzBulkService(t *testing.T) (*InteractionService, *mocks.MockInteractionRepository) {
	t.Helper()
	repo := mocks.NewMockInteractionRepository(gomock.NewController(t))
	return NewInteractionService(repo, zap.NewNop()), repo
}

func TestJizzBulk_DedupeAndSkipped(t *testing.T) {
	svc, repo := newJizzBulkService(t)
	var at time.Time
	repo.EXPECT().IncrementJizzedBulk(uint(1), []uint{4, 5, 6}, gomock.Any()).
		DoAndReturn(func(_ uint, _ []uint, when time.Time) (map[uint]int, error) {
			at = when
			// 6 is trashed: left out
			return map[uint]int{4: 1, 5: 3}, nil
		})
	res, err := svc.IncrementJizzedBulk(1, []uint{4, 5, 4, 0, 6, 5})
	if err != nil {
		t.Fatalf("bulk: %v", err)
	}
	if len(res.Applied) != 2 || res.Applied[0] != 4 || res.Applied[1] != 5 || len(res.Skipped) != 1 || res.Skipped[0] != 6 {
		t.Fatalf("result = %+v", res)
	}
	if res.Counts[5] != 3 || !res.JizzedAt.Equal(at) || at.Nanosecond()%1000 != 0 || at.Location() != time.UTC {
		t.Fatalf("counts %v, at %v (sent %v)", res.Counts, res.JizzedAt, at)
	}
}

func TestJizzBulk_Limits(t *testing.T) {
	svc, _ := newJizzBulkService(t)
	if _, err := svc.IncrementJizzedBulk(1, nil); !apperrors.IsValidation(err) {
		t.Fatalf("empty = %v", err)
	}
	if _, err := svc.IncrementJizzedBulk(1, []uint{0, 0}); !apperrors.IsValidation(err) {
		t.Fatalf("only zeros = %v", err)
	}
	ten := []uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if _, err := svc.IncrementJizzedBulk(1, ten); !apperrors.IsValidation(err) {
		t.Fatalf("over the cap = %v", err)
	}
}

func TestJizzBulk_RepositoryFailureChangesNothing(t *testing.T) {
	svc, repo := newJizzBulkService(t)
	repo.EXPECT().IncrementJizzedBulk(uint(1), []uint{4}, gomock.Any()).Return(nil, errors.New("boom"))
	if _, err := svc.IncrementJizzedBulk(1, []uint{4}); err == nil {
		t.Fatal("a repository failure was not reported")
	}
}

func TestJizzBulk_Undo(t *testing.T) {
	svc, repo := newJizzBulkService(t)
	at := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	repo.EXPECT().UndoJizzedBulk(uint(1), []uint{4, 5}, at).Return(map[uint]int{4: 0}, nil)
	res, err := svc.UndoJizzedBulk(1, []uint{4, 5, 4}, at)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0] != 4 || res.Counts[4] != 0 || len(res.Skipped) != 1 {
		t.Fatalf("undo = %+v", res)
	}
	// too late, in the future, or without a time
	for _, when := range []time.Time{time.Now().Add(-JizzBulkUndoWindow - time.Minute), time.Now().Add(time.Hour), {}} {
		if _, err := svc.UndoJizzedBulk(1, []uint{4}, when); !apperrors.IsValidation(err) {
			t.Fatalf("undo at %v = %v", when, err)
		}
	}
}
