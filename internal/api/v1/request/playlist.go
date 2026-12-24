package request

import "goonhub/internal/data"

type CreatePlaylistRequest struct {
	Name        string  `json:"name" binding:"required"`
	Description *string `json:"description,omitempty"`
	Visibility  string  `json:"visibility,omitempty"`
	// Kind is "scenes" (default), "markers" or "smart", fixed at creation
	Kind string `json:"kind,omitempty"`
	// Smart: the rules of a smart playlist (kind "smart" only)
	Smart     *SmartPlaylistRulesRequest `json:"smart,omitempty"`
	TagIDs    []uint                     `json:"tag_ids,omitempty"`
	SceneIDs  []uint                     `json:"scene_ids,omitempty"`
	MarkerIDs []uint                     `json:"marker_ids,omitempty"`
}

type UpdatePlaylistRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Visibility  *string `json:"visibility,omitempty"`
}

type AddPlaylistScenesRequest struct {
	SceneIDs []uint `json:"scene_ids" binding:"required"`
}

// RemovePlaylistScenesRequest: expected_version is the items version the removal was made on
// (absent: no check; docs/COLLABORATIVE_PLAYLISTS.md)
type RemovePlaylistScenesRequest struct {
	SceneIDs        []uint `json:"scene_ids" binding:"required"`
	ExpectedVersion *int64 `json:"expected_version,omitempty"`
}

// ReorderPlaylistScenesRequest: expected_version as RemovePlaylistScenesRequest
type ReorderPlaylistScenesRequest struct {
	SceneIDs        []uint `json:"scene_ids" binding:"required"`
	ExpectedVersion *int64 `json:"expected_version,omitempty"`
}

type SetPlaylistTagsRequest struct {
	TagIDs []uint `json:"tag_ids"`
}

// UpdatePlaylistProgressRequest: scene_id for a scene playlist, marker_id for a marker
// playlist (its scene is stored).
type UpdatePlaylistProgressRequest struct {
	SceneID   uint    `json:"scene_id"`
	MarkerID  *uint   `json:"marker_id,omitempty"`
	PositionS float64 `json:"position_s"`
}

// PlaylistMarkerIDsRequest: expected_version (remove, reorder) is the items version the
// change was made on (absent: no check)
type PlaylistMarkerIDsRequest struct {
	MarkerIDs       []uint `json:"marker_ids" binding:"required"`
	ExpectedVersion *int64 `json:"expected_version,omitempty"`
}

// InvitePlaylistCollaboratorRequest invites a user to collaborate on a playlist (role editor,
// the default, or manager)
type InvitePlaylistCollaboratorRequest struct {
	UserID uint   `json:"user_id" binding:"required"`
	Role   string `json:"role,omitempty"`
}

// SetPlaylistCollaboratorRoleRequest changes the role of a collaborator
type SetPlaylistCollaboratorRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

// AddPlaylistMarkersFromFilterRequest selects markers like the marker pages: label for a label
// page, else the listing of GET /markers/all (same values as its query parameters, lists
// comma-separated).
type AddPlaylistMarkersFromFilterRequest struct {
	Label      string `json:"label"`
	Labels     string `json:"labels"`
	Tags       string `json:"tags"`
	Actors     string `json:"actors"`
	Studio     string `json:"studio"`
	MarkerTags string `json:"marker_tags"`
	RangesOnly bool   `json:"ranges_only"`
	Sort       string `json:"sort"`
	Seed       int64  `json:"seed"`
}

// SetPlaylistSharesRequest replaces the friends a playlist is explicitly shared with ([] clears
// them).
type SetPlaylistSharesRequest struct {
	UserIDs []uint `json:"user_ids" binding:"required"`
}

// SmartPlaylistRulesRequest are the rules of a smart playlist (docs/SMART_PLAYLISTS.md): the
// criteria of a saved search (same JSON as saved_searches.filters, sort included) and the most
// scenes it lists (absent or 0: the server maximum).
type SmartPlaylistRulesRequest struct {
	Filters data.Filters `json:"filters"`
	Limit   *int         `json:"limit,omitempty"`
}

// UpdateSmartPlaylistRequest replaces the rules of a smart playlist; reshuffle draws a new
// order for the random sort.
type UpdateSmartPlaylistRequest struct {
	SmartPlaylistRulesRequest
	Reshuffle bool `json:"reshuffle,omitempty"`
}

// PreviewSmartPlaylistRequest resolves rules being edited: the first count scenes (default 24)
// with the given seed of the random sort (0: any).
type PreviewSmartPlaylistRequest struct {
	SmartPlaylistRulesRequest
	Seed  int64 `json:"seed,omitempty"`
	Count int   `json:"count,omitempty"`
}
