// Package swipe is Swipe Match (docs/SWIPE_MATCH.md): a few users swipe through the same deck
// of scenes, each on their own device; the scenes they agree on become matches, which can fill
// a Goon2gether room.
//
// What a member learns of the others is their progress (how many cards) and the matches, never
// a vote: no answer, event or error of this package tells how somebody else voted.
package swipe

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/lifecycle"
	"goonhub/internal/together"
)

const (
	maxNameLength   = 100
	minDeckSize     = 5
	maxSessionsList = 100
	sweepInterval   = time.Minute
)

// Social is what the invitations need of the social graph (data.SocialRepository).
type Social interface {
	GetUser(ctx context.Context, userID uint) (*data.SocialUser, error)
	FriendIDs(ctx context.Context, userID uint) ([]uint, error)
	ListFriends(ctx context.Context, userID uint, page, limit int) ([]data.SocialUser, int64, error)
	SearchUsers(ctx context.Context, viewerID uint, query string, page, limit int) ([]data.SocialUser, int64, error)
}

// Privacy reads the privacy settings (core.PrivacyService).
type Privacy interface {
	VisibleTo(ctx context.Context, viewerID uint, ownerIDs []uint, key string) (map[uint]bool, error)
	CanViewAll(ctx context.Context, viewerID, ownerID uint, keys ...string) (bool, error)
}

// Accesses resolves the permissions of other users (core.RBACService).
type Accesses interface {
	ResolveUser(userID uint) (*core.UserAccess, error)
	UserHasPermission(userID uint, permission string) bool
}

// Events sends personal live events (core.EventBus).
type Events interface {
	PublishToUser(userID uint, event core.SceneEvent)
}

// Messenger sends the invitations as direct messages (core.MessageService).
type Messenger interface {
	SendDirect(ctx context.Context, sender core.MessageActor, recipientID uint, in core.SendMessageInput) (*core.ConversationView, *core.MessageView, error)
}

// Rooms are the Goon2gether lobbies (together.Hub).
type Rooms interface {
	CreateLobby(a together.Actor, in together.CreateInput) (*together.Summary, error)
	AddToQueue(a together.Actor, id uuid.UUID, items []together.ItemInput) (queued, suggested int, err error)
	InviteCard(id uuid.UUID, inviterID uint, viewer *core.UserAccess) (*core.LobbyInviteCard, error)
	AcceptInvite(id uuid.UUID, inviterID, userID uint, username string) error
}

// Service is Swipe Match.
type Service struct {
	repo    data.SwipeRepository
	social  Social
	privacy Privacy
	access  Accesses
	events  Events
	decks   *DeckBuilder
	logger  *zap.Logger
	now     func() time.Time

	messages Messenger // nil: no invitation by message
	rooms    Rooms     // nil: Goon2gether is off
	maxQueue int       // items a room holds (0: no limit)

	manager  *lifecycle.Manager
	stopOnce sync.Once
}

// NewService creates the service. SetMessenger and SetRooms add the optional parts.
func NewService(repo data.SwipeRepository, social Social, privacy Privacy, access Accesses, events Events, decks *DeckBuilder, logger *zap.Logger) *Service {
	return &Service{
		repo: repo, social: social, privacy: privacy, access: access, events: events, decks: decks, logger: logger,
		now: time.Now, manager: lifecycle.NewManager(logger),
	}
}

// SetMessenger lets the invitations be sent as direct messages too.
func (s *Service) SetMessenger(m Messenger) { s.messages = m }

// SetRooms lets the matches fill a Goon2gether room of at most maxQueue items (0: no limit).
func (s *Service) SetRooms(r Rooms, maxQueue int) { s.rooms, s.maxQueue = r, maxQueue }

func internalErr(message string, err error) error { return apperrors.NewInternalError(message, err) }

// mapErr maps a repository error to its API error.
func mapErr(err error, message string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apperrors.ErrSwipeSessionNotFound
	case errors.Is(err, data.ErrSwipeActiveLimit):
		return apperrors.ErrSwipeActiveLimit
	case errors.Is(err, data.ErrSwipeEnded):
		return apperrors.ErrSwipeOver
	case errors.Is(err, data.ErrSwipeNotMember):
		return apperrors.ErrSwipeSessionNotFound
	case errors.Is(err, data.ErrSwipeNotInDeck):
		return apperrors.ErrSwipeCardNotFound
	case errors.Is(err, data.ErrSwipeSceneGone):
		return apperrors.ErrSwipeSceneGone
	case errors.Is(err, data.ErrSwipeAlreadyVoted):
		return apperrors.ErrSwipeAlreadyVoted
	case errors.Is(err, data.ErrSwipeNotLastVote):
		return apperrors.ErrSwipeNotLastVote
	case errors.Is(err, data.ErrSwipeMatchFinal):
		return apperrors.ErrSwipeMatchFinal
	case errors.Is(err, data.ErrSwipeMembersFull):
		return apperrors.ErrSwipeParticipantsFull
	case errors.Is(err, data.ErrSwipeAlreadyMember):
		return apperrors.ErrSwipeAlreadyMember
	}
	return internalErr(message, err)
}

