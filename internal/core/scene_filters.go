package core

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/searchquery"
)

// NormalizeTextFilters returns the stored form of the text options of saved criteria: the
// match type as a current mode ("" for Smart, the default; the old broad, strict, frequency
// mapped to smart, words, smart) and the "Search in" fields (known ones, canonical order, nil
// for every field).
func NormalizeTextFilters(matchType string, searchIn []string) (string, []string) {
	mode := searchquery.ParseMode(matchType)
	if mode == searchquery.ModeSmart {
		matchType = ""
	} else {
		matchType = string(mode)
	}
	return matchType, searchquery.ScopeStrings(searchquery.ParseScope(searchIn))
}

// Saved search criteria (data.Filters, the model of saved searches) run later: the profile
// custom lists (docs/PROFILES.md) and the smart playlists (docs/SMART_PLAYLISTS.md) share their
// validation and their mapping to the scene search.

// validateSceneFilters checks search criteria saved for later (custom lists, smart playlists):
// bounded texts and lists, known values, a known sort; size criteria need files:view_size for
// the user saving them, as for a saved search. It returns them cleaned.
func validateSceneFilters(f data.Filters, owner PermissionHolder) (data.Filters, error) {
	f.Query = strings.TrimSpace(f.Query)
	if utf8.RuneCountInString(f.Query) > customListQueryMax {
		return f, customListError("filters.query", fmt.Sprintf("at most %d characters", customListQueryMax))
	}
	if !searchquery.KnownMode(f.MatchType) {
		return f, customListError("filters.match_type", "unknown match type")
	}
	f.MatchType, f.SearchIn = NormalizeTextFilters(f.MatchType, f.SearchIn)
	for name, values := range map[string][]string{
		"selected_tags": f.SelectedTags, "selected_actors": f.SelectedActors,
		"source_sites": f.SourceSites, "selected_marker_labels": f.MarkerLabels,
	} {
		if len(values) > customListValuesMax {
			return f, customListError("filters."+name, fmt.Sprintf("at most %d values", customListValuesMax))
		}
		for _, v := range values {
			if v == "" || utf8.RuneCountInString(v) > 255 {
				return f, customListError("filters."+name, "invalid value")
			}
		}
	}
	if utf8.RuneCountInString(f.Studio) > 255 {
		return f, customListError("filters.studio", "too long")
	}
	if _, ok := resolutionHeights[f.Resolution]; f.Resolution != "" && !ok {
		return f, customListError("filters.resolution", "unknown resolution")
	}
	for name, v := range map[string]*int{"min_duration": f.MinDuration, "max_duration": f.MaxDuration, "min_size": f.MinSize,
		"max_size": f.MaxSize, "min_jizz_count": f.MinJizzCount, "max_jizz_count": f.MaxJizzCount} {
		if v != nil && (*v < 0 || *v > 1_000_000_000) {
			return f, customListError("filters."+name, "out of range")
		}
	}
	for name, v := range map[string]*float64{"min_rating": f.MinRating, "max_rating": f.MaxRating} {
		if v != nil && (*v < 0 || *v > ProfileRatingMax) {
			return f, customListError("filters."+name, "a rating is between 0 and 5")
		}
	}
	for name, v := range map[string]string{"min_date": f.MinDate, "max_date": f.MaxDate} {
		if v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return f, customListError("filters."+name, "a date is YYYY-MM-DD")
			}
		}
	}
	if !profileListSorts[f.Sort] {
		return f, customListError("filters.sort", fmt.Sprintf("unknown sort %q", f.Sort))
	}
	if SavedSearchUsesSize(f) && !owner.Has(PermFilesViewSize) {
		return f, apperrors.NewForbiddenError("size criteria need the files:view_size permission")
	}
	return f, nil
}

// sceneSearchParamsFromFilters maps saved criteria (data.Filters, the saved search model) to
// the scene search: the user-specific criteria (watched, rated, liked, jizz, markers and their
// labels, user sorts) are evaluated for userID, the file criteria with the viewer's
// permissions (no size criterion without files:view_size: they are dropped; the text query
// does not match paths without files:view_paths). ok is false when the criteria name tags that
// do not exist (nothing can match: dropping them would widen the result).
func sceneSearchParamsFromFilters(f data.Filters, userID uint, viewer PermissionHolder, tags ProfileTagResolver, page, limit int) (data.SceneSearchParams, bool, error) {
	if !viewer.Has(PermFilesViewSize) {
		f = WithoutSizeFilters(f)
	}
	sortOrder := f.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}
	p := data.SceneSearchParams{
		Page: page, Limit: limit, Query: f.Query, Studio: f.Studio, Sort: sortOrder, UserID: userID,
		MatchMode: string(searchquery.ParseMode(f.MatchType)), SearchIn: f.SearchIn, HideFilePaths: !viewer.Has(PermFilesViewPaths),
		HasActors: f.HasActors, HasTags: f.HasTags, HasStudio: f.HasStudio, HasSource: f.HasSource,
		SourceSites: NormalizeSourceSites(f.SourceSites), Watched: f.Watched, Rated: f.Rated, HasMarkers: f.HasMarkers,
		Liked: f.Liked, MarkerLabels: f.MarkerLabels, Actors: f.SelectedActors,
	}
	deref := func(v *int) int {
		if v == nil {
			return 0
		}
		return *v
	}
	p.MinDuration, p.MaxDuration = deref(f.MinDuration), deref(f.MaxDuration)
	p.MinSizeMB, p.MaxSizeMB = deref(f.MinSize), deref(f.MaxSize)
	p.MinJizzCount, p.MaxJizzCount = deref(f.MinJizzCount), deref(f.MaxJizzCount)
	if f.MinRating != nil {
		p.MinRating = *f.MinRating
	}
	if f.MaxRating != nil {
		p.MaxRating = *f.MaxRating
	}
	if t, err := time.Parse("2006-01-02", f.MinDate); err == nil {
		p.MinDate = &t
	}
	if t, err := time.Parse("2006-01-02", f.MaxDate); err == nil {
		end := t.Add(24*time.Hour - time.Second)
		p.MaxDate = &end
	}
	if h, ok := resolutionHeights[f.Resolution]; ok {
		p.MinHeight, p.MaxHeight = h[0], h[1]
	}
	if len(f.SelectedTags) > 0 {
		if tags == nil {
			return p, false, nil
		}
		ids, err := tags.GetIDsByNames(f.SelectedTags)
		if err != nil {
			return p, false, fmt.Errorf("failed to resolve the tags: %w", err)
		}
		// Every tag must match: one that does not exist anymore matches nothing
		distinct := make(map[string]bool, len(f.SelectedTags))
		for _, name := range f.SelectedTags {
			distinct[name] = true
		}
		if len(ids) == 0 || len(ids) < len(distinct) {
			return p, false, nil
		}
		p.TagIDs = ids
	}
	return p, true, nil
}

// ValidateSceneFilters is validateSceneFilters for the features outside this package that save
// or run search criteria (the Swipe Match decks, docs/SWIPE_MATCH.md).
func ValidateSceneFilters(f data.Filters, owner PermissionHolder) (data.Filters, error) {
	return validateSceneFilters(f, owner)
}

// SceneFilterSearch maps search criteria to the scene search, evaluated for the viewer (see
// sceneSearchParamsFromFilters). ok is false when nothing can match.
func SceneFilterSearch(f data.Filters, viewer *UserAccess, tags ProfileTagResolver, limit int) (params data.SceneSearchParams, ok bool, err error) {
	return sceneSearchParamsFromFilters(f, viewer.UserID, viewer, tags, 1, limit)
}
