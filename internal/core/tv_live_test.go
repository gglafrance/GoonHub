package core

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

type tvFakeAccess struct {
	mu    sync.Mutex
	users map[uint]*UserAccess
}

func (f *tvFakeAccess) ResolveUser(id uint) (*UserAccess, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u := f.users[id]; u != nil {
		return u, nil
	}
	return nil, apperrors.NewNotFoundError("user", id)
}

func (f *tvFakeAccess) set(u *UserAccess) {
	f.mu.Lock()
	f.users[u.UserID] = u
	f.mu.Unlock()
}

func (f *tvFakeAccess) GetUser(_ context.Context, id uint) (*data.SocialUser, error) {
	return &data.SocialUser{ID: id, Username: fmt.Sprintf("user%d", id), DisplayName: fmt.Sprintf("User %d", id), AvatarVersion: 7}, nil
}

type tvFakeEmotes struct{}

func (tvFakeEmotes) HasEmote(name string) bool { return name == "pog" }

const (
	tvAll = uint(iota + 1)
	tvMods
	tvMine // personal, of user 2
	tvMute // chat and reactions off
)

type tvLiveLab struct {
	t       *testing.T
	s       *TVService
	bus     *EventBus
	access  *tvFakeAccess
	streams map[uint]<-chan SceneEvent
}

// newTVLiveLab has users 2 and 3, moderator 4, administrator 1 and invisible user 5.
func newTVLiveLab(t *testing.T, settings string) *tvLiveLab {
	t.Helper()
	repo := mocks.NewMockTVRepository(gomock.NewController(t))
	repo.EXPECT().GetSettings().Return([]byte(settings), nil).AnyTimes()
	owner := uint(2)
	channel := func(id uint, live bool) data.TVChannel {
		return data.TVChannel{ID: id, Enabled: true, Audience: data.TVAudienceEveryone, ChatEnabled: live, ReactionsEnabled: live}
	}
	mods, mine := channel(tvMods, true), channel(tvMine, true)
	mods.Audience, mods.Roles, mine.OwnerUserID = data.TVAudienceRoles, []string{"moderator"}, &owner
	repo.EXPECT().ListAllChannels().Return([]data.TVChannel{channel(tvAll, true), mods, mine, channel(tvMute, false)}, nil).AnyTimes()

	user := func(id uint, role string, super bool) *UserAccess {
		return NewUserAccess(id, role, super, PermTVWatch, PermScenesView, PermTVPersonal)
	}
	access := &tvFakeAccess{users: map[uint]*UserAccess{}}
	for _, u := range []*UserAccess{user(1, "admin", true), user(2, "user", false), user(3, "user", false), user(4, "moderator", false), user(5, "user", false)} {
		access.set(u)
	}
	lab := &tvLiveLab{t: t, bus: NewEventBus(zap.NewNop()), access: access, streams: map[uint]<-chan SceneEvent{}}
	lab.s = NewTVService(TVServiceDeps{Repo: repo, EventBus: lab.bus, Presence: tvFakePresence{5: true}, Access: access, Users: access, Emotes: tvFakeEmotes{}})
	t.Cleanup(lab.s.Stop)
	for id := range access.users {
		_, lab.streams[id] = lab.bus.SubscribeUser(id)
	}
	return lab
}

func (l *tvLiveLab) user(id uint) *UserAccess {
	u, err := l.access.ResolveUser(id)
	if err != nil {
		l.t.Fatal(err)
	}
	return u
}

func (l *tvLiveLab) tune(id, channel uint) *TVPulse {
	l.t.Helper()
	pulse, err := l.s.Heartbeat(context.Background(), l.user(id), channel, "tab")
	if err != nil {
		l.t.Fatalf("user %d on channel %d: %v", id, channel, err)
	}
	return pulse
}

// drain flushes, then returns the events of a user of one type.
func (l *tvLiveLab) drain(id uint, kind string) []map[string]any {
	l.s.flushLive()
	var out []map[string]any
	for {
		select {
		case ev := <-l.streams[id]:
			if ev.Type == kind {
				out = append(out, ev.Data.(map[string]any))
			}
		default:
			return out
		}
	}
}

