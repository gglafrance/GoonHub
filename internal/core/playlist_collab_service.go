package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): the owner of a playlist invites
// other users to edit it with them.
//   - editor: changes the items (add, remove, reorder);
//   - manager: also the name, description and tags, invites editors and removes them;
//   - the owner alone deletes the playlist, changes its visibility and shares, its rules, the
//     roles, and removes managers.
//
// An invitation is pending until the invitee accepts it (playlists:collaborate) or declines
// it. Pending invitees and collaborators see the playlist whatever its audience. Smart
// playlists cannot be collaborative (their rules are their owner's). Item changes bump the
// items version (reorders and bulk removals sent with an older version are refused, 409) and
// tell the members of the playlist over SSE (playlist:changed).

// SSE events of the collaborative playlists, targeted at one user (the playlist: prefix is in
// sseTargetedPrefixes).
const (
	// EventPlaylistChanged: a playlist the user is a member of changed (data: uuid, by, what)
	EventPlaylistChanged = "playlist:changed"
	// EventPlaylistInvited: the user was invited to collaborate (data: the invitation)
	EventPlaylistInvited = "playlist:invited"
	// EventPlaylistInvitationsChanged: the pending invitations of the user changed (data: count)
	EventPlaylistInvitationsChanged = "playlist:invitations_changed"
)

// What changed in a playlist (EventPlaylistChanged "what").
const (
	PlaylistChangeItems         = "items"
	PlaylistChangeDetails       = "details"
	PlaylistChangeCollaborators = "collaborators"
	PlaylistChangeDeleted       = "deleted"
)

// maxCollabCandidates bounds the users the invitation picker lists.
const maxCollabCandidates = 200

// PlaylistPermissionChecker tells whether another user holds a permission (RBACService).
type PlaylistPermissionChecker interface {
	UserHasPermission(userID uint, permission string) bool
}

// PlaylistPrivacyChecker tells who passes a privacy item of a user (PrivacyService).
type PlaylistPrivacyChecker interface {
	VisibleTo(ctx context.Context, viewerID uint, ownerIDs []uint, key string) (map[uint]bool, error)
}

// PlaylistEventPublisher sends personal live events (EventBus).
type PlaylistEventPublisher interface {
	PublishToUser(userID uint, event SceneEvent)
}

// SetCollaboration gives the service what the invitations need: the privacy settings of the
// invitees, their permissions and the live events. Without them nobody can be invited and
// nothing is published.
func (s *PlaylistService) SetCollaboration(privacy PlaylistPrivacyChecker, perms PlaylistPermissionChecker, events PlaylistEventPublisher) {
	s.privacy = privacy
	s.perms = perms
	s.events = events
}

// PlaylistUserInfo is a user shown on a playlist (who added an item).
type PlaylistUserInfo struct {
	ID            uint   `json:"id"`
	Username      string `json:"username"`
	DisplayName   string `json:"display_name"`
	AvatarVersion int64  `json:"avatar_version"`
}

