package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// PlaylistOwnerResponse represents the owner of a playlist
type PlaylistOwnerResponse struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// PlaylistTagResponse represents a tag on a playlist
type PlaylistTagResponse struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// PlaylistThumbnailSceneResponse represents a scene thumbnail in the playlist grid
type PlaylistThumbnailSceneResponse struct {
	ID            uint   `json:"id"`
	ThumbnailPath string `json:"thumbnail_path"`
}

// PlaylistThumbnailMarkerResponse is a marker thumbnail of a marker playlist card
// (/marker-thumbnails/:id?v=version)
type PlaylistThumbnailMarkerResponse struct {
	ID      uint  `json:"id"`
	Version int64 `json:"version"`
}

// PlaylistListItemResponse is the API response for a playlist list item
type PlaylistListItemResponse struct {
	UUID            string                           `json:"uuid"`
	Name            string                           `json:"name"`
	Description     *string                          `json:"description"`
	Visibility      string                           `json:"visibility"`
	Kind            string                           `json:"kind"`
	SceneCount      int64                            `json:"scene_count"`
	MarkerCount     int64                            `json:"marker_count"`
	TotalDuration   int64                            `json:"total_duration"`
	Owner           PlaylistOwnerResponse            `json:"owner"`
	Tags            []PlaylistTagResponse            `json:"tags"`
	ThumbnailScenes []PlaylistThumbnailSceneResponse `json:"thumbnail_scenes"`
	// ThumbnailMarkers: marker playlists (thumbnail_scenes is empty then)
	ThumbnailMarkers []PlaylistThumbnailMarkerResponse `json:"thumbnail_markers"`
	IsLiked          bool                              `json:"is_liked"`
	LikeCount        int64                             `json:"like_count"`
	CreatedAt        time.Time                         `json:"created_at"`
	UpdatedAt        time.Time                         `json:"updated_at"`
	// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): the accepted collaborators,
	// the viewer's role (owner, manager, editor, or "") and the items version
	Collaborators []core.PlaylistCollaboratorInfo `json:"collaborators"`
	MyRole        string                          `json:"my_role"`
	ItemsVersion  int64                           `json:"items_version"`
}

// PlaylistSceneEntryResponse is the API response for a scene in a playlist
type PlaylistSceneEntryResponse struct {
	Position int           `json:"position"`
	Scene    SceneListItem `json:"scene"`
	AddedAt  time.Time     `json:"added_at"`
	// AddedBy is who added the scene (collaborative playlists)
	AddedBy *core.PlaylistUserInfo `json:"added_by"`
}

// PlaylistResumeResponse is the API response for playlist resume info
type PlaylistResumeResponse struct {
	SceneID   *uint   `json:"scene_id"`
	MarkerID  *uint   `json:"marker_id"`
	PositionS float64 `json:"position_s"`
}

// PlaylistDetailResponse is the API response for a full playlist detail: scenes for a scene
// playlist, markers for a marker playlist (the other list is empty)
type PlaylistDetailResponse struct {
	PlaylistListItemResponse
	Scenes  []PlaylistSceneEntryResponse `json:"scenes"`
	Markers []core.PlaylistMarkerEntry   `json:"markers"`
	// MarkerDefaultDuration is the play length of a marker without an end (seconds)
	MarkerDefaultDuration int                     `json:"marker_default_duration"`
	Resume                *PlaylistResumeResponse `json:"resume"`
	// SharedWith: the friends the playlist is explicitly shared with, only sent to its owner
	SharedWith []PlaylistShareUserResponse `json:"shared_with,omitempty"`
	// Smart: the rules of a smart playlist (its scenes are resolved for the viewer)
	Smart *core.SmartPlaylistInfo `json:"smart,omitempty"`
	// WatchedSceneIDs: the scenes of the playlist (of its markers) the viewer watched to the end
	WatchedSceneIDs []uint `json:"watched_scene_ids"`
	// Access: what the viewer may do (docs/COLLABORATIVE_PLAYLISTS.md)
	Access core.PlaylistAccess `json:"access"`
	// AllCollaborators: every collaborator with the pending invitations (owner and managers)
	AllCollaborators []core.PlaylistCollaboratorInfo `json:"all_collaborators,omitempty"`
	// Invitation: the viewer's pending invitation to collaborate on the playlist
	Invitation *core.PlaylistCollaboratorInfo `json:"invitation,omitempty"`
}

