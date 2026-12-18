package core

import (
	"fmt"
	"sort"

	"go.uber.org/zap"

	"goonhub/internal/data"
)

// WatchProgress represents the watch progress for a scene
type WatchProgress struct {
	LastPosition int `json:"last_position"`
	Duration     int `json:"duration"`
}

// HomepageSectionData represents a section with its fetched scene data
type HomepageSectionData struct {
	Section       data.HomepageSection   `json:"section"`
	Scenes        []data.Scene           `json:"scenes"`
	Total         int64                  `json:"total"`
	Seed          int64                  `json:"seed,omitempty"`
	WatchProgress map[uint]WatchProgress `json:"watch_progress,omitempty"`
	Ratings       map[uint]float64       `json:"ratings,omitempty"`
	Playlists     []PlaylistListItem     `json:"playlists,omitempty"`
	// Widget is the payload of widget sections (see homepage_widgets.go)
	Widget any `json:"widget,omitempty"`
}

// HomepageResponse represents the full homepage data
type HomepageResponse struct {
	Config      data.HomepageConfig   `json:"config"`
	ActiveTabID string                `json:"active_tab_id"`
	Sections    []HomepageSectionData `json:"sections"`
}

// HomepageService handles fetching homepage section data
type HomepageService struct {
	settingsService    *SettingsService
	searchService      *SearchService
	savedSearchService *SavedSearchService
	playlistService    *PlaylistService
	watchHistoryRepo   data.WatchHistoryRepository
	interactionRepo    data.InteractionRepository
	sceneRepo          data.SceneRepository
	tagRepo            data.TagRepository
	actorRepo          data.ActorRepository
	studioRepo         data.StudioRepository
	logger             *zap.Logger
	widgetDeps         HomepageWidgetDeps
}

// NewHomepageService creates a new HomepageService
func NewHomepageService(
	settingsService *SettingsService,
	searchService *SearchService,
	savedSearchService *SavedSearchService,
	playlistService *PlaylistService,
	watchHistoryRepo data.WatchHistoryRepository,
	interactionRepo data.InteractionRepository,
	sceneRepo data.SceneRepository,
	tagRepo data.TagRepository,
	actorRepo data.ActorRepository,
	studioRepo data.StudioRepository,
	logger *zap.Logger,
) *HomepageService {
	return &HomepageService{
		settingsService:    settingsService,
		searchService:      searchService,
		savedSearchService: savedSearchService,
		playlistService:    playlistService,
		watchHistoryRepo:   watchHistoryRepo,
		interactionRepo:    interactionRepo,
		sceneRepo:          sceneRepo,
		tagRepo:            tagRepo,
		actorRepo:          actorRepo,
		studioRepo:         studioRepo,
		logger:             logger,
	}
}

// GetHomepageData fetches the homepage data of one tab for a user (tabID empty: default tab).
func (s *HomepageService) GetHomepageData(userID uint, tabID string) (*HomepageResponse, error) {
	stored, err := s.settingsService.GetHomepageConfig(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get homepage config: %w", err)
	}
	config := *stored
	config.Normalize()

	tab := config.FindTab(tabID)
	if tab == nil {
		tab = config.FindTab(config.DefaultTabID)
	}

	// Sort sections by order
	sections := make([]data.HomepageSection, len(tab.Sections))
	copy(sections, tab.Sections)
	sort.Slice(sections, func(i, j int) bool {
		return sections[i].Order < sections[j].Order
	})

	// Fetch data for each enabled section
	response := &HomepageResponse{
		Config:      config,
		ActiveTabID: tab.ID,
		Sections:    make([]HomepageSectionData, 0, len(sections)),
	}

	enabled := make([]data.HomepageSection, 0, len(sections))
	for _, section := range sections {
		if section.Enabled {
			enabled = append(enabled, section)
		}
	}

	// The sections are independent: they are fetched a few at a time, each result kept at its
	// position
	results := make([]HomepageSectionData, len(enabled))
	runBounded(len(enabled), pageFetchConcurrency, func(i int) {
		section := enabled[i]
		sectionData, err := s.fetchSectionData(userID, section)
		if err != nil {
			s.logger.Warn("failed to fetch section data",
				zap.String("section_id", section.ID),
				zap.String("section_type", section.Type),
				zap.Error(err),
			)
			// Continue with empty section rather than failing entire request
			sectionData = &HomepageSectionData{
				Section: section,
				Scenes:  []data.Scene{},
				Total:   0,
			}
		}
		results[i] = *sectionData
	})
	response.Sections = append(response.Sections, results...)

	return response, nil
}

