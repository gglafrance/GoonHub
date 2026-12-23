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
	page, err := s.userSortPage(allIDs, params)
	if err != nil {
		return nil, err
	}
	return s.scenesOfPage(page)
}

// userSortPage is the page of IDs of handleUserSort.
func (s *SearchService) userSortPage(allIDs []uint, params data.SceneSearchParams) (*SearchIDsResult, error) {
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
	return &SearchIDsResult{IDs: pageOf(ordered, page, limit), Total: total}, nil
}

// orderByKeys sorts ids by their key (missing keys last), ties by ascending id.
func orderByKeys(ids []uint, keys map[uint]float64, desc bool) []uint {
	return orderIDsByKey(ids, keys, desc, true)
}

// orderIDsByKey sorts ids by their key, ties by ascending id. With missingLast the ids without a
// key come after all the others in both directions; otherwise a missing key reads as the zero
// value. The keys are looked up once (not in each comparison): the order is total, so it is
// the same as any sort with this comparison.
//
// Only the ids with a key are compared by it (a few interactions among the whole library); the
// others all have the same one, so they are in id order, merged at their place.
func orderIDsByKey[K int64 | float64](ids []uint, keys map[uint]K, desc, missingLast bool) []uint {
	type entry struct {
		id  uint
		key K
	}
	compare := func(a, b entry) int {
		if a.key != b.key {
			if (a.key > b.key) == desc {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.id, b.id)
	}
	keyed := make([]entry, 0, min(len(ids), len(keys)))
	missing := make([]uint, 0, len(ids))
	for _, id := range ids {
		if k, ok := keys[id]; ok {
			keyed = append(keyed, entry{id: id, key: k})
		} else {
			missing = append(missing, id)
		}
	}
	slices.SortFunc(keyed, compare)
	slices.Sort(missing) // usually already sorted

	ordered := make([]uint, 0, len(ids))
	if missingLast {
		for _, e := range keyed {
			ordered = append(ordered, e.id)
		}
		return append(ordered, missing...)
	}
	next := 0
	for _, e := range keyed {
		for next < len(missing) && compare(entry{id: missing[next]}, e) < 0 {
			ordered = append(ordered, missing[next])
			next++
		}
		ordered = append(ordered, e.id)
	}
	return append(ordered, missing[next:]...)
}
