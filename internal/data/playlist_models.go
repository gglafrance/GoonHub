package data

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Playlist struct {
	ID          uint      `gorm:"primarykey" json:"id"`
	UUID        uuid.UUID `gorm:"type:uuid;uniqueIndex" json:"uuid"`
	UserID      uint      `gorm:"not null" json:"user_id"`
	Name        string    `gorm:"size:255;not null" json:"name"`
	Description *string   `gorm:"type:text" json:"description"`
	Visibility  string    `gorm:"size:20;not null;default:'private'" json:"visibility"`
	// Kind is what the playlist holds, chosen at creation: PlaylistKindScenes,
	// PlaylistKindMarkers or PlaylistKindSmart.
	Kind string `gorm:"size:20;not null;default:'scenes'" json:"kind"`
	// Smart playlists (docs/SMART_PLAYLISTS.md): the rules (a saved search's filters, its sort
	// included), the most scenes it lists (nil = playlists.smart_max_items) and the seed of
	// the random sort. Nil and zero for the other kinds.
	SmartFilters *Filters `gorm:"type:jsonb" json:"smart_filters,omitempty"`
	SmartLimit   *int     `json:"smart_limit,omitempty"`
	SmartSeed    int64    `gorm:"not null;default:0" json:"smart_seed"`
	// ItemsVersion is bumped by every change of the items (docs/COLLABORATIVE_PLAYLISTS.md): a
	// reorder or a bulk removal made on an older version is refused
	ItemsVersion int64     `gorm:"not null;default:0;->" json:"items_version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	User User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// BeforeCreate generates a UUID if not set
func (p *Playlist) BeforeCreate(tx *gorm.DB) error {
	if p.UUID == uuid.Nil {
		p.UUID = uuid.New()
	}
	return nil
}

// Playlist visibilities (docs/PLAYLISTS.md): who can see a playlist besides its owner. The
// values are the privacy audiences of docs/SOCIAL.md (core.Audience), with the same meaning:
// public is every signed-in user of the instance, followers the users who follow the owner
// (mutuals and friends too), mutuals the users the owner follows back (and friends), friends
// the owner's friends, private nobody. Explicit shares (playlist_user_shares) add friends on
// top of any of them.
const (
	PlaylistVisibilityPrivate   = "private"
	PlaylistVisibilityFriends   = "friends"
	PlaylistVisibilityMutuals   = "mutuals"
	PlaylistVisibilityFollowers = "followers"
	PlaylistVisibilityPublic    = "public"
)

// ValidPlaylistVisibility reports whether v is a known visibility.
func ValidPlaylistVisibility(v string) bool {
	switch v {
	case PlaylistVisibilityPrivate, PlaylistVisibilityFriends, PlaylistVisibilityMutuals,
		PlaylistVisibilityFollowers, PlaylistVisibilityPublic:
		return true
	}
	return false
}

// PlaylistUserShare is an explicit share of a playlist with a friend of its owner (counted
// only while they are friends).
type PlaylistUserShare struct {
	PlaylistID uint      `gorm:"primaryKey;autoIncrement:false"`
	UserID     uint      `gorm:"primaryKey;autoIncrement:false"`
	CreatedAt  time.Time `gorm:"not null;default:now()"`
}

func (PlaylistUserShare) TableName() string { return "playlist_user_shares" }

// PlaylistShareUser is a user a playlist is explicitly shared with.
type PlaylistShareUser struct {
	ID       uint   `gorm:"column:id"`
	Username string `gorm:"column:username"`
}

// Playlist kinds: a playlist holds scenes (playlist_scenes) or markers (playlist_markers), or
// rules resolved to scenes when read (smart).
const (
	PlaylistKindScenes  = "scenes"
	PlaylistKindMarkers = "markers"
	// PlaylistKindSmart: scenes resolved from rules when read (docs/SMART_PLAYLISTS.md)
	PlaylistKindSmart = "smart"
)

type PlaylistScene struct {
	ID         uint      `gorm:"primarykey" json:"id"`
	PlaylistID uint      `gorm:"not null" json:"playlist_id"`
	SceneID    uint      `gorm:"not null" json:"scene_id"`
	Position   int       `gorm:"not null" json:"position"`
	AddedAt    time.Time `gorm:"not null;default:now()" json:"added_at"`
	// AddedBy is the user who added the scene (nil: before migration 134, the owner)
	AddedBy *uint `json:"added_by"`

	Scene Scene `gorm:"foreignKey:SceneID" json:"scene,omitempty"`
}

// PlaylistMarker is a marker in a marker playlist (once per playlist).
type PlaylistMarker struct {
	ID         uint      `gorm:"primarykey" json:"id"`
	PlaylistID uint      `gorm:"not null" json:"playlist_id"`
	MarkerID   uint      `gorm:"not null" json:"marker_id"`
	Position   int       `gorm:"not null" json:"position"`
	AddedAt    time.Time `gorm:"not null;default:now()" json:"added_at"`
	// AddedBy is the user who added the marker (nil: before migration 134, the owner)
	AddedBy *uint `json:"added_by"`
}

// PlaylistMarkerRow is a marker of a playlist with what playing it needs from its scene. Only
// markers of scenes neither trashed nor deleted are returned.
type PlaylistMarkerRow struct {
	Position      int
	AddedAt       time.Time
	AddedBy       *uint
	MarkerID      uint
	MarkerUserID  uint
	SceneID       uint
	Timestamp     int
	EndTimestamp  *int
	Label         string
	Color         string
	ThumbnailPath string
	// AnimatedThumbnailPath is the animated clip of the marker ("" when none)
	AnimatedThumbnailPath string
	UpdatedAt             time.Time
	SceneTitle            string
	SceneDuration         int
}

// PlaylistMarkerStats sums up the playable markers of a marker playlist.
type PlaylistMarkerStats struct {
	MarkerCount   int64
	SceneCount    int64
	TotalDuration int64
}

// PlaylistSceneStats sums up a scene playlist: SceneCount counts its rows, TotalDuration sums
// the durations of its scenes that are not deleted.
type PlaylistSceneStats struct {
	SceneCount    int64
	TotalDuration int64
}

// PlaylistThumbnailRef is a scene picked as a thumbnail of a scene playlist card.
type PlaylistThumbnailRef struct {
	ID            uint
	ThumbnailPath string
}

// PlaylistLikeInfo is the like count of a playlist and whether a given user likes it.
type PlaylistLikeInfo struct {
	LikeCount int64
	IsLiked   bool
}

type PlaylistTag struct {
	PlaylistID uint `gorm:"not null" json:"playlist_id"`
	TagID      uint `gorm:"not null" json:"tag_id"`

	Tag Tag `gorm:"foreignKey:TagID" json:"tag,omitempty"`
}

type PlaylistLike struct {
	UserID     uint      `gorm:"not null" json:"user_id"`
	PlaylistID uint      `gorm:"not null" json:"playlist_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type PlaylistProgress struct {
	UserID      uint  `gorm:"not null" json:"user_id"`
	PlaylistID  uint  `gorm:"not null" json:"playlist_id"`
	LastSceneID *uint `json:"last_scene_id"`
	// LastMarkerID is the last marker played, in a marker playlist
	LastMarkerID  *uint     `json:"last_marker_id"`
	LastPositionS float64   `gorm:"not null;default:0" json:"last_position_s"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TableName: the table is playlist_progress (GORM would look for playlist_progresses, which
// made the progress calls fail before migration 096)
func (PlaylistProgress) TableName() string {
	return "playlist_progress"
}

// Playlist list scopes (PlaylistListParams.Owner).
const (
	// PlaylistScopeMine: the viewer's playlists.
	PlaylistScopeMine = "me"
	// PlaylistScopeAll: every playlist the viewer can see (theirs included).
	PlaylistScopeAll = "all"
	// PlaylistScopeLiked: the playlists the viewer liked and still can see.
	PlaylistScopeLiked = "liked"
	// PlaylistScopeShared: other users' playlists the viewer can see that are shared with an
	// audience narrower than the instance, or with the viewer by name, plus the instance-public
	// ones of the users the viewer follows or is friends with.
	PlaylistScopeShared = "shared"
	// PlaylistScopePublic: the instance-public playlists.
	PlaylistScopePublic = "public"
	// PlaylistScopeUser: the playlists of OwnerID the viewer can see.
	PlaylistScopeUser = "user"
	// PlaylistScopeCollab: the playlists the viewer collaborates on (accepted invitations,
	// docs/COLLABORATIVE_PLAYLISTS.md).
	PlaylistScopeCollab = "collab"
	// PlaylistScopeEditable: the playlists whose items the viewer may change: their own (with
	// CanEditOwn) and those they collaborate on (with CanCollaborate), smart ones excluded.
	PlaylistScopeEditable = "editable"
)

// PlaylistListParams holds query params for listing playlists
type PlaylistListParams struct {
	UserID uint
	// Owner is the scope (PlaylistScope*, "" = all)
	Owner string
	// OwnerID is the user listed by PlaylistScopeUser
	OwnerID uint
	// CanViewOthers: the viewer may see other users' playlists (playlists:view_public);
	// without it every scope only holds the viewer's own playlists
	CanViewOthers bool
	// CanEditOwn (playlists:edit) and CanCollaborate (playlists:collaborate) choose what the
	// editable scope holds
	CanEditOwn     bool
	CanCollaborate bool
	Visibility     string // a PlaylistVisibility* value, or "" (all)
	Kind           string // PlaylistKindScenes, PlaylistKindMarkers, or "" (all)
	TagIDs         []uint
	Search         string // name ILIKE search
	Sort           string
	Page           int
	Limit          int
}
