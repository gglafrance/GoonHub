package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Tier lists (docs/TIER_LISTS.md, migration 150): items of one type placed in ordered tiers, by
// hand or from the duel ranking.

// How a refresh cuts the ranking into tiers.
const (
	TierAutoByShare  = "share"
	TierAutoByRating = "rating"
)

// Tier is a tier of a list. Key never changes (the items refer to it).
type Tier struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// Share is the part of the ranked items it takes, in percent (auto_by share)
	Share float64 `json:"share"`
	// MinRating is the lowest duel rating it takes (auto_by rating); nil: no floor
	MinRating *float64 `json:"min_rating"`
}

// Tiers is the JSONB list of the tiers, best first.
type Tiers []Tier

// Value implements driver.Valuer for JSONB storage (never null).
func (t Tiers) Value() (driver.Value, error) {
	if t == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]Tier(t))
}

// Scan implements sql.Scanner for JSONB retrieval.
func (t *Tiers) Scan(value any) error { return scanJSONColumn(value, (*[]Tier)(t)) }

// Index returns the place of a tier (0 = best), -1 when unknown.
func (t Tiers) Index(key string) int {
	for i, tier := range t {
		if tier.Key == key {
			return i
		}
	}
	return -1
}

// TierList is a row of tier_lists.
type TierList struct {
	ID          uint      `gorm:"primarykey"`
	UUID        uuid.UUID `gorm:"type:uuid;not null"`
	UserID      uint      `gorm:"not null"`
	ItemType    string    `gorm:"size:10;not null"`
	Name        string    `gorm:"size:120;not null"`
	Description string    `gorm:"type:text;not null"`
	Visibility  string    `gorm:"size:16;not null"`
	Tiers       Tiers     `gorm:"type:jsonb;not null"`
	AutoBy      string    `gorm:"size:10;not null"`
	Pool        *ItemPool `gorm:"type:jsonb"`
	Version     int64     `gorm:"not null"`
	RefreshedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (TierList) TableName() string { return "tier_lists" }

// BeforeCreate generates the UUID if not set.
func (l *TierList) BeforeCreate(tx *gorm.DB) error {
	if l.UUID == uuid.Nil {
		l.UUID = uuid.New()
	}
	return nil
}

// TierListItem is a row of tier_list_items. TierKey nil: in the tray.
type TierListItem struct {
	TierListID uint    `gorm:"primaryKey;autoIncrement:false"`
	ItemID     uint    `gorm:"primaryKey;autoIncrement:false"`
	TierKey    *string `gorm:"size:16"`
	Position   int     `gorm:"not null"`
	// Manual: placed by hand, a refresh leaves it there
	Manual bool `gorm:"not null"`
	// FromPool: added by a refresh, which also removes it once it left the pool
	FromPool bool      `gorm:"not null"`
	AddedAt  time.Time `gorm:"not null"`
}

func (TierListItem) TableName() string { return "tier_list_items" }

// Tier returns the key of its tier, "" in the tray.
func (i TierListItem) Tier() string {
	if i.TierKey == nil {
		return ""
	}
	return *i.TierKey
}

// TierListRow is a list with its owner, for the listings and share cards.
type TierListRow struct {
	TierList
	OwnerUsername string
	// VisibleToViewer: the viewer is in its audience (the owner is not looked at)
	VisibleToViewer bool
}

// TierListPreview is what a card shows of the items the viewer sees: how many there are, in all
// and by tier ("" = tray), and the first ones, best tier first.
type TierListPreview struct {
	Count      int64
	TierCounts map[string]int64
	Items      []TierListItem
}

// TierListQuery filters the lists a viewer can see.
type TierListQuery struct {
	ViewerID uint
	// Mine: the viewer's own; else those of others, of OwnerID when given
	Mine     bool
	OwnerID  uint
	ItemType string
	// Related: only of the people the viewer follows and their friends
	Related bool
	Offset  int
	Limit   int
}

// Errors of the tier list repository.
var (
	// ErrTierListLimit: the user has as many lists as allowed.
	ErrTierListLimit = errors.New("too many tier lists")
	// ErrTierListVersion: the list changed since the version the change was made on.
	ErrTierListVersion = errors.New("tier list changed meanwhile")
)
