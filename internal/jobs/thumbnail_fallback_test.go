package jobs

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.uber.org/zap"
)

func TestThumbnailPositions(t *testing.T) {
	for duration, want := range map[int][]int{0: {0}, 1: {0}, 3: {1, 0}, 9: {4, 2, 0}, 100: {50, 25, 10, 0}} {
		if got := thumbnailPositions(duration); !slices.Equal(got, want) {
			t.Errorf("%d s: got %v, want %v", duration, got, want)
		}
	}
}

func TestExtractFirstReadable(t *testing.T) {
	newJob := func(ctx context.Context) *ThumbnailJob {
		return &ThumbnailJob{jobState: jobState{ctx: ctx}, duration: 100, logger: zap.NewNop()}
	}
	first := errors.New("first")
	for name, tc := range map[string]struct {
		good  string
		seek  string
		tried []string
	}{
		"middle":  {"50", "50", []string{"50"}},
		"earlier": {"10", "10", []string{"50", "25", "10"}},
		"never":   {"", "", []string{"50", "25", "10", "0"}},
	} {
		var tried []string
		seek, err := newJob(context.Background()).extractFirstReadable(func(s string) error {
			tried = append(tried, s)
			if s == tc.good {
				return nil
			}
			if s == "50" {
				return first
			}
			return errors.New("other")
		})
		if seek != tc.seek || !slices.Equal(tried, tc.tried) || (tc.good == "") != errors.Is(err, first) {
			t.Errorf("%s: seek %q, err %v, tried %v", name, seek, err, tried)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	if _, err := newJob(ctx).extractFirstReadable(func(string) error { calls++; cancel(); return ctx.Err() }); calls != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled job must stop: %d calls, err %v", calls, err)
	}
}
