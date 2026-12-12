package core

import (
	"fmt"
	"math/rand"
	"sort"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/meilisearch"
)

// bytesPerMB converts the file size filters (megabytes) to bytes.
const bytesPerMB = 1024 * 1024

// SearchResult contains the result of a search query.
type SearchResult struct {
	Scenes []data.Scene
	Total  int64
	Seed   int64 // Non-zero only for random sort
	// Text is how the search text was understood (nil without text)
	Text *TextSearch
}

// SceneIndexer defines the interface for scene search indexing operations.
// This interface allows services to update the search index without depending
// directly on SearchService, enabling better testability.
type SceneIndexer interface {
	IndexScene(scene *data.Scene) error
	UpdateSceneIndex(scene *data.Scene) error
	BulkUpdateSceneIndex(scenes []data.Scene) error
	DeleteSceneIndex(id uint) error
	BulkDeleteSceneIndex(ids []uint) error
}

// SearchService orchestrates search operations using Meilisearch.
// User-specific filters (liked, rating, jizz_count, marker_labels) are handled by pre-querying
// PostgreSQL for matching scene IDs, then passing those as filters to Meilisearch.
type SearchService struct {
	meiliClient     *meilisearch.Client
	sceneRepo       data.SceneRepository
	interactionRepo data.InteractionRepository
	tagRepo         data.TagRepository
	actorRepo       data.ActorRepository
	markerRepo      data.MarkerRepository
	logger          *zap.Logger
	// altTitles gives the alternative titles indexed with the scenes (nil: none)
	altTitles AlternativeTitleSource
	// textRepo runs the exact text mode (nil: not available)
	textRepo data.SceneTextRepository
}

// NewSearchService creates a new SearchService.
func NewSearchService(
	meiliClient *meilisearch.Client,
	sceneRepo data.SceneRepository,
	interactionRepo data.InteractionRepository,
	tagRepo data.TagRepository,
	actorRepo data.ActorRepository,
	markerRepo data.MarkerRepository,
	logger *zap.Logger,
) *SearchService {
	return &SearchService{
		meiliClient:     meiliClient,
		sceneRepo:       sceneRepo,
		interactionRepo: interactionRepo,
		tagRepo:         tagRepo,
		actorRepo:       actorRepo,
		markerRepo:      markerRepo,
		logger:          logger,
	}
}

// SearchIDsResult is one page of a search as ordered scene IDs, without the scenes.
type SearchIDsResult struct {
	IDs   []uint
	Total int64
	Seed  int64 // Non-zero only for random sort
	// Text is how the search text was understood (nil without text)
	Text *TextSearch
}

// Search performs a search for scenes using Meilisearch.
func (s *SearchService) Search(params data.SceneSearchParams) (*SearchResult, error) {
	page, err := s.SearchIDs(params)
	if err != nil {
		return nil, err
	}
	return s.scenesOfPage(page)
}

// SearchIDs runs a search like Search and returns the ordered scene IDs of the page, without
// reading the scenes: callers wanting many of them (smart playlists) read the scenes in
// batches. The page comes from one Meilisearch request (or one fetch of all the matching IDs
// for the sorts done in Go), not from offset pages: Meilisearch ranks offset+limit hits for
// each request, so paging would cost the square of the size. Meilisearch never returns hits
// past maxTotalHits whatever the offset: a page ending beyond it is cut there
// (GetMaxTotalHits).
func (s *SearchService) SearchIDs(params data.SceneSearchParams) (*SearchIDsResult, error) {
	if s.meiliClient == nil {
		return nil, fmt.Errorf("meilisearch is not configured")
	}
	text := ResolveTextSearch(params.Query, params.MatchMode, params.SearchIn, params.HideFilePaths)
	res, err := s.searchIDs(params, text)
	if err != nil {
		return nil, err
	}
	if !text.IsEmpty() || len(text.Ignored) > 0 {
		res.Text = &text
	}
	return res, nil
}

