package core

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// TierListService manages the tier lists (docs/TIER_LISTS.md): items of one type placed in
// ordered tiers, by hand or from the duel ranking.
//   - Only the owner changes a list. Others see it when they are in its audience and have
//     tier_lists:view, without what is about the owner's work: the pool, what was placed by
//     hand, the ratings, the items not placed yet.
//   - A viewer never sees an item they may not access: every item is read with their own rights.
//   - Trashed scenes disappear from the lists and come back when they are restored.
//   - Changing the name, the tiers or the audience is refused (409) when the list changed since
//     expected_version; moves, additions and removals apply to the current list.
//   - Every change is published to the owner's tabs (TierListChangedEvent).
type TierListService struct {
	repo      data.TierListRepository
	duels     data.DuelRepository
	pools     *RankedPools
	playlists TierListPlaylists
	eventBus  *EventBus
	logger    *zap.Logger
}

// TierListPlaylists creates playlists from tiers (PlaylistService).
type TierListPlaylists interface {
	Create(viewer *UserAccess, input CreatePlaylistInput) (*data.Playlist, error)
}

// TierListChangedEvent tells the tabs of the owner that a list was created, changed or deleted
// (personal, PublishToUser; data: uuid, version, what).
const TierListChangedEvent = "tier_list:changed"

const (
	tierListNameMax        = 120
	tierListDescriptionMax = 2000
	tierNameMax            = 40
	// TierListMaxTiers is the most tiers of a list
	TierListMaxTiers = 20
	// tierListPreviewItems is how many items a card shows
	tierListPreviewItems = 8
	tierListPageMax      = 60
)

func floatPtr(v float64) *float64 { return &v }

// DefaultTiers are the tiers of a new list. The colors are data of the list (each can be
// changed), not colors of the interface.
func DefaultTiers() data.Tiers {
	return data.Tiers{
		{Key: "s", Name: "S", Color: "#ff7f7f", Share: 10, MinRating: floatPtr(1800)},
		{Key: "a", Name: "A", Color: "#ffbf7f", Share: 20, MinRating: floatPtr(1650)},
		{Key: "b", Name: "B", Color: "#ffdf7f", Share: 40, MinRating: floatPtr(1500)},
		{Key: "c", Name: "C", Color: "#bfe07f", Share: 20, MinRating: floatPtr(1350)},
		{Key: "d", Name: "D", Color: "#7fbfff", Share: 10},
	}
}

// NewTierListService creates the service.
func NewTierListService(repo data.TierListRepository, duels data.DuelRepository, pools *RankedPools, playlists TierListPlaylists, eventBus *EventBus, logger *zap.Logger) *TierListService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TierListService{repo: repo, duels: duels, pools: pools, playlists: playlists, eventBus: eventBus, logger: logger}
}

// TierListEntry is an item of a list as a viewer sees it.
type TierListEntry struct {
	data.TierListItem
	Card data.ItemCard
	// Rating is the owner's duel rating (only for them), nil when never compared
	Rating *data.DuelRating
	// Reliable: the rating has enough duels behind it
	Reliable bool
	// Details: the viewer's stars and like, the actors, the views...
	Details data.TierItemDetails
}

// TierListView is a list with its items.
type TierListView struct {
	data.TierListRow
	Mine  bool
	Items []TierListEntry
	// Unavailable counts, for the owner, the items not shown at the moment (trashed scenes,
	// markers not shared anymore)
	Unavailable int
	MaxItems    int
	// PoolLabel names the pool, for the owner
	PoolLabel string
}

// TierListCard is a list in a listing: the number of items the viewer sees and the first ones.
type TierListCard struct {
	data.TierListRow
	Mine  bool
	Count int64
	// TierCounts are the items the viewer sees by tier ("" = tray)
	TierCounts map[string]int64
	Items      []data.ItemCard
	// ItemTiers are the tiers of Items
	ItemTiers []string
}

// TierListInput creates a list.
type TierListInput struct {
	ItemType    string
	Name        string
	Description string
	Visibility  string
	Tiers       data.Tiers
	AutoBy      string
	Pool        *data.ItemPool
	// ItemIDs are put in the tray
	ItemIDs []uint
	// Fill places the items of the pool from the ranking at once
	Fill bool
}

// TierListUpdate changes a list: the fields given replace the stored ones.
type TierListUpdate struct {
	ExpectedVersion int64
	Name            *string
	Description     *string
	Visibility      *string
	Tiers           *data.Tiers
	AutoBy          *string
	Pool            *data.ItemPool
	// ClearPool: refreshes only place the items already there
	ClearPool bool
}

