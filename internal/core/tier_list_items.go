package core

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// The items of the tier lists (docs/TIER_LISTS.md): adding, moving, removing, the refresh from
// the ranking, the comparison of two lists and the playlist made from tiers.

// TierPlacements is where the items of a list are after a change, without their cards.
type TierPlacements struct {
	List  data.TierList
	Items []data.TierListItem
	// Added and Skipped count the items of an addition (skipped: already in the list)
	Added   int
	Skipped int
}

func nowPtr() *time.Time {
	now := time.Now()
	return &now
}

// label names a pool without reading its items ("" when it cannot be read anymore).
func (r *RankedPools) label(viewer *UserAccess, itemType string, p data.ItemPool) string {
	resolved, err := r.Resolve(viewer, itemType, data.ItemPool{Source: p.Source, ID: p.ID, UUID: p.UUID, Scope: p.Scope, Limit: 1}, 1)
	if err != nil {
		return ""
	}
	return resolved.Label
}

// AddItems puts items in the tray: the given ones, or those of a pool. Items already in the
// list are skipped. Refused when they do not all fit, except for a pool (its first ones come).
func (s *TierListService) AddItems(viewer *UserAccess, rawID string, ids []uint, pool *data.ItemPool) (*TierPlacements, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	row, err := s.own(viewer, rawID)
	if err != nil {
		return nil, err
	}
	if pool != nil {
		resolved, err := s.pools.Resolve(viewer, row.ItemType, *pool, settings.MaxItemsPerList)
		if err != nil {
			return nil, err
		}
		ids = resolved.Items
	} else if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("item_ids", "give at least one item")
	}
	adding, err := s.trayItems(viewer, row.ItemType, ids)
	if err != nil {
		return nil, err
	}
	out := &TierPlacements{}
	l, items, err := s.mutate(viewer, rawID, "items", func(l *data.TierList, items []data.TierListItem) ([]data.TierListItem, error) {
		have := make(map[uint]bool, len(items))
		for _, it := range items {
			have[it.ItemID] = true
		}
		out.Added, out.Skipped = 0, 0
		for _, it := range adding {
			if have[it.ItemID] {
				out.Skipped++
				continue
			}
			if len(items) >= settings.MaxItemsPerList {
				if pool == nil {
					return nil, apperrors.ErrTierListFull(settings.MaxItemsPerList)
				}
				break
			}
			it.Position = math.MaxInt32
			items = append(items, it)
			out.Added++
		}
		return orderTierItems(l.Tiers, items), nil
	})
	if err != nil {
		return nil, err
	}
	out.List, out.Items = *l, items
	return out, nil
}

// own loads a list of the viewer.
func (s *TierListService) own(viewer *UserAccess, rawID string) (*data.TierListRow, error) {
	row, err := visibleTierList(s.repo, viewer, rawID)
	if err != nil {
		return nil, err
	}
	if row.UserID != viewer.UserID {
		return nil, apperrors.ErrTierListNotFound
	}
	return row, nil
}

// changeItems changes the items of a list of the viewer, whatever its version.
func (s *TierListService) changeItems(viewer *UserAccess, rawID string, fn func(l *data.TierList, items []data.TierListItem) ([]data.TierListItem, error)) (*TierPlacements, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	l, items, err := s.mutate(viewer, rawID, "items", fn)
	if err != nil {
		return nil, err
	}
	return &TierPlacements{List: *l, Items: items}, nil
}

// RemoveItems takes items out of a list.
func (s *TierListService) RemoveItems(viewer *UserAccess, rawID string, ids []uint) (*TierPlacements, error) {
	if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("item_ids", "give at least one item")
	}
	gone := make(map[uint]bool, len(ids))
	for _, id := range ids {
		gone[id] = true
	}
	return s.changeItems(viewer, rawID, func(l *data.TierList, items []data.TierListItem) ([]data.TierListItem, error) {
		kept := make([]data.TierListItem, 0, len(items))
		for _, it := range items {
			if !gone[it.ItemID] {
				kept = append(kept, it)
			}
		}
		return orderTierItems(l.Tiers, kept), nil
	})
}