// searchIDs is SearchIDs with the text resolved.
func (s *SearchService) searchIDs(params data.SceneSearchParams, text TextSearch) (*SearchIDsResult, error) {

	isRandomSort := params.Sort == "random"
	isJizzSort := isJizzSortOrder(params.Sort)
	isUserSort := isUserSortOrder(params.Sort)

	// Start with SceneIDs pre-filter if provided (e.g., folder search)
	var preFilteredIDs []uint
	if len(params.SceneIDs) > 0 {
		preFilteredIDs = params.SceneIDs
	}

	// Handle user-specific filters by pre-querying PostgreSQL for scene IDs
	if s.hasUserFilters(params) {
		ids, err := s.getUserFilteredIDs(params)
		if err != nil {
			return nil, fmt.Errorf("failed to get user-filtered IDs: %w", err)
		}
		// If user filters are active but no scenes match, return empty result
		if len(ids) == 0 {
			return &SearchIDsResult{IDs: []uint{}}, nil
		}
		// Intersect with folder pre-filter if present
		if len(preFilteredIDs) > 0 {
			preFilteredIDs = intersect(preFilteredIDs, ids)
			if len(preFilteredIDs) == 0 {
				return &SearchIDsResult{IDs: []uint{}}, nil
			}
		} else {
			preFilteredIDs = ids
		}
	}

	// Handle PornDB ID filter by pre-querying PostgreSQL
	if params.HasPornDBID != nil {
		var porndbIDs []uint
		var err error
		if *params.HasPornDBID {
			porndbIDs, err = s.sceneRepo.GetSceneIDsWithPornDBID()
		} else {
			porndbIDs, err = s.sceneRepo.GetSceneIDsWithoutPornDBID()
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get PornDB scene IDs: %w", err)
		}
		if len(porndbIDs) == 0 {
			return &SearchIDsResult{IDs: []uint{}}, nil
		}
		if len(preFilteredIDs) > 0 {
			preFilteredIDs = intersect(preFilteredIDs, porndbIDs)
			if len(preFilteredIDs) == 0 {
				return &SearchIDsResult{IDs: []uint{}}, nil
			}
		} else {
			preFilteredIDs = porndbIDs
		}
	}

	// The search text (docs/SEARCH.md): a Meilisearch query, and sets of scenes to keep or
	// to remove
	relevance := params.Sort == "relevance"
	txt, err := s.resolveText(text, s.buildMeiliParams(params, nil), relevance)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the search text: %w", err)
	}
	if txt.hasRequire {
		if len(preFilteredIDs) > 0 {
			preFilteredIDs = intersect(preFilteredIDs, txt.require)
		} else {
			preFilteredIDs = txt.require
		}
		if len(preFilteredIDs) == 0 {
			return &SearchIDsResult{IDs: []uint{}}, nil
		}
	}

	// Build Meilisearch search params
	meiliParams := s.buildMeiliParams(params, preFilteredIDs)
	meiliParams.Query = txt.query
	meiliParams.AttributesToSearchOn = txt.attrs
	meiliParams.MatchingStrategy = txt.strategy

	// Negative user status filters (unwatched, unrated, without markers)
	excludedIDs, err := s.getUserExcludedIDs(params)
	if err != nil {
		return nil, err
	}
	meiliParams.ExcludeSceneIDs = append(excludedIDs, txt.exclude...)

	// Exact text sorted by relevance: every match, ordered by the SQL rank
	isRankSort := relevance && txt.rank != nil
	if isRandomSort || isJizzSort || isUserSort || isRankSort {
		meiliParams.FetchAllIDs = true
	}

	// Perform Meilisearch search
	result, err := s.meiliClient.Search(meiliParams)
	if err != nil {
		return nil, fmt.Errorf("meilisearch search failed: %w", err)
	}

	// If no results, return empty
	if len(result.IDs) == 0 {
		return &SearchIDsResult{IDs: []uint{}}, nil
	}

	// For random sort, shuffle all IDs and paginate in Go
	if isRandomSort {
		return randomSortPage(result.IDs, params), nil
	}

	// O sorts are user specific: order all matching IDs in Go, then paginate
	if isJizzSort {
		return s.jizzSortPage(result.IDs, params)
	}

	// Rating, like, view sorts of the user: same, by the user's interactions
	if isUserSort {
		return s.userSortPage(result.IDs, params)
	}

	if isRankSort {
		return rankPage(result.IDs, txt.rank, params.Page, params.Limit), nil
	}

	return &SearchIDsResult{IDs: result.IDs, Total: result.TotalCount}, nil
}

// scenesOfPage reads the scenes of a page of IDs from PostgreSQL (in their order).
func (s *SearchService) scenesOfPage(page *SearchIDsResult) (*SearchResult, error) {
	if len(page.IDs) == 0 {
		return &SearchResult{Scenes: []data.Scene{}, Total: page.Total, Seed: page.Seed, Text: page.Text}, nil
	}
	scenes, err := s.sceneRepo.GetByIDs(page.IDs)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch scenes by IDs: %w", err)
	}
	return &SearchResult{Scenes: scenes, Total: page.Total, Seed: page.Seed, Text: page.Text}, nil
}

