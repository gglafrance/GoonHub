package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Swipe Match (docs/SWIPE_MATCH.md, migration 149): sessions in which a few users vote on the
// same deck of scenes, and the scenes they agree on.

// Match rules of a session.
const (
	SwipeRuleAll      = "all"      // every member likes the scene
	SwipeRuleMajority = "majority" // more than half of the members do
)

// Statuses of a session, and why it ended.
const (
	SwipeSessionActive = "active"
	SwipeSessionEnded  = "ended"

	SwipeEndByCreator = "ended"
	SwipeEndExpired   = "expired"
	SwipeEndAlone     = "alone" // fewer than two members left
)

// Statuses of a member. Invited and joined members count for the match rule.
const (
	SwipeMemberInvited = "invited"
	SwipeMemberJoined  = "joined"
	SwipeMemberLeft    = "left" // declined, left or removed
)

// Votes.
const (
	SwipeVoteNo    = 0
	SwipeVoteYes   = 1
	SwipeVoteSuper = 2
)

// Deck sources.
const (
	SwipeSourceLibrary   = "library"   // the whole library
	SwipeSourceUnwatched = "unwatched" // scenes no member watched
	SwipeSourceMix       = "mix"       // the members' tastes and some discovery
	SwipeSourceSearch    = "search"    // search filters (or a saved search)
	SwipeSourcePlaylist  = "playlist"  // a playlist of scenes the creator sees
)

// SwipeSource tells where the cards of a session come from. Only the creator ever sees more
// than the kind: a saved search or a playlist may be private.
type SwipeSource struct {
	Kind         string   `json:"kind"`
	Filters      *Filters `json:"filters,omitempty"`
	PlaylistUUID string   `json:"playlist_uuid,omitempty"`
	// Label is the name of the saved search or playlist when the session was created
	Label       string `json:"label,omitempty"`
	MinDuration int    `json:"min_duration,omitempty"`
	MaxDuration int    `json:"max_duration,omitempty"`
}

// Value implements driver.Valuer for JSONB storage.
func (s SwipeSource) Value() (driver.Value, error) { return json.Marshal(s) }

// Scan implements sql.Scanner for JSONB retrieval.
func (s *SwipeSource) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*s = SwipeSource{}
		return nil
	case []byte:
		return json.Unmarshal(v, s)
	case string:
		return json.Unmarshal([]byte(v), s)
	}
	return errors.New("failed to scan SwipeSource: expected []byte")
}

// SwipeSettings are the instance settings of Swipe Match (table swipe_settings, one row).
type SwipeSettings struct {
	ID                   int       `gorm:"primaryKey" json:"-"`
	Enabled              bool      `gorm:"not null" json:"enabled"`
	MaxParticipants      int       `gorm:"not null" json:"max_participants"`
	MaxDeckSize          int       `gorm:"not null" json:"max_deck_size"`
	DefaultDeckSize      int       `gorm:"not null" json:"default_deck_size"`
	DefaultMinDuration   int       `gorm:"not null" json:"default_min_duration"`
	SessionLifetimeHours int       `gorm:"not null" json:"session_lifetime_hours"`
	MaxActiveSessions    int       `gorm:"not null" json:"max_active_sessions"`
	RetentionDays        int       `gorm:"not null" json:"retention_days"`
	UpdatedBy            *uint     `json:"-"`
	UpdatedAt            time.Time `json:"-"`
}

func (SwipeSettings) TableName() string { return "swipe_settings" }

// DefaultSwipeSettings are the settings before an administrator changes them (the column
// defaults of migration 149).
func DefaultSwipeSettings() SwipeSettings {
	return SwipeSettings{
		ID: 1, Enabled: true, MaxParticipants: 8, MaxDeckSize: 200, DefaultDeckSize: 30, DefaultMinDuration: 60,
		SessionLifetimeHours: 168, MaxActiveSessions: 5, RetentionDays: 30,
	}
}