// MoveItems puts items in a tier ("" = tray), before another item of it (0 = at the end). They
// count as placed by hand: a refresh leaves them there.
func (s *TierListService) MoveItems(viewer *UserAccess, rawID string, ids []uint, tier string, before uint) (*TierPlacements, error) {
	if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("item_ids", "give at least one item")
	}
	return s.changeItems(viewer, rawID, func(l *data.TierList, items []data.TierListItem) ([]data.TierListItem, error) {
		if tier != "" && l.Tiers.Index(tier) < 0 {
			return nil, apperrors.NewValidationErrorWithField("tier", "this tier does not exist anymore")
		}
		return moveTierItems(l.Tiers, items, ids, tier, before), nil
	})
}

// UnpinItems lets the refresh place items again (none given: all of them). They stay where they
// are until then.
func (s *TierListService) UnpinItems(viewer *UserAccess, rawID string, ids []uint) (*TierPlacements, error) {
	only := make(map[uint]bool, len(ids))
	for _, id := range ids {
		only[id] = true
	}
	return s.changeItems(viewer, rawID, func(_ *data.TierList, items []data.TierListItem) ([]data.TierListItem, error) {
		for i := range items {
			if len(only) == 0 || only[items[i].ItemID] {
				items[i].Manual = false
			}
		}
		return items, nil
	})
}

// TierRefresh is what a refresh does, or did.
type TierRefresh struct {
	ItemType string
	Moves    []TierMove
	// Cards of the moved items
	Cards map[uint]data.ItemCard
	// Hash names the result: applying needs it, and is refused when it would be another one
	Hash string
	// Skipped counts the items of the pool that do not fit in the list
	Skipped int
	// Unranked counts the items waiting for enough duels
	Unranked int
	Applied  bool
}

// plan computes the refresh of a list of the viewer from its current items.
func (s *TierListService) plan(viewer *UserAccess, l *data.TierList, items []data.TierListItem, settings *data.DuelSettingsRecord) (*tierPlan, error) {
	in := tierPlanInput{list: *l, items: items, maxItems: settings.MaxItemsPerList, hasPool: l.Pool != nil}
	ids := make([]uint, len(items))
	for i, it := range items {
		ids[i] = it.ItemID
	}
	var err error
	if in.live, err = s.duels.LiveItems(viewer.UserID, l.ItemType, ids); err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	if in.hasPool {
		pool, err := s.pools.Resolve(viewer, l.ItemType, *l.Pool, settings.MaxItemsPerList)
		if err != nil {
			return nil, err
		}
		hidden, err := s.duels.Hidden(viewer.UserID, l.ItemType, pool.Items)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read the hidden items", err)
		}
		for _, id := range pool.Items {
			if !hidden[id] {
				in.pool = append(in.pool, id)
			}
		}
		ids = append(ids, in.pool...)
	}
	ratings, err := s.duels.Ratings(viewer.UserID, l.ItemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the ratings of the duels", err)
	}
	rel := settings.Reliability()
	in.ratings = make(map[uint]tierRating, len(ratings))
	for id, r := range ratings {
		in.ratings[id] = tierRating{value: r.Rating, reliable: rel.Reached(r.Duels, r.Deviation)}
	}
	plan := planTierRefresh(in)
	return &plan, nil
}

// Refresh places the items of a list from the ranking. Without a hash it only tells what would
// change; with the hash of that preview it does it, or answers ErrTierListPlanChanged when the
// result would be another one by now.
func (s *TierListService) Refresh(viewer *UserAccess, rawID, hash string) (*TierRefresh, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	row, err := s.own(viewer, rawID)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.Items(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items of the tier list", err)
	}
	plan, err := s.plan(viewer, &row.TierList, items, settings)
	if err != nil {
		return nil, err
	}
	out := &TierRefresh{ItemType: row.ItemType, Moves: plan.moves, Hash: plan.hash, Skipped: plan.skipped}
	for _, it := range plan.items {
		if it.TierKey == nil && !it.Manual {
			out.Unranked++
		}
	}
	if hash == "" {
		ids := make([]uint, len(plan.moves))
		for i, m := range plan.moves {
			ids[i] = m.ItemID
		}
		if out.Cards, err = s.duels.ItemCards(viewer.UserID, row.ItemType, ids, false); err != nil {
			return nil, apperrors.NewInternalError("failed to read the items", err)
		}
		return out, nil
	}
	if hash != plan.hash {
		return nil, apperrors.ErrTierListPlanChanged
	}
	if _, _, err = s.mutate(viewer, rawID, "refreshed", func(l *data.TierList, _ []data.TierListItem) ([]data.TierListItem, error) {
		if l.Version != row.Version {
			return nil, apperrors.ErrTierListPlanChanged
		}
		l.RefreshedAt = nowPtr()
		return plan.items, nil
	}); err != nil {
		return nil, err
	}
	out.Applied = true
	return out, nil
}