// GetSectionData fetches data for a single section
func (s *HomepageService) GetSectionData(userID uint, sectionID string) (*HomepageSectionData, error) {
	config, err := s.settingsService.GetHomepageConfig(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get homepage config: %w", err)
	}

	section := config.FindSection(sectionID)
	if section == nil {
		return nil, fmt.Errorf("section not found: %s", sectionID)
	}

	return s.fetchSectionData(userID, *section)
}

func (s *HomepageService) fetchSectionData(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	var sectionData *HomepageSectionData
	var err error

	// A size sort stored before migration 094 falls back to the section default for a user
	// without files:view_size
	if IsSizeSort(section.Sort) && !s.userHas(userID, PermFilesViewSize) {
		section.Sort = ""
	}

	switch section.Type {
	case "latest":
		sectionData, err = s.fetchLatestSection(userID, section)
	case "actor":
		sectionData, err = s.fetchActorSection(userID, section)
	case "studio":
		sectionData, err = s.fetchStudioSection(userID, section)
	case "tag":
		sectionData, err = s.fetchTagSection(userID, section)
	case "saved_search":
		sectionData, err = s.fetchSavedSearchSection(userID, section)
	case "continue_watching":
		sectionData, err = s.fetchContinueWatchingSection(userID, section)
	case "most_viewed":
		sectionData, err = s.fetchMostViewedSection(userID, section)
	case "liked":
		sectionData, err = s.fetchLikedSection(userID, section)
	case "playlist":
		sectionData, err = s.fetchPlaylistSection(userID, section)
	default:
		spec, ok := homepageWidgets[section.Type]
		if !ok {
			return nil, fmt.Errorf("unknown section type: %s", section.Type)
		}
		sectionData, err = spec.Fetch(s, userID, section)
	}

	if err != nil {
		return nil, err
	}

	// Enrich with ratings
	if len(sectionData.Scenes) > 0 {
		sectionData.Ratings = s.fetchRatingsForScenes(userID, sectionData.Scenes)
	}

	return sectionData, nil
}

// fetchRatingsForScenes fetches user ratings for a list of scenes
func (s *HomepageService) fetchRatingsForScenes(userID uint, scenes []data.Scene) map[uint]float64 {
	if s.interactionRepo == nil {
		return nil
	}

	sceneIDs := make([]uint, len(scenes))
	for i, v := range scenes {
		sceneIDs[i] = v.ID
	}

	ratings, err := s.interactionRepo.GetRatingsBySceneIDs(userID, sceneIDs)
	if err != nil {
		s.logger.Warn("failed to fetch ratings for scenes", zap.Error(err))
		return nil
	}

	return ratings
}

