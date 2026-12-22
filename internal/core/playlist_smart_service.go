package core

import (
	"fmt"
	"math/rand/v2"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Smart playlists (docs/SMART_PLAYLISTS.md). A playlist of kind "smart" holds rules instead of
// items: the criteria of a saved search (data.Filters, sort included), an optional limit and
// the seed of the random sort. Its scenes are resolved by the scene search each time it is
// read, for the viewer:
//   - the user-specific criteria (watched, rated, liked, jizz counts, has markers, marker
//     labels) and sorts (my rating, my views...) are evaluated for the viewer, not the owner:
//     the playlist "unwatched videos tagged X" lists what each viewer has not watched;
//   - the file criteria follow the viewer's permissions: rules on file sizes resolve to nothing
//     for a viewer without files:view_size (Unavailable "size"), the text query does not match
//     paths without files:view_paths;
//   - trashed and deleted scenes are never listed (the search leaves them out), and the scenes
//     are redacted with the viewer's file visibility like any playlist.

// SmartPlaylistSearcher runs scene searches (SearchService): the ordered IDs of the matching
// scenes (the scenes are read in batches by the playlist service), and the most hits the
// search returns (Meilisearch maxTotalHits, 0 when unknown).
type SmartPlaylistSearcher interface {
	SearchIDs(params data.SceneSearchParams) (*SearchIDsResult, error)
	GetMaxTotalHits() int64
}

// SetSmartSearcher gives the service the scene search the smart playlists are resolved with
// (without it they list nothing, Unavailable "search").
func (s *PlaylistService) SetSmartSearcher(searcher SmartPlaylistSearcher) {
	s.searcher = searcher
}

// Reasons why a smart playlist lists nothing for a viewer (SmartPlaylistInfo.Unavailable).
const (
	SmartUnavailablePermission = "permission" // no scenes:view
	SmartUnavailableSize       = "size"       // rules on file sizes, no files:view_size
	SmartUnavailableSearch     = "search"     // the search is not available
)

// Most scenes a smart playlist lists on the server (the cap): the admin setting
// app_settings.smart_playlist_max_items (Settings > App > Advanced) when set, else
// playlists.smart_max_items, else defaultSmartMaxItems; always within the bounds below and
// never above the most hits the search returns.
const (
	defaultSmartMaxItems = 1000
	// MinSmartPlaylistMaxItems and MaxSmartPlaylistMaxItems bound the admin setting
	MinSmartPlaylistMaxItems = 1
	MaxSmartPlaylistMaxItems = 100000
	// smartSceneBatch is the most scenes read from PostgreSQL in one query when a smart
	// playlist is resolved (bounded IN lists, under the parameter limit)
	smartSceneBatch = 1000
)

// SmartPlaylistLimits is the cap of the smart playlists and where it comes from (the admin
// app settings show it).
type SmartPlaylistLimits struct {
	// MaxItems is the cap applied now
	MaxItems int `json:"max_items"`
	// Setting is the admin setting (nil: the default applies)
	Setting *int `json:"setting"`
	// Default is the cap without the setting (playlists.smart_max_items of the config)
	Default int `json:"default"`
	// SearchMaxHits is the most hits the search returns (0: unknown); a larger cap is cut to it
	SearchMaxHits int64 `json:"search_max_hits"`
	Min           int   `json:"min"`
	Max           int   `json:"max"`
}

// SmartMaxItemsSettings reads the admin setting of the cap (data.AppSettingsRepository).
type SmartMaxItemsSettings interface {
	Get() (*data.AppSettingsRecord, error)
}

// SetAppSettings gives the service the app settings holding the admin cap of the smart
// playlists; it is read on each use (cached by the repository), so a change applies at once.
func (s *PlaylistService) SetAppSettings(settings SmartMaxItemsSettings) {
	s.appSettings = settings
}

// clampSmartMaxItems keeps a cap within the bounds of the setting.
func clampSmartMaxItems(v int) int {
	return min(max(v, MinSmartPlaylistMaxItems), MaxSmartPlaylistMaxItems)
}

// resolveSmartMaxItems is the cap of the smart playlists: the admin setting when set, else the
// config value, else defaultSmartMaxItems, within the bounds, and at most searchMaxHits when it
// is known (the search never returns more hits, whatever the paging).
func resolveSmartMaxItems(setting *int, configured int, searchMaxHits int64) int {
	v := defaultSmartMaxItems
	if configured > 0 {
		v = configured
	}
	if setting != nil && *setting > 0 {
		v = *setting
	}
	v = clampSmartMaxItems(v)
	if searchMaxHits > 0 && int64(v) > searchMaxHits {
		v = int(searchMaxHits)
	}
	return v
}

// SmartLimits returns the cap of the smart playlists and where it comes from. An unreadable
// setting falls back to the default (logged).
func (s *PlaylistService) SmartLimits() SmartPlaylistLimits {
	limits := SmartPlaylistLimits{Default: defaultSmartMaxItems, Min: MinSmartPlaylistMaxItems, Max: MaxSmartPlaylistMaxItems}
	if s.smartMax > 0 {
		limits.Default = clampSmartMaxItems(s.smartMax)
	}
	if s.appSettings != nil {
		record, err := s.appSettings.Get()
		if err != nil {
			s.logger.Warn("failed to read the smart playlist cap setting", zap.Error(err))
		} else if record.SmartPlaylistMaxItems != nil {
			v := *record.SmartPlaylistMaxItems
			limits.Setting = &v
		}
	}
	if s.searcher != nil {
		limits.SearchMaxHits = s.searcher.GetMaxTotalHits()
	}
	limits.MaxItems = resolveSmartMaxItems(limits.Setting, limits.Default, limits.SearchMaxHits)
	return limits
}

// smartCardThumbnails is the number of scenes resolved for a smart playlist card.
const smartCardThumbnails = playlistThumbnailCount

// SmartRulesInput are the rules of a smart playlist: the search criteria and the most scenes
// it lists (nil or 0: playlists.smart_max_items).
type SmartRulesInput struct {
	Filters data.Filters
	Limit   *int
}

// SmartPlaylistInfo is the rules of a smart playlist as a viewer gets them.
type SmartPlaylistInfo struct {
	// Filters are the rules (size criteria left out for a viewer without files:view_size)
	Filters data.Filters `json:"filters"`
	// Limit is the playlist's own limit (nil: MaxItems)
	Limit *int `json:"limit"`
	// MaxItems is the most scenes a smart playlist lists on this server
	MaxItems int `json:"max_items"`
	// TotalMatches counts the scenes matching the rules for the viewer, before the limit
	TotalMatches int64 `json:"total_matches"`
	// Unavailable tells why nothing is listed for the viewer ("" when the rules ran)
	Unavailable string `json:"unavailable,omitempty"`
}

// SmartPreview is what rules give for the viewer while they are edited.
type SmartPreview struct {
	// Count is the number of scenes the playlist would list (the matches, within the limit)
	Count        int64        `json:"count"`
	TotalMatches int64        `json:"total_matches"`
	Scenes       []data.Scene `json:"-"`
	Unavailable  string       `json:"unavailable,omitempty"`
	// MaxItems is the most scenes a smart playlist lists on this server
	MaxItems int `json:"max_items"`
}

// smartMaxItems is the most scenes of a smart playlist on this server (SmartLimits).
func (s *PlaylistService) smartMaxItems() int {
	return s.SmartLimits().MaxItems
}

// smartLimitWithin is the number of scenes a smart playlist lists at most under the cap: its
// own limit when lower (a cap lowered after the limit was saved wins).
func smartLimitWithin(limit *int, capItems int) int {
	if limit != nil && *limit > 0 && *limit < capItems {
		return *limit
	}
	return capItems
}

// smartLimit is the number of scenes a smart playlist lists at most.
func (s *PlaylistService) smartLimit(limit *int) int {
	return smartLimitWithin(limit, s.smartMaxItems())
}

// newSmartSeed is the seed of the random sort of a new smart playlist (non-zero, exact in JS).
func newSmartSeed() int64 {
	return rand.Int64N(1<<53-1) + 1
}

// checkSmartRules validates rules saved by the viewer and returns them cleaned.
func (s *PlaylistService) checkSmartRules(viewer *UserAccess, in *SmartRulesInput) (data.Filters, *int, error) {
	if in == nil {
		return data.Filters{}, nil, apperrors.NewValidationErrorWithField("smart", "a smart playlist needs rules")
	}
	f, err := validateSceneFilters(in.Filters, viewer)
	if err != nil {
		return data.Filters{}, nil, err
	}
	var limit *int
	if in.Limit != nil && *in.Limit != 0 {
		if capItems := s.smartMaxItems(); *in.Limit < 0 || *in.Limit > capItems {
			return data.Filters{}, nil, apperrors.NewValidationErrorWithField("smart.limit",
				fmt.Sprintf("the limit is between 1 and %d", capItems))
		}
		v := *in.Limit
		limit = &v
	}
	return f, limit, nil
}

// resolveSmart runs rules for the viewer and returns the first count scenes, the number of
// matches, and why nothing ran ("" when it did). One search gives the ordered IDs (count of
// them at most, count being within the cap, itself within the search's most hits), then the
// scenes are read in batches of smartSceneBatch: no query per scene, no IN list over the
// PostgreSQL parameter limit, whatever the cap.
func (s *PlaylistService) resolveSmart(viewer *UserAccess, f data.Filters, seed int64, count int) ([]data.Scene, int64, string, error) {
	if !viewer.Has(PermScenesView) {
		return []data.Scene{}, 0, SmartUnavailablePermission, nil
	}
	if SavedSearchUsesSize(f) && !viewer.Has(PermFilesViewSize) {
		return []data.Scene{}, 0, SmartUnavailableSize, nil
	}
	if s.searcher == nil {
		return []data.Scene{}, 0, SmartUnavailableSearch, nil
	}
	params, ok, err := sceneSearchParamsFromFilters(f, viewer.UserID, viewer, s.tagRepo, 1, count)
	if err != nil {
		return nil, 0, "", apperrors.NewInternalError("failed to resolve the smart playlist rules", err)
	}
	if !ok {
		return []data.Scene{}, 0, "", nil
	}
	params.Seed = seed
	res, err := s.searcher.SearchIDs(params)
	if err != nil {
		return nil, 0, "", apperrors.NewInternalError("failed to run the smart playlist", err)
	}
	ids := res.IDs
	if len(ids) > count {
		ids = ids[:count]
	}
	scenes, err := s.scenesInBatches(ids)
	if err != nil {
		return nil, 0, "", apperrors.NewInternalError("failed to read the smart playlist scenes", err)
	}
	return scenes, res.Total, "", nil
}

// PoolSource returns a playlist the viewer sees, for the pools of the duels and tier lists
// (RankedPools): a smart playlist comes with the ids of its scenes, resolved for the viewer.
func (s *PlaylistService) PoolSource(viewer *UserAccess, uuid string) (*data.Playlist, []uint, error) {
	p, err := s.viewablePlaylist(viewer, uuid)
	if err != nil || playlistKind(p) != data.PlaylistKindSmart {
		return p, nil, err
	}
	scenes, _, _, err := s.resolveSmart(viewer, smartRulesOf(p), p.SmartSeed, smartLimitWithin(p.SmartLimit, s.smartMaxItems()))
	if err != nil {
		return nil, nil, err
	}
	ids := make([]uint, len(scenes))
	for i, sc := range scenes {
		ids[i] = sc.ID
	}
	return p, ids, nil
}

// scenesInBatches reads the scenes of ids in their order, smartSceneBatch at a time; trashed
// and deleted scenes are left out (SceneRepository.GetByIDs).
func (s *PlaylistService) scenesInBatches(ids []uint) ([]data.Scene, error) {
	scenes := make([]data.Scene, 0, len(ids))
	for start := 0; start < len(ids); start += smartSceneBatch {
		batch, err := s.sceneRepo.GetByIDs(ids[start:min(start+smartSceneBatch, len(ids))])
		if err != nil {
			return nil, err
		}
		for _, sc := range batch {
			if sc.TrashedAt == nil {
				scenes = append(scenes, sc)
			}
		}
	}
	return scenes, nil
}

// smartRulesOf returns the rules of a smart playlist (empty rules for a row without any).
func smartRulesOf(p *data.Playlist) data.Filters {
	if p.SmartFilters == nil {
		return data.Filters{}
	}
	return *p.SmartFilters
}

// smartDetail resolves a smart playlist for the viewer: its scenes in order and its rules.
func (s *PlaylistService) smartDetail(viewer *UserAccess, p *data.Playlist, detail *PlaylistDetail) error {
	rules := smartRulesOf(p)
	capItems := s.smartMaxItems()
	scenes, total, unavailable, err := s.resolveSmart(viewer, rules, p.SmartSeed, smartLimitWithin(p.SmartLimit, capItems))
	if err != nil {
		return err
	}
	detail.Scenes = make([]PlaylistSceneEntry, len(scenes))
	var duration int64
	for i, sc := range scenes {
		detail.Scenes[i] = PlaylistSceneEntry{Position: i, Scene: sc, AddedAt: p.UpdatedAt}
		duration += int64(sc.Duration)
	}
	detail.SceneCount = int64(len(scenes))
	detail.TotalDuration = duration
	shown := rules
	if !viewer.Has(PermFilesViewSize) {
		shown = WithoutSizeFilters(rules)
	}
	detail.Smart = &SmartPlaylistInfo{
		Filters:      shown,
		Limit:        p.SmartLimit,
		MaxItems:     capItems,
		TotalMatches: total,
		Unavailable:  unavailable,
	}
	return nil
}

// enrichSmartCards fills the counts and thumbnails of the smart playlist cards, each resolved
// for the viewer (one search per playlist, its first scenes only; the total duration is only
// known on the playlist page).
func (s *PlaylistService) enrichSmartCards(viewer *UserAccess, playlists []data.Playlist, items []PlaylistListItem) {
	capItems := 0
	for i := range playlists {
		p := &playlists[i]
		if playlistKind(p) != data.PlaylistKindSmart {
			continue
		}
		scenes, total, _, err := s.resolveSmart(viewer, smartRulesOf(p), p.SmartSeed, smartCardThumbnails)
		if err != nil {
			s.logger.Warn("failed to resolve a smart playlist card", zap.String("uuid", p.UUID.String()), zap.Error(err))
			continue
		}
		if capItems == 0 {
			capItems = s.smartMaxItems()
		}
		limit := int64(smartLimitWithin(p.SmartLimit, capItems))
		items[i].SceneCount = min(total, limit)
		thumbs := []PlaylistThumbnailScene{}
		for _, sc := range scenes {
			if sc.ThumbnailPath != "" {
				thumbs = append(thumbs, PlaylistThumbnailScene{ID: sc.ID, ThumbnailPath: sc.ThumbnailPath})
			}
		}
		items[i].ThumbnailScenes = thumbs
	}
}

// UpdateSmart replaces the rules of the viewer's smart playlist (playlists:smart_create);
// reshuffle draws a new seed for the random sort.
func (s *PlaylistService) UpdateSmart(viewer *UserAccess, uuid string, in SmartRulesInput, reshuffle bool) (*data.Playlist, error) {
	if !viewer.Has(PermPlaylistsSmart) {
		return nil, apperrors.ErrPlaylistSmartForbidden
	}
	playlist, err := s.ownedPlaylistOfKind(viewerID(viewer), uuid, data.PlaylistKindSmart)
	if err != nil {
		return nil, err
	}
	f, limit, err := s.checkSmartRules(viewer, &in)
	if err != nil {
		return nil, err
	}
	playlist.SmartFilters = &f
	playlist.SmartLimit = limit
	if reshuffle || playlist.SmartSeed == 0 {
		playlist.SmartSeed = newSmartSeed()
	}
	if err := s.repo.Update(playlist); err != nil {
		return nil, apperrors.NewInternalError("failed to update the smart playlist", err)
	}
	s.logger.Info("Smart playlist rules updated", zap.Uint("user_id", playlist.UserID), zap.String("uuid", uuid))
	return playlist, nil
}

// PreviewSmart resolves rules being edited for the viewer: the number of scenes the playlist
// would list and the first count of them (seed: the random sort's, 0 for a new one).
func (s *PlaylistService) PreviewSmart(viewer *UserAccess, in SmartRulesInput, seed int64, count int) (*SmartPreview, error) {
	if !viewer.Has(PermPlaylistsSmart) {
		return nil, apperrors.ErrPlaylistSmartForbidden
	}
	f, limit, err := s.checkSmartRules(viewer, &in)
	if err != nil {
		return nil, err
	}
	capItems := s.smartMaxItems()
	max := smartLimitWithin(limit, capItems)
	if count <= 0 || count > max {
		count = min(max, 24)
	}
	if seed == 0 {
		seed = 1
	}
	scenes, total, unavailable, err := s.resolveSmart(viewer, f, seed, count)
	if err != nil {
		return nil, err
	}
	return &SmartPreview{Count: min(total, int64(max)), TotalMatches: total, Scenes: scenes, Unavailable: unavailable, MaxItems: capItems}, nil
}