// TierDifference is an item placed in both lists.
type TierDifference struct {
	Card data.ItemCard
	// Tier and OtherTier are its tiers in both lists
	Tier      data.Tier
	OtherTier data.Tier
	// Difference is how much higher the other list puts it, from -1 (their last tier, your
	// first) to 1
	Difference float64
}

// TierComparison compares two lists of the same type.
type TierComparison struct {
	List  data.TierListRow
	Other data.TierListRow
	// Items placed in both, the biggest disagreements first
	Items []TierDifference
	// Agreement is 100 when every common item is at the same height, 0 at the opposite
	Agreement int
	// OnlyMine and OnlyOther count the items placed in one of the two only
	OnlyMine  int
	OnlyOther int
}

// Compare compares two lists the viewer sees, on the items they see. The heights are compared,
// not the names of the tiers: the lists may have different numbers of tiers.
func (s *TierListService) Compare(viewer *UserAccess, rawID, otherID string) (*TierComparison, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if !viewer.Has(PermTierListsView) {
		return nil, apperrors.NewForbiddenError("you are not allowed to see the tier lists of others")
	}
	var views [2]*TierListView
	for i, id := range []string{rawID, otherID} {
		row, err := visibleTierList(s.repo, viewer, id)
		if err != nil {
			return nil, err
		}
		if views[i], err = s.view(viewer, row, settings); err != nil {
			return nil, err
		}
	}
	a, b := views[0], views[1]
	if a.ItemType != b.ItemType {
		return nil, apperrors.NewValidationErrorWithField("other", "the two lists hold different types of items")
	}
	if a.UUID == b.UUID {
		return nil, apperrors.NewValidationErrorWithField("other", "pick another list to compare with")
	}
	out := &TierComparison{List: a.TierListRow, Other: b.TierListRow, Items: []TierDifference{}}
	others := make(map[uint]string, len(b.Items))
	for _, it := range b.Items {
		if it.TierKey != nil {
			others[it.ItemID] = *it.TierKey
		}
	}
	// Height of a tier: 1 for the first, 0 for the last
	height := func(tiers data.Tiers, i int) float64 {
		if len(tiers) < 2 {
			return 1
		}
		return 1 - float64(i)/float64(len(tiers)-1)
	}
	sum := 0.0
	for _, it := range a.Items {
		if it.TierKey == nil {
			continue
		}
		key, ok := others[it.ItemID]
		if !ok {
			out.OnlyMine++
			continue
		}
		delete(others, it.ItemID)
		i, j := a.Tiers.Index(*it.TierKey), b.Tiers.Index(key)
		if i < 0 || j < 0 {
			continue
		}
		d := height(b.Tiers, j) - height(a.Tiers, i)
		sum += math.Abs(d)
		out.Items = append(out.Items, TierDifference{Card: it.Card, Tier: a.Tiers[i], OtherTier: b.Tiers[j], Difference: d})
	}
	out.OnlyOther = len(others)
	sort.SliceStable(out.Items, func(i, j int) bool {
		return math.Abs(out.Items[i].Difference) > math.Abs(out.Items[j].Difference)
	})
	if n := len(out.Items); n > 0 {
		out.Agreement = int(math.Round(100 * (1 - sum/float64(n))))
	}
	return out, nil
}