func (s *TierListService) enabled() (*data.DuelSettingsRecord, error) {
	settings, err := s.duels.Settings()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the tier list settings", err)
	}
	if !settings.TierListsEnabled {
		return nil, apperrors.ErrTierListsDisabled
	}
	return settings, nil
}

// MaxPerUser is the most lists of an account (0 = no limit), for the listings.
func (s *TierListService) MaxPerUser() int {
	settings, err := s.duels.Settings()
	if err != nil {
		return data.DefaultDuelSettings().MaxListsPerUser
	}
	return settings.MaxListsPerUser
}

func (s *TierListService) publish(userID uint, id uuid.UUID, version int64, what string) {
	if s.eventBus != nil {
		s.eventBus.PublishToUser(userID, SceneEvent{Type: TierListChangedEvent, Data: map[string]any{"uuid": id.String(), "version": version, "what": what}})
	}
}

// checkTierVisibility: public needs tier_lists:publish, the other audiences tier_lists:share;
// keeping the current one or going private is always allowed.
func checkTierVisibility(viewer *UserAccess, current, next string) error {
	switch Audience(next) {
	case AudiencePrivate:
		return nil
	case AudiencePublic:
		if next != current && !viewer.Has(PermTierListsPublish) {
			return apperrors.ErrTierListPublishForbidden
		}
	case AudienceFriends, AudienceMutuals, AudienceFollowers:
		if next != current && !viewer.Has(PermTierListsShare) {
			return apperrors.ErrTierListShareForbidden
		}
	default:
		return apperrors.NewValidationErrorWithField("visibility", "the visibility is private, friends, mutuals, followers or public")
	}
	return nil
}

var tierColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func newTierKey() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// normalizeTiers checks the tiers sent by a client; a tier without a key is a new one.
func normalizeTiers(in data.Tiers, autoBy string) (data.Tiers, error) {
	invalid := func(message string) (data.Tiers, error) {
		return nil, apperrors.NewValidationErrorWithField("tiers", message)
	}
	if len(in) == 0 || len(in) > TierListMaxTiers {
		return invalid(fmt.Sprintf("a list has 1 to %d tiers", TierListMaxTiers))
	}
	out := make(data.Tiers, len(in))
	seen := map[string]bool{}
	total, last := 0.0, math.Inf(1)
	for i, t := range in {
		t.Name, t.Key, t.Color = strings.TrimSpace(t.Name), strings.TrimSpace(t.Key), strings.ToLower(t.Color)
		if t.Name == "" || utf8.RuneCountInString(t.Name) > tierNameMax {
			return invalid(fmt.Sprintf("a tier name has 1 to %d characters", tierNameMax))
		}
		if !tierColorRe.MatchString(t.Color) {
			return invalid("a tier color looks like #ff7f7f")
		}
		if t.Key == "" {
			t.Key = newTierKey()
		}
		if len(t.Key) > 16 || seen[t.Key] {
			return invalid("each tier needs its own key")
		}
		seen[t.Key] = true
		if math.IsNaN(t.Share) || t.Share < 0 || t.Share > 100 {
			return invalid("a share is between 0 and 100")
		}
		total += t.Share
		if t.MinRating != nil && (math.IsNaN(*t.MinRating) || *t.MinRating < 0 || *t.MinRating > 5000) {
			return invalid("a lowest rating is between 0 and 5000")
		}
		if autoBy == data.TierAutoByRating {
			floor := math.Inf(-1)
			if t.MinRating != nil {
				floor = *t.MinRating
			}
			if floor >= last {
				return invalid("the lowest ratings go down from the first tier to the last")
			}
			last = floor
		}
		out[i] = t
	}
	if autoBy == data.TierAutoByShare && total <= 0 {
		return invalid("give a share to at least one tier")
	}
	return out, nil
}

func normalizeAutoBy(v string) (string, error) {
	switch v {
	case "", data.TierAutoByShare:
		return data.TierAutoByShare, nil
	case data.TierAutoByRating:
		return v, nil
	}
	return "", apperrors.NewValidationErrorWithField("auto_by", "the tiers are cut by share or by rating")
}

func normalizeTierListName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > tierListNameMax {
		return "", apperrors.NewValidationErrorWithField("name", fmt.Sprintf("the name has 1 to %d characters", tierListNameMax))
	}
	return name, nil
}

func normalizeTierListDescription(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > tierListDescriptionMax {
		return "", apperrors.NewValidationErrorWithField("description", fmt.Sprintf("the description has at most %d characters", tierListDescriptionMax))
	}
	return text, nil
}