// settings reads the instance settings and refuses when Swipe Match is off.
func (s *Service) settings() (*data.SwipeSettings, error) {
	st, err := s.repo.GetSettings()
	if err != nil {
		return nil, internalErr("failed to read the Swipe Match settings", err)
	}
	if !st.Enabled {
		return nil, apperrors.ErrSwipeDisabled
	}
	return st, nil
}

// session loads a session the user is a member of or invited to (not found otherwise).
func (s *Service) session(userID uint, id uuid.UUID) (*data.SwipeSession, *data.SwipeParticipant, error) {
	if _, err := s.settings(); err != nil {
		return nil, nil, err
	}
	sess, err := s.repo.Get(id)
	if err != nil {
		return nil, nil, mapErr(err, "failed to read the session")
	}
	me, err := s.repo.Member(sess.ID, userID)
	if err != nil {
		return nil, nil, internalErr("failed to read the session", err)
	}
	if me == nil {
		return nil, nil, apperrors.ErrSwipeSessionNotFound
	}
	return sess, me, nil
}

// joinedSession is session for a member who joined: the cards and matches are theirs to see.
func (s *Service) joinedSession(userID uint, id uuid.UUID) (*data.SwipeSession, *data.SwipeParticipant, error) {
	sess, me, err := s.session(userID, id)
	if err != nil {
		return nil, nil, err
	}
	if me.Status != data.SwipeMemberJoined {
		return nil, nil, apperrors.ErrSwipeNotJoined
	}
	return sess, me, nil
}

// createdSession is session for its creator.
func (s *Service) createdSession(userID uint, id uuid.UUID) (*data.SwipeSession, error) {
	sess, _, err := s.session(userID, id)
	if err != nil {
		return nil, err
	}
	if sess.CreatorID != userID {
		return nil, apperrors.ErrSwipeCreatorOnly
	}
	return sess, nil
}

// Config gives the limits of the creation form.
func (s *Service) Config() (*ConfigView, error) {
	st, err := s.repo.GetSettings()
	if err != nil {
		return nil, internalErr("failed to read the Swipe Match settings", err)
	}
	return &ConfigView{
		Enabled: st.Enabled, MaxParticipants: st.MaxParticipants, MaxDeckSize: st.MaxDeckSize, DefaultDeckSize: st.DefaultDeckSize,
		DefaultMinDuration: st.DefaultMinDuration, SessionLifetimeHours: st.SessionLifetimeHours,
		MaxActiveSessions: st.MaxActiveSessions, Together: s.rooms != nil,
	}, nil
}

// Summary gives the pending invitations of the user (none while Swipe Match is off).
func (s *Service) Summary(userID uint) (*SummaryView, error) {
	st, err := s.repo.GetSettings()
	if err != nil {
		return nil, internalErr("failed to read the Swipe Match settings", err)
	}
	out := &SummaryView{Enabled: st.Enabled}
	if st.Enabled {
		if out.Invitations, err = s.repo.CountInvitations(userID, s.now()); err != nil {
			return nil, internalErr("failed to count the invitations", err)
		}
	}
	return out, nil
}

// List gives the sessions of the user, the running ones first.
func (s *Service) List(a Actor) ([]SessionView, error) {
	if _, err := s.settings(); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListForUser(a.ID, maxSessionsList)
	if err != nil {
		return nil, internalErr("failed to list the sessions", err)
	}
	return s.views(a, rows, false)
}

// Get gives a session of the user, with its room.
func (s *Service) Get(a Actor, id uuid.UUID) (*SessionView, error) {
	sess, _, err := s.session(a.ID, id)
	if err != nil {
		return nil, err
	}
	return s.view(a, sess)
}

