package core

import (
	"math/rand"
	"slices"
	"sort"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// referenceOrder is the ordering of the o and user sorts as first written (a stable sort with
// the keys looked up in each comparison): orderIDsByKey must give exactly the same order.
func referenceOrder[K int64 | float64](ids []uint, keys map[uint]K, desc, missingLast bool) []uint {
	ordered := slices.Clone(ids)
	sort.SliceStable(ordered, func(i, j int) bool {
		ki, okI := keys[ordered[i]]
		kj, okJ := keys[ordered[j]]
		if missingLast && okI != okJ {
			return okI
		}
		if ki != kj {
			if desc {
				return ki > kj
			}
			return ki < kj
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

func TestOrderIDsByKey_MatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for round := 0; round < 50; round++ {
		n := 1 + rng.Intn(3000)
		ids := make([]uint, 0, n)
		seen := map[uint]bool{}
		for len(ids) < n {
			id := uint(1 + rng.Intn(10*n))
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		intKeys := map[uint]int64{}
		floatKeys := map[uint]float64{}
		for _, id := range ids {
			if rng.Intn(3) == 0 {
				// Few distinct values: many ties broken by id
				intKeys[id] = int64(rng.Intn(5))
				floatKeys[id] = float64(rng.Intn(10)) / 2
			}
		}
		for _, desc := range []bool{true, false} {
			for _, missingLast := range []bool{true, false} {
				if got, want := orderIDsByKey(ids, intKeys, desc, missingLast), referenceOrder(ids, intKeys, desc, missingLast); !slices.Equal(got, want) {
					t.Fatalf("int keys, desc=%v missingLast=%v: order differs", desc, missingLast)
				}
				if got, want := orderIDsByKey(ids, floatKeys, desc, missingLast), referenceOrder(ids, floatKeys, desc, missingLast); !slices.Equal(got, want) {
					t.Fatalf("float keys, desc=%v missingLast=%v: order differs", desc, missingLast)
				}
			}
		}
	}
}

// largeIDs returns more scene IDs than fit in one key query, in a shuffled order.
func largeIDs() []uint {
	ids := make([]uint, jizzLookupBatch+500)
	for i := range ids {
		ids[i] = uint(i + 1)
	}
	rand.New(rand.NewSource(2)).Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	return ids
}

func pageCollector(scenes *mocks.MockSceneRepository, got *[]uint) {
	scenes.EXPECT().GetByIDs(gomock.Any()).DoAndReturn(func(page []uint) ([]data.Scene, error) {
		*got = append([]uint(nil), page...)
		out := make([]data.Scene, len(page))
		for i, id := range page {
			out[i] = data.Scene{ID: id}
		}
		return out, nil
	})
}

// Beyond one query of IDs, the o keys are read for all the user's scenes in one query (keys of
// scenes outside the result are ignored) and the order is the one of the reference sort.
func TestHandleJizzSort_AllOfUserKeys(t *testing.T) {
	ids := largeIDs()
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	counts := map[uint]int{5: 3, 77: 3, 9000: 1, 10400: 7, 999999: 50} // 999999 is not in the result
	last := map[uint]time.Time{5: base, 77: base.Add(time.Hour), 10400: base, 999999: base.Add(9 * time.Hour)}
	for _, sortName := range []string{sortJizzCountDesc, sortJizzCountAsc, sortLastJizzDesc, sortLastJizzAsc} {
		t.Run(sortName, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			interactions := mocks.NewMockInteractionRepository(ctrl)
			scenes := mocks.NewMockSceneRepository(ctrl)
			svc := NewSearchService(nil, scenes, interactions, nil, nil, nil, zap.NewNop())

			byCount := sortName == sortJizzCountDesc || sortName == sortJizzCountAsc
			desc := sortName == sortJizzCountDesc || sortName == sortLastJizzDesc
			keys := map[uint]int64{}
			if byCount {
				interactions.EXPECT().GetUserJizzCounts(uint(4)).Return(counts, nil).Times(2)
				for id, c := range counts {
					keys[id] = int64(c)
				}
			} else {
				interactions.EXPECT().GetUserLastJizzTimes(uint(4)).Return(last, nil).Times(2)
				for id, at := range last {
					keys[id] = at.UnixNano()
				}
			}
			want := referenceOrder(ids, keys, desc, !byCount)

			for _, page := range []int{1, 2} {
				var got []uint
				pageCollector(scenes, &got)
				result, err := svc.handleJizzSort(ids, data.SceneSearchParams{UserID: 4, Sort: sortName, Page: page, Limit: 20})
				if err != nil {
					t.Fatal(err)
				}
				if result.Total != int64(len(ids)) {
					t.Fatalf("total = %d", result.Total)
				}
				if !slices.Equal(got, want[(page-1)*20:page*20]) {
					t.Fatalf("page %d: got %v, want %v", page, got, want[(page-1)*20:page*20])
				}
			}
		})
	}
}

func TestUserSortKeys_AllOfUser(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockInteractionRepository(ctrl)
	s := NewSearchService(nil, nil, repo, nil, nil, nil, zap.NewNop())
	ids := largeIDs()
	at := time.Unix(100, 0)

	repo.EXPECT().GetUserRatings(uint(5)).Return(map[uint]float64{2: 4.5}, nil)
	if keys, err := s.userSortKeys(data.SceneSearchParams{UserID: 5, Sort: SortMyRatingDesc}, ids); err != nil || keys[2] != 4.5 || len(keys) != 1 {
		t.Fatalf("ratings: %v %v", keys, err)
	}
	repo.EXPECT().GetUserLikeTimes(uint(5)).Return(map[uint]time.Time{3: at}, nil)
	if keys, _ := s.userSortKeys(data.SceneSearchParams{UserID: 5, Sort: SortLikedAtDesc}, ids); keys[3] != float64(at.UnixNano()) {
		t.Fatalf("likes: %v", keys)
	}
	repo.EXPECT().GetUserWatchStats(uint(5)).Return(map[uint]data.SceneWatchStat{1: {SceneID: 1, Count: 7, Last: at}}, nil).Times(2)
	if keys, _ := s.userSortKeys(data.SceneSearchParams{UserID: 5, Sort: SortMyViewsDesc}, ids); keys[1] != 7 {
		t.Fatalf("views: %v", keys)
	}
	if keys, _ := s.userSortKeys(data.SceneSearchParams{UserID: 5, Sort: SortLastWatchedDesc}, ids); keys[1] != float64(at.UnixNano()) {
		t.Fatalf("last watched: %v", keys)
	}
}
