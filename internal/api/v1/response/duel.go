package response

import (
	"math"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// RankedItemResponse is an item of the duels and tier lists, whatever its type
// (docs/DUELS.md, "API"). No file information.
type RankedItemResponse struct {
	Type string `json:"type"`
	ID   uint   `json:"id"`
	UUID string `json:"uuid,omitempty"`
	Name string `json:"name"`
	// ImageURL is the picture of an actor or the logo of a studio
	ImageURL string `json:"image_url,omitempty"`
	// SceneID is the scene, the scene of a marker, or one standing for an actor or studio in
	// motion (duels only)
	SceneID    uint   `json:"scene_id,omitempty"`
	SceneTitle string `json:"scene_title,omitempty"`
	Duration   int    `json:"duration,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	// Start and End are the range of a marker (seconds)
	Start        *int   `json:"start,omitempty"`
	End          *int   `json:"end,omitempty"`
	Color        string `json:"color,omitempty"`
	HasThumbnail bool   `json:"has_thumbnail"`
	HasPreview   bool   `json:"has_preview"`
	// Version changes with the thumbnails (?v=)
	Version int64 `json:"version"`
}

// NewRankedItem converts a card.
func NewRankedItem(itemType string, c data.ItemCard) RankedItemResponse {
	out := RankedItemResponse{
		Type: itemType, ID: c.ID, UUID: c.UUID, Name: c.Name, ImageURL: c.ImageURL, SceneID: c.SceneID, SceneTitle: c.SceneTitle,
		Duration: c.Duration, Width: c.Width, Height: c.Height, Color: c.Color,
		HasThumbnail: c.HasThumbnail, HasPreview: c.HasPreview, Version: data.MarkerThumbnailVersion(c.UpdatedAt),
	}
	if itemType == data.RankedMarker {
		start := c.Start
		out.Start, out.End = &start, c.End
	}
	return out
}

func newRankedItems(itemType string, cards []data.ItemCard) []RankedItemResponse {
	out := make([]RankedItemResponse, len(cards))
	for i, c := range cards {
		out[i] = NewRankedItem(itemType, c)
	}
	return out
}

// DuelBracketResponse is a tournament: winners holds 0 for the matches to play, items the
// entrants still available.
type DuelBracketResponse struct {
	Entrants []uint               `json:"entrants"`
	Winners  []uint               `json:"winners"`
	Items    []RankedItemResponse `json:"items"`
}

// DuelSessionResponse is a duel session.
type DuelSessionResponse struct {
	UUID     string        `json:"uuid"`
	ItemType string        `json:"item_type"`
	Mode     string        `json:"mode"`
	Pool     data.ItemPool `json:"pool"`
	Label    string        `json:"label"`
	// Items is the size of the pool, Duels the answers given in this session
	Items      int                  `json:"items"`
	Duels      int64                `json:"duels"`
	Progress   *core.DuelProgress   `json:"progress"`
	Bracket    *DuelBracketResponse `json:"bracket"`
	FinishedAt *time.Time           `json:"finished_at"`
	CreatedAt  time.Time            `json:"created_at"`
	UpdatedAt  time.Time            `json:"updated_at"`
}

// NewDuelSession converts a session.
func NewDuelSession(v core.DuelSessionView) DuelSessionResponse {
	out := DuelSessionResponse{
		UUID: v.UUID.String(), ItemType: v.ItemType, Mode: v.Mode, Pool: v.Pool, Label: v.Label, Items: len(v.ItemIDs), Duels: v.Duels,
		Progress: v.Progress, FinishedAt: v.FinishedAt, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
	if v.Bracket != nil {
		out.Bracket = &DuelBracketResponse{Entrants: v.Bracket.Entrants, Winners: v.Bracket.Winners, Items: []RankedItemResponse{}}
		for _, id := range v.Bracket.Entrants {
			if card, ok := v.Cards[id]; ok {
				out.Bracket.Items = append(out.Bracket.Items, NewRankedItem(v.ItemType, card))
			}
		}
	}
	return out
}

// DuelSideResponse is an item of a pair with how much is known of it.
type DuelSideResponse struct {
	RankedItemResponse
	Duels    int  `json:"duels"`
	Reliable bool `json:"reliable"`
}

// DuelPairResponse is a pair.
type DuelPairResponse struct {
	Left  DuelSideResponse `json:"left"`
	Right DuelSideResponse `json:"right"`
	Match *int             `json:"match"`
}

func newDuelPair(itemType string, p core.DuelPair) DuelPairResponse {
	side := func(s core.DuelSide) DuelSideResponse {
		return DuelSideResponse{RankedItemResponse: NewRankedItem(itemType, s.Card), Duels: s.Duels, Reliable: s.Reliable}
	}
	return DuelPairResponse{Left: side(p.Left), Right: side(p.Right), Match: p.Match}
}

// DuelNextResponse is POST /duels/sessions/:uuid/next.
type DuelNextResponse struct {
	Pairs     []DuelPairResponse  `json:"pairs"`
	Exhausted bool                `json:"exhausted"`
	Session   DuelSessionResponse `json:"session"`
}

// NewDuelNext converts the next pairs.
func NewDuelNext(n *core.DuelNext) DuelNextResponse {
	out := DuelNextResponse{Pairs: make([]DuelPairResponse, len(n.Pairs)), Exhausted: n.Exhausted, Session: NewDuelSession(n.Session)}
	for i, p := range n.Pairs {
		out.Pairs[i] = newDuelPair(n.Session.ItemType, p)
	}
	return out
}

// DuelChangeResponse is what an answer did to a rating.
type DuelChangeResponse struct {
	ID     uint    `json:"id"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
}

// DuelResultResponse is POST /duels/sessions/:uuid/results.
type DuelResultResponse struct {
	DuelID     uint               `json:"duel_id"`
	Left       DuelChangeResponse `json:"left"`
	Right      DuelChangeResponse `json:"right"`
	Winners    []uint             `json:"winners,omitempty"`
	FinishedAt *time.Time         `json:"finished_at"`
}

// NewDuelResult converts a recorded answer.
func NewDuelResult(a *core.DuelAnswered) DuelResultResponse {
	out := DuelResultResponse{
		DuelID: a.DuelID, FinishedAt: a.Session.FinishedAt,
		Left:  DuelChangeResponse{ID: a.Left.ItemID, Before: a.Left.Before, After: a.Left.After},
		Right: DuelChangeResponse{ID: a.Right.ItemID, Before: a.Right.Before, After: a.Right.After},
	}
	if a.Session.Bracket != nil {
		out.Winners = a.Session.Bracket.Winners
	}
	return out
}

// DuelUndoResponse is POST /duels/sessions/:uuid/undo: the pair to show again (null when one of
// its items is not available anymore).
type DuelUndoResponse struct {
	Result  string              `json:"result"`
	Pair    *DuelPairResponse   `json:"pair"`
	Session DuelSessionResponse `json:"session"`
}

// NewDuelUndo converts an undone answer.
func NewDuelUndo(u *core.DuelUndone) DuelUndoResponse {
	out := DuelUndoResponse{Result: u.Result, Session: NewDuelSession(u.Session)}
	if u.Pair != nil {
		pair := newDuelPair(u.Session.ItemType, *u.Pair)
		out.Pair = &pair
	}
	return out
}

// RankResponse is the place of an item in the user's ranking: rank is null until enough duels.
type RankResponse struct {
	Rank      *int `json:"rank"`
	RankedOf  int  `json:"ranked_of"`
	Rating    int  `json:"rating"`
	Deviation int  `json:"deviation"`
	Duels     int  `json:"duels"`
	Wins      int  `json:"wins"`
	Losses    int  `json:"losses"`
	Ties      int  `json:"ties"`
	Reliable  bool `json:"reliable"`
}

// NewRank converts a ranked item; nil gives zero duels.
func NewRank(r *data.RankedItem) RankResponse {
	if r == nil {
		return RankResponse{}
	}
	return RankResponse{
		Rank: r.Rank, RankedOf: r.ReliableTotal, Rating: int(math.Round(r.Rating)), Deviation: int(math.Round(r.Deviation)),
		Duels: r.Duels, Wins: r.Wins, Losses: r.Losses, Ties: r.Ties, Reliable: r.Reliable,
	}
}

// RankingEntryResponse is an item of the ranking.
type RankingEntryResponse struct {
	RankResponse
	Item       RankedItemResponse `json:"item"`
	LastDuelAt time.Time          `json:"last_duel_at"`
}

// RankingResponse is GET /duels/ranking/:type.
type RankingResponse struct {
	Items         []RankingEntryResponse `json:"items"`
	Total         int64                  `json:"total"`
	ReliableTotal int                    `json:"reliable_total"`
}

// NewRanking converts a page of the ranking.
func NewRanking(itemType string, p *core.RankingPage) RankingResponse {
	out := RankingResponse{Items: make([]RankingEntryResponse, len(p.Items)), Total: p.Total, ReliableTotal: p.ReliableTotal}
	for i, e := range p.Items {
		out.Items[i] = RankingEntryResponse{RankResponse: NewRank(&e.RankedItem), Item: NewRankedItem(itemType, e.Card), LastDuelAt: e.LastDuelAt}
	}
	return out
}

// HiddenItemsResponse is GET /duels/hidden/:type.
type HiddenItemsResponse struct {
	Items []RankedItemResponse `json:"items"`
}

// NewHiddenItems converts the hidden items.
func NewHiddenItems(itemType string, cards []data.ItemCard) HiddenItemsResponse {
	return HiddenItemsResponse{Items: newRankedItems(itemType, cards)}
}

// RatingProposalResponse is a star rating the conversion would set.
type RatingProposalResponse struct {
	Item    RankedItemResponse `json:"item"`
	Rank    int                `json:"rank"`
	Current float64            `json:"current"`
	Rating  float64            `json:"rating"`
}

// RatingsPreviewResponse is GET /duels/ranking/:type/ratings.
type RatingsPreviewResponse struct {
	Changes      []RatingProposalResponse `json:"changes"`
	TotalChanges int                      `json:"total_changes"`
	Ranked       int                      `json:"ranked"`
	KeptRated    int                      `json:"kept_rated"`
	Unchanged    int                      `json:"unchanged"`
}

// NewRatingsPreview converts a preview.
func NewRatingsPreview(itemType string, p *core.RatingsPreview) RatingsPreviewResponse {
	out := RatingsPreviewResponse{Changes: make([]RatingProposalResponse, len(p.Changes)), TotalChanges: p.TotalChanges,
		Ranked: p.Ranked, KeptRated: p.KeptRated, Unchanged: p.Unchanged}
	for i, c := range p.Changes {
		out.Changes[i] = RatingProposalResponse{Item: NewRankedItem(itemType, c.Card), Rank: c.Rank, Current: c.Current, Rating: c.Rating}
	}
	return out
}

// TierListOwnerResponse is the owner of a list.
type TierListOwnerResponse struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// TierListInfoResponse is a list without its items. The pool is only given to the owner.
type TierListInfoResponse struct {
	UUID        string                `json:"uuid"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	ItemType    string                `json:"item_type"`
	Visibility  string                `json:"visibility"`
	Tiers       data.Tiers            `json:"tiers"`
	AutoBy      string                `json:"auto_by"`
	Pool        *data.ItemPool        `json:"pool"`
	Owner       TierListOwnerResponse `json:"owner"`
	Mine        bool                  `json:"mine"`
	Version     int64                 `json:"version"`
	RefreshedAt *time.Time            `json:"refreshed_at"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

func newTierListInfo(r data.TierListRow, mine bool) TierListInfoResponse {
	return TierListInfoResponse{
		UUID: r.UUID.String(), Name: r.Name, Description: r.Description, ItemType: r.ItemType, Visibility: r.Visibility,
		Tiers: r.Tiers, AutoBy: r.AutoBy, Pool: r.Pool, Owner: TierListOwnerResponse{ID: r.UserID, Username: r.OwnerUsername}, Mine: mine,
		Version: r.Version, RefreshedAt: r.RefreshedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// TierListItemResponse is an item of a list; tier "" is the tray. Manual and the rating are
// only given to the owner.
type TierListItemResponse struct {
	RankedItemResponse
	Tier     string `json:"tier"`
	Manual   bool   `json:"manual"`
	Rating   int    `json:"rating,omitempty"`
	Duels    int    `json:"duels"`
	Reliable bool   `json:"reliable"`
	// Stars and Liked are the reader's own (of the scene, for a marker); Views, Studio and
	// Actors those of the scene, SceneCount that of an actor or studio. Not given in the listings.
	Stars      float64  `json:"stars,omitempty"`
	Liked      bool     `json:"liked,omitempty"`
	Views      int64    `json:"views,omitempty"`
	Studio     string   `json:"studio,omitempty"`
	Actors     []string `json:"actors,omitempty"`
	SceneCount int64    `json:"scene_count,omitempty"`
}

// TierListResponse is GET /tier-lists/:uuid, the items tier after tier, in order.
type TierListResponse struct {
	TierListInfoResponse
	Items       []TierListItemResponse `json:"items"`
	Unavailable int                    `json:"unavailable"`
	MaxItems    int                    `json:"max_items"`
	PoolLabel   string                 `json:"pool_label"`
}

// NewTierList converts a list.
func NewTierList(v *core.TierListView) TierListResponse {
	out := TierListResponse{TierListInfoResponse: newTierListInfo(v.TierListRow, v.Mine), Items: make([]TierListItemResponse, len(v.Items)),
		Unavailable: v.Unavailable, MaxItems: v.MaxItems, PoolLabel: v.PoolLabel}
	for i, e := range v.Items {
		item := TierListItemResponse{RankedItemResponse: NewRankedItem(v.ItemType, e.Card), Tier: e.Tier(), Manual: e.Manual, Reliable: e.Reliable,
			Stars: e.Details.Stars, Liked: e.Details.Liked, Views: e.Details.Views, Studio: e.Details.Studio, Actors: e.Details.Actors, SceneCount: e.Details.SceneCount}
		if e.Rating != nil {
			item.Rating, item.Duels = int(math.Round(e.Rating.Rating)), e.Rating.Duels
		}
		out.Items[i] = item
	}
	return out
}

// TierListCardResponse is a list of a listing: its first items, best tier first.
type TierListCardResponse struct {
	TierListInfoResponse
	ItemCount int64 `json:"item_count"`
	// TierCounts are the items by tier ("" = tray, in one's own lists)
	TierCounts map[string]int64       `json:"tier_counts"`
	Preview    []TierListItemResponse `json:"preview"`
}

// TierListsResponse is GET /tier-lists.
type TierListsResponse struct {
	Lists []TierListCardResponse `json:"lists"`
	Total int64                  `json:"total"`
	// MaxPerUser is the most lists of an account (0 = no limit)
	MaxPerUser int `json:"max_per_user"`
}

// NewTierLists converts a page of lists.
func NewTierLists(cards []core.TierListCard, total int64, maxPerUser int) TierListsResponse {
	out := TierListsResponse{Lists: make([]TierListCardResponse, len(cards)), Total: total, MaxPerUser: maxPerUser}
	for i, c := range cards {
		card := TierListCardResponse{TierListInfoResponse: newTierListInfo(c.TierListRow, c.Mine), ItemCount: c.Count, TierCounts: c.TierCounts, Preview: make([]TierListItemResponse, len(c.Items))}
		for j, it := range c.Items {
			card.Preview[j] = TierListItemResponse{RankedItemResponse: NewRankedItem(c.ItemType, it), Tier: c.ItemTiers[j]}
		}
		out.Lists[i] = card
	}
	return out
}

// TierPlacementResponse is where an item is after a change.
type TierPlacementResponse struct {
	ID     uint   `json:"id"`
	Tier   string `json:"tier"`
	Manual bool   `json:"manual"`
}

// TierPlacementsResponse answers the changes of the items: every item in order, without cards.
type TierPlacementsResponse struct {
	Version int64                   `json:"version"`
	Items   []TierPlacementResponse `json:"items"`
	Added   int                     `json:"added"`
	Skipped int                     `json:"skipped"`
}

// NewTierPlacements converts placements.
func NewTierPlacements(p *core.TierPlacements) TierPlacementsResponse {
	out := TierPlacementsResponse{Version: p.List.Version, Items: make([]TierPlacementResponse, len(p.Items)), Added: p.Added, Skipped: p.Skipped}
	for i, it := range p.Items {
		out.Items[i] = TierPlacementResponse{ID: it.ItemID, Tier: it.Tier(), Manual: it.Manual}
	}
	return out
}

// TierMoveResponse is a change of a refresh ("" is the tray).
type TierMoveResponse struct {
	Item    RankedItemResponse `json:"item"`
	From    string             `json:"from"`
	To      string             `json:"to"`
	Added   bool               `json:"added"`
	Removed bool               `json:"removed"`
}

// TierRefreshResponse is GET and POST /tier-lists/:uuid/refresh.
type TierRefreshResponse struct {
	Moves    []TierMoveResponse `json:"moves"`
	Hash     string             `json:"hash"`
	Skipped  int                `json:"skipped"`
	Unranked int                `json:"unranked"`
	Applied  bool               `json:"applied"`
}

// NewTierRefresh converts a refresh.
func NewTierRefresh(itemType string, r *core.TierRefresh) TierRefreshResponse {
	out := TierRefreshResponse{Moves: []TierMoveResponse{}, Hash: r.Hash, Skipped: r.Skipped, Unranked: r.Unranked, Applied: r.Applied}
	for _, m := range r.Moves {
		if card, ok := r.Cards[m.ItemID]; ok {
			out.Moves = append(out.Moves, TierMoveResponse{Item: NewRankedItem(itemType, card), From: m.From, To: m.To, Added: m.Added, Removed: m.Removed})
		}
	}
	return out
}

// TierDifferenceResponse is an item both lists place.
type TierDifferenceResponse struct {
	Item       RankedItemResponse `json:"item"`
	Tier       data.Tier          `json:"tier"`
	OtherTier  data.Tier          `json:"other_tier"`
	Difference float64            `json:"difference"`
}

// TierComparisonResponse is GET /tier-lists/:uuid/compare/:other.
type TierComparisonResponse struct {
	List      TierListInfoResponse     `json:"list"`
	Other     TierListInfoResponse     `json:"other"`
	Items     []TierDifferenceResponse `json:"items"`
	Agreement int                      `json:"agreement"`
	OnlyList  int                      `json:"only_list"`
	OnlyOther int                      `json:"only_other"`
}

// NewTierComparison converts a comparison for a viewer.
func NewTierComparison(viewerID uint, c *core.TierComparison) TierComparisonResponse {
	out := TierComparisonResponse{List: newTierListInfo(c.List, c.List.UserID == viewerID), Other: newTierListInfo(c.Other, c.Other.UserID == viewerID),
		Items: make([]TierDifferenceResponse, len(c.Items)), Agreement: c.Agreement, OnlyList: c.OnlyMine, OnlyOther: c.OnlyOther}
	for i, d := range c.Items {
		out.Items[i] = TierDifferenceResponse{Item: NewRankedItem(c.List.ItemType, d.Card), Tier: d.Tier, OtherTier: d.OtherTier, Difference: d.Difference}
	}
	return out
}