// List returns a page of the viewer's own lists, or of those of others they may see.
func (s *TierListService) List(viewer *UserAccess, q data.TierListQuery, page int) ([]TierListCard, int64, error) {
	if _, err := s.enabled(); err != nil {
		return nil, 0, err
	}
	if q.ItemType != "" {
		if err := checkRankedType(q.ItemType); err != nil {
			return nil, 0, err
		}
	}
	if !q.Mine && !viewer.Has(PermTierListsView) {
		return []TierListCard{}, 0, nil
	}
	q.ViewerID = viewer.UserID
	q.Limit = max(1, min(q.Limit, tierListPageMax))
	q.Offset = (max(1, page) - 1) * q.Limit
	rows, total, err := s.repo.List(q)
	if err != nil {
		return nil, 0, apperrors.NewInternalError("failed to list the tier lists", err)
	}
	cards, err := s.cards(viewer.UserID, rows)
	return cards, total, err
}

// cards adds the first items of the lists: one query for the previews and one of cards per type.
func (s *TierListService) cards(viewerID uint, rows []data.TierListRow) ([]TierListCard, error) {
	lists := make([]data.TierList, len(rows))
	for i, row := range rows {
		lists[i] = row.TierList
	}
	previews, err := s.repo.Previews(viewerID, lists, tierListPreviewItems)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the tier lists", err)
	}
	byType := map[string][]uint{}
	for _, l := range lists {
		for _, it := range previews[l.ID].Items {
			byType[l.ItemType] = append(byType[l.ItemType], it.ItemID)
		}
	}
	items := make(map[string]map[uint]data.ItemCard, len(byType))
	for itemType, ids := range byType {
		if items[itemType], err = s.duels.ItemCards(viewerID, itemType, ids, false); err != nil {
			return nil, apperrors.NewInternalError("failed to read the items", err)
		}
	}
	out := make([]TierListCard, len(rows))
	for i, row := range rows {
		p := previews[row.ID]
		card := TierListCard{TierListRow: row, Mine: row.UserID == viewerID, Count: p.Count, TierCounts: p.TierCounts, Items: []data.ItemCard{}, ItemTiers: []string{}}
		for _, it := range p.Items {
			if c, ok := items[row.ItemType][it.ItemID]; ok {
				card.Items, card.ItemTiers = append(card.Items, c), append(card.ItemTiers, it.Tier())
			}
		}
		if card.TierCounts == nil {
			card.TierCounts = map[string]int64{}
		}
		if !card.Mine {
			card.Pool = nil
		}
		out[i] = card
	}
	return out, nil
}

// Get returns a list the viewer may see.
func (s *TierListService) Get(viewer *UserAccess, rawID string) (*TierListView, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	row, err := visibleTierList(s.repo, viewer, rawID)
	if err != nil {
		return nil, err
	}
	return s.view(viewer, row, settings)
}

func (s *TierListService) view(viewer *UserAccess, row *data.TierListRow, settings *data.DuelSettingsRecord) (*TierListView, error) {
	items, err := s.repo.Items(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items of the tier list", err)
	}
	ids := make([]uint, len(items))
	for i, it := range items {
		ids[i] = it.ItemID
	}
	cards, err := s.duels.ItemCards(viewer.UserID, row.ItemType, ids, false)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	seen := make([]uint, 0, len(cards))
	for id := range cards {
		seen = append(seen, id)
	}
	details, err := s.repo.ItemDetails(viewer.UserID, row.ItemType, seen)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	v := &TierListView{TierListRow: *row, Mine: row.UserID == viewer.UserID, Items: make([]TierListEntry, 0, len(items)), MaxItems: settings.MaxItemsPerList}
	if !v.Mine {
		v.Pool = nil
		v.RefreshedAt = nil
		for _, it := range items {
			if card, ok := cards[it.ItemID]; ok && it.TierKey != nil {
				v.Items = append(v.Items, TierListEntry{TierListItem: data.TierListItem{ItemID: it.ItemID, TierKey: it.TierKey, Position: it.Position}, Card: card, Details: details[it.ItemID]})
			}
		}
		return v, nil
	}
	ratings, err := s.duels.Ratings(viewer.UserID, row.ItemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the ratings of the duels", err)
	}
	rel := settings.Reliability()
	for _, it := range items {
		card, ok := cards[it.ItemID]
		if !ok {
			v.Unavailable++
			continue
		}
		entry := TierListEntry{TierListItem: it, Card: card, Details: details[it.ItemID]}
		if r, ok := ratings[it.ItemID]; ok {
			entry.Rating, entry.Reliable = &r, rel.Reached(r.Duels, r.Deviation)
		}
		v.Items = append(v.Items, entry)
	}
	if v.Pool != nil {
		v.PoolLabel = s.pools.label(viewer, v.ItemType, *v.Pool)
	}
	return v, nil
}

