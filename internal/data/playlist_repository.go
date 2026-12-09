package data

type PlaylistRepository interface {
	// CRUD
	Create(playlist *Playlist) error
	GetByUUID(uuid string) (*Playlist, error)
	GetByID(id uint) (*Playlist, error)
	Update(playlist *Playlist) error
	Delete(id uint) error

	// Listing
	List(params PlaylistListParams) ([]Playlist, int64, error)

	// Sharing (docs/PLAYLISTS.md)
	// VisibleTo returns, among the given playlists, those whose audience the viewer is in or
	// that are explicitly shared with them (PlaylistOthersVisibleSQL). It does not look at the
	// owner nor at the viewer's permissions: the caller does. Missing ids are not visible.
	VisibleTo(viewerID uint, playlistIDs []uint) (map[uint]bool, error)
	// ListUserShares returns the users a playlist is explicitly shared with, by username.
	ListUserShares(playlistID uint) ([]PlaylistShareUser, error)
	// SetUserShares replaces the explicit shares of a playlist.
	SetUserShares(playlistID uint, userIDs []uint) error
	// Duplicate creates dst (its owner, name, kind...) with the tags of the source playlist and
	// its items, in one transaction: the scenes of a scene playlist that are neither trashed
	// nor deleted (in order), or the given markers of a marker playlist (in that order).
	Duplicate(sourceID uint, dst *Playlist, markerIDs []uint) error

	// Scenes. Every change of the items bumps playlists.items_version (and locks the playlist
	// row while it runs); a change given an expectedVersion fails with
	// ErrPlaylistVersionConflict when the items changed since (nil: no check).
	// AddScenes appends the scenes, added by addedBy (0: unknown).
	AddScenes(playlistID uint, sceneIDs []uint, addedBy uint) error
	RemoveScene(playlistID uint, sceneID uint) error
	RemoveScenes(playlistID uint, sceneIDs []uint, expectedVersion *int64) error
	ReorderScenes(playlistID uint, sceneIDs []uint, expectedVersion *int64) error
	GetPlaylistScenes(playlistID uint) ([]PlaylistScene, error)
	GetMaxPosition(playlistID uint) (int, error)

	// Tags
	GetPlaylistTags(playlistID uint) ([]Tag, error)
	SetPlaylistTags(playlistID uint, tagIDs []uint) error

	// Likes
	ToggleLike(userID uint, playlistID uint) (bool, error)
	GetLikeStatus(userID uint, playlistID uint) (bool, error)
	GetLikeCount(playlistID uint) (int64, error)

	// Progress
	GetProgress(userID uint, playlistID uint) (*PlaylistProgress, error)
	// UpsertProgress records the last item played: a scene, or a marker (markerID, in a
	// marker playlist) with its scene.
	UpsertProgress(userID uint, playlistID uint, sceneID uint, markerID *uint, positionS float64) error

	// Card data of several playlists at once (list and detail views). Each map holds an entry
	// only for the playlists that have something: a missing one is zero (or empty).
	//
	// GetSceneStatsMultiple counts the rows of scene playlists and sums the durations of their
	// scenes that are not deleted.
	GetSceneStatsMultiple(playlistIDs []uint) (map[uint]PlaylistSceneStats, error)
	// GetThumbnailScenesMultiple returns, per scene playlist, its first scenes by position that
	// are not deleted and have a thumbnail, at most limit of them.
	GetThumbnailScenesMultiple(playlistIDs []uint, limit int) (map[uint][]PlaylistThumbnailRef, error)
	// GetPlaylistTagsMultiple returns the tags of each playlist, by name.
	GetPlaylistTagsMultiple(playlistIDs []uint) (map[uint][]Tag, error)
	// GetLikeInfoMultiple returns the like count of each playlist and whether userID likes it.
	GetLikeInfoMultiple(userID uint, playlistIDs []uint) (map[uint]PlaylistLikeInfo, error)

	// Markers (marker playlists, see playlist_marker_repository.go)
	// AddMarkers appends the markers not already in the playlist, in the given order, and
	// returns how many were added. It fails with an error for which IsPlaylistFull is true
	// when the playlist would hold more than maxItems markers (0 = no limit); nothing is
	// added then. addedBy is the user adding them (0: unknown).
	AddMarkers(playlistID uint, markerIDs []uint, maxItems int, addedBy uint) (int, error)
	// RemoveMarkers removes markers from the playlist and returns how many were removed
	// (expectedVersion: see the scenes).
	RemoveMarkers(playlistID uint, markerIDs []uint, expectedVersion *int64) (int64, error)
	// ReorderMarkers gives the listed markers the positions 0..n-1, in the given order.
	ReorderMarkers(playlistID uint, markerIDs []uint, expectedVersion *int64) error
	// GetPlaylistMarkers returns the playable markers (scene neither trashed nor deleted), by
	// position.
	GetPlaylistMarkers(playlistID uint) ([]PlaylistMarkerRow, error)
	// HasMarker reports whether the marker is in the playlist and returns its scene.
	HasMarker(playlistID uint, markerID uint) (bool, uint, error)
	// GetMarkerStatsMultiple counts, per marker playlist, the playable markers, their scenes,
	// and sums their play length (defaultDuration seconds for a marker without an end, see
	// docs/MARKER_PLAYLISTS.md). A playlist without playable markers has no entry.
	GetMarkerStatsMultiple(playlistIDs []uint, defaultDuration int) (map[uint]PlaylistMarkerStats, error)
	// GetThumbnailMarkersMultiple returns, per marker playlist, its first playable markers
	// having a thumbnail, by position, at most limit of them.
	GetThumbnailMarkersMultiple(playlistIDs []uint, limit int) (map[uint][]MarkerThumbnailRef, error)
	// FilterVisibleMarkerIDs keeps, in order and without duplicates, the markers the user sees
	// (VisibleMarkersSQL) whose scene is neither trashed nor deleted.
	FilterVisibleMarkerIDs(userID uint, markerIDs []uint) ([]uint, error)
	// ResolveVisibleMarkerIDs returns the markers the user sees matching a marker listing
	// (label = "" for every label; opts as GET /markers/all) whose scene is neither trashed
	// nor deleted, in the listing order, at most limit of them.
	ResolveVisibleMarkerIDs(userID uint, label string, opts MarkerListOptions, limit int) ([]uint, error)

	// Collaborators (docs/COLLABORATIVE_PLAYLISTS.md, playlist_collab_repository.go)
	// GetCollaborator returns the collaborator row of a user (any status), nil when none.
	GetCollaborator(playlistID, userID uint) (*PlaylistCollaborator, error)
	// ListCollaborators returns the collaborators of each playlist (both statuses): accepted
	// first, managers before editors, then by when they joined.
	ListCollaborators(playlistIDs []uint) (map[uint][]PlaylistCollaboratorRow, error)
	// CountCollaborators counts the collaborators of a playlist, pending invitations included.
	CountCollaborators(playlistID uint) (int64, error)
	// CreateCollaborator inserts an invitation (or a collaborator); ErrPlaylistCollaboratorExists
	// when the user already has a row.
	CreateCollaborator(c *PlaylistCollaborator) error
	// AcceptCollaborator turns a pending invitation into a collaborator (false: none pending).
	AcceptCollaborator(playlistID, userID uint) (bool, error)
	// SetCollaboratorRole changes the role of a collaborator (false: no such collaborator).
	SetCollaboratorRole(playlistID, userID uint, role string) (bool, error)
	// DeleteCollaborator removes a collaborator or an invitation (false: none).
	DeleteCollaborator(playlistID, userID uint) (bool, error)
	// ListInvitations returns the pending invitations of a user, newest first.
	ListInvitations(userID uint) ([]PlaylistInvitationRow, error)
	// CountInvitations counts the pending invitations of a user.
	CountInvitations(userID uint) (int64, error)
	// MemberIDs returns the owner and the accepted collaborators of a playlist.
	MemberIDs(playlistID uint) ([]uint, error)
	// PlaylistUsers returns the name and avatar of users (missing ids are left out).
	PlaylistUsers(userIDs []uint) (map[uint]PlaylistUser, error)
}
