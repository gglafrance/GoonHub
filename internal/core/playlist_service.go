package core

import (
	"errors"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
)

// Defaults of the marker playlist settings (config playlists.*) when they are not set.
const (
	defaultPlaylistMarkerDuration = 30
	// maxPlaylistMarkerResolve bounds the markers a filter adds when the playlists have no
	// size limit (playlists.max_markers = 0)
	maxPlaylistMarkerResolve = 10000
)

// PlaylistService handles playlist business logic. Who sees a playlist: docs/PLAYLISTS.md.
type PlaylistService struct {
	repo      data.PlaylistRepository
	sceneRepo data.SceneRepository
	tagRepo   data.TagRepository
	// social tells who the friends of an owner are (explicit shares)
	social data.SocialRepository
	// searcher resolves the smart playlists (SetSmartSearcher)
	searcher SmartPlaylistSearcher
	// smartMax is the default cap of the smart playlists (playlists.smart_max_items), used when
	// the admin setting is not set (SmartLimits)
	smartMax int
	// appSettings holds the admin cap of the smart playlists (SetAppSettings, nil: none)
	appSettings SmartMaxItemsSettings
	logger      *zap.Logger
	// maxMarkers is the size limit of a marker playlist (0 = none)
	maxMarkers int
	// markerDefaultDuration is the play length of a marker without an end, in seconds
	markerDefaultDuration int
	// activity records the playlists shared and their new items for the friends feed (nil:
	// not recorded)
	activity *ActivityService
	// Collaborative playlists (SetCollaboration, docs/COLLABORATIVE_PLAYLISTS.md): the privacy
	// settings and permissions of the invitees, the live events, the most collaborators of a
	// playlist (0 = none)
	privacy          PlaylistPrivacyChecker
	perms            PlaylistPermissionChecker
	events           PlaylistEventPublisher
	maxCollaborators int
}

// SetActivity wires the friends activity feed (docs/ACTIVITY_FEED.md).
func (s *PlaylistService) SetActivity(a *ActivityService) { s.activity = a }

// NewPlaylistService creates a new PlaylistService
func NewPlaylistService(repo data.PlaylistRepository, sceneRepo data.SceneRepository, tagRepo data.TagRepository, social data.SocialRepository, cfg config.PlaylistsConfig, logger *zap.Logger) *PlaylistService {
	maxMarkers := cfg.MaxMarkers
	if maxMarkers < 0 {
		maxMarkers = 0
	}
	defaultDuration := cfg.MarkerDefaultDuration
	if defaultDuration <= 0 {
		defaultDuration = defaultPlaylistMarkerDuration
	}
	return &PlaylistService{
		repo:                  repo,
		sceneRepo:             sceneRepo,
		tagRepo:               tagRepo,
		social:                social,
		smartMax:              cfg.SmartMaxItems,
		logger:                logger,
		maxMarkers:            maxMarkers,
		markerDefaultDuration: defaultDuration,
		maxCollaborators:      max(cfg.MaxCollaborators, 0),
	}
}

// CreatePlaylistInput holds input for creating a playlist
type CreatePlaylistInput struct {
	Name        string
	Description *string
	// Visibility is a data.PlaylistVisibility* value ("" = private)
	Visibility string
	// Kind is data.PlaylistKindScenes (default), data.PlaylistKindMarkers or
	// data.PlaylistKindSmart (Smart then holds its rules)
	Kind      string
	Smart     *SmartRulesInput
	TagIDs    []uint
	SceneIDs  []uint
	MarkerIDs []uint
}

// UpdatePlaylistInput holds input for updating a playlist
type UpdatePlaylistInput struct {
	Name        *string
	Description *string
	Visibility  *string
}

// PlaylistOwner contains owner info for responses
type PlaylistOwner struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// PlaylistThumbnailScene contains minimal scene info for thumbnail grid
type PlaylistThumbnailScene struct {
	ID            uint   `json:"id"`
	ThumbnailPath string `json:"thumbnail_path"`
}

// PlaylistThumbnailMarker is a marker thumbnail of a marker playlist card; Version is the
// thumbnail version (data.MarkerThumbnailVersion) appended to its URL.
type PlaylistThumbnailMarker struct {
	ID      uint  `json:"id"`
	Version int64 `json:"version"`
}

