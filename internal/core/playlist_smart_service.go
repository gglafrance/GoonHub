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

// SmartPlaylistSearcher runs scene searches (SearchService).
type SmartPlaylistSearcher interface {
	Search(params data.SceneSearchParams) (*SearchResult, error)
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

// defaultSmartMaxItems is the most scenes of a smart playlist when playlists.smart_max_items is
// not set.
const defaultSmartMaxItems = 500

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

// smartMaxItems is the most scenes of a smart playlist on this server.
func (s *PlaylistService) smartMaxItems() int {
	if s.smartMax > 0 {
		return s.smartMax
	}
	return defaultSmartMaxItems
}

// smartLimit is the number of scenes a smart playlist lists at most.
func (s *PlaylistService) smartLimit(limit *int) int {
	max := s.smartMaxItems()
	if limit != nil && *limit > 0 && *limit < max {
		return *limit
	}
	return max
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
		if *in.Limit < 0 || *in.Limit > s.smartMaxItems() {
			return data.Filters{}, nil, apperrors.NewValidationErrorWithField("smart.limit",
				fmt.Sprintf("the limit is between 1 and %d", s.smartMaxItems()))
		}
		v := *in.Limit
		limit = &v
	}
	return f, limit, nil
}

// resolveSmart runs rules for the viewer and returns the first count scenes, the number of
// matches, and why nothing ran ("" when it did).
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
	res, err := s.searcher.Search(params)
	if err != nil {
		return nil, 0, "", apperrors.NewInternalError("failed to run the smart playlist", err)
	}
	scenes := make([]data.Scene, 0, len(res.Scenes))
	for _, sc := range res.Scenes {
		if sc.TrashedAt == nil && len(scenes) < count {
			scenes = append(scenes, sc)
		}
	}
	return scenes, res.Total, "", nil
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
	scenes, total, unavailable, err := s.resolveSmart(viewer, rules, p.SmartSeed, s.smartLimit(p.SmartLimit))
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
		MaxItems:     s.smartMaxItems(),
		TotalMatches: total,
		Unavailable:  unavailable,
	}
	return nil
}

// enrichSmartCards fills the counts and thumbnails of the smart playlist cards, each resolved
// for the viewer (one search per playlist, its first scenes only; the total duration is only
// known on the playlist page).
func (s *PlaylistService) enrichSmartCards(viewer *UserAccess, playlists []data.Playlist, items []PlaylistListItem) {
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
		limit := int64(s.smartLimit(p.SmartLimit))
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
	max := s.smartLimit(limit)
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
	return &SmartPreview{Count: min(total, int64(max)), TotalMatches: total, Scenes: scenes, Unavailable: unavailable, MaxItems: s.smartMaxItems()}, nil
}