const tvLiveOn = `{"enabled": true, "personal_enabled": true}`

func TestTVChat(t *testing.T) {
	lab := newTVLiveLab(t, tvLiveOn)
	ctx, s := context.Background(), lab.s
	lab.tune(2, tvAll)
	lab.tune(5, tvAll) // invisible: not counted, but in the room
	lab.tune(3, tvMute)
	msg, err := s.SendChat(ctx, lab.user(2), tvAll, "  hello\r\nthere ")
	if err != nil {
		t.Fatal(err)
	}
	if msg.Text != "hello\nthere" || msg.User != (MessageUser{ID: 2, Username: "user2", DisplayName: "User 2", AvatarVersion: 7}) {
		t.Fatalf("message = %+v", msg)
	}
	for id, want := range map[uint]int{2: 1, 5: 1, 3: 0, 1: 0} {
		if got := lab.drain(id, TVChatEvent); len(got) != want {
			t.Errorf("user %d got %d messages, want %d", id, len(got), want)
		}
	}
	list, rev, err := s.Chat(lab.user(3), tvAll)
	if err != nil || len(list) != 1 || rev != msg.Rev {
		t.Fatalf("history = %+v, %d, %v", list, rev, err)
	}
	if pulse := lab.tune(3, tvAll); pulse.ChatRev != rev || *pulse.Viewers != 2 {
		t.Fatalf("pulse = %+v", pulse)
	}

	// Reactions on the message: one per user and key, the shared copy never changes
	reacted, err := s.ReactToChat(ctx, lab.user(3), tvAll, msg.ID, ":pog:", true)
	if err != nil || len(reacted.Reactions) != 1 || reacted.Rev <= msg.Rev || len(msg.Reactions) != 0 {
		t.Fatalf("reacted = %+v, %v", reacted, err)
	}
	if again, err := s.ReactToChat(ctx, lab.user(3), tvAll, msg.ID, ":pog:", true); err != nil || again.Rev != reacted.Rev {
		t.Fatalf("reacting again = %+v, %v", again, err)
	}
	if two, err := s.ReactToChat(ctx, lab.user(2), tvAll, msg.ID, ":pog:", true); err != nil || two.Reactions[0].Count != 2 || reacted.Reactions[0].Count != 1 {
		t.Fatalf("second = %+v, first = %+v, %v", two, reacted, err)
	}
	if _, err := s.ReactToChat(ctx, lab.user(3), tvAll, msg.ID, ":nope:", true); !apperrors.IsValidation(err) {
		t.Fatalf("unknown emote: %v", err)
	}

	// Deleting: one's own, or a moderator's
	if err := s.DeleteChat(lab.user(3), tvAll, msg.ID, false); err == nil {
		t.Fatal("someone else's message was deleted")
	}
	if err := s.DeleteChat(lab.user(4), tvAll, msg.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := lab.drain(2, TVChatDeletedEvent); len(got) != 1 || got[0]["id"] != msg.ID {
		t.Fatalf("deletion events = %+v", got)
	}
	if err := s.DeleteChat(lab.user(2), tvAll, msg.ID, false); err == nil {
		t.Fatal("deleted twice")
	}
	if list, _, _ := s.Chat(lab.user(2), tvAll); len(list) != 0 {
		t.Fatalf("left = %+v", list)
	}
}

func TestTVChat_Bounds(t *testing.T) {
	lab := newTVLiveLab(t, `{"enabled": true, "chat_history": 10, "chat_max_length": 20, "chat_rate_limit": 100}`)
	ctx := context.Background()
	for _, text := range []string{"", "  \n ", strings.Repeat("é", 21), "a\x00b", "a\xffb"} {
		if _, err := lab.s.SendChat(ctx, lab.user(2), tvAll, text); !apperrors.IsValidation(err) {
			t.Errorf("%q: %v", text, err)
		}
	}
	for i := range 100 {
		if _, err := lab.s.SendChat(ctx, lab.user(2), tvAll, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	list, _, _ := lab.s.Chat(lab.user(2), tvAll)
	if len(list) != 10 || list[0].Text != "90" || list[9].Text != "99" {
		t.Fatalf("history = %+v", list)
	}
	now := time.Now()
	lab.s.now = func() time.Time { return now }
	limited := 0
	for range 150 {
		if _, err := lab.s.SendChat(ctx, lab.user(3), tvAll, "x"); err != nil {
			limited++
		}
	}
	if limited != 50 {
		t.Fatalf("%d messages refused, want 50", limited)
	}
}

// Who may not watch a channel reads, writes and receives nothing of it.
func TestTVLive_Audience(t *testing.T) {
	lab := newTVLiveLab(t, tvLiveOn)
	ctx, s := context.Background(), lab.s
	for name, c := range map[string]struct{ user, channel uint }{"roles": {2, tvMods}, "personal": {3, tvMine}, "personal, administrator": {1, tvMine}} {
		u := lab.user(c.user)
		if _, _, err := s.Chat(u, c.channel); !apperrors.IsNotFound(err) {
			t.Errorf("%s, reading: %v", name, err)
		}
		if _, err := s.SendChat(ctx, u, c.channel, "x"); !apperrors.IsNotFound(err) {
			t.Errorf("%s, writing: %v", name, err)
		}
		if err := s.React(u, c.channel, "🔥"); !apperrors.IsNotFound(err) {
			t.Errorf("%s, reacting: %v", name, err)
		}
		if err := s.DeleteChat(u, c.channel, 1, true); !apperrors.IsNotFound(err) {
			t.Errorf("%s, moderating: %v", name, err)
		}
	}
	if _, err := s.SendChat(ctx, lab.user(1), tvMute, "x"); err == nil {
		t.Error("wrote in a chat that is off")
	}
	if err := s.React(lab.user(1), tvMute, "🔥"); err == nil {
		t.Error("reacted on a channel without reactions")
	}

	// A role lost while tuned: nothing more, without waiting for the next heartbeat
	lab.tune(4, tvMods)
	lab.tune(1, tvMods)
	lab.drain(4, "")
	lab.access.set(NewUserAccess(4, "user", false, PermTVWatch, PermScenesView))
	if _, err := s.SendChat(ctx, lab.user(1), tvMods, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := s.React(lab.user(1), tvMods, "🔥"); err != nil {
		t.Fatal(err)
	}
	lab.tune(1, tvMods)
	if got := append(lab.drain(4, TVChatEvent), lab.drain(4, TVReactionsEvent)...); len(got) != 0 {
		t.Fatalf("a former moderator got %+v", got)
	}
	// The counts name only the channels one may watch
	lab.tune(2, tvMine)
	for _, ev := range lab.drain(1, TVViewersEvent) {
		if _, found := ev["viewers"].(map[uint]int)[tvMine]; found {
			t.Fatal("an administrator got the viewers of a personal channel")
		}
	}
}

func TestTVReactions(t *testing.T) {
	lab := newTVLiveLab(t, `{"enabled": true, "reaction_rate_limit": 10}`)
	lab.tune(2, tvAll)
	lab.tune(3, tvMute)
	lab.s.live.mu.Lock()
	lab.s.live.flush = time.NewTimer(time.Hour) // only the flushes of the test
	lab.s.live.mu.Unlock()
	limited := 0
	for range 40 {
		if lab.s.React(lab.user(2), tvAll, "🔥") != nil {
			limited++
		}
	}
	if err := lab.s.React(lab.user(3), tvAll, ":pog:"); err != nil {
		t.Fatal(err)
	}
	if err := lab.s.React(lab.user(3), tvAll, "text"); !apperrors.IsValidation(err) {
		t.Fatalf("text as a reaction: %v", err)
	}
	if limited < 28 {
		t.Fatalf("%d reactions refused", limited)
	}
	got := lab.drain(2, TVReactionsEvent)
	if len(got) != 1 {
		t.Fatalf("%d events for a burst, want 1", len(got))
	}
	if kinds := got[0]["reactions"].(map[string]int); kinds["🔥"] != 40-limited || kinds[":pog:"] != 1 {
		t.Fatalf("reactions = %v", kinds)
	}
	if got := lab.drain(3, TVReactionsEvent); len(got) != 0 {
		t.Fatalf("another channel got %+v", got)
	}
}

func TestTVViewersEvents(t *testing.T) {
	lab := newTVLiveLab(t, tvLiveOn)
	lab.tune(2, tvAll)
	lab.tune(3, tvAll)
	last := func(id, channel uint) any {
		events := lab.drain(id, TVViewersEvent)
		if len(events) == 0 {
			return nil
		}
		if n, ok := events[len(events)-1]["viewers"].(map[uint]int)[channel]; ok {
			return n
		}
		return nil
	}
	if n := last(2, tvAll); n != 2 {
		t.Fatalf("after two joined: %v", n)
	}
	lab.tune(3, tvAll) // the same tab again
	lab.tune(5, tvAll) // invisible: nothing may show that they came
	if n := last(2, tvAll); n != nil {
		t.Fatalf("an event without a change: %v", n)
	}
	lab.tune(3, tvMute)
	if n := last(2, tvAll); n != 1 {
		t.Fatalf("after one zapped: %v", n)
	}
	lab.s.Leave(lab.user(3), "tab")
	if n := last(2, tvMute); n != 0 {
		t.Fatalf("after one left: %v", n)
	}
}

func TestTVLiveSettings(t *testing.T) {
	for name, change := range map[string]func(*TVSettings){
		"history": func(s *TVSettings) { s.ChatHistory = 5 },
		"length":  func(s *TVSettings) { s.ChatMaxLength = 0 },
		"rate":    func(s *TVSettings) { s.ReactionRateLimit = 0 },
		"text":    func(s *TVSettings) { s.ReactionEmojis = []string{"hello"} },
		"twice":   func(s *TVSettings) { s.ReactionEmojis = []string{"🔥", "🔥"} },
		"many":    func(s *TVSettings) { s.ReactionEmojis = make([]string, 25) },
	} {
		cfg := DefaultTVSettings()
		change(&cfg)
		if err := cfg.Validate(); !apperrors.IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A patch leaves the settings in use alone
	repo := mocks.NewMockTVRepository(gomock.NewController(t))
	repo.EXPECT().GetSettings().Return([]byte(`{}`), nil).AnyTimes()
	repo.EXPECT().SaveSettings(gomock.Any(), uint(1)).Return(nil).AnyTimes()
	s := NewTVService(TVServiceDeps{Repo: repo})
	before := s.Settings()
	res, err := s.UpdateSettings([]byte(`{"reaction_emojis": ["👀", ":pog:"]}`), 1)
	if err != nil || len(res.Settings.ReactionEmojis) != 2 || before.ReactionEmojis[0] != "🔥" {
		t.Fatalf("updated = %+v, before = %v, %v", res, before.ReactionEmojis, err)
	}
	if res, err = s.UpdateSettings([]byte(`{"reaction_emojis": null}`), 1); err != nil || res.Settings.ReactionEmojis == nil {
		t.Fatalf("null list = %+v, %v", res, err)
	}
}

func TestTVLive_Concurrent(t *testing.T) {
	lab := newTVLiveLab(t, `{"enabled": true, "chat_history": 20, "chat_rate_limit": 100, "reaction_rate_limit": 200}`)
	ctx := context.Background()
	var wg sync.WaitGroup
	for id := uint(1); id <= 5; id++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u := lab.user(id)
			for i := range 60 {
				_, _ = lab.s.Heartbeat(ctx, u, tvAll+uint(i%2)*3, "tab")
				if msg, err := lab.s.SendChat(ctx, u, tvAll, "x"); err == nil {
					_, _ = lab.s.ReactToChat(ctx, u, tvAll, msg.ID, "🔥", true)
					_ = lab.s.DeleteChat(u, tvAll, msg.ID, i%3 == 0)
				}
				_ = lab.s.React(u, tvAll, "🔥")
				_, _, _ = lab.s.Chat(u, tvAll)
				if i%10 == 0 {
					lab.s.sweepLive()
				}
				lab.s.Leave(u, "tab")
			}
		}()
	}
	wg.Wait()
	if n := len(lab.s.viewers.rooms(time.Now())); n != 0 {
		t.Fatalf("%d channels still watched", n)
	}
}