// handleRandomSort deterministically selects a random page of IDs and returns the matching scenes.
// Each scene is ranked by a hash of the seed and its own ID (randomRank), not by its place in
// the result set: with the same seed, removing or adding a scene (a video deleted, a filter
// that matches one more) only moves the scenes after it by one, the order of the others stays
// the same. Only the first offset+limit ranks are kept (bounded heap, O(n log(offset+limit))).
func (s *SearchService) handleRandomSort(allIDs []uint, params data.SceneSearchParams) (*SearchResult, error) {
	return s.scenesOfPage(randomSortPage(allIDs, params))
}

// randomSortPage is the page of IDs of handleRandomSort.
func randomSortPage(allIDs []uint, params data.SceneSearchParams) *SearchIDsResult {
	seed := params.Seed
	if seed == 0 {
		// Generate a random seed within JavaScript's Number.MAX_SAFE_INTEGER (2^53 - 1)
		// to avoid precision loss when the seed round-trips through JSON/JavaScript.
		seed = rand.Int63n(9007199254740991) + 1
	}

	n := len(allIDs)
	total := int64(n)

	offset := (params.Page - 1) * params.Limit
	if offset >= n {
		return &SearchIDsResult{IDs: []uint{}, Total: total, Seed: seed}
	}

	end := offset + params.Limit
	if end > n {
		end = n
	}

	ranked := firstRandomRanks(allIDs, seed, end)
	pageIDs := make([]uint, 0, end-offset)
	for _, r := range ranked[offset:] {
		pageIDs = append(pageIDs, r.id)
	}
	return &SearchIDsResult{IDs: pageIDs, Total: total, Seed: seed}
}

// Sorts ordering scenes by the user's o, done in Go over all matching IDs.
const (
	sortLastJizzDesc  = "last_jizz_desc"
	sortLastJizzAsc   = "last_jizz_asc"
	sortJizzCountDesc = "jizz_count_desc"
	sortJizzCountAsc  = "jizz_count_asc"
)

// isJizzSortOrder reports whether the sort orders scenes by the user's o (last dated o or
// o count).
func isJizzSortOrder(sort string) bool {
	switch sort {
	case sortLastJizzDesc, sortLastJizzAsc, sortJizzCountDesc, sortJizzCountAsc:
		return true
	}
	return false
}

// jizzLookupBatch is the most scene IDs whose sort keys are read with the IDs in the query (one
// IN list, under the PostgreSQL parameter limit). Beyond, all the user's keys are read in one
// query on the user's own rows (usually far fewer than the library) and only
// those of the listed scenes are used: same keys, without sending the library as IN lists.
const jizzLookupBatch = 10000

// handleJizzSort orders the matching scenes by the user's o, then paginates:
//   - last_jizz_desc / last_jizz_asc: by the most recent dated o; scenes without a dated o
//     come last in both directions;
//   - jizz_count_desc / jizz_count_asc: by the o count; scenes without o count as 0, so they
//     come last in "most" and first in "least".
//
// Ties are broken by ascending scene ID.
func (s *SearchService) handleJizzSort(allIDs []uint, params data.SceneSearchParams) (*SearchResult, error) {
	page, err := s.jizzSortPage(allIDs, params)
	if err != nil {
		return nil, err
	}
	return s.scenesOfPage(page)
}

