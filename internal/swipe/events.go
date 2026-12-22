package swipe

import (
	"github.com/google/uuid"
	"go.uber.org/zap"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// SSE events, each targeted at one user (the swipe: prefix is in sseTargetedPrefixes). None
// carries a vote: a refusal is never told to anybody, not even as "no match on this card".
const (
	// EventInvited: the user was invited (data: InvitedEvent)
	EventInvited = "swipe:invited"
	// EventInvitations: the pending invitations of the user changed (data: count)
	EventInvitations = "swipe:invitations_changed"
	// EventMatch: a scene became a match (data: MatchEvent), to each member who joined
	EventMatch = "swipe:match"
	// EventProgress: a member voted or undid a vote (data: ProgressEvent), a number of cards only
	EventProgress = "swipe:progress"
	// EventSession: a session changed (data: session_id, what), reload it
	EventSession = "swipe:session"
	// EventRemoved: the user is no longer in the session (data: session_id, name)
	EventRemoved = "swipe:removed"
)

// What changed in a session (EventSession "what").
const (
	ChangeParticipants = "participants"
	ChangeExtended     = "extended"
	ChangeEnded        = "ended"
	ChangeDeleted      = "deleted"
	ChangeRoom         = "room"
)

// InvitedEvent is the data of EventInvited. MessageSent: the invitation also came as a direct
// message, whose own notification is enough.
type InvitedEvent struct {
	SessionID   string   `json:"session_id"`
	Name        string   `json:"name"`
	Creator     UserView `json:"creator"`
	MessageSent bool     `json:"message_sent"`
}

// MatchEvent is the data of EventMatch.
type MatchEvent struct {
	SessionID string    `json:"session_id"`
	Name      string    `json:"name"`
	Scene     SceneCard `json:"scene"`
	Matches   int       `json:"matches"`
}

// ProgressEvent is the data of EventProgress.
type ProgressEvent struct {
	SessionID string `json:"session_id"`
	UserID    uint   `json:"user_id"`
	Voted     int    `json:"voted"`
	Total     int    `json:"total"`
}

func (s *Service) publish(userID uint, kind string, payload any) {
	if s.events != nil {
		s.events.PublishToUser(userID, core.SceneEvent{Type: kind, Data: payload})
	}
}

func joinedOf(members []data.SwipeMember) []data.SwipeMember {
	out := make([]data.SwipeMember, 0, len(members))
	for _, m := range members {
		if m.Status == data.SwipeMemberJoined {
			out = append(out, m)
		}
	}
	return out
}

// notifySession tells the members that the session changed.
func (s *Service) notifySession(sess *data.SwipeSession, what string, members []data.SwipeMember) {
	payload := map[string]any{"session_id": sess.UUID.String(), "what": what}
	for _, m := range members {
		s.publish(m.UserID, EventSession, payload)
	}
}

// notifyOver tells everybody that the session is over; its pending invitations go with it.
func (s *Service) notifyOver(sess *data.SwipeSession, what string) {
	members, err := s.members(sess.ID)
	if err != nil {
		s.logger.Warn("Failed to read the participants of an ended session", zap.String("session", sess.UUID.String()), zap.Error(err))
		return
	}
	s.notifySession(sess, what, members)
	s.notifyInvitees(members)
}

// notifyInvitees refreshes the invitation count of the members who had not joined.
func (s *Service) notifyInvitees(members []data.SwipeMember) {
	for _, m := range members {
		if m.Status == data.SwipeMemberInvited {
			s.notifyInvitations(m.UserID)
		}
	}
}

func (s *Service) notifyInvitations(userID uint) {
	count, err := s.repo.CountInvitations(userID, s.now())
	if err != nil {
		s.logger.Warn("Failed to count the Swipe Match invitations", zap.Uint("user_id", userID), zap.Error(err))
		return
	}
	s.publish(userID, EventInvitations, map[string]any{"count": count})
}

// notifyProgress tells the joined members (the voter's other tabs too) how far a member is.
func (s *Service) notifyProgress(id uuid.UUID, members []data.SwipeMember, userID uint, p data.SwipeProgress) {
	ev := ProgressEvent{SessionID: id.String(), UserID: userID, Voted: p.Voted[userID], Total: p.Total}
	for _, m := range joinedOf(members) {
		s.publish(m.UserID, EventProgress, ev)
	}
}

// notifyMatches announces new matches to the members who joined and may still see scenes. The
// event is the same for everybody and does not tell who completed the match.
func (s *Service) notifyMatches(sess *data.SwipeSession, members []data.SwipeMember, sceneIDs []uint, matches int) {
	if len(sceneIDs) == 0 {
		return
	}
	rows, err := s.repo.SceneRows(sceneIDs)
	if err != nil {
		s.logger.Warn("Failed to read the matched scenes", zap.String("session", sess.UUID.String()), zap.Error(err))
		return
	}
	for _, m := range joinedOf(members) {
		if !s.canSwipe(m.UserID) {
			continue
		}
		for _, id := range sceneIDs {
			row, ok := rows[id]
			if !ok {
				continue
			}
			s.publish(m.UserID, EventMatch, MatchEvent{SessionID: sess.UUID.String(), Name: sess.Name, Scene: toSceneCard(row), Matches: matches})
		}
	}
}

// canSwipe tells whether a user may still take part: swipe:use and scenes:view.
func (s *Service) canSwipe(userID uint) bool {
	return s.access.UserHasPermission(userID, core.PermSwipeUse) && s.access.UserHasPermission(userID, core.PermScenesView)
}