// PlaylistCollaboratorInfo is a collaborator of a playlist (or a pending invitee).
type PlaylistCollaboratorInfo struct {
	PlaylistUserInfo
	Role       string     `json:"role"`
	Status     string     `json:"status"`
	InvitedBy  *uint      `json:"invited_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
}

// PlaylistInvitationInfo is a pending invitation of the viewer.
type PlaylistInvitationInfo struct {
	UUID    string            `json:"uuid"`
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	Role    string            `json:"role"`
	Owner   PlaylistOwner     `json:"owner"`
	Inviter *PlaylistUserInfo `json:"inviter"`
	SentAt  time.Time         `json:"created_at"`
}

// PlaylistCollabCandidate is a user of the invitation picker: whether they can be invited and,
// when not, why ("member", "pending", "owner", "privacy", "permission", "not_friend").
type PlaylistCollabCandidate struct {
	PlaylistUserInfo
	Friend    bool   `json:"friend"`
	CanInvite bool   `json:"can_invite"`
	Reason    string `json:"reason,omitempty"`
}

// PlaylistAccess is what the viewer may do on a playlist.
type PlaylistAccess struct {
	// Role: owner, manager, editor, or "" (not a member; a pending invitee is not one yet)
	Role string `json:"my_role"`
	// CanEditItems: add, remove, reorder (never on a smart playlist)
	CanEditItems bool `json:"can_edit_items"`
	// CanManage: name, description, tags; see and remove editors
	CanManage bool `json:"can_manage"`
	// CanInvite: invite collaborators (managers: editors only)
	CanInvite bool `json:"can_invite"`
}

func toCollaboratorInfo(row data.PlaylistCollaboratorRow) PlaylistCollaboratorInfo {
	return PlaylistCollaboratorInfo{
		PlaylistUserInfo: PlaylistUserInfo{ID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, AvatarVersion: row.AvatarVersion},
		Role:             row.Role,
		Status:           row.Status,
		InvitedBy:        row.InvitedBy,
		CreatedAt:        row.CreatedAt,
		AcceptedAt:       row.AcceptedAt,
	}
}

func toUserInfo(u data.PlaylistUser) PlaylistUserInfo {
	return PlaylistUserInfo{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarVersion: u.AvatarVersion}
}

// collaboratorOf returns the collaborator row of the user on the playlist (nil: none).
func (s *PlaylistService) collaboratorOf(userID uint, p *data.Playlist) (*data.PlaylistCollaborator, error) {
	if userID == 0 || p.UserID == userID {
		return nil, nil
	}
	c, err := s.repo.GetCollaborator(p.ID, userID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	return c, nil
}

// memberRole is the role of the user on the playlist: owner, or the role of an accepted
// collaborator ("" otherwise).
func (s *PlaylistService) memberRole(userID uint, p *data.Playlist) (string, error) {
	if userID != 0 && p.UserID == userID {
		return data.PlaylistRoleOwner, nil
	}
	c, err := s.collaboratorOf(userID, p)
	if err != nil || c == nil || c.Status != data.PlaylistCollaboratorAccepted {
		return "", err
	}
	return c.Role, nil
}

// accessFor computes what the viewer may do on a playlist they have the role on.
func accessFor(viewer *UserAccess, p *data.Playlist, role string) PlaylistAccess {
	a := PlaylistAccess{Role: role}
	smart := playlistKind(p) == data.PlaylistKindSmart
	switch role {
	case data.PlaylistRoleOwner:
		a.CanEditItems = !smart && viewer.Has(PermPlaylistsEdit)
		a.CanManage = viewer.Has(PermPlaylistsEdit)
		a.CanInvite = !smart && viewer.Has(PermPlaylistsInviteCollab)
	case data.PlaylistRoleManager:
		collab := viewer.Has(PermPlaylistsCollaborate)
		a.CanEditItems = !smart && collab
		a.CanManage = collab
		a.CanInvite = !smart && collab && viewer.Has(PermPlaylistsInviteCollab)
	case data.PlaylistRoleEditor:
		a.CanEditItems = !smart && viewer.Has(PermPlaylistsCollaborate)
	}
	return a
}

// playlistForEdit loads a playlist the viewer may change: its items (manage false), or its
// name, description and tags (manage true). The owner needs playlists:edit; a collaborator
// needs playlists:collaborate and, to manage, the manager role. Returns the viewer's role.
func (s *PlaylistService) playlistForEdit(viewer *UserAccess, uuid string, manage bool) (*data.Playlist, string, error) {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, "", err
	}
	role, err := s.memberRole(viewerID(viewer), playlist)
	if err != nil {
		return nil, "", err
	}
	access := accessFor(viewer, playlist, role)
	switch {
	case role == "":
		return nil, "", apperrors.ErrPlaylistForbidden
	case manage && !access.CanManage:
		if role == data.PlaylistRoleEditor {
			return nil, "", apperrors.NewForbiddenError("editors change the items only: ask a manager or the owner")
		}
		return nil, "", apperrors.NewForbiddenError("you are not allowed to edit this playlist")
	}
	return playlist, role, nil
}

// itemsEditablePlaylist loads a playlist holding kind whose items the viewer may change.
func (s *PlaylistService) itemsEditablePlaylist(viewer *UserAccess, uuid, kind string) (*data.Playlist, error) {
	playlist, role, err := s.playlistForEdit(viewer, uuid, false)
	if err != nil {
		return nil, err
	}
	if playlistKind(playlist) != kind {
		return nil, apperrors.ErrPlaylistKindMismatch
	}
	if !accessFor(viewer, playlist, role).CanEditItems {
		return nil, apperrors.NewForbiddenError("you are not allowed to edit this playlist")
	}
	return playlist, nil
}

// mapItemsError maps the repository errors of an item change.
func mapItemsError(err error, message string) error {
	if errors.Is(err, data.ErrPlaylistVersionConflict) {
		return apperrors.ErrPlaylistVersionConflict
	}
	return apperrors.NewInternalError(message, err)
}

// notifyChanged tells the members of a playlist (owner and accepted collaborators, the actor
// included: their other tabs) that it changed. Best effort.
func (s *PlaylistService) notifyChanged(p *data.Playlist, actorID uint, what string, extra ...uint) {
	if s.events == nil {
		return
	}
	ids, err := s.repo.MemberIDs(p.ID)
	if err != nil {
		s.logger.Warn("failed to read the playlist members", zap.String("uuid", p.UUID.String()), zap.Error(err))
		ids = []uint{p.UserID}
	}
	ids = append(ids, extra...)
	payload := map[string]any{"uuid": p.UUID.String(), "by": actorID, "what": what}
	seen := make(map[uint]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		s.events.PublishToUser(id, SceneEvent{Type: EventPlaylistChanged, Data: payload})
	}
}

// notifyInvitations sends a user the number of their pending invitations. Best effort.
func (s *PlaylistService) notifyInvitations(userID uint) {
	if s.events == nil {
		return
	}
	count, err := s.repo.CountInvitations(userID)
	if err != nil {
		s.logger.Warn("failed to count playlist invitations", zap.Uint("user_id", userID), zap.Error(err))
		return
	}
	s.events.PublishToUser(userID, SceneEvent{Type: EventPlaylistInvitationsChanged, Data: map[string]any{"count": count}})
}

// collaboratorInfos lists the collaborators of a playlist the viewer sees: the accepted ones,
// and the pending invitations for the owner and the managers.
func (s *PlaylistService) collaboratorInfos(rows []data.PlaylistCollaboratorRow, withPending bool) []PlaylistCollaboratorInfo {
	out := make([]PlaylistCollaboratorInfo, 0, len(rows))
	for _, row := range rows {
		if row.Status != data.PlaylistCollaboratorAccepted && !withPending {
			continue
		}
		out = append(out, toCollaboratorInfo(row))
	}
	return out
}

// ListCollaborators returns the collaborators of a playlist the viewer can see (pending
// invitations for the owner and the managers only).
func (s *PlaylistService) ListCollaborators(viewer *UserAccess, uuid string) ([]PlaylistCollaboratorInfo, PlaylistAccess, error) {
	playlist, err := s.viewablePlaylist(viewer, uuid)
	if err != nil {
		return nil, PlaylistAccess{}, err
	}
	role, err := s.memberRole(viewerID(viewer), playlist)
	if err != nil {
		return nil, PlaylistAccess{}, err
	}
	access := accessFor(viewer, playlist, role)
	rows, err := s.repo.ListCollaborators([]uint{playlist.ID})
	if err != nil {
		return nil, access, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	return s.collaboratorInfos(rows[playlist.ID], access.CanManage && role != ""), access, nil
}

// managerAccess loads a playlist on which the viewer invites and removes collaborators: its
// owner, or a manager with playlists:collaborate. Smart playlists are refused.
func (s *PlaylistService) managerAccess(viewer *UserAccess, uuid string) (*data.Playlist, string, error) {
	playlist, role, err := s.playlistForEdit(viewer, uuid, true)
	if err != nil {
		return nil, "", err
	}
	if playlistKind(playlist) == data.PlaylistKindSmart {
		return nil, "", apperrors.ErrPlaylistSmartNotCollaborative
	}
	return playlist, role, nil
}

// Invite invites a user to collaborate on a playlist (pending until they accept). The owner
// invites editors and managers, a manager invites editors. The invitee must hold
// playlists:collaborate, let the inviter invite them (privacy item playlist_invites) and be
// their friend unless the inviter has playlists:collaborate_any_user.
func (s *PlaylistService) Invite(ctx context.Context, viewer *UserAccess, uuid string, targetID uint, role string) (*PlaylistCollaboratorInfo, error) {
	if !viewer.Has(PermPlaylistsInviteCollab) {
		return nil, apperrors.NewForbiddenError("you are not allowed to invite collaborators")
	}
	playlist, myRole, err := s.managerAccess(viewer, uuid)
	if err != nil {
		return nil, err
	}
	if role == "" {
		role = data.PlaylistRoleEditor
	}
	if !data.ValidPlaylistCollaboratorRole(role) {
		return nil, apperrors.NewValidationErrorWithField("role", "role must be editor or manager")
	}
	if role == data.PlaylistRoleManager && myRole != data.PlaylistRoleOwner {
		return nil, apperrors.ErrPlaylistOwnerOnly
	}
	if targetID == 0 || targetID == viewer.UserID || targetID == playlist.UserID {
		return nil, apperrors.NewValidationErrorWithField("user_id", "you cannot invite yourself or the owner of the playlist")
	}
	users, err := s.repo.PlaylistUsers([]uint{targetID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the user", err)
	}
	target, ok := users[targetID]
	if !ok {
		return nil, apperrors.NewNotFoundError("user", targetID)
	}
	existing, err := s.repo.GetCollaborator(playlist.ID, targetID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	if existing != nil {
		return nil, apperrors.ErrPlaylistCollaboratorExists
	}
	if s.maxCollaborators > 0 {
		count, err := s.repo.CountCollaborators(playlist.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to count the playlist collaborators", err)
		}
		if count >= int64(s.maxCollaborators) {
			return nil, apperrors.ErrPlaylistCollaboratorsFull
		}
	}
	reason, err := s.inviteBlocker(ctx, viewer, []uint{targetID})
	if err != nil {
		return nil, err
	}
	switch reason[targetID] {
	case "":
	case "not_friend":
		return nil, apperrors.ErrPlaylistInviteFriendsOnly
	case "permission":
		return nil, apperrors.ErrPlaylistInviteCannotCollaborate
	default:
		return nil, apperrors.ErrPlaylistInviteNotAllowed
	}

	inviter := viewer.UserID
	row := &data.PlaylistCollaborator{
		PlaylistID: playlist.ID,
		UserID:     targetID,
		Role:       role,
		Status:     data.PlaylistCollaboratorPending,
		InvitedBy:  &inviter,
		CreatedAt:  time.Now(),
	}
	if err := s.repo.CreateCollaborator(row); err != nil {
		if errors.Is(err, data.ErrPlaylistCollaboratorExists) {
			return nil, apperrors.ErrPlaylistCollaboratorExists
		}
		return nil, apperrors.NewInternalError("failed to invite the collaborator", err)
	}
	s.logger.Info("Playlist collaborator invited",
		zap.Uint("user_id", viewer.UserID),
		zap.Uint("invitee_id", targetID),
		zap.String("role", role),
		zap.String("uuid", uuid),
	)

	info := PlaylistCollaboratorInfo{
		PlaylistUserInfo: toUserInfo(target),
		Role:             role,
		Status:           data.PlaylistCollaboratorPending,
		InvitedBy:        &inviter,
		CreatedAt:        row.CreatedAt,
	}
	if s.events != nil {
		inviterInfo := PlaylistUserInfo{ID: viewer.UserID}
		if u, err := s.repo.PlaylistUsers([]uint{viewer.UserID}); err == nil {
			if me, ok := u[viewer.UserID]; ok {
				inviterInfo = toUserInfo(me)
			}
		}
		s.events.PublishToUser(targetID, SceneEvent{Type: EventPlaylistInvited, Data: PlaylistInvitationInfo{
			UUID:    playlist.UUID.String(),
			Name:    playlist.Name,
			Kind:    playlistKind(playlist),
			Role:    role,
			Owner:   PlaylistOwner{ID: playlist.UserID, Username: playlist.User.Username},
			Inviter: &inviterInfo,
			SentAt:  row.CreatedAt,
		}})
		s.notifyInvitations(targetID)
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeCollaborators)
	return &info, nil
}

// inviteBlocker tells, for each user, why the viewer cannot invite them ("" when they can):
// "permission" (no playlists:collaborate), "privacy" (their playlist_invites setting) or
// "not_friend" (without playlists:collaborate_any_user).
func (s *PlaylistService) inviteBlocker(ctx context.Context, viewer *UserAccess, userIDs []uint) (map[uint]string, error) {
	out := make(map[uint]string, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	if s.privacy == nil || s.perms == nil {
		for _, id := range userIDs {
			out[id] = "privacy"
		}
		return out, nil
	}
	friends := map[uint]bool{}
	if !viewer.Has(PermPlaylistsCollaborateAnyUser) {
		if s.social == nil {
			for _, id := range userIDs {
				out[id] = "not_friend"
			}
			return out, nil
		}
		ids, err := s.social.FriendIDs(ctx, viewer.UserID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read friends", err)
		}
		for _, id := range ids {
			friends[id] = true
		}
	}
	allowed, err := s.privacy.VisibleTo(ctx, viewer.UserID, userIDs, PrivacyPlaylistInvites)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the privacy settings", err)
	}
	for _, id := range userIDs {
		switch {
		case !viewer.Has(PermPlaylistsCollaborateAnyUser) && !friends[id]:
			out[id] = "not_friend"
		case !allowed[id]:
			out[id] = "privacy"
		case !s.perms.UserHasPermission(id, PermPlaylistsCollaborate):
			out[id] = "permission"
		default:
			out[id] = ""
		}
	}
	return out, nil
}

// InviteCandidates lists the users the viewer may pick in the invitation dialog of a playlist:
// their friends (matching query), then, with playlists:collaborate_any_user and a query of 2
// characters or more, the other users found. Each says whether they can be invited.
func (s *PlaylistService) InviteCandidates(ctx context.Context, viewer *UserAccess, uuid, query string) ([]PlaylistCollabCandidate, error) {
	playlist, _, err := s.managerAccess(viewer, uuid)
	if err != nil {
		return nil, err
	}
	if s.social == nil {
		return []PlaylistCollabCandidate{}, nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	friends, _, err := s.social.ListFriends(ctx, viewer.UserID, 1, maxCollabCandidates)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read friends", err)
	}
	var users []data.SocialUser
	isFriend := make(map[uint]bool, len(friends))
	for _, f := range friends {
		isFriend[f.ID] = true
		if q == "" || strings.Contains(strings.ToLower(f.Username), q) || strings.Contains(strings.ToLower(f.DisplayName), q) {
			users = append(users, f)
		}
	}
	if viewer.Has(PermPlaylistsCollaborateAnyUser) && len([]rune(q)) >= 2 {
		found, _, err := s.social.SearchUsers(ctx, viewer.UserID, q, 1, 20)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to search users", err)
		}
		for _, u := range found {
			if !isFriend[u.ID] {
				users = append(users, u)
			}
		}
	}
	rows, err := s.repo.ListCollaborators([]uint{playlist.ID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	status := make(map[uint]string, len(rows[playlist.ID]))
	for _, row := range rows[playlist.ID] {
		status[row.UserID] = row.Status
	}
	ids := make([]uint, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	blockers, err := s.inviteBlocker(ctx, viewer, ids)
	if err != nil {
		return nil, err
	}
	out := make([]PlaylistCollabCandidate, 0, len(users))
	for _, u := range users {
		if u.ID == viewer.UserID {
			continue
		}
		c := PlaylistCollabCandidate{
			PlaylistUserInfo: PlaylistUserInfo{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarVersion: u.AvatarVersion},
			Friend:           isFriend[u.ID],
		}
		switch {
		case u.ID == playlist.UserID:
			c.Reason = "owner"
		case status[u.ID] == data.PlaylistCollaboratorAccepted:
			c.Reason = "member"
		case status[u.ID] == data.PlaylistCollaboratorPending:
			c.Reason = "pending"
		default:
			c.Reason = blockers[u.ID]
		}
		c.CanInvite = c.Reason == ""
		out = append(out, c)
	}
	return out, nil
}

// SetCollaboratorRole changes the role of a collaborator (owner only).
func (s *PlaylistService) SetCollaboratorRole(viewer *UserAccess, uuid string, targetID uint, role string) (*PlaylistCollaboratorInfo, error) {
	playlist, myRole, err := s.managerAccess(viewer, uuid)
	if err != nil {
		return nil, err
	}
	if myRole != data.PlaylistRoleOwner {
		return nil, apperrors.ErrPlaylistOwnerOnly
	}
	if !data.ValidPlaylistCollaboratorRole(role) {
		return nil, apperrors.NewValidationErrorWithField("role", "role must be editor or manager")
	}
	ok, err := s.repo.SetCollaboratorRole(playlist.ID, targetID, role)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to change the collaborator role", err)
	}
	if !ok {
		return nil, apperrors.ErrPlaylistCollaboratorNotFound
	}
	s.logger.Info("Playlist collaborator role changed",
		zap.Uint("user_id", viewer.UserID), zap.Uint("collaborator_id", targetID),
		zap.String("role", role), zap.String("uuid", uuid))
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeCollaborators)
	return s.collaboratorInfo(playlist.ID, targetID)
}

// collaboratorInfo reads one collaborator of a playlist.
func (s *PlaylistService) collaboratorInfo(playlistID, userID uint) (*PlaylistCollaboratorInfo, error) {
	rows, err := s.repo.ListCollaborators([]uint{playlistID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	for _, row := range rows[playlistID] {
		if row.UserID == userID {
			info := toCollaboratorInfo(row)
			return &info, nil
		}
	}
	return nil, apperrors.ErrPlaylistCollaboratorNotFound
}

// RemoveCollaborator removes a collaborator or revokes an invitation: the owner removes
// anyone, a manager removes editors. Removing oneself is leaving (or declining).
func (s *PlaylistService) RemoveCollaborator(viewer *UserAccess, uuid string, targetID uint) error {
	if targetID == viewerID(viewer) {
		return s.leave(viewer, uuid, "")
	}
	playlist, myRole, err := s.playlistForEdit(viewer, uuid, true)
	if err != nil {
		return err
	}
	target, err := s.repo.GetCollaborator(playlist.ID, targetID)
	if err != nil {
		return apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	if target == nil {
		return apperrors.ErrPlaylistCollaboratorNotFound
	}
	if myRole != data.PlaylistRoleOwner {
		if target.Role == data.PlaylistRoleManager {
			return apperrors.ErrPlaylistOwnerOnly
		}
		if !viewer.Has(PermPlaylistsInviteCollab) {
			return apperrors.NewForbiddenError("you are not allowed to remove collaborators")
		}
	}
	// The removed user gets the change too (their page reloads and loses access)
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeCollaborators, targetID)
	if _, err := s.repo.DeleteCollaborator(playlist.ID, targetID); err != nil {
		return apperrors.NewInternalError("failed to remove the collaborator", err)
	}
	s.logger.Info("Playlist collaborator removed",
		zap.Uint("user_id", viewer.UserID), zap.Uint("collaborator_id", targetID), zap.String("uuid", uuid))
	if target.Status == data.PlaylistCollaboratorPending {
		s.notifyInvitations(targetID)
	}
	return nil
}

// AcceptInvitation makes the viewer a collaborator of a playlist they were invited to (needs
// playlists:collaborate).
func (s *PlaylistService) AcceptInvitation(viewer *UserAccess, uuid string) (*PlaylistCollaboratorInfo, error) {
	if !viewer.Has(PermPlaylistsCollaborate) {
		return nil, apperrors.NewForbiddenError("you are not allowed to collaborate on playlists")
	}
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return nil, err
	}
	ok, err := s.repo.AcceptCollaborator(playlist.ID, viewer.UserID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to accept the invitation", err)
	}
	if !ok {
		return nil, apperrors.ErrPlaylistCollaboratorNotFound
	}
	s.logger.Info("Playlist invitation accepted", zap.Uint("user_id", viewer.UserID), zap.String("uuid", uuid))
	s.notifyInvitations(viewer.UserID)
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeCollaborators)
	return s.collaboratorInfo(playlist.ID, viewer.UserID)
}

// DeclineInvitation refuses a pending invitation.
func (s *PlaylistService) DeclineInvitation(viewer *UserAccess, uuid string) error {
	return s.leave(viewer, uuid, data.PlaylistCollaboratorPending)
}

// Leave stops collaborating on a playlist.
func (s *PlaylistService) Leave(viewer *UserAccess, uuid string) error {
	return s.leave(viewer, uuid, data.PlaylistCollaboratorAccepted)
}

// leave removes the viewer's own collaborator row (of the given status, "" for any).
func (s *PlaylistService) leave(viewer *UserAccess, uuid, status string) error {
	playlist, err := s.findPlaylist(uuid)
	if err != nil {
		return err
	}
	c, err := s.collaboratorOf(viewerID(viewer), playlist)
	if err != nil {
		return err
	}
	if c == nil || (status != "" && c.Status != status) {
		return apperrors.ErrPlaylistCollaboratorNotFound
	}
	if _, err := s.repo.DeleteCollaborator(playlist.ID, viewer.UserID); err != nil {
		return apperrors.NewInternalError("failed to leave the playlist", err)
	}
	s.logger.Info("Playlist collaboration left",
		zap.Uint("user_id", viewer.UserID), zap.String("status", c.Status), zap.String("uuid", uuid))
	if c.Status == data.PlaylistCollaboratorPending {
		s.notifyInvitations(viewer.UserID)
	}
	s.notifyChanged(playlist, viewer.UserID, PlaylistChangeCollaborators, viewer.UserID)
	return nil
}

// Invitations lists the pending invitations of the viewer.
func (s *PlaylistService) Invitations(viewer *UserAccess) ([]PlaylistInvitationInfo, error) {
	rows, err := s.repo.ListInvitations(viewerID(viewer))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the invitations", err)
	}
	out := make([]PlaylistInvitationInfo, 0, len(rows))
	for _, row := range rows {
		info := PlaylistInvitationInfo{
			UUID:   row.PlaylistUUID,
			Name:   row.PlaylistName,
			Kind:   row.PlaylistKind,
			Role:   row.Role,
			Owner:  PlaylistOwner{ID: row.OwnerID, Username: row.OwnerUsername},
			SentAt: row.CreatedAt,
		}
		if row.InvitedBy != nil {
			info.Inviter = &PlaylistUserInfo{ID: *row.InvitedBy, Username: row.InviterUsername, DisplayName: row.InviterDisplayName, AvatarVersion: row.InviterAvatarVersion}
		}
		out = append(out, info)
	}
	return out, nil
}

// resolveAddedBy fills who added each item of a playlist (an item without an adder, added
// before migration 134, is the owner's). One query for every adder.
func (s *PlaylistService) resolveAddedBy(p *data.Playlist, scenes []PlaylistSceneEntry, sceneBy []*uint, markers []PlaylistMarkerEntry, markerBy []*uint) {
	ids := []uint{p.UserID}
	for _, by := range append(append([]*uint{}, sceneBy...), markerBy...) {
		if by != nil {
			ids = append(ids, *by)
		}
	}
	users, err := s.repo.PlaylistUsers(ids)
	if err != nil {
		s.logger.Warn("failed to read who added the playlist items", zap.Error(err))
		return
	}
	pick := func(by *uint) *PlaylistUserInfo {
		id := p.UserID
		if by != nil {
			id = *by
		}
		u, ok := users[id]
		if !ok {
			// A deleted account: shown as the owner's item
			if u, ok = users[p.UserID]; !ok {
				return nil
			}
		}
		info := toUserInfo(u)
		return &info
	}
	for i := range scenes {
		if i < len(sceneBy) {
			scenes[i].AddedBy = pick(sceneBy[i])
		}
	}
	for i := range markers {
		if i < len(markerBy) {
			markers[i].AddedBy = pick(markerBy[i])
		}
	}
}

// cardRole is the role of the viewer on a playlist from its collaborator rows ("" when they
// are neither its owner nor an accepted collaborator).
func cardRole(viewerID uint, p *data.Playlist, rows []data.PlaylistCollaboratorRow) string {
	if viewerID != 0 && p.UserID == viewerID {
		return data.PlaylistRoleOwner
	}
	for _, row := range rows {
		if row.UserID == viewerID && row.Status == data.PlaylistCollaboratorAccepted {
			return row.Role
		}
	}
	return ""
}

// collabDetail fills what the playlist page needs about the collaboration: the viewer's
// access, every collaborator with the pending invitations (owner and managers) and the
// viewer's own pending invitation.
func (s *PlaylistService) collabDetail(viewer *UserAccess, p *data.Playlist, detail *PlaylistDetail) error {
	rows, err := s.repo.ListCollaborators([]uint{p.ID})
	if err != nil {
		return apperrors.NewInternalError("failed to read the playlist collaborators", err)
	}
	me := viewerID(viewer)
	role := cardRole(me, p, rows[p.ID])
	detail.MyRole = role
	detail.Access = accessFor(viewer, p, role)
	if role != "" && detail.Access.CanManage {
		detail.AllCollaborators = s.collaboratorInfos(rows[p.ID], true)
	}
	for _, row := range rows[p.ID] {
		if row.UserID == me && row.Status == data.PlaylistCollaboratorPending {
			info := toCollaboratorInfo(row)
			detail.Invitation = &info
		}
	}
	return nil
}
