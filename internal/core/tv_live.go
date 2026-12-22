package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/time/rate"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Live side of the TV channels (docs/TV_CHANNELS.md, "Chat, reactions and viewers"): a chat, the
// reactions floating over the video and the number of viewers. All of it is in memory and
// bounded. The events go through the SSE stream of the users tuned to the channel, whose access
// is checked again for each event (publishLive).

// Events of the live side, always targeted at one user (the tv: family of the SSE filter).
const (
	// TVViewersEvent: {viewers: {channel id: number}}, the counts that changed
	TVViewersEvent = "tv:viewers"
	// TVChatEvent: {channel_id, message}, a message sent or whose reactions changed
	TVChatEvent = "tv:chat"
	// TVChatDeletedEvent: {channel_id, id, rev}
	TVChatDeletedEvent = "tv:chat_deleted"
	// TVReactionsEvent: {channel_id, reactions: {key: count}}, those of a short moment, no names
	TVReactionsEvent = "tv:reactions"
)

const (
	// tvLiveFlush gathers the reactions and the changes of the viewers into one event
	tvLiveFlush = 200 * time.Millisecond
	// tvLiveSweep is how often the tabs gone without a word are looked for, while there are some
	tvLiveSweep = 15 * time.Second
	// tvLiveWindow is the window of the rate limits of the settings
	tvLiveWindow = 10 * time.Second
	// tvLiveKinds bounds the different reactions of one event, the rest is dropped
	tvLiveKinds = 30
)

// TVChatLimits are the caps of the reactions on a message (0: none).
type TVChatLimits struct {
	MaxKinds   int `json:"max_kinds"`
	MaxPerUser int `json:"max_per_user"`
}

// TVChatReactionLimits returns the caps, the same as those of the messages between users.
func TVChatReactionLimits() TVChatLimits {
	return TVChatLimits{MaxKinds: defaultMaxReactionKinds, MaxPerUser: defaultMaxReactionsPerUser}
}

// TVAccessResolver gives the live access of a user (RBACService).
type TVAccessResolver interface {
	ResolveUser(userID uint) (*UserAccess, error)
}

// TVUserCards gives the name and avatar of a user (data.SocialRepository).
type TVUserCards interface {
	GetUser(ctx context.Context, userID uint) (*data.SocialUser, error)
}

// TVChatMessage is a message of the chat of a channel. Never changed once shared: a change makes
// a copy with a higher Rev.
type TVChatMessage struct {
	ID        int64                 `json:"id"`
	Rev       int64                 `json:"rev"`
	User      MessageUser           `json:"user"`
	Text      string                `json:"text"`
	At        int64                 `json:"at"` // Unix milliseconds
	Reactions []MessageReactionView `json:"reactions"`
}

type tvRoom struct {
	messages []TVChatMessage
	rev      int64
}

type tvLimitKey struct {
	userID uint
	kind   string
}

type tvLimit struct {
	limiter *rate.Limiter
	perTime int
	used    time.Time
}

// tvLive is the state of the live side.
type tvLive struct {
	mu      sync.Mutex
	seq     int64 // ids and revisions of the messages
	rooms   map[uint]*tvRoom
	pending map[uint]map[string]int // reactions to send, by channel
	limits  map[tvLimitKey]*tvLimit
	flush   *time.Timer
	sweep   *time.Timer
	stopped bool

	flushMu sync.Mutex // one flush at a time: the counts are sent in order
	sent    map[uint]int
}

func newTVLive() *tvLive {
	// The ids go on after a restart: a client never takes a new message for an old one
	return &tvLive{seq: time.Now().UnixMilli(), rooms: map[uint]*tvRoom{}, limits: map[tvLimitKey]*tvLimit{}, sent: map[uint]int{}}
}

// allow takes a token of a user, for at most limit actions of a kind per tvLiveWindow.
func (l *tvLive) allow(userID uint, kind string, limit int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := tvLimitKey{userID, kind}
	entry := l.limits[key]
	if entry == nil || entry.perTime != limit {
		entry = &tvLimit{limiter: rate.NewLimiter(rate.Every(tvLiveWindow/time.Duration(limit)), limit), perTime: limit}
		l.limits[key] = entry
	}
	entry.used = now
	return entry.limiter.AllowN(now, 1)
}

func (l *tvLive) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	for _, timer := range []*time.Timer{l.flush, l.sweep} {
		if timer != nil {
			timer.Stop()
		}
	}
}