// jizzSortPage is the page of IDs of handleJizzSort.
func (s *SearchService) jizzSortPage(allIDs []uint, params data.SceneSearchParams) (*SearchIDsResult, error) {
	byCount := params.Sort == sortJizzCountDesc || params.Sort == sortJizzCountAsc
	desc := params.Sort == sortLastJizzDesc || params.Sort == sortJizzCountDesc

	keys, err := s.jizzSortKeys(params.UserID, allIDs, byCount)
	if err != nil {
		return nil, err
	}
	// A missing count reads as 0 (the zero value); scenes without a dated o come last
	ordered := orderIDsByKey(allIDs, keys, desc, !byCount)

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

// pageOf returns the IDs of a page (1-based) of ordered ids ([] past the end).
func pageOf(ordered []uint, page, limit int) []uint {
	offset := (page - 1) * limit
	if offset >= len(ordered) {
		return []uint{}
	}
	end := min(offset+limit, len(ordered))
	return ordered[offset:end]
}

// jizzSortKeys reads the o sort key of the scenes of ids the user has one for: the o count, or
// the time of the last dated o (UnixNano).
func (s *SearchService) jizzSortKeys(userID uint, ids []uint, byCount bool) (map[uint]int64, error) {
	if userID == 0 || s.interactionRepo == nil {
		return map[uint]int64{}, nil
	}
	allOfUser := len(ids) > jizzLookupBatch
	if byCount {
		var counts map[uint]int
		var err error
		if allOfUser {
			counts, err = s.interactionRepo.GetUserJizzCounts(userID)
		} else {
			counts, err = s.interactionRepo.GetJizzCountsBySceneIDs(userID, ids)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get o counts: %w", err)
		}
		keys := make(map[uint]int64, len(counts))
		for id, count := range counts {
			keys[id] = int64(count)
		}
		return keys, nil
	}
	var times map[uint]time.Time
	var err error
	if allOfUser {
		times, err = s.interactionRepo.GetUserLastJizzTimes(userID)
	} else {
		times, err = s.interactionRepo.GetLastJizzTimes(userID, ids)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get last o times: %w", err)
	}
	keys := make(map[uint]int64, len(times))
	for id, at := range times {
		keys[id] = at.UnixNano()
	}
	return keys, nil
}

// hasUserFilters returns true if the params include user-specific filters.
func (s *SearchService) hasUserFilters(params data.SceneSearchParams) bool {
	if params.UserID == 0 {
		return false
	}
	return (params.Liked != nil && *params.Liked) ||
		params.MinRating > 0 || params.MaxRating > 0 ||
		params.MinJizzCount > 0 || params.MaxJizzCount > 0 ||
		len(params.MarkerLabels) > 0 ||
		isTrue(params.Watched) || isTrue(params.Rated) || isTrue(params.HasMarkers)
}

func isTrue(b *bool) bool  { return b != nil && *b }
func isFalse(b *bool) bool { return b != nil && !*b }

// getUserStatusIncludes returns the scene ID sets required by the positive user status filters
// (watched, rated, with markers).
func (s *SearchService) getUserStatusIncludes(params data.SceneSearchParams) ([][]uint, error) {
	var sets [][]uint
	if isTrue(params.Watched) {
		ids, err := s.interactionRepo.GetWatchedSceneIDs(params.UserID)
		if err != nil {
			return nil, fmt.Errorf("failed to get watched scene IDs: %w", err)
		}
		sets = append(sets, ids)
	}
	if isTrue(params.Rated) {
		ids, err := s.interactionRepo.GetRatedSceneIDs(params.UserID, 0, 0)
		if err != nil {
			return nil, fmt.Errorf("failed to get rated scene IDs: %w", err)
		}
		sets = append(sets, ids)
	}
	if isTrue(params.HasMarkers) {
		ids, err := s.interactionRepo.GetMarkedSceneIDs(params.UserID)
		if err != nil {
			return nil, fmt.Errorf("failed to get marked scene IDs: %w", err)
		}
		sets = append(sets, ids)
	}
	return sets, nil
}

// getUserExcludedIDs returns the scenes removed by the negative user status filters
// (unwatched, unrated, without markers).
func (s *SearchService) getUserExcludedIDs(params data.SceneSearchParams) ([]uint, error) {
	if params.UserID == 0 {
		return nil, nil
	}
	seen := make(map[uint]bool)
	var excluded []uint
	add := func(ids []uint) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				excluded = append(excluded, id)
			}
		}
	}
	if isFalse(params.Watched) {
		ids, err := s.interactionRepo.GetWatchedSceneIDs(params.UserID)
		if err != nil {
			return nil, fmt.Errorf("failed to get watched scene IDs: %w", err)
		}
		add(ids)
	}
	if isFalse(params.Rated) {
		ids, err := s.interactionRepo.GetRatedSceneIDs(params.UserID, 0, 0)
		if err != nil {
			return nil, fmt.Errorf("failed to get rated scene IDs: %w", err)
		}
		add(ids)
	}
	if isFalse(params.HasMarkers) {
		ids, err := s.interactionRepo.GetMarkedSceneIDs(params.UserID)
		if err != nil {
			return nil, fmt.Errorf("failed to get marked scene IDs: %w", err)
		}
		add(ids)
	}
	return excluded, nil
}

