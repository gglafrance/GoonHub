package core

import (
	"context"
	"fmt"
	"time"

	"goonhub/internal/data"
)

// tier_lists: the owner's tier lists that the viewer can see (each one by its own audience,
// docs/TIER_LISTS.md), last changed first. The viewer needs tier_lists:view; the items are
// those they see themselves.

// ProfileTierListItem is a list of the tier lists block.
type ProfileTierListItem struct {
	UUID      string    `json:"uuid"`
	Name      string    `json:"name"`
	ItemType  string    `json:"item_type"`
	ItemCount int64     `json:"item_count"`
	UpdatedAt time.Time `json:"updated_at"`
	// Tiers are the first tiers, Images the pictures of the first items with their tier
	Tiers  data.Tiers             `json:"tiers"`
	Images []ProfileTierListImage `json:"images"`
}

// ProfileTierListImage is the picture of an item ("" without one).
type ProfileTierListImage struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Tier string `json:"tier"`
}

// ProfileTierListsPayload is the payload of the tier lists block.
type ProfileTierListsPayload struct {
	OwnerID uint                  `json:"owner_id"`
	Items   []ProfileTierListItem `json:"items"`
}

func init() {
	registerProfileBlock(ProfileBlockSpec{
		Type:             "tier_lists",
		Label:            "Tier lists",
		Description:      "Your tier lists, each one shown only to the people it is shared with",
		PrivacyItem:      PrivacyTierLists,
		ViewerPermission: PermTierListsView,
		Options:          []ProfileBlockOption{profileCountOption(4)},
		DefaultVisible:   true,
		Order:            95,
		Fetch:            fetchTierListsBlock,
	})
}

func fetchTierListsBlock(_ context.Context, deps *ProfileBlockDeps, req ProfileBlockRequest) (*ProfileBlockData, error) {
	payload := ProfileTierListsPayload{OwnerID: req.OwnerID, Items: []ProfileTierListItem{}}
	if deps.TierLists == nil || !req.Viewer.Has(PermScenesView) {
		return &ProfileBlockData{Widget: payload, Empty: true}, nil
	}
	cards, total, err := deps.TierLists(req.OwnerID, req.Viewer.UserID, req.Config.Int("count"))
	if err != nil {
		return nil, fmt.Errorf("failed to read the tier lists: %w", err)
	}
	for _, c := range cards {
		item := ProfileTierListItem{UUID: c.UUID.String(), Name: c.Name, ItemType: c.ItemType, ItemCount: c.Count,
			UpdatedAt: c.UpdatedAt, Tiers: c.Tiers, Images: []ProfileTierListImage{}}
		for i, it := range c.Items {
			item.Images = append(item.Images, ProfileTierListImage{Name: it.Name, URL: itemImageURL(c.ItemType, it), Tier: c.ItemTiers[i]})
		}
		payload.Items = append(payload.Items, item)
	}
	return &ProfileBlockData{Widget: payload, Total: &total, Empty: len(cards) == 0}, nil
}