// flushSoon sends what is waiting in a moment.
func (s *TVService) flushSoon() {
	l := s.live
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.flush == nil && !l.stopped {
		l.flush = time.AfterFunc(tvLiveFlush, s.flushLive)
	}
}

// flushLive sends the reactions gathered and the counts that changed.
func (s *TVService) flushLive() {
	l := s.live
	l.flushMu.Lock()
	defer l.flushMu.Unlock()
	l.mu.Lock()
	pending := l.pending
	l.pending, l.flush = nil, nil
	l.mu.Unlock()

	rooms := s.viewers.rooms(s.now())
	if len(rooms) > 0 {
		l.mu.Lock()
		if l.sweep == nil && !l.stopped {
			l.sweep = time.AfterFunc(tvLiveSweep, s.sweepLive)
		}
		l.mu.Unlock()
	}

	cfg := s.Settings()
	changed := map[uint]int{}
	if !cfg.ShowViewers {
		l.sent = map[uint]int{}
	} else {
		for id, users := range rooms {
			if n := users.visible(); n != l.sent[id] {
				changed[id] = n
			}
		}
		for id := range l.sent {
			if rooms[id] == nil {
				changed[id] = 0
			}
		}
		for id, n := range changed {
			l.sent[id] = n
			if n == 0 {
				delete(l.sent, id)
			}
		}
	}
	if len(rooms) == 0 || (len(changed) == 0 && len(pending) == 0) || s.eventBus == nil {
		return
	}
	channels, err := s.onAirChannels()
	if err != nil {
		return // the clients read the counts again with their heartbeat
	}
	everybody := map[uint]bool{}
	for _, users := range rooms {
		for id := range users {
			everybody[id] = true
		}
	}
	for userID := range everybody {
		access := s.liveAccess(userID)
		counts := map[uint]int{}
		for i := range channels {
			ch := &channels[i]
			if access == nil || !s.mayWatch(ch, access) {
				continue
			}
			if n, ok := changed[ch.ID]; ok {
				counts[ch.ID] = n
			}
			_, tuned := rooms[ch.ID][userID]
			if reactions := pending[ch.ID]; tuned && len(reactions) > 0 && cfg.ReactionsEnabled && ch.ReactionsEnabled {
				s.eventBus.PublishToUser(userID, SceneEvent{Type: TVReactionsEvent, Data: map[string]any{"channel_id": ch.ID, "reactions": reactions}})
			}
		}
		if len(counts) > 0 {
			s.eventBus.PublishToUser(userID, SceneEvent{Type: TVViewersEvent, Data: map[string]any{"viewers": counts}})
		}
	}
}

// sweepLive forgets the tabs gone without a word, the rate limits that are over and the chats of
// the channels that are gone or off.
func (s *TVService) sweepLive() {
	l := s.live
	l.mu.Lock()
	l.sweep = nil
	l.mu.Unlock()
	if channels, err := s.onAirChannels(); err == nil {
		on := tvChannelIDs(channels)
		now := s.now()
		l.mu.Lock()
		for id := range l.rooms {
			if !slices.Contains(on, id) {
				delete(l.rooms, id)
			}
		}
		for key, entry := range l.limits {
			if now.Sub(entry.used) > 2*tvLiveWindow {
				delete(l.limits, key)
			}
		}
		l.mu.Unlock()
	}
	s.flushLive()
}

// liveAccess returns the current access of a user who may watch the TV, nil otherwise.
func (s *TVService) liveAccess(userID uint) *UserAccess {
	if s.access == nil {
		return nil
	}
	access, err := s.access.ResolveUser(userID)
	if err != nil || !access.Has(PermTVWatch) || !access.Has(PermScenesView) {
		return nil
	}
	return access
}

// publishLive sends an event to the users tuned to a channel who may still watch it.
func (s *TVService) publishLive(ch *data.TVChannel, event SceneEvent) {
	if s.eventBus == nil {
		return
	}
	for userID := range s.viewers.rooms(s.now())[ch.ID] {
		if access := s.liveAccess(userID); access != nil && s.mayWatch(ch, access) {
			s.eventBus.PublishToUser(userID, event)
		}
	}
}

// chatChannel returns a channel the viewer may watch and whose chat is on.
func (s *TVService) chatChannel(viewer *UserAccess, id uint) (*data.TVChannel, error) {
	ch, err := s.watchable(viewer, id)
	if err != nil {
		return nil, err
	}
	if !s.Settings().ChatEnabled || !ch.ChatEnabled {
		return nil, apperrors.NewForbiddenErrorWithCode("the chat of this channel is turned off", "TV_CHAT_DISABLED")
	}
	return ch, nil
}