func (s *Service) view(a Actor, sess *data.SwipeSession) (*SessionView, error) {
	views, err := s.views(a, []data.SwipeSession{*sess}, true)
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) views(a Actor, rows []data.SwipeSession, withRoom bool) ([]SessionView, error) {
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	members, err := s.repo.Members(ids)
	if err != nil {
		return nil, internalErr("failed to read the participants", err)
	}
	progress, err := s.repo.Progress(ids)
	if err != nil {
		return nil, internalErr("failed to read the progress", err)
	}
	out := make([]SessionView, len(rows))
	for i := range rows {
		out[i] = s.toView(a, &rows[i], members[rows[i].ID], progress[rows[i].ID])
		if withRoom && out[i].Joined {
			out[i].Room = s.roomView(a, &rows[i])
		}
	}
	return out, nil
}

func (s *Service) toView(a Actor, r *data.SwipeSession, members []data.SwipeMember, p data.SwipeProgress) SessionView {
	v := SessionView{
		ID: r.UUID.String(), Name: r.Name, Rule: r.Rule, Source: SourceView{Kind: r.Source.Kind},
		Running: r.Running(s.now()), CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, EndedAt: r.EndedAt,
		IsCreator: r.CreatorID == a.ID, Cards: p.Total, Voted: p.Voted[a.ID],
		Participants: make([]ParticipantView, 0, len(members)),
	}
	if v.IsCreator {
		v.Source.Label, v.Source.MinDuration, v.Source.MaxDuration = r.Source.Label, r.Source.MinDuration, r.Source.MaxDuration
	}
	switch {
	case r.EndReason != nil:
		v.EndReason = *r.EndReason
	case !v.Running:
		v.EndReason = data.SwipeEndExpired
	}
	for _, m := range members {
		pv := ParticipantView{UserView: memberUser(m), Status: m.Status, IsCreator: m.UserID == r.CreatorID, Voted: p.Voted[m.UserID]}
		if pv.IsCreator {
			v.Creator = pv.UserView
		}
		if m.UserID == a.ID {
			v.Joined = m.Status == data.SwipeMemberJoined
		}
		v.Participants = append(v.Participants, pv)
	}
	if v.Joined {
		v.Matches = p.Matches
	}
	return v
}

// Create makes a session: the deck is drawn now and is the same for everybody. The other
// participants are invited; the creator has joined already.
func (s *Service) Create(ctx context.Context, a Actor, in CreateInput) (*SessionView, error) {
	st, err := s.settings()
	if err != nil {
		return nil, err
	}
	others := uniqueOthers(in.ParticipantIDs, a.ID)
	if len(others) == 0 {
		return nil, apperrors.NewValidationErrorWithField("participant_ids", "invite at least one person")
	}
	if len(others)+1 > st.MaxParticipants {
		return nil, apperrors.ErrSwipeParticipantsFull
	}
	rule := in.Rule
	switch {
	case rule == "":
		rule = data.SwipeRuleAll
	case rule != data.SwipeRuleAll && rule != data.SwipeRuleMajority:
		return nil, apperrors.NewValidationErrorWithField("rule", "rule must be all or majority")
	}
	if rule == data.SwipeRuleMajority && len(others) < 2 {
		return nil, apperrors.NewValidationErrorWithField("rule", "the majority rule needs at least three people")
	}
	size := in.DeckSize
	if size == 0 {
		size = st.DefaultDeckSize
	}
	if size < minDeckSize || size > st.MaxDeckSize {
		return nil, apperrors.NewValidationErrorWithField("deck_size", fmt.Sprintf("a deck has %d to %d cards", minDeckSize, st.MaxDeckSize))
	}
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > maxNameLength {
		return nil, apperrors.NewValidationErrorWithField("name", fmt.Sprintf("a name has at most %d characters", maxNameLength))
	}
	invited, err := s.checkInvitees(ctx, a, others)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = defaultName(invited)
	}
	source, err := s.decks.Resolve(a, in.Source, st)
	if err != nil {
		return nil, err
	}
	scenes, err := s.decks.Draw(ctx, a, source, append([]uint{a.ID}, others...), nil, size)
	if err != nil {
		return nil, err
	}
	if len(scenes) == 0 {
		return nil, apperrors.ErrSwipeEmptyDeck
	}

	now := s.now()
	sess := &data.SwipeSession{
		CreatorID: a.ID, Name: name, Rule: rule, Source: *source, CreatedAt: now, UpdatedAt: now,
		ExpiresAt: now.Add(time.Duration(st.SessionLifetimeHours) * time.Hour),
	}
	members := []data.SwipeParticipant{{UserID: a.ID, Status: data.SwipeMemberJoined, Seed: rand.Int64(), InvitedAt: now, JoinedAt: &now}}
	members = append(members, newInvitees(others, now)...)
	if err := s.repo.Create(sess, members, scenes, st.MaxActiveSessions, now); err != nil {
		return nil, mapErr(err, "failed to create the session")
	}
	s.logger.Info("Swipe Match session created", zap.Uint("user_id", a.ID), zap.String("session", sess.UUID.String()),
		zap.Int("participants", len(members)), zap.Int("cards", len(scenes)), zap.String("source", source.Kind))
	s.announce(ctx, a, sess, others, in.SendMessage == nil || *in.SendMessage)
	return s.view(a, sess)
}

