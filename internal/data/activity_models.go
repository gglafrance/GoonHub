package data

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Friends activity feed (docs/ACTIVITY_FEED.md, migration 133): user_activities holds one row
// per action of a user; the feed of a viewer is filtered when it is read.

// Activity kinds (user_activities.kind, checked by the database).
const (
	ActivitySceneLiked        = "scene_liked"
	ActivitySceneRated        = "scene_rated"
	ActivitySceneJizzed       = "scene_jizzed"
	ActivityMarkerCreated     = "marker_created"
	ActivityPlaylistPublished = "playlist_published"
	ActivityPlaylistUpdated   = "playlist_updated"
	ActivityListCreated       = "list_created"
	ActivityFriendship        = "friendship"
	ActivityFollow            = "follow"
	ActivityLobbyOpened       = "lobby_opened"
)

// Subject types of the activities (user_activities.subject_type).
const (
	ActivitySubjectScene    = "scene"
	ActivitySubjectMarker   = "marker"
	ActivitySubjectPlaylist = "playlist"
	ActivitySubjectList     = "list"
	ActivitySubjectUser     = "user"
	ActivitySubjectLobby    = "lobby"
)

// ActivityPayload is the small snapshot stored with an activity (JSONB). Only the fields of
// the kind are set.
type ActivityPayload struct {
	// Rating of a scene_rated (0.5 to 5)
	Rating *float64 `json:"rating,omitempty"`
	// Count of O of a scene_jizzed (coalesced)
	Count int `json:"count,omitempty"`
	// Added items of a playlist_updated (coalesced)
	Added int `json:"added,omitempty"`
	// Title snapshot of a playlist, list or lobby (the current one is shown when it still exists)
	Title string `json:"title,omitempty"`
	// UUID of a playlist or lobby
	UUID string `json:"uuid,omitempty"`
}

func (p ActivityPayload) Value() (driver.Value, error) {
	return json.Marshal(p)
}

func (p *ActivityPayload) Scan(value any) error {
	if value == nil {
		*p = ActivityPayload{}
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("failed to scan ActivityPayload: expected []byte")
	}
	*p = ActivityPayload{}
	return json.Unmarshal(raw, p)
}

// UserActivity is a row of user_activities.
type UserActivity struct {
	ID          uint            `gorm:"primarykey"`
	UserID      uint            `gorm:"not null"`
	Kind        string          `gorm:"size:32;not null"`
	SubjectType string          `gorm:"size:16;not null"`
	SubjectID   uint            `gorm:"not null"`
	SceneID     *uint           `gorm:"column:scene_id"`
	Payload     ActivityPayload `gorm:"type:jsonb;not null"`
	CreatedAt   time.Time       `gorm:"not null"`
	UpdatedAt   time.Time       `gorm:"not null"`
}

func (UserActivity) TableName() string { return "user_activities" }

// FeedCursor is the position of the last activity of a feed page (keyset: created_at, id).
type FeedCursor struct {
	CreatedAt time.Time
	ID        uint
}

// FeedQuery selects the activities a viewer may get. The privacy and permission checks are
// made by the caller (core.ActivityService) and given here as the actors allowed per kind; the
// query adds what only the database knows: the subject still exists and is visible to the
// viewer (live scene, existing marker on a live scene, the like/rating/relation still holds,
// playlist audience, public lobby still open).
type FeedQuery struct {
	ViewerID uint
	// ActorsByKind: for each kind asked, the actors whose activities of that kind the viewer
	// may see (an absent or empty kind gives nothing)
	ActorsByKind map[string][]uint
	// CanViewOtherPlaylists: playlists:view_public (else only the viewer's own playlists)
	CanViewOtherPlaylists bool
	// Before: only activities strictly before this position (next page)
	Before *FeedCursor
	// After: only activities created strictly after this time (unread count)
	After *time.Time
	Limit int
}

// FeedScene is a scene shown in the feed: no file information.
type FeedScene struct {
	ID        uint      `gorm:"column:id"`
	Title     string    `gorm:"column:title"`
	Duration  int       `gorm:"column:duration"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

// FeedMarker is a marker shown in the feed, with the title of its scene.
type FeedMarker struct {
	ID           uint      `gorm:"column:id"`
	SceneID      uint      `gorm:"column:scene_id"`
	SceneTitle   string    `gorm:"column:scene_title"`
	Timestamp    int       `gorm:"column:timestamp"`
	EndTimestamp *int      `gorm:"column:end_timestamp"`
	Label        string    `gorm:"column:label"`
	Color        string    `gorm:"column:color"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

// FeedPlaylist is a playlist shown in the feed.
type FeedPlaylist struct {
	ID           uint   `gorm:"column:id"`
	UUID         string `gorm:"column:uuid"`
	Name         string `gorm:"column:name"`
	Kind         string `gorm:"column:kind"`
	Visibility   string `gorm:"column:visibility"`
	ItemCount    int64  `gorm:"column:item_count"`
	CoverSceneID *uint  `gorm:"column:cover_scene_id"`
}

// FeedLobby is a public Goon2gether lobby shown in the feed.
type FeedLobby struct {
	ID   uint   `gorm:"column:id"`
	UUID string `gorm:"column:uuid"`
	Name string `gorm:"column:name"`
}

// FeedList is a profile custom list shown in the feed (its filters decide the privacy items
// it depends on; they are never sent).
type FeedList struct {
	ID       uint    `gorm:"column:id"`
	UserID   uint    `gorm:"column:user_id"`
	Title    string  `gorm:"column:title"`
	Audience string  `gorm:"column:audience"`
	Filters  Filters `gorm:"column:filters"`
}