// Chat returns the last messages of a channel, oldest first, and their revision.
func (s *TVService) Chat(viewer *UserAccess, channelID uint) ([]TVChatMessage, int64, error) {
	if _, err := s.chatChannel(viewer, channelID); err != nil {
		return nil, 0, err
	}
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	room := s.live.rooms[channelID]
	if room == nil {
		return []TVChatMessage{}, 0, nil
	}
	return append([]TVChatMessage{}, room.messages...), room.rev, nil
}

// cleanTVChat trims a message; the control characters are refused, but for the line breaks.
func cleanTVChat(text string, maxLength int) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	fail := func(message string) (string, error) {
		return "", apperrors.NewValidationErrorWithField("text", message)
	}
	if text == "" {
		return fail("empty message")
	}
	if utf8.RuneCountInString(text) > maxLength {
		return fail(fmt.Sprintf("a message has at most %d characters", maxLength))
	}
	if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) {
		return fail("invalid character in the message")
	}
	return text, nil
}

func (s *TVService) userCard(ctx context.Context, userID uint) (MessageUser, error) {
	if s.users == nil {
		return MessageUser{ID: userID}, nil
	}
	u, err := s.users.GetUser(ctx, userID)
	if err != nil {
		return MessageUser{}, fmt.Errorf("failed to read the user: %w", err)
	}
	return messageUserFrom(u), nil
}

// SendChat adds a message to the chat of a channel.
func (s *TVService) SendChat(ctx context.Context, viewer *UserAccess, channelID uint, text string) (*TVChatMessage, error) {
	ch, err := s.chatChannel(viewer, channelID)
	if err != nil {
		return nil, err
	}
	cfg := s.Settings()
	if text, err = cleanTVChat(text, cfg.ChatMaxLength); err != nil {
		return nil, err
	}
	if !s.live.allow(viewer.UserID, "chat", cfg.ChatRateLimit, s.now()) {
		return nil, apperrors.ErrMessageRateLimited()
	}
	user, err := s.userCard(ctx, viewer.UserID)
	if err != nil {
		return nil, err
	}
	l := s.live
	l.mu.Lock()
	l.seq++
	msg := TVChatMessage{ID: l.seq, Rev: l.seq, User: user, Text: text, At: s.now().UnixMilli(), Reactions: []MessageReactionView{}}
	room := l.rooms[channelID]
	if room == nil {
		room = &tvRoom{}
		l.rooms[channelID] = room
	}
	room.rev = msg.Rev
	room.messages = append(room.messages, msg)
	if extra := len(room.messages) - cfg.ChatHistory; extra > 0 {
		room.messages = slices.Clone(room.messages[extra:])
	}
	l.mu.Unlock()
	s.publishLive(ch, SceneEvent{Type: TVChatEvent, Data: map[string]any{"channel_id": channelID, "message": msg}})
	return &msg, nil
}

// changeChat runs fn on a message of a channel, under the lock.
func (l *tvLive) changeChat(channelID uint, id int64, fn func(room *tvRoom, i int) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	room := l.rooms[channelID]
	if room == nil {
		return apperrors.ErrMessageNotFound()
	}
	i := slices.IndexFunc(room.messages, func(m TVChatMessage) bool { return m.ID == id })
	if i < 0 {
		return apperrors.ErrMessageNotFound()
	}
	return fn(room, i)
}

// DeleteChat deletes a message: the viewer's own, or anyone's for a moderator (moderate).
func (s *TVService) DeleteChat(viewer *UserAccess, channelID uint, id int64, moderate bool) error {
	// Also while the chat is off: what was said can still be removed
	ch, err := s.watchable(viewer, channelID)
	if err != nil {
		return err
	}
	var rev int64
	if err := s.live.changeChat(channelID, id, func(room *tvRoom, i int) error {
		if !moderate && room.messages[i].User.ID != viewer.UserID {
			return apperrors.NewForbiddenError("this message is not yours")
		}
		s.live.seq++
		rev = s.live.seq
		room.rev = rev
		room.messages = slices.Delete(slices.Clone(room.messages), i, i+1)
		return nil
	}); err != nil {
		return err
	}
	s.publishLive(ch, SceneEvent{Type: TVChatDeletedEvent, Data: map[string]any{"channel_id": channelID, "id": id, "rev": rev}})
	return nil
}

// checkTVReaction accepts an emoji or an emote of the server.
func (s *TVService) checkTVReaction(key string) error {
	switch CheckReactionKey(key, s.emotes) {
	case ReactionKeyOK:
		return nil
	case ReactionKeyUnknownEmote:
		return apperrors.NewValidationErrorWithField("emoji", "no such emote")
	default:
		return apperrors.NewValidationErrorWithField("emoji", "not an emoji or a server emote")
	}
}