// PlaylistTagInfo contains tag info for responses
type PlaylistTagInfo struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// PlaylistListItem is an enriched playlist for list views
type PlaylistListItem struct {
	UUID            string                   `json:"uuid"`
	Name            string                   `json:"name"`
	Description     *string                  `json:"description"`
	Visibility      string                   `json:"visibility"`
	Kind            string                   `json:"kind"`
	SceneCount      int64                    `json:"scene_count"`
	MarkerCount     int64                    `json:"marker_count"`
	TotalDuration   int64                    `json:"total_duration"`
	Owner           PlaylistOwner            `json:"owner"`
	Tags            []PlaylistTagInfo        `json:"tags"`
	ThumbnailScenes []PlaylistThumbnailScene `json:"thumbnail_scenes"`
	// ThumbnailMarkers are the thumbnails of a marker playlist (ThumbnailScenes stays empty)
	ThumbnailMarkers []PlaylistThumbnailMarker `json:"thumbnail_markers"`
	IsLiked          bool                      `json:"is_liked"`
	LikeCount        int64                     `json:"like_count"`
	CreatedAt        time.Time                 `json:"created_at"`
	UpdatedAt        time.Time                 `json:"updated_at"`
	// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): the accepted collaborators,
	// the viewer's role ("owner", "manager", "editor" or "") and the items version
	Collaborators []PlaylistCollaboratorInfo `json:"collaborators"`
	MyRole        string                     `json:"my_role"`
	ItemsVersion  int64                      `json:"items_version"`
}

// PlaylistSceneEntry is a scene entry within a playlist
type PlaylistSceneEntry struct {
	Position int        `json:"position"`
	Scene    data.Scene `json:"scene"`
	AddedAt  time.Time  `json:"added_at"`
	// AddedBy is who added the scene (the owner for the items added before migration 134)
	AddedBy *PlaylistUserInfo `json:"added_by"`
}

// PlaylistResume holds resume position info
type PlaylistResume struct {
	SceneID *uint `json:"scene_id"`
	// MarkerID is the last marker played, in a marker playlist
	MarkerID  *uint   `json:"marker_id"`
	PositionS float64 `json:"position_s"`
}

// PlaylistDetail extends PlaylistListItem with its items (scenes or markers, by kind) and
// resume info
type PlaylistDetail struct {
	PlaylistListItem
	// SharedWith are the friends the playlist is explicitly shared with (owner only, nil for
	// the other viewers)
	SharedWith []data.PlaylistShareUser `json:"shared_with,omitempty"`
	Scenes     []PlaylistSceneEntry     `json:"scenes"`
	Markers    []PlaylistMarkerEntry    `json:"markers"`
	// MarkerDefaultDuration is the play length of a marker without an end (marker playlists)
	MarkerDefaultDuration int             `json:"marker_default_duration"`
	Resume                *PlaylistResume `json:"resume"`
	// Smart: the rules of a smart playlist (its Scenes are resolved for the viewer)
	Smart *SmartPlaylistInfo `json:"smart,omitempty"`
	// Access: what the viewer may do (role, edit items, manage, invite)
	Access PlaylistAccess `json:"access"`
	// AllCollaborators: the collaborators with the pending invitations, for the owner and the
	// managers (nil for the others: Collaborators lists the accepted ones)
	AllCollaborators []PlaylistCollaboratorInfo `json:"all_collaborators,omitempty"`
	// Invitation: the viewer's pending invitation to collaborate on it
	Invitation *PlaylistCollaboratorInfo `json:"invitation,omitempty"`
}

func validateVisibility(v string) error {
	if v != "" && !data.ValidPlaylistVisibility(v) {
		return apperrors.ErrPlaylistInvalidVisibility
	}
	return nil
}

// checkVisibilityAllowed checks that the viewer may set a playlist's visibility from current
// to next ("" = private): public to the instance needs playlists:publish, an audience of
// friends, mutuals or followers needs playlists:share. Keeping the current value, or making it
// private, is always allowed (a playlist published before stays public until changed).
func checkVisibilityAllowed(viewer *UserAccess, current, next string) error {
	if next == "" {
		next = data.PlaylistVisibilityPrivate
	}
	if next == current || next == data.PlaylistVisibilityPrivate {
		return nil
	}
	if next == data.PlaylistVisibilityPublic {
		if !viewer.Has(PermPlaylistsPublish) {
			return apperrors.ErrPlaylistPublishForbidden
		}
		return nil
	}
	if !viewer.Has(PermPlaylistsShare) {
		return apperrors.ErrPlaylistShareForbidden
	}
	return nil
}

// viewerID is the user id of a viewer (0 without one).
func viewerID(viewer *UserAccess) uint {
	if viewer == nil {
		return 0
	}
	return viewer.UserID
}