// getUserFilteredIDs queries PostgreSQL for scene IDs matching user-specific filters.
func (s *SearchService) getUserFilteredIDs(params data.SceneSearchParams) ([]uint, error) {
	var result []uint
	filterCount := 0

	if params.Liked != nil && *params.Liked {
		filterCount++
	}
	if params.MinRating > 0 || params.MaxRating > 0 {
		filterCount++
	}
	if params.MinJizzCount > 0 || params.MaxJizzCount > 0 {
		filterCount++
	}
	if len(params.MarkerLabels) > 0 {
		filterCount++
	}
	for _, status := range []*bool{params.Watched, params.Rated, params.HasMarkers} {
		if isTrue(status) {
			filterCount++
		}
	}
	needsIntersection := filterCount > 1

	// Get liked scene IDs
	if params.Liked != nil && *params.Liked {
		ids, err := s.interactionRepo.GetLikedSceneIDs(params.UserID)
		if err != nil {
			return nil, fmt.Errorf("failed to get liked scene IDs: %w", err)
		}
		if needsIntersection && result == nil {
			result = ids
		} else if needsIntersection {
			result = intersect(result, ids)
		} else {
			return ids, nil
		}
	}

	// Get rated scene IDs
	if params.MinRating > 0 || params.MaxRating > 0 {
		ids, err := s.interactionRepo.GetRatedSceneIDs(params.UserID, params.MinRating, params.MaxRating)
		if err != nil {
			return nil, fmt.Errorf("failed to get rated scene IDs: %w", err)
		}
		if needsIntersection && result == nil {
			result = ids
		} else if needsIntersection {
			result = intersect(result, ids)
		} else {
			return ids, nil
		}
	}

	// Get jizzed scene IDs
	if params.MinJizzCount > 0 || params.MaxJizzCount > 0 {
		ids, err := s.interactionRepo.GetJizzedSceneIDs(params.UserID, params.MinJizzCount, params.MaxJizzCount)
		if err != nil {
			return nil, fmt.Errorf("failed to get jizzed scene IDs: %w", err)
		}
		if needsIntersection && result == nil {
			result = ids
		} else if needsIntersection {
			result = intersect(result, ids)
		} else {
			return ids, nil
		}
	}

	// Positive user status filters (watched, rated, with markers) are always intersected
	statusSets, err := s.getUserStatusIncludes(params)
	if err != nil {
		return nil, err
	}
	if len(statusSets) > 0 {
		needsIntersection = true
	}
	for _, ids := range statusSets {
		if result == nil {
			result = ids
		} else {
			result = intersect(result, ids)
		}
	}

	// Get scene IDs with markers matching specified labels
	if len(params.MarkerLabels) > 0 {
		ids, err := s.markerRepo.GetSceneIDsByLabels(params.UserID, params.MarkerLabels)
		if err != nil {
			return nil, fmt.Errorf("failed to get marker scene IDs: %w", err)
		}
		if needsIntersection && result == nil {
			result = ids
		} else if needsIntersection {
			result = intersect(result, ids)
		} else {
			return ids, nil
		}
	}

	return result, nil
}

// buildMeiliParams converts SceneSearchParams to Meilisearch SearchParams.
func (s *SearchService) buildMeiliParams(params data.SceneSearchParams, preFilteredIDs []uint) meilisearch.SearchParams {
	meiliParams := meilisearch.SearchParams{
		Query:    params.Query,
		TagIDs:   params.TagIDs,
		Actors:   params.Actors,
		Studio:   params.Studio,
		SceneIDs: preFilteredIDs,
		Offset:   (params.Page - 1) * params.Limit,
		Limit:    params.Limit,
		// paths and file names are not searched for users who may not see them
		ExcludeFileAttributes: params.HideFilePaths,
	}

	if params.MinDuration > 0 {
		minDur := float64(params.MinDuration)
		meiliParams.MinDuration = &minDur
	}
	if params.MaxDuration > 0 {
		maxDur := float64(params.MaxDuration)
		meiliParams.MaxDuration = &maxDur
	}
	meiliParams.HasActors = params.HasActors
	meiliParams.HasTags = params.HasTags
	meiliParams.HasStudio = params.HasStudio
	meiliParams.SourceSites = params.SourceSites
	meiliParams.HasSource = params.HasSource
	if params.MinSizeMB > 0 {
		minSize := int64(params.MinSizeMB) * bytesPerMB
		meiliParams.MinSize = &minSize
	}
	if params.MaxSizeMB > 0 {
		maxSize := int64(params.MaxSizeMB) * bytesPerMB
		meiliParams.MaxSize = &maxSize
	}
	if params.MinHeight > 0 {
		meiliParams.MinHeight = &params.MinHeight
	}
	if params.MaxHeight > 0 {
		meiliParams.MaxHeight = &params.MaxHeight
	}
	if params.MinDate != nil {
		ts := params.MinDate.Unix()
		meiliParams.DateAfter = &ts
	}
	if params.MaxDate != nil {
		ts := params.MaxDate.Unix()
		meiliParams.DateBefore = &ts
	}

	// Sort mapping
	switch params.Sort {
	case "relevance":
		meiliParams.Sort = ""
	case "random":
		meiliParams.Sort = "" // No Meilisearch sort; shuffle happens in Go
	case "title_asc":
		meiliParams.Sort = "title"
		meiliParams.SortDir = "asc"
	case "title_desc":
		meiliParams.Sort = "title"
		meiliParams.SortDir = "desc"
	case "duration_asc":
		meiliParams.Sort = "duration"
		meiliParams.SortDir = "asc"
	case "duration_desc":
		meiliParams.Sort = "duration"
		meiliParams.SortDir = "desc"
	case "size_asc":
		meiliParams.Sort = "size"
		meiliParams.SortDir = "asc"
	case "size_desc":
		meiliParams.Sort = "size"
		meiliParams.SortDir = "desc"
	case "created_at_asc":
		meiliParams.Sort = "created_at"
		meiliParams.SortDir = "asc"
	case "view_count_desc":
		meiliParams.Sort = "view_count"
		meiliParams.SortDir = "desc"
	case "view_count_asc":
		meiliParams.Sort = "view_count"
		meiliParams.SortDir = "asc"
	default:
		meiliParams.Sort = "created_at"
		meiliParams.SortDir = "desc"
	}

	return meiliParams
}

