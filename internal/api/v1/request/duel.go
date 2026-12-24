package request

import (
	"github.com/google/uuid"

	"goonhub/internal/data"
)

// DuelPoolRequest is POST /duels/pool-preview.
type DuelPoolRequest struct {
	ItemType string        `json:"item_type"`
	Pool     data.ItemPool `json:"pool"`
}

// DuelStartRequest is POST /duels/sessions.
type DuelStartRequest struct {
	ItemType string        `json:"item_type"`
	Mode     string        `json:"mode"`
	Pool     data.ItemPool `json:"pool"`
	Size     int           `json:"size"`
	Seeded   bool          `json:"seeded"`
}

// DuelNextRequest is POST /duels/sessions/:uuid/next.
type DuelNextRequest struct {
	Count        int       `json:"count"`
	Exclude      [][2]uint `json:"exclude"`
	AllowRepeats bool      `json:"allow_repeats"`
}

// DuelResultRequest is POST /duels/sessions/:uuid/results.
type DuelResultRequest struct {
	ClientID uuid.UUID `json:"client_id"`
	LeftID   uint      `json:"left_id"`
	RightID  uint      `json:"right_id"`
	Result   string    `json:"result"`
}

// DuelUndoRequest is POST /duels/sessions/:uuid/undo (duel_id 0: the last one).
type DuelUndoRequest struct {
	DuelID uint `json:"duel_id"`
}

// DuelRatingsRequest is POST /duels/ranking/:type/ratings: the changes of the preview.
type DuelRatingsRequest struct {
	Changes []struct {
		ID      uint    `json:"id"`
		Current float64 `json:"current"`
		Rating  float64 `json:"rating"`
	} `json:"changes"`
}

// TierListCreateRequest is POST /tier-lists.
type TierListCreateRequest struct {
	ItemType    string         `json:"item_type"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Visibility  string         `json:"visibility"`
	Tiers       data.Tiers     `json:"tiers"`
	AutoBy      string         `json:"auto_by"`
	Pool        *data.ItemPool `json:"pool"`
	ItemIDs     []uint         `json:"item_ids"`
	Fill        bool           `json:"fill"`
}

// TierListUpdateRequest is PUT /tier-lists/:uuid.
type TierListUpdateRequest struct {
	ExpectedVersion int64          `json:"expected_version"`
	Name            *string        `json:"name"`
	Description     *string        `json:"description"`
	Visibility      *string        `json:"visibility"`
	Tiers           *data.Tiers    `json:"tiers"`
	AutoBy          *string        `json:"auto_by"`
	Pool            *data.ItemPool `json:"pool"`
	ClearPool       bool           `json:"clear_pool"`
}

// TierListItemsRequest names items of a list: POST /tier-lists/:uuid/items (or a pool),
// /items/remove, /items/unpin and /items/move (tier "" = tray, before_id 0 = at the end).
type TierListItemsRequest struct {
	ItemIDs  []uint         `json:"item_ids"`
	Pool     *data.ItemPool `json:"pool"`
	Tier     string         `json:"tier"`
	BeforeID uint           `json:"before_id"`
}

// TierListRefreshRequest is POST /tier-lists/:uuid/refresh: the hash of the preview.
type TierListRefreshRequest struct {
	Hash string `json:"hash"`
}

// TierListNameRequest is POST /tier-lists/:uuid/duplicate and /playlist (with tiers).
type TierListNameRequest struct {
	Name  string   `json:"name"`
	Tiers []string `json:"tiers"`
}