func (s *HomepageService) fetchLatestSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		UserID: userID,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchActorSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	actorUUID, ok := section.Config["actor_uuid"].(string)
	if !ok || actorUUID == "" {
		return nil, fmt.Errorf("actor_uuid not found in config")
	}

	// Get actor name from UUID
	actor, err := s.actorRepo.GetByUUID(actorUUID)
	if err != nil {
		return nil, fmt.Errorf("actor not found: %w", err)
	}

	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		Actors: []string{actor.Name},
		UserID: userID,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchStudioSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	studioUUID, ok := section.Config["studio_uuid"].(string)
	if !ok || studioUUID == "" {
		return nil, fmt.Errorf("studio_uuid not found in config")
	}

	// Get studio name from UUID
	studio, err := s.studioRepo.GetByUUID(studioUUID)
	if err != nil {
		return nil, fmt.Errorf("studio not found: %w", err)
	}

	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		Studio: studio.Name,
		UserID: userID,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchTagSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	var tagID uint
	switch v := section.Config["tag_id"].(type) {
	case float64:
		tagID = uint(v)
	case string:
		var parsed uint64
		if _, err := fmt.Sscanf(v, "%d", &parsed); err != nil {
			return nil, fmt.Errorf("invalid tag_id format: %s", v)
		}
		tagID = uint(parsed)
	default:
		return nil, fmt.Errorf("tag_id not found in config")
	}

	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		TagIDs: []uint{tagID},
		UserID: userID,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchSavedSearchSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	savedSearchUUID, ok := section.Config["saved_search_uuid"].(string)
	if !ok || savedSearchUUID == "" {
		return nil, fmt.Errorf("saved_search_uuid not found in config")
	}

	savedSearch, err := s.savedSearchService.GetByUUID(userID, savedSearchUUID)
	if err != nil {
		return nil, fmt.Errorf("saved search not found: %w", err)
	}
	// Size bounds and sorts are ignored for a user without files:view_size (saved before
	// migration 094), and the query is not matched on paths without files:view_paths
	if !s.userHas(userID, PermFilesViewSize) {
		savedSearch.Filters = WithoutSizeFilters(savedSearch.Filters)
		if IsSizeSort(section.Sort) {
			section.Sort = ""
		}
	}

	sortOrder := section.Sort
	if sortOrder == "" && savedSearch.Filters.Sort != "" {
		sortOrder = savedSearch.Filters.Sort
	}
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	// Convert saved search filters to SceneSearchParams
	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		Query:  savedSearch.Filters.Query,
		Studio: savedSearch.Filters.Studio,
		UserID: userID,
		// paths and file names are not searched without files:view_paths
		HideFilePaths: !s.userHas(userID, PermFilesViewPaths),
	}

	// the text options (old match types included, see searchquery.ParseMode)
	params.MatchMode = savedSearch.Filters.MatchType
	params.SearchIn = savedSearch.Filters.SearchIn

	// Convert tag names to tag IDs
	if len(savedSearch.Filters.SelectedTags) > 0 {
		tagIDs, err := s.tagRepo.GetIDsByNames(savedSearch.Filters.SelectedTags)
		if err != nil {
			s.logger.Warn("failed to get tag IDs", zap.Error(err))
		} else {
			params.TagIDs = tagIDs
		}
	}

	if len(savedSearch.Filters.SelectedActors) > 0 {
		params.Actors = savedSearch.Filters.SelectedActors
	}

	if savedSearch.Filters.MinDuration != nil {
		params.MinDuration = *savedSearch.Filters.MinDuration
	}
	if savedSearch.Filters.MaxDuration != nil {
		params.MaxDuration = *savedSearch.Filters.MaxDuration
	}
	if savedSearch.Filters.MinSize != nil {
		params.MinSizeMB = *savedSearch.Filters.MinSize
	}
	if savedSearch.Filters.MaxSize != nil {
		params.MaxSizeMB = *savedSearch.Filters.MaxSize
	}
	params.HasActors = savedSearch.Filters.HasActors
	params.HasTags = savedSearch.Filters.HasTags
	params.HasStudio = savedSearch.Filters.HasStudio
	params.SourceSites = NormalizeSourceSites(savedSearch.Filters.SourceSites)
	params.HasSource = savedSearch.Filters.HasSource
	params.Watched = savedSearch.Filters.Watched
	params.Rated = savedSearch.Filters.Rated
	params.HasMarkers = savedSearch.Filters.HasMarkers
	if len(savedSearch.Filters.MarkerLabels) > 0 {
		params.MarkerLabels = savedSearch.Filters.MarkerLabels
	}

	if savedSearch.Filters.Liked != nil {
		params.Liked = savedSearch.Filters.Liked
	}
	if savedSearch.Filters.MinRating != nil {
		params.MinRating = *savedSearch.Filters.MinRating
	}
	if savedSearch.Filters.MaxRating != nil {
		params.MaxRating = *savedSearch.Filters.MaxRating
	}
	if savedSearch.Filters.MinJizzCount != nil {
		params.MinJizzCount = *savedSearch.Filters.MinJizzCount
	}
	if savedSearch.Filters.MaxJizzCount != nil {
		params.MaxJizzCount = *savedSearch.Filters.MaxJizzCount
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchContinueWatchingSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	// Get scenes with resume positions (not completed)
	// Fetch more than needed to filter for incomplete watches
	watches, err := s.watchHistoryRepo.ListUserLatestWatches(userID, section.Limit*3)
	if err != nil {
		return nil, fmt.Errorf("failed to get watch history: %w", err)
	}

	// Filter to only incomplete watches with position > 0
	// Also build a map of scene ID -> last position
	var sceneIDs []uint
	watchPositions := make(map[uint]int)
	for _, watch := range watches {
		if !watch.Completed && watch.LastPosition > 0 {
			sceneIDs = append(sceneIDs, watch.SceneID)
			watchPositions[watch.SceneID] = watch.LastPosition
			if len(sceneIDs) >= section.Limit {
				break
			}
		}
	}

	if len(sceneIDs) == 0 {
		return &HomepageSectionData{
			Section: section,
			Scenes:  []data.Scene{},
			Total:   0,
		}, nil
	}

	scenes, err := s.sceneRepo.GetByIDs(sceneIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get scenes: %w", err)
	}

	// Build watch progress map with position and duration
	watchProgress := make(map[uint]WatchProgress)
	for _, scene := range scenes {
		if pos, ok := watchPositions[scene.ID]; ok {
			watchProgress[scene.ID] = WatchProgress{
				LastPosition: pos,
				Duration:     scene.Duration,
			}
		}
	}

	// Return the actual count of scenes we found, not the unfiltered total
	return &HomepageSectionData{
		Section:       section,
		Scenes:        scenes,
		Total:         int64(len(scenes)),
		WatchProgress: watchProgress,
	}, nil
}

