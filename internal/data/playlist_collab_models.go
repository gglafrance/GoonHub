package data

import (
	"errors"
	"time"
)

// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md, migration 134): users invited by
// the owner (or a manager) edit a playlist with them.

// Collaborator roles: an editor changes the items (add, remove, reorder); a manager also
// changes the name, description and tags, and invites or removes editors.
const (
	PlaylistRoleEditor  = "editor"
	PlaylistRoleManager = "manager"
	// PlaylistRoleOwner is not stored: the owner of the playlist (playlists.user_id)
	PlaylistRoleOwner = "owner"
)

// Collaborator statuses: invited and not answered yet, or member of the playlist.
const (
	PlaylistCollaboratorPending  = "pending"
	PlaylistCollaboratorAccepted = "accepted"
)

// ValidPlaylistCollaboratorRole reports whether role is a collaborator role.
func ValidPlaylistCollaboratorRole(role string) bool {
	return role == PlaylistRoleEditor || role == PlaylistRoleManager
}

// PlaylistCollaborator is a user invited to edit a playlist (pending) or editing it (accepted).
type PlaylistCollaborator struct {
	PlaylistID uint       `gorm:"primaryKey;autoIncrement:false"`
	UserID     uint       `gorm:"primaryKey;autoIncrement:false"`
	Role       string     `gorm:"size:10;not null;default:'editor'"`
	Status     string     `gorm:"size:10;not null;default:'pending'"`
	InvitedBy  *uint      `gorm:"column:invited_by"`
	CreatedAt  time.Time  `gorm:"not null;default:now()"`
	AcceptedAt *time.Time `gorm:"column:accepted_at"`
}

func (PlaylistCollaborator) TableName() string { return "playlist_collaborators" }

// PlaylistCollaboratorRow is a collaborator of a playlist with what the UI shows of them.
type PlaylistCollaboratorRow struct {
	PlaylistID    uint       `gorm:"column:playlist_id"`
	UserID        uint       `gorm:"column:user_id"`
	Username      string     `gorm:"column:username"`
	DisplayName   string     `gorm:"column:display_name"`
	AvatarVersion int64      `gorm:"column:avatar_version"`
	Role          string     `gorm:"column:role"`
	Status        string     `gorm:"column:status"`
	InvitedBy     *uint      `gorm:"column:invited_by"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	AcceptedAt    *time.Time `gorm:"column:accepted_at"`
}

// PlaylistInvitationRow is a pending invitation of a user, with its playlist and who sent it.
type PlaylistInvitationRow struct {
	PlaylistID           uint      `gorm:"column:playlist_id"`
	PlaylistUUID         string    `gorm:"column:playlist_uuid"`
	PlaylistName         string    `gorm:"column:playlist_name"`
	PlaylistKind         string    `gorm:"column:playlist_kind"`
	OwnerID              uint      `gorm:"column:owner_id"`
	OwnerUsername        string    `gorm:"column:owner_username"`
	InvitedBy            *uint     `gorm:"column:invited_by"`
	InviterUsername      string    `gorm:"column:inviter_username"`
	InviterDisplayName   string    `gorm:"column:inviter_display_name"`
	InviterAvatarVersion int64     `gorm:"column:inviter_avatar_version"`
	Role                 string    `gorm:"column:role"`
	CreatedAt            time.Time `gorm:"column:created_at"`
}

// PlaylistUser is a user shown on a playlist (owner, collaborator, who added an item).
type PlaylistUser struct {
	ID            uint   `gorm:"column:id"`
	Username      string `gorm:"column:username"`
	DisplayName   string `gorm:"column:display_name"`
	AvatarVersion int64  `gorm:"column:avatar_version"`
}

// ErrPlaylistVersionConflict is returned by the item changes made on an expected items version
// when the items changed since (someone else edited the playlist).
var ErrPlaylistVersionConflict = errors.New("playlist items changed since the given version")

// ErrPlaylistCollaboratorExists is returned when inviting a user who already is a collaborator
// (pending or accepted).
var ErrPlaylistCollaboratorExists = errors.New("user already is a collaborator of the playlist")
