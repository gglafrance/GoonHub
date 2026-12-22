package swipe

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

const maxCandidates = 200

// blockers tells, for each user, why the actor cannot invite them ("" when they can):
// not_friend (without swipe:invite_any_user), privacy (their swipe_invites setting) or
// permission (they cannot use Swipe Match or see scenes).
func (s *Service) blockers(ctx context.Context, a Actor, userIDs []uint) (map[uint]string, error) {
	out := make(map[uint]string, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	anyUser := a.Access.Has(core.PermSwipeInviteAny)
	friends := map[uint]bool{}
	if !anyUser {
		ids, err := s.social.FriendIDs(ctx, a.ID)
		if err != nil {
			return nil, internalErr("failed to read friends", err)
		}
		for _, id := range ids {
			friends[id] = true
		}
	}
	allowed, err := s.privacy.VisibleTo(ctx, a.ID, userIDs, core.PrivacySwipeInvites)
	if err != nil {
		return nil, internalErr("failed to read the privacy settings", err)
	}
	for _, id := range userIDs {
		switch {
		case !anyUser && !friends[id]:
			out[id] = "not_friend"
		case !allowed[id]:
			out[id] = "privacy"
		case !s.canSwipe(id):
			out[id] = "permission"
		default:
			out[id] = ""
		}
	}
	return out, nil
}

// checkInvitees refuses when one of the users does not exist or cannot be invited.
func (s *Service) checkInvitees(ctx context.Context, a Actor, ids []uint) ([]data.SocialUser, error) {
	users := make([]data.SocialUser, 0, len(ids))
	for _, id := range ids {
		u, err := s.social.GetUser(ctx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("user", id)
		}
		if err != nil {
			return nil, internalErr("failed to read the user", err)
		}
		users = append(users, *u)
	}
	reasons, err := s.blockers(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if reason := reasons[u.ID]; reason != "" {
			return nil, apperrors.ErrSwipeInvite(u.Username, reason)
		}
	}
	return users, nil
}

// announce tells the invited users: a live event, and a direct message with the card of the
// session when asked. Best effort: the invitation is already in their list.
func (s *Service) announce(ctx context.Context, a Actor, sess *data.SwipeSession, userIDs []uint, withMessage bool) {
	creator := UserView{ID: a.ID, Username: a.Username}
	if u, err := s.social.GetUser(ctx, a.ID); err == nil {
		creator = toUserView(*u)
	}
	withMessage = withMessage && s.messages != nil && a.Access.Has(core.PermMessagesUse)
	for _, id := range userIDs {
		sent := false
		if withMessage {
			_, _, err := s.messages.SendDirect(ctx, messageActor(a), id, core.SendMessageInput{
				Attachment: &core.AttachmentInput{Kind: data.AttachmentSwipe, SwipeID: sess.UUID.String()},
			})
			if sent = err == nil; !sent {
				s.logger.Debug("Swipe Match invitation not sent as a message", zap.Uint("user_id", id), zap.Error(err))
			}
		}
		s.publish(id, EventInvited, InvitedEvent{SessionID: sess.UUID.String(), Name: sess.Name, Creator: creator, MessageSent: sent})
		s.notifyInvitations(id)
	}
}

// Candidates lists the users the actor may pick: their friends matching the query, then, with
// swipe:invite_any_user and two characters or more, the other users found. With a session, its
// members are marked.
func (s *Service) Candidates(ctx context.Context, a Actor, query string, sessionID *uuid.UUID) ([]CandidateView, error) {
	member := map[uint]bool{a.ID: true}
	if sessionID != nil {
		sess, err := s.createdSession(a.ID, *sessionID)
		if err != nil {
			return nil, err
		}
		members, err := s.members(sess.ID)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			member[m.UserID] = true
		}
	} else if _, err := s.settings(); err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	friends, _, err := s.social.ListFriends(ctx, a.ID, 1, maxCandidates)
	if err != nil {
		return nil, internalErr("failed to read friends", err)
	}
	isFriend := make(map[uint]bool, len(friends))
	var users []data.SocialUser
	for _, f := range friends {
		isFriend[f.ID] = true
		if strings.Contains(strings.ToLower(f.Username), q) || strings.Contains(strings.ToLower(f.DisplayName), q) {
			users = append(users, f)
		}
	}
	if a.Access.Has(core.PermSwipeInviteAny) && len([]rune(q)) >= 2 {
		found, _, err := s.social.SearchUsers(ctx, a.ID, q, 1, 20)
		if err != nil {
			return nil, internalErr("failed to search users", err)
		}
		for _, u := range found {
			if !isFriend[u.ID] && u.ID != a.ID {
				users = append(users, u)
			}
		}
	}
	ids := make([]uint, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	reasons, err := s.blockers(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	out := make([]CandidateView, len(users))
	for i, u := range users {
		reason := reasons[u.ID]
		if member[u.ID] {
			reason = "member"
		}
		out[i] = CandidateView{UserView: toUserView(u), Friend: isFriend[u.ID], CanInvite: reason == "", Reason: reason}
	}
	return out, nil
}

// Invite adds people to a running session. From then on their agreement is needed too for the
// new matches (the ones already made stay).
func (s *Service) Invite(ctx context.Context, a Actor, id uuid.UUID, userIDs []uint, withMessage bool) (*SessionView, error) {
	sess, err := s.createdSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	st, err := s.settings()
	if err != nil {
		return nil, err
	}
	others := uniqueOthers(userIDs, a.ID)
	if len(others) == 0 {
		return nil, apperrors.NewValidationErrorWithField("user_ids", "choose at least one person")
	}
	if len(others) > st.MaxParticipants {
		return nil, apperrors.ErrSwipeParticipantsFull
	}
	if _, err := s.checkInvitees(ctx, a, others); err != nil {
		return nil, err
	}
	if err := s.repo.AddMembers(sess.ID, newInvitees(others, s.now()), st.MaxParticipants, s.now()); err != nil {
		return nil, mapErr(err, "failed to invite")
	}
	s.announce(ctx, a, sess, others, withMessage)
	s.notifyParticipants(sess)
	return s.view(a, sess)
}

// Join accepts the invitation of the user.
func (s *Service) Join(a Actor, id uuid.UUID) (*SessionView, error) {
	sess, _, err := s.session(a.ID, id)
	if err != nil {
		return nil, err
	}
	joined, err := s.repo.Join(sess.ID, a.ID, s.now())
	if err != nil {
		return nil, mapErr(err, "failed to join the session")
	}
	if joined {
		s.notifyInvitations(a.ID)
		s.notifyParticipants(sess)
	}
	return s.view(a, sess)
}

// Leave removes the user from the session, or declines the invitation.
func (s *Service) Leave(a Actor, id uuid.UUID) error {
	sess, _, err := s.session(a.ID, id)
	if err != nil {
		return err
	}
	if sess.CreatorID == a.ID {
		return apperrors.ErrSwipeCreatorStays
	}
	return s.remove(sess, a.ID, false)
}

// RemoveParticipant removes somebody from a session of the actor.
func (s *Service) RemoveParticipant(a Actor, id uuid.UUID, userID uint) (*SessionView, error) {
	sess, err := s.createdSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	if userID == a.ID {
		return nil, apperrors.ErrSwipeCreatorStays
	}
	if err := s.remove(sess, userID, true); err != nil {
		return nil, err
	}
	if sess, err = s.repo.Get(id); err != nil {
		return nil, mapErr(err, "failed to read the session")
	}
	return s.view(a, sess)
}

// remove takes a member out of a session and announces what follows: matches the remaining
// members agree on now, or the end when fewer than two are left.
func (s *Service) remove(sess *data.SwipeSession, userID uint, tell bool) error {
	res, err := s.repo.Leave(sess.ID, userID, s.now())
	if err != nil {
		if errors.Is(err, data.ErrSwipeNotMember) {
			return apperrors.NewNotFoundError("participant", userID)
		}
		return mapErr(err, "failed to remove the participant")
	}
	if tell {
		s.publish(userID, EventRemoved, map[string]any{"session_id": sess.UUID.String(), "name": sess.Name})
	}
	s.notifyInvitations(userID)
	if res.Ended {
		s.notifyOver(sess, ChangeEnded)
		return nil
	}
	members, err := s.members(sess.ID)
	if err != nil {
		s.logger.Warn("Failed to announce a departure", zap.String("session", sess.UUID.String()), zap.Error(err))
		return nil
	}
	s.notifySession(sess, ChangeParticipants, members)
	if len(res.NewMatches) > 0 {
		if p, err := s.progress(sess.ID); err == nil {
			s.notifyMatches(sess, members, res.NewMatches, p.Matches)
		}
	}
	return nil
}

func (s *Service) notifyParticipants(sess *data.SwipeSession) {
	members, err := s.members(sess.ID)
	if err != nil {
		s.logger.Warn("Failed to read the participants", zap.String("session", sess.UUID.String()), zap.Error(err))
		return
	}
	s.notifySession(sess, ChangeParticipants, members)
}

// RelationChanged is called when the relation of two users changes (follow, friendship). In
// the running sessions one of them created, the other stays only while they could still be
// invited: ending a friendship takes the former friend out.
func (s *Service) RelationChanged(a, b uint) {
	sessions, err := s.repo.SessionsBetween(a, b)
	if err != nil {
		s.logger.Warn("Failed to check the Swipe Match sessions of a relation", zap.Error(err))
		return
	}
	for i := range sessions {
		sess := &sessions[i]
		other := a
		if sess.CreatorID == a {
			other = b
		}
		access, err := s.access.ResolveUser(sess.CreatorID)
		if err != nil {
			s.logger.Warn("Failed to read the permissions of a session creator", zap.Uint("user_id", sess.CreatorID), zap.Error(err))
			continue
		}
		reasons, err := s.blockers(context.Background(), Actor{ID: sess.CreatorID, Access: access}, []uint{other})
		if err != nil {
			s.logger.Warn("Failed to check a Swipe Match participant", zap.Uint("user_id", other), zap.Error(err))
			continue
		}
		if reasons[other] == "" {
			continue
		}
		if err := s.remove(sess, other, true); err != nil {
			s.logger.Warn("Failed to remove a Swipe Match participant", zap.String("session", sess.UUID.String()),
				zap.Uint("user_id", other), zap.Error(err))
		}
	}
}

// --- the invitation card in a conversation (docs/MESSAGES.md) ---

var _ core.SwipeInvites = (*Service)(nil)

// CanSendCard returns nil when the user may send the card of the session: its creator, while
// it runs.
func (s *Service) CanSendCard(sessionID uuid.UUID, senderID uint) error {
	sess, err := s.createdSession(senderID, sessionID)
	if err != nil {
		return err
	}
	if !sess.Running(s.now()) {
		return apperrors.ErrSwipeOver
	}
	return nil
}

// InviteCards describes the sessions to a viewer: only those they are invited to or a member of.
func (s *Service) InviteCards(ids []uuid.UUID, viewer *core.UserAccess) (map[uuid.UUID]*core.SwipeInviteCard, error) {
	out := make(map[uuid.UUID]*core.SwipeInviteCard, len(ids))
	if viewer == nil {
		return out, nil
	}
	if _, err := s.settings(); err != nil {
		if errors.Is(err, apperrors.ErrSwipeDisabled) {
			return out, nil
		}
		return nil, err
	}
	for _, id := range ids {
		if _, done := out[id]; done {
			continue
		}
		sess, me, err := s.session(viewer.UserID, id)
		if apperrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("swipe card: %w", err)
		}
		views, err := s.views(Actor{ID: viewer.UserID, Access: viewer}, []data.SwipeSession{*sess}, false)
		if err != nil {
			return nil, err
		}
		v := views[0]
		out[id] = &core.SwipeInviteCard{
			ID: v.ID, Name: v.Name, CreatorUsername: v.Creator.Username, Members: len(v.Participants), Cards: v.Cards,
			Joined: me.Status == data.SwipeMemberJoined, Running: v.Running,
		}
	}
	return out, nil
}