func newInvitees(ids []uint, now time.Time) []data.SwipeParticipant {
	out := make([]data.SwipeParticipant, len(ids))
	for i, id := range ids {
		out[i] = data.SwipeParticipant{UserID: id, Status: data.SwipeMemberInvited, Seed: rand.Int64(), InvitedAt: now}
	}
	return out
}

// defaultName is "Swipe with bob", "Swipe with bob and 2 more".
func defaultName(invited []data.SocialUser) string {
	name := "Swipe with " + invited[0].Username
	if n := len(invited) - 1; n > 0 {
		name += fmt.Sprintf(" and %d more", n)
	}
	if r := []rune(name); len(r) > maxNameLength {
		name = string(r[:maxNameLength])
	}
	return name
}

func uniqueOthers(ids []uint, me uint) []uint {
	seen := map[uint]bool{0: true, me: true}
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Extend adds cards to the deck ("more cards"), from the same source.
func (s *Service) Extend(ctx context.Context, a Actor, id uuid.UUID, count int) (*SessionView, error) {
	sess, err := s.createdSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	if !sess.Running(s.now()) {
		return nil, apperrors.ErrSwipeOver
	}
	st, err := s.settings()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		count = st.DefaultDeckSize
	}
	if count < 1 || count > st.MaxDeckSize {
		return nil, apperrors.NewValidationErrorWithField("count", fmt.Sprintf("add 1 to %d cards", st.MaxDeckSize))
	}
	deck, err := s.repo.DeckSceneIDs(sess.ID)
	if err != nil {
		return nil, internalErr("failed to read the deck", err)
	}
	if len(deck) >= st.MaxDeckSize {
		return nil, apperrors.ErrSwipeDeckFull
	}
	members, err := s.members(sess.ID)
	if err != nil {
		return nil, err
	}
	userIDs := make([]uint, len(members))
	for i, m := range members {
		userIDs[i] = m.UserID
	}
	scenes, err := s.decks.Draw(ctx, a, &sess.Source, userIDs, deck, min(count, st.MaxDeckSize-len(deck)))
	if err != nil {
		return nil, err
	}
	added := 0
	if len(scenes) > 0 {
		if added, err = s.repo.Extend(sess.ID, scenes, st.MaxDeckSize, s.now()); err != nil {
			return nil, mapErr(err, "failed to add cards")
		}
	}
	if added == 0 {
		return nil, apperrors.ErrSwipeNoMoreCards
	}
	s.notifySession(sess, ChangeExtended, joinedOf(members))
	return s.view(a, sess)
}

// End closes a session of the user: no more votes, the matches stay.
func (s *Service) End(a Actor, id uuid.UUID) (*SessionView, error) {
	sess, err := s.createdSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	ended, err := s.repo.End(sess.ID, data.SwipeEndByCreator, s.now())
	if err != nil {
		return nil, internalErr("failed to end the session", err)
	}
	if ended {
		s.notifyOver(sess, ChangeEnded)
	}
	if sess, err = s.repo.Get(id); err != nil {
		return nil, mapErr(err, "failed to read the session")
	}
	return s.view(a, sess)
}

// Delete removes a session of the user, with its votes and matches, for everybody.
func (s *Service) Delete(a Actor, id uuid.UUID) error {
	sess, err := s.createdSession(a.ID, id)
	if err != nil {
		return err
	}
	members, err := s.members(sess.ID)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(sess.ID); err != nil {
		return internalErr("failed to delete the session", err)
	}
	s.notifySession(sess, ChangeDeleted, members)
	s.notifyInvitees(members)
	return nil
}

func (s *Service) members(sessionID uint) ([]data.SwipeMember, error) {
	m, err := s.repo.Members([]uint{sessionID})
	if err != nil {
		return nil, internalErr("failed to read the participants", err)
	}
	return m[sessionID], nil
}