func (s *HomepageService) fetchMostViewedSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "view_count_desc"
	}

	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		UserID: userID,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchLikedSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	sortOrder := section.Sort
	if sortOrder == "" {
		sortOrder = "created_at_desc"
	}

	liked := true
	params := data.SceneSearchParams{
		Page:   1,
		Limit:  section.Limit,
		Sort:   sortOrder,
		UserID: userID,
		Liked:  &liked,
	}

	result, err := s.searchService.Search(params)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	return &HomepageSectionData{
		Section: section,
		Scenes:  result.Scenes,
		Total:   result.Total,
		Seed:    result.Seed,
	}, nil
}

func (s *HomepageService) fetchPlaylistSection(userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	if s.playlistService == nil {
		return &HomepageSectionData{
			Section: section,
			Scenes:  []data.Scene{},
		}, nil
	}

	filter := "all"
	if f, ok := section.Config["filter"].(string); ok && f != "" {
		filter = f
	}

	owner := "all"
	visibility := ""
	switch filter {
	case "own":
		owner = "me"
	case "public":
		visibility = "public"
	}

	params := data.PlaylistListParams{
		Owner:      owner,
		Visibility: visibility,
		Sort:       "updated_at_desc",
		Page:       1,
		Limit:      section.Limit,
	}

	// The section lists what the user can see: their permissions decide whether other users'
	// playlists are included, and how the smart playlist cards are resolved
	var granted []string
	for _, perm := range []string{PermPlaylistsPublic, PermScenesView, PermFilesViewSize, PermFilesViewPaths} {
		if s.userHas(userID, perm) {
			granted = append(granted, perm)
		}
	}
	items, total, err := s.playlistService.List(NewUserAccess(userID, "", false, granted...), params)
	if err != nil {
		return nil, fmt.Errorf("failed to list playlists: %w", err)
	}

	return &HomepageSectionData{
		Section:   section,
		Scenes:    []data.Scene{},
		Total:     total,
		Playlists: items,
	}, nil
}
