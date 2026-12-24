package core

import (
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// RankedPools resolves the pools of the duels and tier lists (docs/DUELS.md, "Pools"): it
// checks that the viewer may see what the items are taken from, then reads the items they see.

// PoolPlaylists gives the playlists a viewer can take items from (PlaylistService).
type PoolPlaylists interface {
	// PoolSource returns a playlist the viewer sees and, for a smart one, its scenes.
	PoolSource(viewer *UserAccess, uuid string) (*data.Playlist, []uint, error)
}

// RankedPools is shared by DuelService and TierListService.
type RankedPools struct {
	repo      data.DuelRepository
	lists     data.TierListRepository
	playlists PoolPlaylists
	searches  data.SavedSearchRepository
	searcher  SmartPlaylistSearcher
	tags      ProfileTagResolver
}

// NewRankedPools creates the resolver. searcher may be nil (no saved search then).
func NewRankedPools(repo data.DuelRepository, lists data.TierListRepository, playlists PoolPlaylists, searches data.SavedSearchRepository, searcher SmartPlaylistSearcher, tags ProfileTagResolver) *RankedPools {
	return &RankedPools{repo: repo, lists: lists, playlists: playlists, searches: searches, searcher: searcher, tags: tags}
}

// ResolvedPool is a pool read for a viewer.
type ResolvedPool struct {
	Pool  data.ItemPool
	Label string
	Items []uint
	// Total counts the items of the source, also those beyond the limit
	Total int64
}

// poolLabels names the sources without an entity.
var poolLabels = map[string]map[string]string{
	data.RankedScene: {
		data.PoolWatched: "Watched videos", data.PoolLiked: "Liked videos", data.PoolRated: "Rated videos", data.PoolRanked: "Videos already compared",
	},
	data.RankedActor: {
		data.PoolWatched: "Actors of watched videos", data.PoolLiked: "Liked actors", data.PoolRated: "Rated actors",
		data.PoolRanked: "Actors already compared", data.PoolAll: "All actors",
	},
	data.RankedStudio: {
		data.PoolWatched: "Studios of watched videos", data.PoolLiked: "Liked studios", data.PoolRated: "Rated studios",
		data.PoolRanked: "Studios already compared", data.PoolAll: "All studios",
	},
	data.RankedMarker: {
		data.PoolMine: "My markers", data.PoolLiked: "Markers of liked videos", data.PoolRanked: "Markers already compared", data.PoolAll: "All markers",
	},
}

const poolLabelMax = 200

// checkPool validates a pool without reading its source.
func checkPool(itemType string, p data.ItemPool) error {
	if !data.ValidRankedType(itemType) {
		return apperrors.NewValidationErrorWithField("item_type", "the type is scene, actor, studio or marker")
	}
	if !data.ValidPoolSource(itemType, p.Source) {
		return apperrors.NewValidationErrorWithField("pool", "unknown source for this type")
	}
	if !slices.Contains([]string{"", data.PoolOrderRecent, data.PoolOrderTop, data.PoolOrderRandom}, p.Order) {
		return apperrors.NewValidationErrorWithField("pool", "the order is recent, top or random")
	}
	if p.Scope != "" && (p.Scope != data.PoolScopeTray || p.Source != data.PoolTierList) {
		return apperrors.NewValidationErrorWithField("pool", "unknown scope")
	}
	if p.Limit < 0 {
		return apperrors.NewValidationErrorWithField("pool", "the limit is positive")
	}
	if data.PoolSourceNeedsID(itemType, p.Source) && p.ID == 0 {
		return apperrors.NewValidationErrorWithField("pool", "this source needs an id")
	}
	return nil
}

// Resolve reads a pool for the viewer, maxItems items at most.
func (r *RankedPools) Resolve(viewer *UserAccess, itemType string, p data.ItemPool, maxItems int) (*ResolvedPool, error) {
	if err := checkPool(itemType, p); err != nil {
		return nil, err
	}
	limit := maxItems
	if p.Limit > 0 && p.Limit < limit {
		limit = p.Limit
	}
	out := &ResolvedPool{Label: poolLabels[itemType][p.Source]}
	q := data.PoolQuery{UserID: viewer.UserID, ItemType: itemType, Limit: limit}
	var err error
	switch {
	case data.PoolSourceNeedsID(itemType, p.Source):
		p.UUID = ""
		if out.Label, err = r.repo.PoolEntityName(p.Source, p.ID); err != nil {
			return nil, apperrors.NewInternalError("failed to read the source of the items", err)
		}
		if out.Label == "" {
			return nil, apperrors.ErrPoolSourceNotFound
		}
	case p.Source == data.PoolPlaylist:
		err = r.playlist(viewer, itemType, p, &q, out)
	case p.Source == data.PoolSavedSearch:
		err = r.savedSearch(viewer, p, &q, out)
	case p.Source == data.PoolTierList:
		err = r.tierList(viewer, itemType, p, &q, out)
	default:
		p.ID, p.UUID = 0, ""
	}
	if err != nil {
		return nil, err
	}
	out.Label = firstRunes(out.Label, poolLabelMax)
	q.Pool, out.Pool = p, p
	if q.SceneIDs != nil {
		// The scenes of a search or smart playlist, in its order
		q.Pool.Source = data.PoolSavedSearch
	}
	if out.Items, out.Total, err = r.repo.PoolItems(q); err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	return out, nil
}

// firstRunes cuts s to most characters.
func firstRunes(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most])
}

