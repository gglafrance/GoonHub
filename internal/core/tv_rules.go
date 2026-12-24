package core

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

// Orders of the scenes of a channel.
const (
	TVOrderRandom        = "random"
	TVOrderNewest        = "newest"
	TVOrderOldest        = "oldest"
	TVOrderReleaseNewest = "release_newest"
	TVOrderReleaseOldest = "release_oldest"
	TVOrderMostViewed    = "most_viewed"
	TVOrderLeastViewed   = "least_viewed"
	TVOrderLongest       = "longest"
	TVOrderShortest      = "shortest"
	TVOrderTitle         = "title"
)

// Shapes of the picture.
const (
	TVOrientationPortrait  = "portrait"
	TVOrientationLandscape = "landscape"
	TVOrientationSquare    = "square"
)

// tvLess tells which of two scenes comes first in each order but random (ties by ID).
var tvLess = map[string]func(a, b *data.TVPoolScene) bool{
	TVOrderNewest: func(a, b *data.TVPoolScene) bool { return a.CreatedAt.After(b.CreatedAt) },
	TVOrderOldest: func(a, b *data.TVPoolScene) bool { return a.CreatedAt.Before(b.CreatedAt) },
	TVOrderReleaseNewest: func(a, b *data.TVPoolScene) bool {
		return b.ReleaseDate == nil && a.ReleaseDate != nil || (a.ReleaseDate != nil && b.ReleaseDate != nil && a.ReleaseDate.After(*b.ReleaseDate))
	},
	TVOrderReleaseOldest: func(a, b *data.TVPoolScene) bool {
		return b.ReleaseDate == nil && a.ReleaseDate != nil || (a.ReleaseDate != nil && b.ReleaseDate != nil && a.ReleaseDate.Before(*b.ReleaseDate))
	},
	TVOrderMostViewed:  func(a, b *data.TVPoolScene) bool { return a.ViewCount > b.ViewCount },
	TVOrderLeastViewed: func(a, b *data.TVPoolScene) bool { return a.ViewCount < b.ViewCount },
	TVOrderLongest:     func(a, b *data.TVPoolScene) bool { return a.Duration > b.Duration },
	TVOrderShortest:    func(a, b *data.TVPoolScene) bool { return a.Duration < b.Duration },
	TVOrderTitle:       func(a, b *data.TVPoolScene) bool { return strings.ToLower(a.Title) < strings.ToLower(b.Title) },
}

// tvNeutralViewer is who the rules of a channel are resolved for: nobody. Its schedule is the
// same for everyone, so nothing personal nor restricted (paths, file sizes) may shape it.
type tvNeutralViewer struct{}

func (tvNeutralViewer) Has(string) bool { return false }

// personalTVFilter names the first criterion that depends on the user, "" when there is none.
func personalTVFilter(f data.Filters) string {
	switch {
	case f.Watched != nil:
		return "watched"
	case f.Rated != nil:
		return "rated"
	case f.Liked != nil:
		return "liked"
	case f.MinRating != nil:
		return "min_rating"
	case f.MaxRating != nil:
		return "max_rating"
	case f.MinJizzCount != nil:
		return "min_jizz_count"
	case f.MaxJizzCount != nil:
		return "max_jizz_count"
	case f.HasMarkers != nil:
		return "has_markers"
	case len(f.MarkerLabels) > 0:
		return "selected_marker_labels"
	}
	return ""
}

// validateTVRules checks and cleans the rules of a channel: search filters that mean the same
// for everyone, without file size.
func validateTVRules(r data.TVRules, field string) (data.TVRules, error) {
	fail := func(name, message string) (data.TVRules, error) {
		return r, apperrors.NewValidationErrorWithField(field+"."+name, message)
	}
	if name := personalTVFilter(r.Filters); name != "" {
		return fail("filters."+name, "a channel is the same for everyone: filters about your own activity can't be used")
	}
	if SavedSearchUsesSize(r.Filters) {
		return fail("filters.min_size", "a channel can't be filtered by file size")
	}
	// The order of the channel replaces the sort of the search
	r.Filters.Sort = ""
	filters, err := validateSceneFilters(r.Filters, tvNeutralViewer{})
	if err != nil {
		return r, err
	}
	r.Filters = filters
	if r.Order == "" {
		r.Order = TVOrderRandom
	}
	if _, known := tvLess[r.Order]; !known && r.Order != TVOrderRandom {
		return fail("order", "unknown order")
	}
	if r.Orientation != "" && !slices.Contains([]string{TVOrientationPortrait, TVOrientationLandscape, TVOrientationSquare}, r.Orientation) {
		return fail("orientation", "orientation must be portrait, landscape or square")
	}
	for name, year := range map[string]int{"min_year": r.MinYear, "max_year": r.MaxYear} {
		if year != 0 && (year < 1900 || year > 2200) {
			return fail(name, "invalid year")
		}
	}
	if r.MinYear != 0 && r.MaxYear != 0 && r.MaxYear < r.MinYear {
		return fail("max_year", "the last year must not be before the first one")
	}
	return r, nil
}

// tvOrientation is the shape of a picture ("" when unknown): square within 5 %.
func tvOrientation(width, height int) string {
	switch {
	case width <= 0 || height <= 0:
		return ""
	case width*100 > height*105:
		return TVOrientationLandscape
	case height*100 > width*105:
		return TVOrientationPortrait
	}
	return TVOrientationSquare
}

// tvRulesMatch applies the criteria the search index does not have.
func tvRulesMatch(r data.TVRules, scene *data.TVPoolScene) bool {
	if r.Orientation != "" && tvOrientation(scene.Width, scene.Height) != r.Orientation {
		return false
	}
	if r.MinYear == 0 && r.MaxYear == 0 {
		return true
	}
	if scene.ReleaseDate == nil {
		return false
	}
	year := scene.ReleaseDate.Year()
	return year >= r.MinYear && (r.MaxYear == 0 || year <= r.MaxYear)
}

// resolvePool lists the scenes that match rules, in their order: the scene search with nobody's
// eyes, then the columns the scheduler needs, in batches.
func (s *TVService) resolvePool(r data.TVRules) (tv.Pool, error) {
	pool := tv.Pool{Random: r.Order == TVOrderRandom || r.Order == ""}
	if s.search == nil {
		return pool, fmt.Errorf("the scene search is not available")
	}
	params, ok, err := sceneSearchParamsFromFilters(r.Filters, 0, tvNeutralViewer{}, s.tags, 1, tvPoolMax)
	if err != nil || !ok {
		return pool, err
	}
	// The one sort that reads every match whatever the result limit of the search engine
	params.Sort, params.Seed = "random", 1
	found, err := s.search.SearchIDs(params)
	if err != nil {
		return pool, fmt.Errorf("failed to search the scenes of the channel: %w", err)
	}
	rows, err := s.repo.PoolScenes(found.IDs)
	if err != nil {
		return pool, err
	}
	kept := rows[:0]
	for i := range rows {
		if tvRulesMatch(r, &rows[i]) {
			kept = append(kept, rows[i])
		}
	}
	less := tvLess[r.Order]
	sort.Slice(kept, func(a, b int) bool {
		if less != nil {
			if less(&kept[a], &kept[b]) {
				return true
			}
			if less(&kept[b], &kept[a]) {
				return false
			}
		}
		return kept[a].ID < kept[b].ID
	})
	pool.Scenes = make([]tv.Scene, len(kept))
	for i := range kept {
		pool.Scenes[i] = tv.Scene{ID: kept[i].ID, Duration: kept[i].Duration}
	}
	return pool, nil
}