// normalizeKind validates a playlist kind; "" is data.PlaylistKindScenes.
func normalizeKind(kind string) (string, error) {
	switch kind {
	case "", data.PlaylistKindScenes:
		return data.PlaylistKindScenes, nil
	case data.PlaylistKindMarkers:
		return data.PlaylistKindMarkers, nil
	case data.PlaylistKindSmart:
		return data.PlaylistKindSmart, nil
	}
	return "", apperrors.ErrPlaylistInvalidKind
}

// playlistKind is the kind of a playlist (rows created before migration 096 hold scenes).
func playlistKind(p *data.Playlist) string {
	switch p.Kind {
	case data.PlaylistKindMarkers, data.PlaylistKindSmart:
		return p.Kind
	}
	return data.PlaylistKindScenes
}

// canView reports whether the viewer can see the playlist: the owner always; a collaborator or
// a pending invitee (docs/COLLABORATIVE_PLAYLISTS.md); another user with playlists:view_public
// when public, or in its audience, or explicitly shared with (docs/PLAYLISTS.md).
func (s *PlaylistService) canView(viewer *UserAccess, p *data.Playlist) (bool, error) {
	if viewer == nil {
		return false, nil
	}
	if p.UserID == viewer.UserID {
		return true, nil
	}
	if c, err := s.collaboratorOf(viewer.UserID, p); err != nil {
		return false, err
	} else if c != nil {
		return true, nil
	}
	if !viewer.Has(PermPlaylistsPublic) {
		return false, nil
	}
	if p.Visibility == data.PlaylistVisibilityPublic {
		return true, nil
	}
	visible, err := s.repo.VisibleTo(viewer.UserID, []uint{p.ID})
	if err != nil {
		return false, apperrors.NewInternalError("failed to check the playlist audience", err)
	}
	return visible[p.ID], nil
}

// viewablePlaylist loads a playlist the viewer can see (ErrPlaylistForbidden otherwise).
func (s *PlaylistService) viewablePlaylist(viewer *UserAccess, uuid string) (*data.Playlist, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	ok, err := s.canView(viewer, playlist)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperrors.ErrPlaylistForbidden
	}
	return playlist, nil
}

// findPlaylist loads a playlist by UUID with typed errors.
func (s *PlaylistService) findPlaylist(uuid string) (*data.Playlist, error) {
	playlist, err := s.repo.GetByUUID(uuid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrPlaylistNotFound(uuid)
		}
		return nil, apperrors.NewInternalError("failed to find playlist", err)
	}
	return playlist, nil
}

// ownedPlaylistOfKind loads a playlist that the user owns and that holds kind (owner-only
// changes: the rules of a smart playlist).
func (s *PlaylistService) ownedPlaylistOfKind(userID uint, uuid, kind string) (*data.Playlist, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	if playlist.UserID != userID {
		return nil, apperrors.ErrPlaylistForbidden
	}
	if playlistKind(playlist) != kind {
		return nil, apperrors.ErrPlaylistKindMismatch
	}
	return playlist, nil
}