// SwipeSession is a row of swipe_sessions.
type SwipeSession struct {
	ID            uint        `gorm:"primarykey"`
	UUID          uuid.UUID   `gorm:"type:uuid;not null"`
	CreatorID     uint        `gorm:"not null"`
	Name          string      `gorm:"size:100;not null"`
	Rule          string      `gorm:"size:10;not null"`
	Source        SwipeSource `gorm:"type:jsonb;not null"`
	Status        string      `gorm:"size:10;not null"`
	EndReason     *string     `gorm:"size:10"`
	ExpiresAt     time.Time   `gorm:"not null"`
	EndedAt       *time.Time
	RoomLobbyUUID *uuid.UUID `gorm:"column:room_lobby_uuid;type:uuid"`
	RoomUserID    *uint
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (SwipeSession) TableName() string { return "swipe_sessions" }

// Running tells whether votes are taken at the given time (an expired session is over even
// before the sweep marks it).
func (s *SwipeSession) Running(now time.Time) bool {
	return s.Status == SwipeSessionActive && now.Before(s.ExpiresAt)
}

// SwipeParticipant is a row of swipe_participants.
type SwipeParticipant struct {
	SessionID uint      `gorm:"primaryKey;autoIncrement:false"`
	UserID    uint      `gorm:"primaryKey;autoIncrement:false"`
	Status    string    `gorm:"size:10;not null"`
	Seed      int64     `gorm:"not null"`
	InvitedAt time.Time `gorm:"not null"`
	JoinedAt  *time.Time
	LeftAt    *time.Time
}

func (SwipeParticipant) TableName() string { return "swipe_participants" }

// SwipeMember is a member of a session with their user card (invited and joined ones).
type SwipeMember struct {
	SessionID     uint
	UserID        uint
	Status        string
	Seed          int64
	JoinedAt      *time.Time
	Username      string
	DisplayName   string
	AvatarVersion int64
}

// SwipeCardRef is a card of a deck.
type SwipeCardRef struct {
	SceneID uint
	Batch   int
}

// SwipeProgress counts the cards of a session whose scene is live, the votes of each member on
// them, and the matches.
type SwipeProgress struct {
	Total   int
	Voted   map[uint]int
	Matches int
}

// SwipeVote is a vote of a member (only ever read for its author).
type SwipeVote struct {
	ID      uint
	SceneID uint
	Vote    int
}

// SwipeVoteResult is what a vote did.
type SwipeVoteResult struct {
	// Changed: the vote was recorded now (false: the same vote was already there, a retry)
	Changed bool
	// Matched: the scene is a match; NewMatch: this vote made it one
	Matched  bool
	NewMatch bool
}

// SwipeLeaveResult is what the departure of a member did.
type SwipeLeaveResult struct {
	// NewMatches are the scenes the remaining members agree on now
	NewMatches []uint
	// Ended: fewer than two members are left, the session is over
	Ended bool
}

// SwipeMatchRow is a match as a member sees it: Super (someone super liked it, not who nor how
// many) and MyVote, the member's own vote (nil: not voted yet).
type SwipeMatchRow struct {
	SceneID   uint
	MatchedAt time.Time
	Super     bool
	MyVote    *int
}

// SwipeSceneRow is what a card shows: never any file information.
type SwipeSceneRow struct {
	ID               uint
	Title            string
	Duration         int
	Width            int
	Height           int
	ThumbnailPath    string
	PreviewVideoPath string
	Studio           string
	UpdatedAt        time.Time
	Tags             []string `gorm:"-"`
	Actors           []string `gorm:"-"`
}

// SwipePoolQuery bounds the scenes a deck is drawn from.
type SwipePoolQuery struct {
	MinDuration int    // seconds, 0: none
	MaxDuration int    // seconds, 0: none
	Exclude     []uint // scenes already in the deck
	UnwatchedBy []uint // users none of whom watched the scene
}

// SwipeTally counts the votes on a card: those of the current members, and those of the users
// who are no longer members (left, removed, account deleted).
type SwipeTally struct {
	ActiveYes int
	ActiveNo  int
	GoneYes   int
	GoneNo    int
}

// SwipeIsMatch is the match rule, for a session of `members` current members. Votes of the
// users who left still count: were they forgotten, the scenes only they refused would turn into
// matches when they leave, which would tell what they refused. A user who left without voting
// on the card is not waited for. A single member never matches alone.
func SwipeIsMatch(rule string, members int, t SwipeTally) bool {
	if members < 2 {
		return false
	}
	if rule == SwipeRuleMajority {
		voters := members + t.GoneYes + t.GoneNo
		return (t.ActiveYes+t.GoneYes)*2 > voters
	}
	return t.ActiveYes == members && t.GoneNo == 0
}
