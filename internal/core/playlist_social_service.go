package core

import (
	"context"
	"fmt"
	"sort"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Playlist sharing (docs/PLAYLISTS.md): explicit shares with friends, duplicates and the
// moderation of the instance-public playlists. The audiences themselves are the visibility of
// the playlist (data.PlaylistVisibility*), checked by canView and data.PlaylistVisibleSQL.

// maxPlaylistShares bounds the friends a playlist is explicitly shared with.
const maxPlaylistShares = 200

// duplicateNameSuffix is appended to the name of a duplicated playlist.
const duplicateNameSuffix = " (copy)"

// GetShares returns the friends the viewer's playlist is explicitly shared with.
func (s *PlaylistService) GetShares(viewer *UserAccess, uuid string) ([]data.PlaylistShareUser, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	if playlist.UserID != viewerID(viewer) {
		return nil, apperrors.ErrPlaylistForbidden
	}
	users, err := s.repo.ListUserShares(playlist.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get playlist shares", err)
	}
	if users == nil {
		users = []data.PlaylistShareUser{}
	}
	return users, nil
}

// SetShares replaces the friends the viewer's playlist is explicitly shared with (they see it
// whatever its visibility, while they stay friends). Every user must be a friend of the owner;
// sharing with someone (a non-empty list) needs playlists:share, clearing the list does not.
func (s *PlaylistService) SetShares(viewer *UserAccess, uuid string, userIDs []uint) ([]data.PlaylistShareUser, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	if playlist.UserID != viewerID(viewer) {
		return nil, apperrors.ErrPlaylistForbidden
	}
	ids := uniqueMarkerIDs(userIDs)
	if len(ids) > 0 && !viewer.Has(PermPlaylistsShare) {
		return nil, apperrors.ErrPlaylistShareForbidden
	}
	if len(ids) > maxPlaylistShares {
		return nil, apperrors.NewValidationErrorWithField("user_ids", fmt.Sprintf("a playlist can be shared with %d friends at most", maxPlaylistShares))
	}
	if len(ids) > 0 {
		if s.social == nil {
			return nil, apperrors.ErrPlaylistShareNotFriend
		}
		friends, err := s.social.FriendIDs(context.Background(), playlist.UserID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read friends", err)
		}
		isFriend := make(map[uint]bool, len(friends))
		for _, id := range friends {
			isFriend[id] = true
		}
		for _, id := range ids {
			if !isFriend[id] {
				return nil, apperrors.ErrPlaylistShareNotFriend
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if err := s.repo.SetUserShares(playlist.ID, ids); err != nil {
		return nil, apperrors.NewInternalError("failed to save playlist shares", err)
	}
	s.logger.Info("Playlist shares updated",
		zap.Uint("user_id", playlist.UserID),
		zap.String("uuid", uuid),
		zap.Int("count", len(ids)),
	)
	return s.GetShares(viewer, uuid)
}

// DuplicateResult is the playlist created by Duplicate.
type DuplicateResult struct {
	Playlist *data.Playlist
	// Skipped counts the items of the source left out: markers the duplicator does not see
	// (data.VisibleMarkersSQL) or over the size limit of a marker playlist
	Skipped int
}

// Duplicate copies a playlist the viewer can see (their own too) into a new private playlist
// of theirs: name "<name> (copy)", same description, kind and tags, and the items in order (the
// scenes neither trashed nor deleted; the markers the viewer sees, within the size limit; the
// rules of a smart playlist, which needs playlists:smart_create).
// Needs playlists:create (and playlists:duplicate, checked by the route).
func (s *PlaylistService) Duplicate(viewer *UserAccess, uuid string) (*DuplicateResult, error) {
	if !viewer.Has(PermPlaylistsCreate) {
		return nil, apperrors.NewForbiddenError("you are not allowed to create playlists")
	}
	source, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return nil, err
	}
	kind := playlistKind(source)

	var markerIDs []uint
	skipped := 0
	if kind == data.PlaylistKindMarkers {
		rows, err := s.repo.GetPlaylistMarkers(source.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to get playlist markers", err)
		}
		ids := make([]uint, len(rows))
		for i, row := range rows {
			ids[i] = row.MarkerID
		}
		if len(ids) > 0 {
			if markerIDs, err = s.repo.FilterVisibleMarkerIDs(viewer.UserID, ids); err != nil {
				return nil, apperrors.NewInternalError("failed to check markers", err)
			}
		}
		if s.maxMarkers > 0 && len(markerIDs) > s.maxMarkers {
			markerIDs = markerIDs[:s.maxMarkers]
		}
		skipped = len(ids) - len(markerIDs)
	}

	dst := &data.Playlist{
		UserID:      viewer.UserID,
		Name:        duplicateName(source.Name),
		Description: source.Description,
		Visibility:  data.PlaylistVisibilityPrivate,
		Kind:        kind,
	}
	// A smart playlist copies its rules (same order: same seed); the copy is a smart playlist
	// of the duplicator, who needs playlists:smart_create
	if kind == data.PlaylistKindSmart {
		if !viewer.Has(PermPlaylistsSmart) {
			return nil, apperrors.ErrPlaylistSmartForbidden
		}
		rules := smartRulesOf(source)
		dst.SmartFilters = &rules
		if source.SmartLimit != nil {
			limit := *source.SmartLimit
			dst.SmartLimit = &limit
		}
		dst.SmartSeed = source.SmartSeed
		if dst.SmartSeed == 0 {
			dst.SmartSeed = newSmartSeed()
		}
	}
	if err := s.repo.Duplicate(source.ID, dst, markerIDs); err != nil {
		return nil, apperrors.NewInternalError("failed to duplicate playlist", err)
	}
	s.logger.Info("Playlist duplicated",
		zap.Uint("user_id", viewer.UserID),
		zap.String("source", uuid),
		zap.String("uuid", dst.UUID.String()),
	)
	return &DuplicateResult{Playlist: dst, Skipped: skipped}, nil
}

// duplicateName is the name of a copy: "<name> (copy)", the name shortened to stay within 255
// characters (on a rune boundary).
func duplicateName(name string) string {
	const maxLen = 255
	if len(name)+len(duplicateNameSuffix) <= maxLen {
		return name + duplicateNameSuffix
	}
	cut := maxLen - len(duplicateNameSuffix)
	runes := []rune(name)
	out := ""
	for _, r := range runes {
		next := out + string(r)
		if len(next) > cut {
			break
		}
		out = next
	}
	return out + duplicateNameSuffix
}

// Unpublish takes another user's instance-public playlist off the instance (it becomes
// private). Needs playlists:moderate (checked by the route); a playlist that is not public is
// left as is. Returns the playlist.
func (s *PlaylistService) Unpublish(viewer *UserAccess, uuid string) (*data.Playlist, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	if playlist.Visibility != data.PlaylistVisibilityPublic {
		return playlist, nil
	}
	playlist.Visibility = data.PlaylistVisibilityPrivate
	if err := s.repo.Update(playlist); err != nil {
		return nil, apperrors.NewInternalError("failed to unpublish playlist", err)
	}
	s.logger.Info("Playlist unpublished",
		zap.Uint("moderator_id", viewerID(viewer)),
		zap.Uint("owner_id", playlist.UserID),
		zap.String("uuid", uuid),
	)
	return playlist, nil
}