func (r *RankedPools) playlist(viewer *UserAccess, itemType string, p data.ItemPool, q *data.PoolQuery, out *ResolvedPool) error {
	if _, err := uuid.Parse(p.UUID); err != nil {
		return apperrors.NewValidationErrorWithField("pool", "invalid playlist id")
	}
	playlist, scenes, err := r.playlists.PoolSource(viewer, p.UUID)
	if apperrors.IsNotFound(err) || apperrors.IsForbidden(err) {
		return apperrors.ErrPoolSourceNotFound
	}
	if err != nil {
		return err
	}
	kind := playlistKind(playlist)
	switch {
	case (itemType == data.RankedMarker) != (kind == data.PlaylistKindMarkers):
		return apperrors.NewValidationErrorWithField("pool", "this playlist holds another type of items")
	case kind == data.PlaylistKindSmart && itemType != data.RankedScene:
		return apperrors.NewValidationErrorWithField("pool", "a smart playlist only gives videos")
	case kind == data.PlaylistKindSmart:
		q.SceneIDs = append([]uint{}, scenes...)
	}
	q.RefID, out.Label = playlist.ID, playlist.Name
	return nil
}

// savedSearch runs one of the viewer's own saved searches with their own permissions.
func (r *RankedPools) savedSearch(viewer *UserAccess, p data.ItemPool, q *data.PoolQuery, out *ResolvedPool) error {
	if _, err := uuid.Parse(p.UUID); err != nil {
		return apperrors.NewValidationErrorWithField("pool", "invalid saved search id")
	}
	search, err := r.searches.GetByUUID(p.UUID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && search.UserID != viewer.UserID) {
		return apperrors.ErrPoolSourceNotFound
	}
	if err != nil {
		return apperrors.NewInternalError("failed to read the saved search", err)
	}
	out.Label, q.SceneIDs = search.Name, []uint{}
	if r.searcher == nil {
		return apperrors.NewValidationErrorWithField("pool", "the search is not available")
	}
	if SavedSearchUsesSize(search.Filters) && !viewer.Has(PermFilesViewSize) {
		return apperrors.NewForbiddenError("this saved search uses file sizes, which you are not allowed to see")
	}
	params, ok, err := sceneSearchParamsFromFilters(search.Filters, viewer.UserID, viewer, r.tags, 1, q.Limit)
	if err != nil {
		return apperrors.NewInternalError("failed to read the saved search", err)
	}
	if !ok {
		return nil
	}
	res, err := r.searcher.SearchIDs(params)
	if err != nil {
		return apperrors.NewInternalError("failed to run the saved search", err)
	}
	q.SceneIDs = append(q.SceneIDs, res.IDs[:min(len(res.IDs), q.Limit)]...)
	return nil
}

func (r *RankedPools) tierList(viewer *UserAccess, itemType string, p data.ItemPool, q *data.PoolQuery, out *ResolvedPool) error {
	list, err := visibleTierList(r.lists, viewer, p.UUID)
	if apperrors.IsNotFound(err) {
		return apperrors.ErrPoolSourceNotFound
	}
	if err != nil {
		return err
	}
	if list.ItemType != itemType {
		return apperrors.NewValidationErrorWithField("pool", "this tier list holds another type of items")
	}
	if p.Scope == data.PoolScopeTray && list.UserID != viewer.UserID {
		return apperrors.ErrPoolSourceNotFound
	}
	q.RefID, out.Label = list.ID, list.Name
	if p.Scope == data.PoolScopeTray {
		out.Label += " (not placed yet)"
	}
	return nil
}

// visibleTierList loads a list the viewer may see: their own, or one of an audience they are in
// with tier_lists:view. Anything else is not found.
func visibleTierList(lists data.TierListRepository, viewer *UserAccess, rawID string) (*data.TierListRow, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, apperrors.NewValidationErrorWithField("uuid", "invalid tier list id")
	}
	list, err := lists.Get(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrTierListNotFound
	}
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the tier list", err)
	}
	if list.UserID == viewer.UserID {
		return list, nil
	}
	if !viewer.Has(PermTierListsView) {
		return nil, apperrors.ErrTierListNotFound
	}
	visible, err := lists.VisibleTo(viewer.UserID, list.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to check who sees the tier list", err)
	}
	if !visible {
		return nil, apperrors.ErrTierListNotFound
	}
	return list, nil
}