// AlternativeTitleSource gives the alternative titles of scenes (names of their deleted copies).
type AlternativeTitleSource interface {
	ListAlternativeTitlesOfScenes(sceneIDs []uint) (map[uint][]string, error)
}

// SetAlternativeTitleSource sets where the alternative titles indexed with the scenes come from.
func (s *SearchService) SetAlternativeTitleSource(src AlternativeTitleSource) {
	s.altTitles = src
}

// alternativeTitlesOf returns the alternative titles of the scenes (an empty map when there is
// no source or on error: the scenes are indexed without them).
func (s *SearchService) alternativeTitlesOf(sceneIDs []uint) map[uint][]string {
	if s.altTitles == nil || len(sceneIDs) == 0 {
		return map[uint][]string{}
	}
	titles, err := s.altTitles.ListAlternativeTitlesOfScenes(sceneIDs)
	if err != nil {
		s.logger.Warn("failed to get alternative titles for indexing", zap.Int("scenes", len(sceneIDs)), zap.Error(err))
		return map[uint][]string{}
	}
	return titles
}

// buildSceneDocument creates a Meilisearch document from a scene with its tags, actors and
// alternative titles.
func buildSceneDocument(scene *data.Scene, tags []data.Tag, actors []data.Actor, altTitles []string) meilisearch.SceneDocument {
	if altTitles == nil {
		altTitles = []string{}
	}
	tagIDs := make([]uint, len(tags))
	tagNames := make([]string, len(tags))
	for i, tag := range tags {
		tagIDs[i] = tag.ID
		tagNames[i] = tag.Name
	}

	actorNames := make([]string, len(actors))
	actorAliases := []string{}
	for i, actor := range actors {
		actorNames[i] = actor.Name
		actorAliases = append(actorAliases, actor.Aliases...)
	}

	doc := meilisearch.SceneDocument{
		ID:               scene.ID,
		Title:            scene.Title,
		OriginalFilename: scene.OriginalFilename,
		Path:             scene.StoredPath,
		Description:      scene.Description,
		Studio:           scene.Studio,
		Actors:           actorNames,
		ActorAliases:     actorAliases,
		TagIDs:           tagIDs,
		TagNames:         tagNames,
		Duration:         float64(scene.Duration),
		Size:             scene.Size,
		Height:           scene.ResolutionSide(),
		CreatedAt:        scene.CreatedAt.Unix(),
		ProcessingStatus: scene.ProcessingStatus,
		ViewCount:        int(scene.ViewCount),
		SourceSite:       SourceSiteFromURL(scene.SourceURL),
	}
	doc.AlternativeTitles = altTitles
	return doc
}

// IndexScene adds or updates a scene in the Meilisearch index.
func (s *SearchService) IndexScene(scene *data.Scene) error {
	if s.meiliClient == nil {
		return nil
	}

	tags, err := s.tagRepo.GetSceneTags(scene.ID)
	if err != nil {
		s.logger.Warn("failed to get scene tags for indexing", zap.Uint("scene_id", scene.ID), zap.Error(err))
	}

	actors, err := s.actorRepo.GetSceneActors(scene.ID)
	if err != nil {
		s.logger.Warn("failed to get scene actors for indexing", zap.Uint("scene_id", scene.ID), zap.Error(err))
	}

	altTitles := s.alternativeTitlesOf([]uint{scene.ID})
	return s.meiliClient.IndexScene(buildSceneDocument(scene, tags, actors, altTitles[scene.ID]))
}