// Create creates a new playlist of the viewer
func (s *PlaylistService) Create(viewer *UserAccess, input CreatePlaylistInput) (*data.Playlist, error) {
	userID := viewerID(viewer)
	if input.Name == "" {
		return nil, apperrors.ErrPlaylistNameRequired
	}
	if len(input.Name) > 255 {
		return nil, apperrors.ErrPlaylistNameTooLong
	}
	if err := validateVisibility(input.Visibility); err != nil {
		return nil, err
	}
	if err := checkVisibilityAllowed(viewer, "", input.Visibility); err != nil {
		return nil, err
	}
	kind, err := normalizeKind(input.Kind)
	if err != nil {
		return nil, err
	}
	if kind == data.PlaylistKindMarkers && len(input.SceneIDs) > 0 {
		return nil, apperrors.ErrPlaylistKindMismatch
	}
	if kind == data.PlaylistKindScenes && len(input.MarkerIDs) > 0 {
		return nil, apperrors.ErrPlaylistKindMismatch
	}
	// Smart playlists: rules, no items (docs/SMART_PLAYLISTS.md)
	var smartFilters *data.Filters
	var smartLimit *int
	if kind == data.PlaylistKindSmart {
		if !viewer.Has(PermPlaylistsSmart) {
			return nil, apperrors.ErrPlaylistSmartForbidden
		}
		if len(input.SceneIDs) > 0 || len(input.MarkerIDs) > 0 {
			return nil, apperrors.ErrPlaylistKindMismatch
		}
		f, limit, err := s.checkSmartRules(viewer, input.Smart)
		if err != nil {
			return nil, err
		}
		smartFilters, smartLimit = &f, limit
	} else if input.Smart != nil {
		return nil, apperrors.ErrPlaylistKindMismatch
	}
	// Markers to add: checked before the playlist exists (only visible ones, within the limit)
	var markerIDs []uint
	if len(input.MarkerIDs) > 0 {
		if markerIDs, err = s.visibleMarkersToAdd(userID, input.MarkerIDs); err != nil {
			return nil, err
		}
		if s.maxMarkers > 0 && len(markerIDs) > s.maxMarkers {
			return nil, apperrors.ErrPlaylistFull
		}
	}

	visibility := input.Visibility
	if visibility == "" {
		visibility = data.PlaylistVisibilityPrivate
	}

	playlist := &data.Playlist{
		UserID:      userID,
		Name:        input.Name,
		Description: input.Description,
		Visibility:  visibility,
		Kind:        kind,
	}
	if kind == data.PlaylistKindSmart {
		playlist.SmartFilters = smartFilters
		playlist.SmartLimit = smartLimit
		playlist.SmartSeed = newSmartSeed()
	}

	if err := s.repo.Create(playlist); err != nil {
		return nil, apperrors.NewInternalError("failed to create playlist", err)
	}

	// Set tags if provided
	if len(input.TagIDs) > 0 {
		if err := s.repo.SetPlaylistTags(playlist.ID, input.TagIDs); err != nil {
			s.logger.Warn("failed to set tags on new playlist", zap.Error(err))
		}
	}

	// Add scenes if provided
	if len(input.SceneIDs) > 0 {
		if err := s.repo.AddScenes(playlist.ID, input.SceneIDs, userID); err != nil {
			s.logger.Warn("failed to add scenes to new playlist", zap.Error(err))
		}
	}
	if len(markerIDs) > 0 {
		if _, err := s.repo.AddMarkers(playlist.ID, markerIDs, s.maxMarkers, userID); err != nil {
			s.logger.Warn("failed to add markers to new playlist", zap.Error(err))
		}
	}

	s.logger.Info("Playlist created",
		zap.Uint("user_id", userID),
		zap.String("name", input.Name),
		zap.String("kind", kind),
		zap.String("uuid", playlist.UUID.String()),
	)

	s.activity.PlaylistVisibilityChanged(userID, playlist, "")

	// Re-fetch to get User populated
	created, err := s.repo.GetByID(playlist.ID)
	if err != nil {
		return playlist, nil
	}
	return created, nil
}

// GetByUUID returns a playlist detail by UUID, if the viewer can see it
func (s *PlaylistService) GetByUUID(viewer *UserAccess, uuid string) (*PlaylistDetail, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return nil, err
	}
	userID := viewer.UserID

	// Build detail
	items, err := s.enrichPlaylistItems(viewer, []data.Playlist{*playlist})
	if err != nil {
		return nil, err
	}

	detail := &PlaylistDetail{
		PlaylistListItem:      items[0],
		Scenes:                []PlaylistSceneEntry{},
		Markers:               []PlaylistMarkerEntry{},
		MarkerDefaultDuration: s.markerDefaultDuration,
	}
	if err := s.collabDetail(viewer, playlist, detail); err != nil {
		return nil, err
	}
	if playlist.UserID == userID {
		shared, err := s.repo.ListUserShares(playlist.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to get playlist shares", err)
		}
		detail.SharedWith = shared
	}
	switch playlistKind(playlist) {
	case data.PlaylistKindMarkers:
		var markerBy []*uint
		if detail.Markers, markerBy, err = s.playlistMarkerEntries(playlist.ID); err != nil {
			return nil, err
		}
		s.resolveAddedBy(playlist, nil, nil, detail.Markers, markerBy)
	case data.PlaylistKindSmart:
		if err := s.smartDetail(viewer, playlist, detail); err != nil {
			return nil, err
		}
	default:
		playlistScenes, err := s.repo.GetPlaylistScenes(playlist.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to get playlist scenes", err)
		}
		detail.Scenes = make([]PlaylistSceneEntry, len(playlistScenes))
		sceneBy := make([]*uint, len(playlistScenes))
		for i, ps := range playlistScenes {
			detail.Scenes[i] = PlaylistSceneEntry{
				Position: ps.Position,
				Scene:    ps.Scene,
				AddedAt:  ps.AddedAt,
			}
			sceneBy[i] = ps.AddedBy
		}
		s.resolveAddedBy(playlist, detail.Scenes, sceneBy, nil, nil)
	}

	// Get resume progress
	var resume *PlaylistResume
	progress, err := s.repo.GetProgress(userID, playlist.ID)
	if err != nil {
		s.logger.Warn("failed to get playlist progress", zap.Error(err))
	}
	if progress != nil {
		resume = &PlaylistResume{
			SceneID:   progress.LastSceneID,
			MarkerID:  progress.LastMarkerID,
			PositionS: progress.LastPositionS,
		}
	}
	detail.Resume = resume

	return detail, nil
}

