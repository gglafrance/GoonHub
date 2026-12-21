package swipe

import (
	"context"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/together"
)

// maxRoomItems is the most items a Goon2gether room takes at once.
const maxRoomItems = 100

// roomView describes the room of a session, nil when there is none or it is closed.
func (s *Service) roomView(a Actor, sess *data.SwipeSession) *RoomView {
	if s.rooms == nil || sess.RoomLobbyUUID == nil || !a.Access.Has(core.PermTogetherUse) {
		return nil
	}
	var opener uint
	if sess.RoomUserID != nil {
		opener = *sess.RoomUserID
	}
	card, err := s.rooms.InviteCard(*sess.RoomLobbyUUID, opener, a.Access)
	if err != nil {
		s.logger.Warn("Failed to read the room of a session", zap.String("session", sess.UUID.String()), zap.Error(err))
		return nil
	}
	if card == nil || (!card.IsMember && !card.Joinable) {
		return nil
	}
	return &RoomView{LobbyID: card.ID, Name: card.Name, OnlineCount: card.OnlineCount, IsMember: card.IsMember, Joinable: card.Joinable}
}

// OpenRoom queues the matches (all, or those chosen; the best ranked first) in a new
// Goon2gether room, or in a room the user is already in, and invites the other members to it.
func (s *Service) OpenRoom(ctx context.Context, a Actor, id uuid.UUID, in RoomInput) (*RoomResult, error) {
	sess, _, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	if s.rooms == nil || !a.Access.Has(core.PermTogetherUse) {
		return nil, apperrors.ErrSwipeTogetherUnavailable
	}
	ids, err := s.matchedIDs(sess, a.ID, in.SceneIDs)
	if err != nil {
		return nil, err
	}
	limit := maxRoomItems
	if s.maxQueue > 0 {
		limit = min(limit, s.maxQueue)
	}
	ids = ids[:min(limit, len(ids))]
	items := make([]together.ItemInput, len(ids))
	for i, sceneID := range ids {
		items[i] = together.ItemInput{SceneID: sceneID}
	}
	out := &RoomResult{}
	var lobby uuid.UUID
	if in.LobbyID != "" {
		if lobby, err = uuid.Parse(in.LobbyID); err != nil {
			return nil, apperrors.NewValidationErrorWithField("lobby_id", "invalid lobby id")
		}
		if out.Queued, out.Suggested, err = s.rooms.AddToQueue(a, lobby, items); err != nil {
			return nil, err
		}
	} else {
		if !a.Access.Has(core.PermTogetherHost) {
			return nil, apperrors.NewForbiddenError("you are not allowed to create a room")
		}
		created, err := s.rooms.CreateLobby(a, together.CreateInput{Name: sess.Name, Items: items})
		if err != nil {
			return nil, err
		}
		if lobby, err = uuid.Parse(created.ID); err != nil {
			return nil, internalErr("failed to open the room", err)
		}
		out.Queued = len(items)
	}
	out.LobbyID = lobby.String()
	if err := s.repo.SetRoom(sess.ID, lobby, a.ID); err != nil {
		return nil, internalErr("failed to keep the room of the session", err)
	}
	s.inviteToRoom(ctx, a, sess, lobby)
	return out, nil
}

// inviteToRoom tells the other joined members: the session shows the room (join it from
// there), and a lobby invitation comes as a message. Best effort.
func (s *Service) inviteToRoom(ctx context.Context, a Actor, sess *data.SwipeSession, lobby uuid.UUID) {
	members, err := s.members(sess.ID)
	if err != nil {
		s.logger.Warn("Failed to invite the participants to the room", zap.String("session", sess.UUID.String()), zap.Error(err))
		return
	}
	joined := joinedOf(members)
	s.notifySession(sess, ChangeRoom, joined)
	if s.messages == nil || !a.Access.Has(core.PermMessagesUse) {
		return
	}
	for _, m := range joined {
		if m.UserID == a.ID || !s.access.UserHasPermission(m.UserID, core.PermTogetherUse) {
			continue
		}
		if _, _, err := s.messages.SendDirect(ctx, messageActor(a), m.UserID, core.SendMessageInput{
			Attachment: &core.AttachmentInput{Kind: data.AttachmentLobby, LobbyID: lobby.String()},
		}); err != nil {
			s.logger.Debug("Room invitation not sent as a message", zap.Uint("user_id", m.UserID), zap.Error(err))
		}
	}
}

// JoinRoom makes the user a member of the room of the session.
func (s *Service) JoinRoom(a Actor, id uuid.UUID) (*RoomResult, error) {
	sess, _, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	if s.rooms == nil || !a.Access.Has(core.PermTogetherUse) {
		return nil, apperrors.ErrSwipeTogetherUnavailable
	}
	if s.roomView(a, sess) == nil {
		return nil, apperrors.ErrSwipeNoRoom
	}
	var opener uint
	if sess.RoomUserID != nil {
		opener = *sess.RoomUserID
	}
	if err := s.rooms.AcceptInvite(*sess.RoomLobbyUUID, opener, a.ID, a.Username); err != nil {
		return nil, err
	}
	return &RoomResult{LobbyID: sess.RoomLobbyUUID.String()}, nil
}
