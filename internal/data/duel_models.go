package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Duels (docs/DUELS.md, migration 150): two items of a type side by side, the better one is
// kept, and a personal rating of each item comes out of it.

// Types of the items that are compared and ranked.
const (
	RankedScene  = "scene"
	RankedActor  = "actor"
	RankedStudio = "studio"
	RankedMarker = "marker"
)

// RankedTypes lists the item types.
var RankedTypes = []string{RankedScene, RankedActor, RankedStudio, RankedMarker}

// ValidRankedType reports whether t is an item type.
func ValidRankedType(t string) bool {
	return t == RankedScene || t == RankedActor || t == RankedStudio || t == RankedMarker
}

// Modes of a duel session.
const (
	DuelModeEndless = "endless"
	DuelModeBracket = "bracket"
)

// Answers of a duel. Left, right and tie count in the ratings; skip (not comparable) and hide
// (never show this item again) do not.
const (
	DuelLeft      = "left"
	DuelRight     = "right"
	DuelTie       = "tie"
	DuelSkip      = "skip"
	DuelHideLeft  = "hide_left"
	DuelHideRight = "hide_right"
)

// ValidDuelResult reports whether r is an answer.
func ValidDuelResult(r string) bool {
	return DuelCounts(r) || r == DuelSkip || r == DuelHideLeft || r == DuelHideRight
}

// DuelCounts reports whether an answer changes the ratings.
func DuelCounts(r string) bool { return r == DuelLeft || r == DuelRight || r == DuelTie }

// ItemPool is what the items of a duel session or of a tier list are taken from: a source and,
// for some, the entity it is about. The sources of each type are in duel_pool_repository.go.
type ItemPool struct {
	Source string `json:"source"`
	// ID is the actor, studio, tag or marker label
	ID uint `json:"id,omitempty"`
	// UUID is the playlist, saved search or tier list
	UUID string `json:"uuid,omitempty"`
	// Scope of a tier list: "" (every item) or "tray" (those not placed yet)
	Scope string `json:"scope,omitempty"`
	// Order chooses the items kept when there are more than Limit: "recent" (default), "top"
	// (best rated by the user) or "random"
	Order string `json:"order,omitempty"`
	// Limit is the most items (0: the instance limit)
	Limit int `json:"limit,omitempty"`
}

// Value implements driver.Valuer for JSONB storage.
func (p ItemPool) Value() (driver.Value, error) { return json.Marshal(p) }

// Scan implements sql.Scanner for JSONB retrieval.
func (p *ItemPool) Scan(value any) error { return scanJSONColumn(value, p) }

// scanJSONColumn reads a JSONB value into dst (NULL leaves it as is).
func scanJSONColumn(value, dst any) error {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return json.Unmarshal(v, dst)
	case string:
		return json.Unmarshal([]byte(v), dst)
	default:
		return fmt.Errorf("failed to scan %T: unexpected %T", dst, value)
	}
}

// DuelBracket is the state of a tournament of 2^n entrants. Matches are numbered round after
// round: the first len(Entrants)/2 are the first round (entrants 2i and 2i+1), then match k is
// between the winners of the matches 2(k-n/2) and 2(k-n/2)+1. Winners holds 0 for a match to
// play; the last one is the final.
type DuelBracket struct {
	Entrants []uint `json:"entrants"`
	Winners  []uint `json:"winners"`
}

// Value implements driver.Valuer for JSONB storage.
func (b DuelBracket) Value() (driver.Value, error) { return json.Marshal(b) }

// Scan implements sql.Scanner for JSONB retrieval.
func (b *DuelBracket) Scan(value any) error { return scanJSONColumn(value, b) }