// Create makes a list.
func (s *TierListService) Create(viewer *UserAccess, in TierListInput) (*TierListView, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if err := checkRankedType(in.ItemType); err != nil {
		return nil, err
	}
	l := &data.TierList{UserID: viewer.UserID, ItemType: in.ItemType, Visibility: in.Visibility, Tiers: in.Tiers, Pool: in.Pool}
	if l.Name, err = normalizeTierListName(in.Name); err != nil {
		return nil, err
	}
	if l.Description, err = normalizeTierListDescription(in.Description); err != nil {
		return nil, err
	}
	if l.Visibility == "" {
		l.Visibility = string(AudiencePrivate)
	}
	if err := checkTierVisibility(viewer, "", l.Visibility); err != nil {
		return nil, err
	}
	if l.AutoBy, err = normalizeAutoBy(in.AutoBy); err != nil {
		return nil, err
	}
	if len(l.Tiers) == 0 {
		l.Tiers = DefaultTiers()
	}
	if l.Tiers, err = normalizeTiers(l.Tiers, l.AutoBy); err != nil {
		return nil, err
	}
	if l.Pool != nil {
		if err := checkPool(l.ItemType, *l.Pool); err != nil {
			return nil, err
		}
	}
	items, err := s.trayItems(viewer, l.ItemType, in.ItemIDs)
	if err != nil {
		return nil, err
	}
	if len(items) > settings.MaxItemsPerList {
		return nil, apperrors.ErrTierListFull(settings.MaxItemsPerList)
	}
	if in.Fill {
		plan, err := s.plan(viewer, l, items, settings)
		if err != nil {
			return nil, err
		}
		items = plan.items
		l.RefreshedAt = nowPtr()
	}
	if err := s.repo.Create(l, items, settings.MaxListsPerUser); err != nil {
		if errors.Is(err, data.ErrTierListLimit) {
			return nil, apperrors.ErrTierListsLimit
		}
		return nil, apperrors.NewInternalError("failed to create the tier list", err)
	}
	s.logger.Info("Tier list created", zap.Uint("user_id", viewer.UserID), zap.String("uuid", l.UUID.String()),
		zap.String("type", l.ItemType), zap.Int("items", len(items)))
	s.publish(viewer.UserID, l.UUID, l.Version, "created")
	return s.Get(viewer, l.UUID.String())
}

// trayItems makes unplaced items of the ids the viewer sees, in order; unknown ones are refused.
func (s *TierListService) trayItems(viewer *UserAccess, itemType string, ids []uint) ([]data.TierListItem, error) {
	live, err := s.duels.LiveItems(viewer.UserID, itemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	seen := make(map[uint]bool, len(ids))
	out := make([]data.TierListItem, 0, len(ids))
	for _, id := range ids {
		if !live[id] {
			return nil, apperrors.ErrRankedItemNotFound
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, data.TierListItem{ItemID: id, Position: len(out)})
		}
	}
	return out, nil
}

// mutate changes a list of the viewer and tells their tabs.
func (s *TierListService) mutate(viewer *UserAccess, rawID, what string, fn data.TierListMutation) (*data.TierList, []data.TierListItem, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, nil, apperrors.NewValidationErrorWithField("uuid", "invalid tier list id")
	}
	l, items, err := s.repo.Mutate(viewer.UserID, id, fn)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil, apperrors.ErrTierListNotFound
	case errors.Is(err, data.ErrTierListVersion):
		return nil, nil, apperrors.ErrTierListConflict
	case apperrors.IsValidation(err), apperrors.IsConflict(err), apperrors.IsForbidden(err):
		return nil, nil, err
	case err != nil:
		return nil, nil, apperrors.NewInternalError("failed to change the tier list", err)
	}
	s.publish(viewer.UserID, l.UUID, l.Version, what)
	return l, items, nil
}