// MakePlaylist creates a playlist of the viewer from the items of some tiers of a list they
// see, best tier first (videos or markers only).
func (s *TierListService) MakePlaylist(viewer *UserAccess, rawID string, tiers []string, name string) (*data.Playlist, error) {
	view, err := s.Get(viewer, rawID)
	if err != nil {
		return nil, err
	}
	in := CreatePlaylistInput{Name: strings.TrimSpace(name), Kind: data.PlaylistKindScenes}
	switch view.ItemType {
	case data.RankedScene:
	case data.RankedMarker:
		in.Kind = data.PlaylistKindMarkers
	default:
		return nil, apperrors.NewValidationErrorWithField("uuid", "a playlist is made of videos or markers")
	}
	wanted := make(map[string]bool, len(tiers))
	var names []string
	for _, t := range view.Tiers {
		for _, key := range tiers {
			if key == t.Key && !wanted[key] {
				wanted[key] = true
				names = append(names, t.Name)
			}
		}
	}
	var ids []uint
	for _, it := range view.Items {
		if wanted[it.Tier()] {
			ids = append(ids, it.ItemID)
		}
	}
	if len(ids) == 0 {
		return nil, apperrors.ErrTierListNothingPlaced
	}
	if in.Name == "" {
		in.Name = firstRunes(view.Name+" ("+strings.Join(names, ", ")+")", 200)
	}
	if in.Kind == data.PlaylistKindMarkers {
		in.MarkerIDs = ids
	} else {
		in.SceneIDs = ids
	}
	playlist, err := s.playlists.Create(viewer, in)
	if err != nil {
		return nil, err
	}
	s.logger.Info("Playlist made from a tier list", zap.Uint("user_id", viewer.UserID), zap.String("tier_list", rawID), zap.Int("items", len(ids)))
	return playlist, nil
}

// ShareableID returns the id of a list the sender sees (TierListShares, docs/MESSAGES.md).
func (s *TierListService) ShareableID(viewer *UserAccess, id uuid.UUID) (uint, error) {
	if _, err := s.enabled(); err != nil {
		return 0, err
	}
	row, err := visibleTierList(s.repo, viewer, id.String())
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

// ShareCards describes shared lists to a viewer (TierListShares).
func (s *TierListService) ShareCards(viewer *UserAccess, ids []uint) (map[uint]*ShareTierListCard, error) {
	out := make(map[uint]*ShareTierListCard, len(ids))
	settings, err := s.duels.Settings()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the tier list settings", err)
	}
	if !settings.TierListsEnabled {
		return out, nil
	}
	rows, err := s.repo.Cards(viewer.UserID, dedupeIDs(ids))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the shared tier lists", err)
	}
	seen := make([]data.TierListRow, 0, len(rows))
	for _, row := range rows {
		out[row.ID] = nil
		if row.UserID == viewer.UserID || (row.VisibleToViewer && viewer.Has(PermTierListsView)) {
			seen = append(seen, row)
		}
	}
	cards, err := s.cards(viewer.UserID, seen)
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		card := &ShareTierListCard{UUID: c.UUID.String(), Name: c.Name, ItemType: c.ItemType, Visibility: c.Visibility,
			OwnerUsername: c.OwnerUsername, ItemCount: c.Count}
		for _, it := range c.Items {
			if card.ThumbnailURL = itemImageURL(c.ItemType, it); card.ThumbnailURL != "" {
				break
			}
		}
		out[c.ID] = card
	}
	return out, nil
}

// itemImageURL is the picture of an item ("" when it has none).
func itemImageURL(itemType string, c data.ItemCard) string {
	switch {
	case !c.HasThumbnail:
		return ""
	case itemType == data.RankedScene:
		return sceneThumbnailURL(c.ID, "set", c.UpdatedAt.UnixMilli())
	case itemType == data.RankedMarker:
		return markerThumbnailURL(c.ID, "set", data.MarkerThumbnailVersion(c.UpdatedAt))
	}
	return c.ImageURL
}

// ProfileLists returns the last changed lists of a user that a viewer may see, for the profile
// block (the block checked the privacy item and the permission of the viewer).
func (s *TierListService) ProfileLists(ownerID, viewerID uint, limit int) ([]TierListCard, int64, error) {
	settings, err := s.duels.Settings()
	if err != nil || !settings.TierListsEnabled {
		return nil, 0, err
	}
	q := data.TierListQuery{ViewerID: viewerID, Limit: limit}
	if q.Mine = ownerID == viewerID; !q.Mine {
		q.OwnerID = ownerID
	}
	rows, total, err := s.repo.List(q)
	if err != nil {
		return nil, 0, err
	}
	cards, err := s.cards(viewerID, rows)
	return cards, total, err
}