// validPlaylistScopes are the list scopes (data.PlaylistScope*).
var validPlaylistScopes = map[string]bool{
	data.PlaylistScopeMine: true, data.PlaylistScopeAll: true, data.PlaylistScopeLiked: true,
	data.PlaylistScopeShared: true, data.PlaylistScopePublic: true, data.PlaylistScopeUser: true,
	data.PlaylistScopeCollab: true, data.PlaylistScopeEditable: true,
}

// List returns a paginated list of the playlists the viewer can see, in a scope
// (data.PlaylistScope*)
func (s *PlaylistService) List(viewer *UserAccess, params data.PlaylistListParams) ([]PlaylistListItem, int64, error) {
	userID := viewerID(viewer)
	params.UserID = userID
	params.CanViewOthers = viewer.Has(PermPlaylistsPublic)
	params.CanEditOwn = viewer.Has(PermPlaylistsEdit)
	params.CanCollaborate = viewer.Has(PermPlaylistsCollaborate)
	if params.Owner == "" {
		params.Owner = data.PlaylistScopeAll
	}
	if !validPlaylistScopes[params.Owner] {
		return nil, 0, apperrors.NewValidationErrorWithField("owner", "owner must be one of me, all, liked, shared, public, user, collab, editable")
	}
	if params.Owner == data.PlaylistScopeUser && params.OwnerID == 0 {
		return []PlaylistListItem{}, 0, nil
	}
	if err := validateVisibility(params.Visibility); err != nil {
		return nil, 0, err
	}
	if params.Kind != "" {
		kind, err := normalizeKind(params.Kind)
		if err != nil {
			return nil, 0, err
		}
		params.Kind = kind
	}
	playlists, total, err := s.repo.List(params)
	if err != nil {
		return nil, 0, apperrors.NewInternalError("failed to list playlists", err)
	}

	items, err := s.enrichPlaylistItems(viewer, playlists)
	if err != nil {
		// The cards are still listed, without their stats
		s.logger.Warn("failed to enrich playlist items", zap.Int("count", len(playlists)), zap.Error(err))
		items = make([]PlaylistListItem, len(playlists))
		for i := range playlists {
			p := &playlists[i]
			items[i] = PlaylistListItem{
				UUID:       p.UUID.String(),
				Name:       p.Name,
				Visibility: p.Visibility,
				Kind:       playlistKind(p),
				CreatedAt:  p.CreatedAt,
				UpdatedAt:  p.UpdatedAt,
			}
		}
	}

	return items, total, nil
}

// Update updates a playlist: its name and description (the owner, or a manager), its
// visibility (the owner only).
func (s *PlaylistService) Update(viewer *UserAccess, uuid string, input UpdatePlaylistInput) (*data.Playlist, error) {
	userID := viewerID(viewer)
	playlist, role, err := s.playlistForEdit(viewer, uuid, true)
	if err != nil {
		return nil, err
	}
	// A manager may resend the current visibility (the edit dialog sends every field)
	if role != data.PlaylistRoleOwner && input.Visibility != nil && *input.Visibility != playlist.Visibility {
		return nil, apperrors.ErrPlaylistOwnerOnly
	}

	if input.Name != nil {
		if *input.Name == "" {
			return nil, apperrors.ErrPlaylistNameRequired
		}
		if len(*input.Name) > 255 {
			return nil, apperrors.ErrPlaylistNameTooLong
		}
		playlist.Name = *input.Name
	}

	if input.Description != nil {
		playlist.Description = input.Description
	}

	previousVisibility := playlist.Visibility
	if input.Visibility != nil {
		if err := validateVisibility(*input.Visibility); err != nil {
			return nil, err
		}
		if err := checkVisibilityAllowed(viewer, playlist.Visibility, *input.Visibility); err != nil {
			return nil, err
		}
		if *input.Visibility == "" {
			playlist.Visibility = data.PlaylistVisibilityPrivate
		} else {
			playlist.Visibility = *input.Visibility
		}
	}

	if err := s.repo.Update(playlist); err != nil {
		return nil, apperrors.NewInternalError("failed to update playlist", err)
	}

	s.logger.Info("Playlist updated",
		zap.Uint("user_id", userID),
		zap.String("uuid", uuid),
	)
	s.activity.PlaylistVisibilityChanged(userID, playlist, previousVisibility)
	s.notifyChanged(playlist, userID, PlaylistChangeDetails)

	return playlist, nil
}