// UpdateSceneIndex updates a scene in the Meilisearch index.
func (s *SearchService) UpdateSceneIndex(scene *data.Scene) error {
	return s.IndexScene(scene)
}

// BulkUpdateSceneIndex updates multiple scenes in the Meilisearch index efficiently.
func (s *SearchService) BulkUpdateSceneIndex(scenes []data.Scene) error {
	if s.meiliClient == nil || len(scenes) == 0 {
		return nil
	}

	// Get scene IDs
	sceneIDs := make([]uint, len(scenes))
	for i, v := range scenes {
		sceneIDs[i] = v.ID
	}

	// Fetch all tags for all scenes in a single query
	tagsByScene, err := s.tagRepo.GetSceneTagsMultiple(sceneIDs)
	if err != nil {
		s.logger.Warn("failed to get scene tags for bulk indexing", zap.Error(err))
		tagsByScene = make(map[uint][]data.Tag)
	}

	// Fetch all actors for all scenes in a single query
	actorsByScene, err := s.actorRepo.GetSceneActorsMultiple(sceneIDs)
	if err != nil {
		s.logger.Warn("failed to get scene actors for bulk indexing", zap.Error(err))
		actorsByScene = make(map[uint][]data.Actor)
	}

	altTitlesByScene := s.alternativeTitlesOf(sceneIDs)

	// Build documents
	docs := make([]meilisearch.SceneDocument, len(scenes))
	for i, scene := range scenes {
		docs[i] = buildSceneDocument(&scene, tagsByScene[scene.ID], actorsByScene[scene.ID], altTitlesByScene[scene.ID])
	}

	// Bulk index
	return s.meiliClient.BulkIndex(docs)
}

// DeleteSceneIndex removes a scene from the Meilisearch index.
func (s *SearchService) DeleteSceneIndex(id uint) error {
	if s.meiliClient == nil {
		return nil
	}
	return s.meiliClient.DeleteScene(id)
}

// BulkDeleteSceneIndex removes multiple scenes from the Meilisearch index in a single request.
func (s *SearchService) BulkDeleteSceneIndex(ids []uint) error {
	if s.meiliClient == nil || len(ids) == 0 {
		return nil
	}
	return s.meiliClient.BulkDeleteScenes(ids)
}

// ReindexAll rebuilds the entire Meilisearch index from PostgreSQL.
func (s *SearchService) ReindexAll() error {
	if s.meiliClient == nil {
		return fmt.Errorf("meilisearch is not configured")
	}

	s.logger.Info("starting full reindex")

	if err := s.meiliClient.ClearIndex(); err != nil {
		return fmt.Errorf("failed to clear index: %w", err)
	}

	scenes, err := s.sceneRepo.GetAll()
	if err != nil {
		return fmt.Errorf("failed to get all scenes: %w", err)
	}

	batchSize := 100
	for i := 0; i < len(scenes); i += batchSize {
		end := i + batchSize
		if end > len(scenes) {
			end = len(scenes)
		}
		batch := scenes[i:end]

		// Get scene IDs for this batch
		batchIDs := make([]uint, len(batch))
		for j, v := range batch {
			batchIDs[j] = v.ID
		}

		// Fetch all tags for this batch in a single query
		tagsByScene, err := s.tagRepo.GetSceneTagsMultiple(batchIDs)
		if err != nil {
			s.logger.Warn("failed to get scene tags for reindexing batch", zap.Error(err))
			tagsByScene = make(map[uint][]data.Tag)
		}

		// Fetch all actors for this batch in a single query
		actorsByScene, err := s.actorRepo.GetSceneActorsMultiple(batchIDs)
		if err != nil {
			s.logger.Warn("failed to get scene actors for reindexing batch", zap.Error(err))
			actorsByScene = make(map[uint][]data.Actor)
		}

		altTitlesByScene := s.alternativeTitlesOf(batchIDs)

		docs := make([]meilisearch.SceneDocument, len(batch))
		for i, scene := range batch {
			docs[i] = buildSceneDocument(&scene, tagsByScene[scene.ID], actorsByScene[scene.ID], altTitlesByScene[scene.ID])
		}

		if err := s.meiliClient.BulkIndex(docs); err != nil {
			return fmt.Errorf("failed to bulk index batch: %w", err)
		}

		s.logger.Info("reindexed batch", zap.Int("start", i), zap.Int("end", end), zap.Int("total", len(scenes)))
	}

	s.logger.Info("full reindex completed", zap.Int("total_scenes", len(scenes)))
	return nil
}