// NewPlaylistListItemResponse converts a service PlaylistListItem to an API response
func NewPlaylistListItemResponse(item core.PlaylistListItem) PlaylistListItemResponse {
	tags := make([]PlaylistTagResponse, len(item.Tags))
	for i, t := range item.Tags {
		tags[i] = PlaylistTagResponse{
			ID:    t.ID,
			Name:  t.Name,
			Color: t.Color,
		}
	}

	thumbnails := make([]PlaylistThumbnailSceneResponse, len(item.ThumbnailScenes))
	for i, ts := range item.ThumbnailScenes {
		thumbnails[i] = PlaylistThumbnailSceneResponse{
			ID:            ts.ID,
			ThumbnailPath: ts.ThumbnailPath,
		}
	}

	thumbnailMarkers := make([]PlaylistThumbnailMarkerResponse, len(item.ThumbnailMarkers))
	for i, tm := range item.ThumbnailMarkers {
		thumbnailMarkers[i] = PlaylistThumbnailMarkerResponse{ID: tm.ID, Version: tm.Version}
	}

	kind := item.Kind
	if kind == "" {
		kind = "scenes"
	}
	collaborators := item.Collaborators
	if collaborators == nil {
		collaborators = []core.PlaylistCollaboratorInfo{}
	}

	return PlaylistListItemResponse{
		UUID:          item.UUID,
		Name:          item.Name,
		Description:   item.Description,
		Visibility:    item.Visibility,
		Kind:          kind,
		SceneCount:    item.SceneCount,
		MarkerCount:   item.MarkerCount,
		TotalDuration: item.TotalDuration,
		Owner: PlaylistOwnerResponse{
			ID:       item.Owner.ID,
			Username: item.Owner.Username,
		},
		Tags:             tags,
		ThumbnailScenes:  thumbnails,
		ThumbnailMarkers: thumbnailMarkers,
		IsLiked:          item.IsLiked,
		LikeCount:        item.LikeCount,
		CreatedAt:        item.CreatedAt,
		UpdatedAt:        item.UpdatedAt,
		Collaborators:    collaborators,
		MyRole:           item.MyRole,
		ItemsVersion:     item.ItemsVersion,
	}
}

// NewPlaylistListResponse converts a slice of service PlaylistListItems to API responses
func NewPlaylistListResponse(items []core.PlaylistListItem) []PlaylistListItemResponse {
	result := make([]PlaylistListItemResponse, len(items))
	for i, item := range items {
		result[i] = NewPlaylistListItemResponse(item)
	}
	return result
}

// NewPlaylistDetailResponse converts a service PlaylistDetail to an API response
func NewPlaylistDetailResponse(detail *core.PlaylistDetail, vis FileVisibility) PlaylistDetailResponse {
	scenes := make([]PlaylistSceneEntryResponse, len(detail.Scenes))
	for i, entry := range detail.Scenes {
		item := ToSceneListItemWithFields(entry.Scene, SceneModelFields, vis)
		// Actor names from the scene row (kept in sync with the scene's actors): the list view
		// of the playlist page shows them, without a query per scene
		if len(entry.Scene.Actors) > 0 {
			item.Actors = []string(entry.Scene.Actors)
		}
		scenes[i] = PlaylistSceneEntryResponse{
			Position: entry.Position,
			Scene:    item,
			AddedAt:  entry.AddedAt,
			AddedBy:  entry.AddedBy,
		}
	}

	var resume *PlaylistResumeResponse
	if detail.Resume != nil {
		resume = &PlaylistResumeResponse{
			SceneID:   detail.Resume.SceneID,
			MarkerID:  detail.Resume.MarkerID,
			PositionS: detail.Resume.PositionS,
		}
	}

	var sharedWith []PlaylistShareUserResponse
	if detail.SharedWith != nil {
		sharedWith = NewPlaylistShareUsers(detail.SharedWith)
	}

	markers := detail.Markers
	if markers == nil {
		markers = []core.PlaylistMarkerEntry{}
	}

	return PlaylistDetailResponse{
		PlaylistListItemResponse: NewPlaylistListItemResponse(detail.PlaylistListItem),
		Scenes:                   scenes,
		Markers:                  markers,
		MarkerDefaultDuration:    detail.MarkerDefaultDuration,
		Resume:                   resume,
		SharedWith:               sharedWith,
		Smart:                    detail.Smart,
		WatchedSceneIDs:          []uint{},
		Access:                   detail.Access,
		AllCollaborators:         detail.AllCollaborators,
		Invitation:               detail.Invitation,
	}
}

// PlaylistShareUserResponse is a friend a playlist is explicitly shared with
type PlaylistShareUserResponse struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// NewPlaylistShareUsers converts the explicit shares of a playlist ([] when none)
func NewPlaylistShareUsers(users []data.PlaylistShareUser) []PlaylistShareUserResponse {
	out := make([]PlaylistShareUserResponse, len(users))
	for i, u := range users {
		out[i] = PlaylistShareUserResponse{ID: u.ID, Username: u.Username}
	}
	return out
}

// SmartPreviewResponse is what rules being edited give for the viewer: the number of scenes the
// playlist would list, the matches before the limit and the first scenes (redacted).
type SmartPreviewResponse struct {
	Count        int64           `json:"count"`
	TotalMatches int64           `json:"total_matches"`
	Unavailable  string          `json:"unavailable,omitempty"`
	MaxItems     int             `json:"max_items"`
	Scenes       []SceneListItem `json:"scenes"`
}

// NewSmartPreviewResponse converts a smart playlist preview with the viewer's file visibility
func NewSmartPreviewResponse(p *core.SmartPreview, vis FileVisibility) SmartPreviewResponse {
	scenes := make([]SceneListItem, len(p.Scenes))
	for i, sc := range p.Scenes {
		scenes[i] = ToSceneListItemWithFields(sc, SceneModelFields, vis)
	}
	return SmartPreviewResponse{Count: p.Count, TotalMatches: p.TotalMatches, Unavailable: p.Unavailable, MaxItems: p.MaxItems, Scenes: scenes}
}