// Delete deletes a playlist
func (s *PlaylistService) Delete(userID uint, uuid string) error {
	playlist, err := s.repo.GetByUUID(uuid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrPlaylistNotFound(uuid)
		}
		return apperrors.NewInternalError("failed to find playlist", err)
	}

	if playlist.UserID != userID {
		if role, err := s.memberRole(userID, playlist); err == nil && role != "" {
			return apperrors.ErrPlaylistOwnerOnly
		}
		return apperrors.ErrPlaylistForbidden
	}

	// The members are told before the collaborators rows go with the playlist
	s.notifyChanged(playlist, userID, PlaylistChangeDeleted)
	if err := s.repo.Delete(playlist.ID); err != nil {
		return apperrors.NewInternalError("failed to delete playlist", err)
	}

	s.logger.Info("Playlist deleted",
		zap.Uint("user_id", userID),
		zap.String("uuid", uuid),
	)

	return nil
}

// AddScenes adds scenes to a playlist (its owner, or a collaborator: the scenes are recorded
// as added by them)
func (s *PlaylistService) AddScenes(viewer *UserAccess, uuid string, sceneIDs []uint) error {
	playlist, err := s.itemsEditablePlaylist(viewer, uuid, data.PlaylistKindScenes)
	if err != nil {
		return err
	}

	if err := s.repo.AddScenes(playlist.ID, sceneIDs, viewer.UserID); err != nil {
		if data.IsDuplicateScene(err) {
			return apperrors.ErrPlaylistSceneAlreadyAdded
		}
		return apperrors.NewInternalError("failed to add scenes to playlist", err)
	}
	s.activity.PlaylistItemsAdded(viewer.UserID, playlist, len(sceneIDs))
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeItems)

	return nil
}

// RemoveScene removes a scene from a playlist
func (s *PlaylistService) RemoveScene(viewer *UserAccess, uuid string, sceneID uint) error {
	playlist, err := s.itemsEditablePlaylist(viewer, uuid, data.PlaylistKindScenes)
	if err != nil {
		return err
	}

	if err := s.repo.RemoveScene(playlist.ID, sceneID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrPlaylistSceneNotInPlaylist
		}
		return apperrors.NewInternalError("failed to remove scene from playlist", err)
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeItems)

	return nil
}

// RemoveScenes removes multiple scenes from a playlist. With expectedVersion, the items must
// not have changed since that version (ErrPlaylistVersionConflict).
func (s *PlaylistService) RemoveScenes(viewer *UserAccess, uuid string, sceneIDs []uint, expectedVersion *int64) error {
	playlist, err := s.itemsEditablePlaylist(viewer, uuid, data.PlaylistKindScenes)
	if err != nil {
		return err
	}

	if len(sceneIDs) == 0 {
		return apperrors.NewValidationError("scene_ids must not be empty")
	}

	if err := s.repo.RemoveScenes(playlist.ID, sceneIDs, expectedVersion); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrPlaylistSceneNotInPlaylist
		}
		return mapItemsError(err, "failed to remove scenes from playlist")
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeItems)

	return nil
}

// ReorderScenes reorders scenes in a playlist (expectedVersion: see RemoveScenes)
func (s *PlaylistService) ReorderScenes(viewer *UserAccess, uuid string, sceneIDs []uint, expectedVersion *int64) error {
	playlist, err := s.itemsEditablePlaylist(viewer, uuid, data.PlaylistKindScenes)
	if err != nil {
		return err
	}

	if err := s.repo.ReorderScenes(playlist.ID, sceneIDs, expectedVersion); err != nil {
		return mapItemsError(err, "failed to reorder scenes")
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeItems)

	return nil
}

