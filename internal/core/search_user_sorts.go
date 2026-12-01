package core

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"goonhub/internal/data"
)

// Sorts ordering scenes by the user's own interactions (besides the o sorts of
// search_service.go), done in Go over all the matching IDs like the o sorts. Scenes without the
// interaction (not rated, not liked, never watched) come last in both directions; ties are
// broken by ascending scene ID. The profile custom lists use them with the owner's
// interactions (docs/PROFILES.md, "Custom lists").
const (
	SortMyRatingDesc    = "my_rating_desc"
	SortMyRatingAsc     = "my_rating_asc"
	SortLikedAtDesc     = "liked_at_desc"
	SortMyViewsDesc     = "my_views_desc"
	SortLastWatchedDesc = "last_watched_desc"
)

// isUserSortOrder reports whether the sort orders scenes by the user's rating, like date,
// views or last watch.
func isUserSortOrder(sort string) bool {
	switch sort {
	case SortMyRatingDesc, SortMyRatingAsc, SortLikedAtDesc, SortMyViewsDesc, SortLastWatchedDesc:
		return true
	}
	return false
}

// userSortKeys reads the sort key of each scene the user interacted with: for the scenes of ids
// when they fit in one query, else for all the user's scenes (see jizzLookupBatch).
func (s *SearchService) userSortKeys(params data.SceneSearchParams, ids []uint) (map[uint]float64, error) {
	if params.UserID == 0 || s.interactionRepo == nil {
		return map[uint]float64{}, nil
	}
	allOfUser := len(ids) > jizzLookupBatch
	repo := s.interactionRepo
	switch params.Sort {
	case SortMyRatingDesc, SortMyRatingAsc:
		var ratings map[uint]float64
		var err error
		if allOfUser {
			ratings, err = repo.GetUserRatings(params.UserID)
		} else {
			ratings, err = repo.GetRatingsBySceneIDs(params.UserID, ids)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get ratings: %w", err)
		}
		return ratings, nil
	case SortLikedAtDesc:
		var times map[uint]time.Time
		var err error
		if allOfUser {
			times, err = repo.GetUserLikeTimes(params.UserID)
		} else {
			times, err = repo.GetLikeTimes(params.UserID, ids)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get like dates: %w", err)
		}
		keys := make(map[uint]float64, len(times))
		for id, at := range times {
			keys[id] = float64(at.UnixNano())
		}
		return keys, nil
	case SortMyViewsDesc, SortLastWatchedDesc:
		var stats map[uint]data.SceneWatchStat
		var err error
		if allOfUser {
			stats, err = repo.GetUserWatchStats(params.UserID)
		} else {
			stats, err = repo.GetWatchStats(params.UserID, ids)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get watch stats: %w", err)
		}
		keys := make(map[uint]float64, len(stats))
		for id, st := range stats {
			if params.Sort == SortMyViewsDesc {
				keys[id] = float64(st.Count)
			} else {
				keys[id] = float64(st.Last.UnixNano())
			}
		}
		return keys, nil
	}
	return map[uint]float64{}, nil
}

// handleUserSort orders all matching IDs by the user's interaction, then paginates.
func (s *SearchService) handleUserSort(allIDs []uint, params data.SceneSearchParams) (*SearchResult, error) {
	keys, err := s.userSortKeys(params, allIDs)
	if err != nil {
		return nil, err
	}
	desc := params.Sort != SortMyRatingAsc
	ordered := orderByKeys(allIDs, keys, desc)

	total := int64(len(ordered))
	page, limit := params.Page, params.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	offset := (page - 1) * limit
	if offset >= len(ordered) {
		return &SearchResult{Scenes: []data.Scene{}, Total: total}, nil
	}
	end := min(offset+limit, len(ordered))
	scenes, err := s.sceneRepo.GetByIDs(ordered[offset:end])
	if err != nil {
		return nil, fmt.Errorf("failed to fetch scenes by IDs: %w", err)
	}
	return &SearchResult{Scenes: scenes, Total: total}, nil
}

// orderByKeys sorts ids by their key (missing keys last), ties by ascending id.
func orderByKeys(ids []uint, keys map[uint]float64, desc bool) []uint {
	return orderIDsByKey(ids, keys, desc, true)
}

// orderIDsByKey sorts ids by their key, ties by ascending id. With missingLast the ids without a
// key come after all the others in both directions; otherwise a missing key reads as the zero
// value. The keys are looked up once (not in each comparison): the order is total, so it is
// the same as any sort with this comparison.
func orderIDsByKey[K int64 | float64](ids []uint, keys map[uint]K, desc, missingLast bool) []uint {
	type entry struct {
		id  uint
		key K
		has bool
	}
	entries := make([]entry, len(ids))
	for i, id := range ids {
		k, ok := keys[id]
		entries[i] = entry{id: id, key: k, has: ok}
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if missingLast && a.has != b.has {
			if a.has {
				return -1
			}
			return 1
		}
		if a.key != b.key {
			if (a.key > b.key) == desc {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.id, b.id)
	})
	ordered := make([]uint, len(entries))
	for i, e := range entries {
		ordered[i] = e.id
	}
	return ordered
}