// DuelSession is a row of duel_sessions: a frozen pool of items being compared.
type DuelSession struct {
	ID         uint          `gorm:"primarykey"`
	UUID       uuid.UUID     `gorm:"type:uuid;not null"`
	UserID     uint          `gorm:"not null"`
	ItemType   string        `gorm:"size:10;not null"`
	Mode       string        `gorm:"size:10;not null"`
	Pool       ItemPool      `gorm:"type:jsonb;not null"`
	Label      string        `gorm:"size:200;not null"`
	ItemIDs    pq.Int64Array `gorm:"column:item_ids;type:bigint[];not null"`
	Bracket    *DuelBracket  `gorm:"type:jsonb"`
	FinishedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (DuelSession) TableName() string { return "duel_sessions" }

// BeforeCreate generates the UUID if not set.
func (s *DuelSession) BeforeCreate(tx *gorm.DB) error {
	if s.UUID == uuid.Nil {
		s.UUID = uuid.New()
	}
	return nil
}

// Items returns the items of the pool, each once (a merge may have made two of them the same).
func (s *DuelSession) Items() []uint { return uniqueInt64s(s.ItemIDs) }

func uniqueInt64s(values []int64) []uint {
	out := make([]uint, len(values))
	for i, v := range values {
		out[i] = uint(v)
	}
	return uniqueUints(out)
}

// Duel is a row of duels: an answer, with the ratings of both items before it.
type Duel struct {
	ID             uint      `gorm:"primarykey"`
	UserID         uint      `gorm:"not null"`
	ItemType       string    `gorm:"size:10;not null"`
	SessionID      *uint     `gorm:"column:session_id"`
	ClientID       uuid.UUID `gorm:"column:client_id;type:uuid;not null"`
	LeftID         uint      `gorm:"column:left_id;not null"`
	RightID        uint      `gorm:"column:right_id;not null"`
	Result         string    `gorm:"size:12;not null"`
	LeftRating     float64   `gorm:"not null"`
	LeftDeviation  float64   `gorm:"not null"`
	RightRating    float64   `gorm:"not null"`
	RightDeviation float64   `gorm:"not null"`
	MatchIndex     *int
	CreatedAt      time.Time
}

func (Duel) TableName() string { return "duels" }

// DuelRating is a row of duel_ratings: the current rating of an item for a user.
type DuelRating struct {
	UserID     uint      `gorm:"primaryKey;autoIncrement:false"`
	ItemType   string    `gorm:"primaryKey;size:10"`
	ItemID     uint      `gorm:"primaryKey;autoIncrement:false"`
	Rating     float64   `gorm:"not null"`
	Deviation  float64   `gorm:"not null"`
	Duels      int       `gorm:"not null"`
	Wins       int       `gorm:"not null"`
	Losses     int       `gorm:"not null"`
	Ties       int       `gorm:"not null"`
	LastDuelAt time.Time `gorm:"not null"`
}

func (DuelRating) TableName() string { return "duel_ratings" }

// Reliability is what a rating needs for its rank to be shown (duel_settings).
type Reliability struct {
	MinDuels     int
	MaxDeviation float64
}

// Reached reports whether a rating is settled enough.
func (r Reliability) Reached(duels int, deviation float64) bool {
	return duels >= r.MinDuels && deviation <= r.MaxDeviation
}

// RankedItem is an item of a ranking. Rank is nil while its rating is not reliable.
type RankedItem struct {
	ItemID     uint
	Rating     float64
	Deviation  float64
	Duels      int
	Wins       int
	Losses     int
	Ties       int
	LastDuelAt time.Time
	Reliable   bool
	Rank       *int
	// ReliableTotal counts the items with a rank
	ReliableTotal int
	// Total counts the items of the ranking
	Total int64
}

// ItemCard is what showing an item needs, whatever its type: never any file information.
type ItemCard struct {
	ID   uint
	UUID string
	// Name is the title of a scene, the name of an actor or studio, the label of a marker
	Name string
	// ImageURL is the picture of an actor or the logo of a studio
	ImageURL string
	// SceneID is the scene itself, the scene of a marker, or a scene of the actor or studio
	// (only asked for the duels) standing for them in motion; 0 when there is none
	SceneID    uint
	SceneTitle string
	Duration   int
	Width      int
	Height     int
	// Start and End are the range of a marker (seconds)
	Start int
	End   *int
	Color string
	// HasThumbnail and HasPreview: the thumbnail and the preview clip (animated thumbnail of a
	// marker) exist
	HasThumbnail bool
	HasPreview   bool
	UpdatedAt    time.Time
}

// DuelSettingsRecord is the single row of duel_settings (docs/DUELS.md, "Settings").
type DuelSettingsRecord struct {
	ID                   int       `gorm:"primaryKey" json:"-"`
	DuelsEnabled         bool      `json:"duels_enabled"`
	TierListsEnabled     bool      `json:"tier_lists_enabled"`
	MaxPoolItems         int       `json:"max_pool_items"`
	ReliableMinDuels     int       `json:"reliable_min_duels"`
	ReliableMaxDeviation int       `json:"reliable_max_deviation"`
	MaxListsPerUser      int       `json:"max_lists_per_user"`
	MaxItemsPerList      int       `json:"max_items_per_list"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func (DuelSettingsRecord) TableName() string { return "duel_settings" }

// DefaultDuelSettings are the values of a new instance (the column defaults).
func DefaultDuelSettings() DuelSettingsRecord {
	return DuelSettingsRecord{
		ID: 1, DuelsEnabled: true, TierListsEnabled: true, MaxPoolItems: 1000,
		ReliableMinDuels: 5, ReliableMaxDeviation: 150, MaxListsPerUser: 50, MaxItemsPerList: 500,
	}
}

// Reliability is the threshold of the settings.
func (s DuelSettingsRecord) Reliability() Reliability {
	return Reliability{MinDuels: s.ReliableMinDuels, MaxDeviation: float64(s.ReliableMaxDeviation)}
}

// Errors of the duel repository.
var (
	// ErrDuelNotLast: only the last answer of a bracket can be undone.
	ErrDuelNotLast = errors.New("not the last duel of the session")
)