// SetTags sets tags on a playlist (its owner, or a manager)
func (s *PlaylistService) SetTags(viewer *UserAccess, uuid string, tagIDs []uint) ([]data.Tag, error) {
	playlist, _, err := s.playlistForEdit(viewer, uuid, true)
	if err != nil {
		return nil, err
	}

	if err := s.repo.SetPlaylistTags(playlist.ID, tagIDs); err != nil {
		return nil, apperrors.NewInternalError("failed to set playlist tags", err)
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeDetails)

	tags, err := s.repo.GetPlaylistTags(playlist.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get playlist tags", err)
	}

	return tags, nil
}

// GetTags returns tags for a playlist the viewer can see
func (s *PlaylistService) GetTags(viewer *UserAccess, uuid string) ([]data.Tag, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return nil, err
	}

	tags, err := s.repo.GetPlaylistTags(playlist.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get playlist tags", err)
	}

	return tags, nil
}

// ToggleLike toggles a like of the viewer on a playlist they can see (it goes to their Liked
// playlists)
func (s *PlaylistService) ToggleLike(viewer *UserAccess, uuid string) (bool, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return false, err
	}

	liked, err := s.repo.ToggleLike(viewer.UserID, playlist.ID)
	if err != nil {
		return false, apperrors.NewInternalError("failed to toggle like", err)
	}

	return liked, nil
}

// GetLikeStatus returns whether the viewer has liked a playlist they can see, and its like
// count
func (s *PlaylistService) GetLikeStatus(viewer *UserAccess, uuid string) (bool, int64, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return false, 0, err
	}

	liked, err := s.repo.GetLikeStatus(viewer.UserID, playlist.ID)
	if err != nil {
		return false, 0, apperrors.NewInternalError("failed to get like status", err)
	}

	count, err := s.repo.GetLikeCount(playlist.ID)
	if err != nil {
		return liked, 0, apperrors.NewInternalError("failed to get like count", err)
	}

	return liked, count, nil
}

// GetProgress returns the viewer's resume progress in a playlist they can see
func (s *PlaylistService) GetProgress(viewer *UserAccess, uuid string) (*PlaylistResume, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return nil, err
	}

	progress, err := s.repo.GetProgress(viewer.UserID, playlist.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get progress", err)
	}

	if progress == nil {
		return &PlaylistResume{}, nil
	}

	return &PlaylistResume{
		SceneID:   progress.LastSceneID,
		MarkerID:  progress.LastMarkerID,
		PositionS: progress.LastPositionS,
	}, nil
}

// UpdateProgress updates resume progress for a playlist: the scene played, or, in a marker
// playlist, the marker played (markerID, which must be in the playlist; its scene is stored).
func (s *PlaylistService) UpdateProgress(viewer *UserAccess, uuid string, sceneID uint, markerID *uint, positionS float64) error {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return err
	}
	userID := viewer.UserID
	if positionS < 0 {
		positionS = 0
	}

	if playlistKind(playlist) == data.PlaylistKindMarkers {
		if markerID == nil {
			return apperrors.NewValidationErrorWithField("marker_id", "marker_id is required for a marker playlist")
		}
		found, markerSceneID, err := s.repo.HasMarker(playlist.ID, *markerID)
		if err != nil {
			return apperrors.NewInternalError("failed to find playlist marker", err)
		}
		if !found {
			return apperrors.ErrPlaylistMarkerNotInPlaylist
		}
		sceneID = markerSceneID
	} else {
		if markerID != nil {
			return apperrors.ErrPlaylistKindMismatch
		}
		if sceneID == 0 {
			return apperrors.NewValidationErrorWithField("scene_id", "scene_id is required")
		}
	}

	if err := s.repo.UpsertProgress(userID, playlist.ID, sceneID, markerID, positionS); err != nil {
		return apperrors.NewInternalError("failed to update progress", err)
	}

	return nil
}

// playlistThumbnailCount is the number of thumbnails of a playlist card.
const playlistThumbnailCount = 4