// SourceSiteCount is a source site with the number of scenes that come from it.
type SourceSiteCount struct {
	Site  string
	Count int64
}

// GetSourceSites lists the source sites of the library with their scene counts, most scenes
// first (then by name). It reads the Meilisearch source_site facet: scenes indexed before
// source sites existed are missing until a full reindex.
func (s *SearchService) GetSourceSites() ([]SourceSiteCount, error) {
	if s.meiliClient == nil {
		return nil, fmt.Errorf("meilisearch is not configured")
	}
	facets, err := s.meiliClient.SourceSiteFacets()
	if err != nil {
		return nil, fmt.Errorf("failed to get source site facets: %w", err)
	}
	return sortSourceSiteCounts(facets), nil
}

// sortSourceSiteCounts converts facet counts to source site counts, most scenes first, ties
// by site name.
func sortSourceSiteCounts(facets []meilisearch.FacetCount) []SourceSiteCount {
	sites := make([]SourceSiteCount, len(facets))
	for i, f := range facets {
		sites[i] = SourceSiteCount{Site: f.Value, Count: f.Count}
	}
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].Count != sites[j].Count {
			return sites[i].Count > sites[j].Count
		}
		return sites[i].Site < sites[j].Site
	})
	return sites
}

// UpdateMaxTotalHits updates the Meilisearch pagination maxTotalHits setting.
func (s *SearchService) UpdateMaxTotalHits(maxTotalHits int64) error {
	if s.meiliClient == nil {
		return fmt.Errorf("meilisearch is not configured")
	}
	return s.meiliClient.UpdateMaxTotalHits(maxTotalHits)
}

// GetMaxTotalHits returns the current Meilisearch maxTotalHits setting.
func (s *SearchService) GetMaxTotalHits() int64 {
	if s.meiliClient == nil {
		return 0
	}
	return s.meiliClient.GetMaxTotalHits()
}

// IsAvailable returns true if Meilisearch is configured and healthy.
func (s *SearchService) IsAvailable() bool {
	if s.meiliClient == nil {
		return false
	}
	return s.meiliClient.Health() == nil
}

// intersect returns the intersection of two slices of uint.
func intersect(a, b []uint) []uint {
	if len(a) == 0 || len(b) == 0 {
		return []uint{}
	}

	set := make(map[uint]struct{}, len(b))
	for _, id := range b {
		set[id] = struct{}{}
	}

	result := make([]uint, 0)
	for _, id := range a {
		if _, ok := set[id]; ok {
			result = append(result, id)
		}
	}

	return result
}

// rankedID is a scene ID with its rank in a random order.
type rankedID struct {
	rank uint64
	id   uint
}

func (a rankedID) before(b rankedID) bool {
	if a.rank != b.rank {
		return a.rank < b.rank
	}
	return a.id < b.id
}

// randomRank is the key of a scene in the random order of a seed: it depends only on the seed
// and the scene ID (splitmix64 mixing), so a scene keeps its place relative to the others
// whatever the result set.
func randomRank(seed int64, id uint) uint64 {
	return splitmix64(uint64(seed) ^ splitmix64(uint64(id)))
}

func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// firstRandomRanks returns the k IDs with the lowest random rank, in rank order. A max-heap of
// the k best seen so far keeps it O(n log k) instead of sorting every ID.
func firstRandomRanks(ids []uint, seed int64, k int) []rankedID {
	if k <= 0 {
		return nil
	}
	h := make([]rankedID, 0, k)
	// worse reports whether a ranks after b (max-heap on the rank order)
	worse := func(a, b rankedID) bool { return b.before(a) }
	up := func(i int) {
		for i > 0 {
			p := (i - 1) / 2
			if !worse(h[i], h[p]) {
				return
			}
			h[i], h[p] = h[p], h[i]
			i = p
		}
	}
	down := func(i int) {
		for {
			l, m := 2*i+1, i
			if l < len(h) && worse(h[l], h[m]) {
				m = l
			}
			if r := l + 1; r < len(h) && worse(h[r], h[m]) {
				m = r
			}
			if m == i {
				return
			}
			h[i], h[m] = h[m], h[i]
			i = m
		}
	}
	for _, id := range ids {
		r := rankedID{rank: randomRank(seed, id), id: id}
		if len(h) < k {
			h = append(h, r)
			up(len(h) - 1)
		} else if r.before(h[0]) {
			h[0] = r
			down(0)
		}
	}
	sort.Slice(h, func(i, j int) bool { return h[i].before(h[j]) })
	return h
}