// Update changes the name, description, audience, tiers or pool of a list. The items of a
// removed tier go to the tray.
func (s *TierListService) Update(viewer *UserAccess, rawID string, in TierListUpdate) (*TierListView, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	if in.ExpectedVersion <= 0 {
		return nil, apperrors.NewValidationErrorWithField("expected_version", "expected_version is required")
	}
	_, _, err := s.mutate(viewer, rawID, "updated", func(l *data.TierList, items []data.TierListItem) ([]data.TierListItem, error) {
		if l.Version != in.ExpectedVersion {
			return nil, data.ErrTierListVersion
		}
		return items, applyTierListUpdate(viewer, l, &items, in)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(viewer, rawID)
}

func applyTierListUpdate(viewer *UserAccess, l *data.TierList, items *[]data.TierListItem, in TierListUpdate) (err error) {
	if in.Name != nil {
		if l.Name, err = normalizeTierListName(*in.Name); err != nil {
			return err
		}
	}
	if in.Description != nil {
		if l.Description, err = normalizeTierListDescription(*in.Description); err != nil {
			return err
		}
	}
	if in.Visibility != nil {
		if err := checkTierVisibility(viewer, l.Visibility, *in.Visibility); err != nil {
			return err
		}
		l.Visibility = *in.Visibility
	}
	if in.AutoBy != nil {
		if l.AutoBy, err = normalizeAutoBy(*in.AutoBy); err != nil {
			return err
		}
	}
	if in.Tiers != nil || in.AutoBy != nil {
		tiers := l.Tiers
		if in.Tiers != nil {
			tiers = *in.Tiers
		}
		if l.Tiers, err = normalizeTiers(tiers, l.AutoBy); err != nil {
			return err
		}
		*items = orderTierItems(l.Tiers, *items)
	}
	switch {
	case in.ClearPool:
		l.Pool = nil
	case in.Pool != nil:
		if err := checkPool(l.ItemType, *in.Pool); err != nil {
			return err
		}
		pool := *in.Pool
		l.Pool = &pool
	}
	return nil
}

// Delete removes a list of the viewer.
func (s *TierListService) Delete(viewer *UserAccess, rawID string) error {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return apperrors.NewValidationErrorWithField("uuid", "invalid tier list id")
	}
	if err := s.repo.Delete(viewer.UserID, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrTierListNotFound
		}
		return apperrors.NewInternalError("failed to delete the tier list", err)
	}
	s.publish(viewer.UserID, id, 0, "deleted")
	return nil
}

// Unpublish makes a public list private, whoever owns it (moderation).
func (s *TierListService) Unpublish(viewer *UserAccess, rawID string) error {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return apperrors.NewValidationErrorWithField("uuid", "invalid tier list id")
	}
	row, err := s.repo.Get(id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && row.Visibility != string(AudiencePublic)) {
		// A list that is not public is none of the moderator's business
		return apperrors.ErrTierListNotFound
	}
	if err != nil {
		return apperrors.NewInternalError("failed to read the tier list", err)
	}
	changed, err := s.repo.Unpublish(id)
	if err != nil {
		return apperrors.NewInternalError("failed to unpublish the tier list", err)
	}
	if changed {
		s.logger.Info("Tier list unpublished", zap.Uint("moderator_id", viewer.UserID), zap.Uint("owner_id", row.UserID), zap.String("uuid", rawID))
		s.publish(row.UserID, id, row.Version+1, "updated")
	}
	return nil
}

// Duplicate copies a list the viewer sees into a private one of theirs, with the items they see
// at the same places. In the copy of somebody else's list the placed items count as placed by
// hand: the ranking of the new owner does not move them until they allow it.
func (s *TierListService) Duplicate(viewer *UserAccess, rawID, name string) (*TierListView, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	source, err := s.Get(viewer, rawID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = firstRunes(source.Name, tierListNameMax-len(duplicateNameSuffix)) + duplicateNameSuffix
	}
	if name, err = normalizeTierListName(name); err != nil {
		return nil, err
	}
	l := &data.TierList{UserID: viewer.UserID, ItemType: source.ItemType, Name: name, Description: source.Description,
		Visibility: string(AudiencePrivate), Tiers: source.Tiers, AutoBy: source.AutoBy, Pool: source.Pool, RefreshedAt: source.RefreshedAt}
	items := make([]data.TierListItem, len(source.Items))
	for i, entry := range source.Items {
		it := entry.TierListItem
		items[i] = data.TierListItem{ItemID: it.ItemID, TierKey: it.TierKey, Position: it.Position, Manual: it.Manual || !source.Mine, FromPool: it.FromPool}
	}
	if err := s.repo.Create(l, orderTierItems(l.Tiers, items), settings.MaxListsPerUser); err != nil {
		if errors.Is(err, data.ErrTierListLimit) {
			return nil, apperrors.ErrTierListsLimit
		}
		return nil, apperrors.NewInternalError("failed to duplicate the tier list", err)
	}
	s.publish(viewer.UserID, l.UUID, l.Version, "created")
	return s.Get(viewer, l.UUID.String())
}