// enrichPlaylistItems enriches playlists with their stats, tags, thumbnails, and like info, in
// a few queries for all of them (whatever their number and kind).
func (s *PlaylistService) enrichPlaylistItems(viewer *UserAccess, playlists []data.Playlist) ([]PlaylistListItem, error) {
	userID := viewerID(viewer)
	allIDs := make([]uint, 0, len(playlists))
	var sceneIDs, markerIDs []uint
	hasSmart := false
	for i := range playlists {
		p := &playlists[i]
		allIDs = append(allIDs, p.ID)
		switch playlistKind(p) {
		case data.PlaylistKindMarkers:
			markerIDs = append(markerIDs, p.ID)
		case data.PlaylistKindSmart:
			hasSmart = true
		default:
			sceneIDs = append(sceneIDs, p.ID)
		}
	}

	if len(playlists) == 0 {
		return []PlaylistListItem{}, nil
	}
	var (
		sceneStats   map[uint]data.PlaylistSceneStats
		thumbScenes  map[uint][]data.PlaylistThumbnailRef
		markerStats  map[uint]data.PlaylistMarkerStats
		thumbMarkers map[uint][]data.MarkerThumbnailRef
		err          error
	)
	if len(sceneIDs) > 0 {
		if sceneStats, err = s.repo.GetSceneStatsMultiple(sceneIDs); err != nil {
			return nil, apperrors.NewInternalError("failed to get playlist scene stats", err)
		}
		if thumbScenes, err = s.repo.GetThumbnailScenesMultiple(sceneIDs, playlistThumbnailCount); err != nil {
			return nil, apperrors.NewInternalError("failed to get thumbnail scenes", err)
		}
	}
	if len(markerIDs) > 0 {
		if markerStats, err = s.repo.GetMarkerStatsMultiple(markerIDs, s.markerDefaultDuration); err != nil {
			return nil, apperrors.NewInternalError("failed to get marker stats", err)
		}
		if thumbMarkers, err = s.repo.GetThumbnailMarkersMultiple(markerIDs, playlistThumbnailCount); err != nil {
			return nil, apperrors.NewInternalError("failed to get thumbnail markers", err)
		}
	}
	tags, err := s.repo.GetPlaylistTagsMultiple(allIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get playlist tags", err)
	}
	likes, err := s.repo.GetLikeInfoMultiple(userID, allIDs)
	if err != nil {
		// Like info is optional: shown as not liked, no likes
		s.logger.Warn("failed to get like info", zap.Error(err))
		likes = nil
	}
	collaborators, err := s.repo.ListCollaborators(allIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}

	items := make([]PlaylistListItem, len(playlists))
	for i := range playlists {
		p := &playlists[i]
		kind := playlistKind(p)
		var sceneCount, markerCount, totalDuration int64
		thumbnails := []PlaylistThumbnailScene{}
		thumbnailMarkers := []PlaylistThumbnailMarker{}
		if kind == data.PlaylistKindMarkers {
			st := markerStats[p.ID]
			sceneCount, markerCount, totalDuration = st.SceneCount, st.MarkerCount, st.TotalDuration
			for _, ref := range thumbMarkers[p.ID] {
				thumbnailMarkers = append(thumbnailMarkers, PlaylistThumbnailMarker{
					ID:      ref.ID,
					Version: data.MarkerThumbnailVersion(ref.UpdatedAt),
				})
			}
		} else {
			st := sceneStats[p.ID]
			sceneCount, totalDuration = st.SceneCount, st.TotalDuration
			for _, sc := range thumbScenes[p.ID] {
				thumbnails = append(thumbnails, PlaylistThumbnailScene{
					ID:            sc.ID,
					ThumbnailPath: sc.ThumbnailPath,
				})
			}
		}

		playlistTags := tags[p.ID]
		tagInfos := make([]PlaylistTagInfo, len(playlistTags))
		for j, t := range playlistTags {
			tagInfos[j] = PlaylistTagInfo{
				ID:    t.ID,
				Name:  t.Name,
				Color: t.Color,
			}
		}

		like := likes[p.ID]
		items[i] = PlaylistListItem{
			UUID:          p.UUID.String(),
			Name:          p.Name,
			Description:   p.Description,
			Visibility:    p.Visibility,
			Kind:          kind,
			SceneCount:    sceneCount,
			MarkerCount:   markerCount,
			TotalDuration: totalDuration,
			Owner: PlaylistOwner{
				ID:       p.UserID,
				Username: p.User.Username,
			},
			Tags:             tagInfos,
			ThumbnailScenes:  thumbnails,
			ThumbnailMarkers: thumbnailMarkers,
			IsLiked:          like.IsLiked,
			LikeCount:        like.LikeCount,
			CreatedAt:        p.CreatedAt,
			UpdatedAt:        p.UpdatedAt,
			Collaborators:    s.collaboratorInfos(collaborators[p.ID], false),
			MyRole:           cardRole(userID, p, collaborators[p.ID]),
			ItemsVersion:     p.ItemsVersion,
		}
	}
	if hasSmart {
		s.enrichSmartCards(viewer, playlists, items)
	}
	return items, nil
}