// ReactToChat adds (or removes) a reaction of the viewer to a message. One that is there already,
// or not there to remove, changes nothing.
func (s *TVService) ReactToChat(ctx context.Context, viewer *UserAccess, channelID uint, id int64, key string, add bool) (*TVChatMessage, error) {
	ch, err := s.chatChannel(viewer, channelID)
	if err != nil {
		return nil, err
	}
	if add {
		if err := s.checkTVReaction(key); err != nil {
			return nil, err
		}
	}
	if !s.live.allow(viewer.UserID, "chat_reaction", s.Settings().ReactionRateLimit, s.now()) {
		return nil, apperrors.ErrReactionRateLimited()
	}
	user, err := s.userCard(ctx, viewer.UserID)
	if err != nil {
		return nil, err
	}
	var msg TVChatMessage
	changed := false
	if err := s.live.changeChat(channelID, id, func(room *tvRoom, i int) error {
		msg = room.messages[i]
		reactions, err := tvToggleReaction(msg.Reactions, key, ReactionUser{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName}, add)
		if err != nil || reactions == nil {
			return err
		}
		changed = true
		s.live.seq++
		msg.Reactions, msg.Rev, room.rev = reactions, s.live.seq, s.live.seq
		room.messages[i] = msg
		return nil
	}); err != nil {
		return nil, err
	}
	if changed {
		s.publishLive(ch, SceneEvent{Type: TVChatEvent, Data: map[string]any{"channel_id": channelID, "message": msg}})
	}
	return &msg, nil
}

// tvToggleReaction returns a copy of the reactions of a message with the one of a user added or
// removed, nil when it changes nothing.
func tvToggleReaction(list []MessageReactionView, key string, user ReactionUser, add bool) ([]MessageReactionView, error) {
	group, mine, there := -1, 0, false
	for i, r := range list {
		if r.Emoji == key {
			group = i
		}
		if slices.ContainsFunc(r.Users, func(u ReactionUser) bool { return u.ID == user.ID }) {
			mine++
			there = there || r.Emoji == key
		}
	}
	if add == there {
		return nil, nil
	}
	if add && group < 0 && len(list) >= defaultMaxReactionKinds {
		return nil, apperrors.ErrReactionLimit(fmt.Sprintf("a message can have at most %d different reactions", defaultMaxReactionKinds))
	}
	if add && mine >= defaultMaxReactionsPerUser {
		return nil, apperrors.ErrReactionLimit(fmt.Sprintf("you can add at most %d reactions to a message", defaultMaxReactionsPerUser))
	}
	out := append([]MessageReactionView{}, list...)
	if group < 0 {
		return append(out, MessageReactionView{Emoji: key, Count: 1, Users: []ReactionUser{user}}), nil
	}
	users := []ReactionUser{}
	for _, u := range out[group].Users {
		if u.ID != user.ID {
			users = append(users, u)
		}
	}
	if add {
		users = append(users, user)
	}
	if len(users) == 0 {
		return slices.Delete(out, group, group+1), nil
	}
	out[group] = MessageReactionView{Emoji: key, Count: len(users), Users: users}
	return out, nil
}

// React floats a reaction over the video for everyone tuned to the channel. The reactions of a
// short moment leave together, as numbers without names.
func (s *TVService) React(viewer *UserAccess, channelID uint, key string) error {
	ch, err := s.watchable(viewer, channelID)
	if err != nil {
		return err
	}
	cfg := s.Settings()
	if !cfg.ReactionsEnabled || !ch.ReactionsEnabled {
		return apperrors.NewForbiddenErrorWithCode("the reactions of this channel are turned off", "TV_REACTIONS_DISABLED")
	}
	if err := s.checkTVReaction(key); err != nil {
		return err
	}
	if !s.live.allow(viewer.UserID, "reaction", cfg.ReactionRateLimit, s.now()) {
		return apperrors.ErrReactionRateLimited()
	}
	l := s.live
	l.mu.Lock()
	if l.pending == nil {
		l.pending = map[uint]map[string]int{}
	}
	kinds := l.pending[channelID]
	if kinds == nil {
		kinds = map[string]int{}
		l.pending[channelID] = kinds
	}
	if _, known := kinds[key]; known || len(kinds) < tvLiveKinds {
		kinds[key]++
	}
	l.mu.Unlock()
	s.flushSoon()
	return nil
}
