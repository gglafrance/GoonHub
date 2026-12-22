package swipe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/persistence/migrator"
	"goonhub/internal/together"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Swipe Match against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database),
// with the real social graph and privacy settings; permissions, events, messages and rooms are
// recorded.

type sentEvent struct {
	User  uint
	Event core.SceneEvent
}

type fakeWorld struct {
	mu      sync.Mutex
	events  []sentEvent
	denied  map[string]bool // "<user>:<permission>"
	sent    []uint          // recipients of direct messages
	lobby   uuid.UUID
	created []together.CreateInput
	added   [][]together.ItemInput
	joined  []uint
}

func (w *fakeWorld) PublishToUser(userID uint, ev core.SceneEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, sentEvent{userID, ev})
}

func (w *fakeWorld) deny(userID uint, perm string) {
	w.denied[fmt.Sprintf("%d:%s", userID, perm)] = true
}

func (w *fakeWorld) UserHasPermission(userID uint, perm string) bool {
	return perm != core.PermSwipeInviteAny && !w.denied[fmt.Sprintf("%d:%s", userID, perm)]
}

func (w *fakeWorld) ResolveUser(userID uint) (*core.UserAccess, error) { return accessOf(userID), nil }

func (w *fakeWorld) SendDirect(_ context.Context, _ core.MessageActor, to uint, _ core.SendMessageInput) (*core.ConversationView, *core.MessageView, error) {
	w.sent = append(w.sent, to)
	return nil, nil, nil
}

func (w *fakeWorld) CreateLobby(_ together.Actor, in together.CreateInput) (*together.Summary, error) {
	w.lobby = uuid.New()
	w.created = append(w.created, in)
	return &together.Summary{ID: w.lobby.String()}, nil
}

func (w *fakeWorld) AddToQueue(_ together.Actor, id uuid.UUID, items []together.ItemInput) (int, int, error) {
	w.lobby = id
	w.added = append(w.added, items)
	return len(items), 0, nil
}

func (w *fakeWorld) InviteCard(id uuid.UUID, _ uint, _ *core.UserAccess) (*core.LobbyInviteCard, error) {
	if id != w.lobby {
		return nil, nil
	}
	return &core.LobbyInviteCard{ID: id.String(), Name: "room", Joinable: true}, nil
}

func (w *fakeWorld) AcceptInvite(_ uuid.UUID, _, userID uint, _ string) error {
	w.joined = append(w.joined, userID)
	return nil
}

// of returns the events of a type sent to a user ("" type: all).
func (w *fakeWorld) of(userID uint, kind string) []core.SceneEvent {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []core.SceneEvent
	for _, e := range w.events {
		if e.User == userID && (kind == "" || e.Event.Type == kind) {
			out = append(out, e.Event)
		}
	}
	return out
}

func (w *fakeWorld) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = nil
}

type fakePlaylists struct{ scenes []uint }

func (p *fakePlaylists) GetByUUID(_ *core.UserAccess, id string) (*core.PlaylistDetail, error) {
	d := &core.PlaylistDetail{}
	d.Name = "secret playlist"
	for _, s := range p.scenes {
		d.Scenes = append(d.Scenes, core.PlaylistSceneEntry{Scene: data.Scene{ID: s}})
	}
	return d, nil
}

func accessOf(userID uint, extra ...string) *core.UserAccess {
	return core.NewUserAccess(userID, "user", false, append([]string{core.PermScenesView, core.PermSwipeUse, core.PermSwipeCreate,
		core.PermSwipeInvite, core.PermTogetherUse, core.PermTogetherHost, core.PermMessagesUse}, extra...)...)
}

type fixture struct {
	t         *testing.T
	db        *gorm.DB
	repo      *data.SwipeRepositoryImpl
	social    *data.SocialRepositoryImpl
	svc       *Service
	world     *fakeWorld
	playlists *fakePlaylists
	prefix    string
	now       time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run the Swipe Match integration tests")
	}
	if err := migrator.Run(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	f := &fixture{t: t, db: db, prefix: "swipe-" + uuid.NewString()[:8], now: time.Now().Truncate(time.Second),
		world: &fakeWorld{denied: map[string]bool{}}, playlists: &fakePlaylists{}}
	t.Cleanup(func() {
		db.Unscoped().Where("stored_path LIKE ?", "/"+f.prefix+"/%").Delete(&data.Scene{})
		db.Where("username LIKE ?", f.prefix+"-%").Delete(&data.User{})
	})
	f.repo, f.social = data.NewSwipeRepository(db), data.NewSocialRepository(db)
	privacy := core.NewPrivacyService(data.NewPrivacyRepository(db), f.social, zap.NewNop())
	decks := NewDeckBuilder(f.repo, nil, nil, nil, f.playlists, data.NewRouletteRepository(db), privacy)
	f.svc = NewService(f.repo, f.social, privacy, f.world, f.world, decks, zap.NewNop())
	f.svc.now = func() time.Time { return f.now }
	f.svc.SetMessenger(f.world)
	f.svc.SetRooms(f.world, 500)
	return f
}

func (f *fixture) user(name string) Actor {
	f.t.Helper()
	u := &data.User{Username: f.prefix + "-" + name, Password: "x", Role: "user"}
	if err := f.db.Create(u).Error; err != nil {
		f.t.Fatalf("create user: %v", err)
	}
	return Actor{ID: u.ID, Username: u.Username, Access: accessOf(u.ID)}
}

func (f *fixture) friends(a Actor, others ...Actor) {
	f.t.Helper()
	for _, b := range others {
		if _, err := f.social.SendFriendRequest(context.Background(), a.ID, b.ID); err != nil {
			f.t.Fatal(err)
		}
		if _, err := f.social.AcceptFriendRequest(context.Background(), b.ID, a.ID); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) scenes(n int) []uint {
	f.t.Helper()
	ids := make([]uint, n)
	for i := range ids {
		s := &data.Scene{Title: fmt.Sprintf("scene %d", i), StoredPath: fmt.Sprintf("/%s/%d.mp4", f.prefix, i), Duration: 300,
			ThumbnailPath: "x", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := f.db.Create(s).Error; err != nil {
			f.t.Fatalf("create scene: %v", err)
		}
		ids[i] = s.ID
	}
	return ids
}

// session creates a running session on the scenes, everybody joined.
func (f *fixture) session(rule string, scenes []uint, creator Actor, others ...Actor) uuid.UUID {
	f.t.Helper()
	f.playlists.scenes = scenes
	f.friends(creator, others...)
	ids := make([]uint, len(others))
	for i, o := range others {
		ids[i] = o.ID
	}
	v, err := f.svc.Create(context.Background(), creator, CreateInput{Rule: rule, ParticipantIDs: ids, DeckSize: max(len(scenes), minDeckSize),
		Source: SourceInput{Kind: data.SwipeSourcePlaylist, PlaylistUUID: "p"}})
	if err != nil {
		f.t.Fatalf("create: %v", err)
	}
	if v.Cards != len(scenes) {
		f.t.Fatalf("deck of %d cards, want %d", v.Cards, len(scenes))
	}
	id := uuid.MustParse(v.ID)
	for _, o := range others {
		if _, err := f.svc.Join(o, id); err != nil {
			f.t.Fatalf("join: %v", err)
		}
	}
	f.world.reset()
	return id
}

func (f *fixture) vote(a Actor, id uuid.UUID, scene uint, vote int) *VoteView {
	f.t.Helper()
	v, err := f.svc.Vote(a, id, scene, vote)
	if err != nil {
		f.t.Fatalf("vote of %s on %d: %v", a.Username, scene, err)
	}
	return v
}

func (f *fixture) matchIDs(a Actor, id uuid.UUID) []uint {
	f.t.Helper()
	m, err := f.svc.Matches(a, id)
	if err != nil {
		f.t.Fatalf("matches: %v", err)
	}
	out := []uint{}
	for _, v := range m {
		out = append(out, v.Scene.ID)
	}
	return out
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got error %v, want %v", err, want)
	}
}

const (
	no    = data.SwipeVoteNo
	yes   = data.SwipeVoteYes
	super = data.SwipeVoteSuper
)

func TestSwipe_InvitationToMatch(t *testing.T) {
	f := newFixture(t)
	alice, bob := f.user("alice"), f.user("bob")
	f.friends(alice, bob)
	scenes := f.scenes(6)
	f.playlists.scenes = scenes
	ctx := context.Background()
	v, err := f.svc.Create(ctx, alice, CreateInput{ParticipantIDs: []uint{bob.ID, bob.ID, alice.ID}, DeckSize: 6, Source: SourceInput{Kind: "playlist"}})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(v.ID)
	if v.Name != "Swipe with "+bob.Username || !v.IsCreator || !v.Joined || len(v.Participants) != 2 || v.Source.Label != "secret playlist" {
		t.Fatalf("created session = %+v", v)
	}
	if len(f.world.of(bob.ID, EventInvited)) != 1 || !slices.Equal(f.world.sent, []uint{bob.ID}) {
		t.Fatalf("bob invited by %d events and messages %v", len(f.world.of(bob.ID, EventInvited)), f.world.sent)
	}
	if s, err := f.svc.Summary(bob.ID); err != nil || s.Invitations != 1 {
		t.Fatalf("summary = %+v, %v", s, err)
	}

	// Invited, not joined: the session, not its cards, matches nor source details
	pending, err := f.svc.Get(bob, id)
	if err != nil || pending.Joined || pending.Source.Label != "" {
		t.Fatalf("pending view = %+v, %v", pending, err)
	}
	_, err = f.svc.Deck(bob, id, 5)
	wantErr(t, err, apperrors.ErrSwipeNotJoined)
	_, err = f.svc.Matches(bob, id)
	wantErr(t, err, apperrors.ErrSwipeNotJoined)
	_, err = f.svc.Vote(bob, id, scenes[0], yes)
	wantErr(t, err, apperrors.ErrSwipeNotJoined)
	f.vote(alice, id, scenes[0], yes) // bob is waited for
	if got := f.matchIDs(alice, id); len(got) != 0 {
		t.Fatalf("matches before bob joined: %v", got)
	}

	if _, err := f.svc.Join(bob, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(bob, id); err != nil {
		t.Fatalf("joining twice: %v", err)
	}
	f.world.reset()
	r := f.vote(bob, id, scenes[0], super)
	if !r.Changed || r.Match == nil || r.Match.ID != scenes[0] || r.Matches != 1 {
		t.Fatalf("vote = %+v", r)
	}
	for _, u := range []Actor{alice, bob} {
		if n := len(f.world.of(u.ID, EventMatch)); n != 1 {
			t.Errorf("%s got %d match events, want 1", u.Username, n)
		}
	}
	m, err := f.svc.Matches(alice, id)
	if err != nil || len(m) != 1 || !m[0].Super || m[0].MyVote != "yes" {
		t.Fatalf("matches = %+v, %v", m, err)
	}

	// Not a member: the session does not exist
	carol := f.user("carol")
	_, err = f.svc.Get(carol, id)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)
	_, err = f.svc.Vote(carol, id, scenes[1], yes)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)
	// A participant does not manage it
	_, err = f.svc.End(bob, id)
	wantErr(t, err, apperrors.ErrSwipeCreatorOnly)
	wantErr(t, f.svc.Delete(bob, id), apperrors.ErrSwipeCreatorOnly)
}

func TestSwipe_RulesWithThree(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.user("a"), f.user("b"), f.user("c")
	scenes := f.scenes(5)
	f.friends(a, b, c)

	all := f.session(data.SwipeRuleAll, scenes, a, b, c)
	f.vote(a, all, scenes[0], yes)
	if r := f.vote(b, all, scenes[0], yes); r.Match != nil {
		t.Fatal("two of three made a match under the everybody rule")
	}
	if r := f.vote(c, all, scenes[0], yes); r.Match == nil {
		t.Fatal("three of three did not match")
	}

	most := f.session(data.SwipeRuleMajority, scenes, a, b, c)
	f.vote(a, most, scenes[0], yes)
	if r := f.vote(b, most, scenes[0], yes); r.Match == nil {
		t.Fatal("two of three did not match under the majority rule")
	}
	f.world.reset()
	// The last vote on a match changes nothing for the others, and a refusal is not echoed
	if r := f.vote(c, most, scenes[0], no); r.Match != nil {
		t.Fatal("a refusal answered with the match moment")
	}
	if n := len(f.world.of(a.ID, EventMatch)); n != 0 {
		t.Fatalf("%d more match events", n)
	}
	// Super likes rank first
	f.vote(a, most, scenes[1], super)
	f.vote(b, most, scenes[1], yes)
	if got := f.matchIDs(c, most); !slices.Equal(got, []uint{scenes[1], scenes[0]}) {
		t.Fatalf("ranking = %v", got)
	}

	_, err := f.svc.Create(context.Background(), a, CreateInput{Rule: data.SwipeRuleMajority, ParticipantIDs: []uint{b.ID}})
	if !apperrors.IsValidation(err) {
		t.Fatalf("majority of two accepted: %v", err)
	}
}

// Everybody votes on every card at the same time, each vote sent twice: one match per scene
// and one notification per member and match.
func TestSwipe_ConcurrentVotes(t *testing.T) {
	f := newFixture(t)
	users := []Actor{f.user("a"), f.user("b"), f.user("c"), f.user("d")}
	scenes := f.scenes(8)
	id := f.session(data.SwipeRuleAll, scenes, users[0], users[1:]...)
	var wg sync.WaitGroup
	var mu sync.Mutex
	changed := 0
	for _, u := range users {
		for _, s := range scenes {
			for range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					r, err := f.svc.Vote(u, id, s, yes)
					if err != nil {
						t.Errorf("vote: %v", err)
						return
					}
					if r.Changed {
						mu.Lock()
						changed++
						mu.Unlock()
					}
				}()
			}
		}
	}
	wg.Wait()
	if want := len(users) * len(scenes); changed != want {
		t.Errorf("%d votes recorded, want %d", changed, want)
	}
	for _, u := range users {
		if got := f.matchIDs(u, id); len(got) != len(scenes) {
			t.Errorf("%d matches, want %d", len(got), len(scenes))
		}
		seen := map[uint]int{}
		for _, e := range f.world.of(u.ID, EventMatch) {
			seen[e.Data.(MatchEvent).Scene.ID]++
		}
		for _, s := range scenes {
			if seen[s] != 1 {
				t.Errorf("%s notified %d times of the match %d", u.Username, seen[s], s)
			}
		}
	}
}

func TestSwipe_RetryAndUndo(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	scenes := f.scenes(5)
	id := f.session(data.SwipeRuleAll, scenes, a, b)

	f.vote(a, id, scenes[0], no)
	f.world.reset()
	if r := f.vote(a, id, scenes[0], no); r.Changed || r.Voted != 1 {
		t.Fatalf("retry = %+v", r)
	}
	if n := len(f.world.of(b.ID, "")); n != 0 {
		t.Fatalf("a retry sent %d events", n)
	}
	_, err := f.svc.Vote(a, id, scenes[0], yes)
	wantErr(t, err, apperrors.ErrSwipeAlreadyVoted)

	// Undo the last vote only, once
	f.vote(a, id, scenes[1], yes)
	_, err = f.svc.Undo(a, id, scenes[0])
	wantErr(t, err, apperrors.ErrSwipeNotLastVote)
	u, err := f.svc.Undo(a, id, scenes[1])
	if err != nil || !u.Undone || u.Card == nil || u.Card.ID != scenes[1] || u.Voted != 1 {
		t.Fatalf("undo = %+v, %v", u, err)
	}
	if u, err = f.svc.Undo(a, id, scenes[1]); err != nil || u.Undone {
		t.Fatalf("second undo = %+v, %v", u, err)
	}
	f.vote(b, id, scenes[1], yes)
	if got := f.matchIDs(b, id); len(got) != 0 {
		t.Fatalf("an undone vote made a match: %v", got)
	}

	// The vote that made the match, then lost its answer: sent again it still tells the match
	f.world.reset()
	if r := f.vote(a, id, scenes[1], yes); r.Match == nil || !r.Changed {
		t.Fatalf("match = %+v", r)
	}
	if r := f.vote(a, id, scenes[1], yes); r.Match == nil || r.Changed {
		t.Fatalf("retried match = %+v", r)
	}
	if n := len(f.world.of(a.ID, EventMatch)); n != 1 {
		t.Fatalf("%d match events, want 1", n)
	}
	// A match is final, for both
	for _, u := range []Actor{a, b} {
		_, err = f.svc.Undo(u, id, scenes[1])
		wantErr(t, err, apperrors.ErrSwipeMatchFinal)
	}
	d, err := f.svc.Deck(a, id, 10)
	if err != nil || d.LastVote == nil || d.LastVote.Undoable || d.LastVote.Vote != "yes" || len(d.Cards) != 3 || d.Remaining != 3 {
		t.Fatalf("deck = %+v, %v", d, err)
	}
}

func TestSwipe_LeavingAndRemoval(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.user("a"), f.user("b"), f.user("c")
	scenes := f.scenes(5)
	id := f.session(data.SwipeRuleAll, scenes, a, b, c)
	for _, u := range []Actor{a, b} {
		f.vote(u, id, scenes[0], yes) // c has not voted
		f.vote(u, id, scenes[1], yes) // c refuses it
	}
	f.vote(c, id, scenes[1], no)
	wantErr(t, f.svc.Leave(a, id), apperrors.ErrSwipeCreatorStays)

	f.world.reset()
	if err := f.svc.Leave(c, id); err != nil {
		t.Fatal(err)
	}
	// Only the card c had not voted on: the other one would tell that c refused it
	if got := f.matchIDs(a, id); !slices.Equal(got, []uint{scenes[0]}) {
		t.Fatalf("matches after the departure = %v, want %v", got, scenes[:1])
	}
	for _, u := range []Actor{a, b} {
		if n := len(f.world.of(u.ID, EventMatch)); n != 1 {
			t.Errorf("%d match events, want 1", n)
		}
	}
	if n := len(f.world.of(c.ID, EventMatch)); n != 0 {
		t.Error("the user who left was told of a match")
	}
	_, err := f.svc.Get(c, id)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)

	// Invited again: the earlier votes are still there
	if _, err := f.svc.Invite(context.Background(), a, id, []uint{c.ID}, false); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Invite(context.Background(), a, id, []uint{c.ID}, false)
	wantErr(t, err, apperrors.ErrSwipeAlreadyMember)
	if _, err := f.svc.Join(c, id); err != nil {
		t.Fatal(err)
	}
	if d, err := f.svc.Deck(c, id, 10); err != nil || d.Voted != 1 {
		t.Fatalf("deck of a returning member = %+v, %v", d, err)
	}

	f.world.reset()
	if _, err := f.svc.RemoveParticipant(a, id, c.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.world.of(c.ID, EventRemoved)) != 1 {
		t.Error("the removed user was not told")
	}
	// Two left, then one: the session ends
	v, err := f.svc.RemoveParticipant(a, id, b.ID)
	if err != nil || v.Running || v.EndReason != data.SwipeEndAlone || v.Matches != 1 {
		t.Fatalf("session of a single member = %+v, %v", v, err)
	}
	_, err = f.svc.Vote(a, id, scenes[2], yes)
	wantErr(t, err, apperrors.ErrSwipeOver)
}

func TestSwipe_FriendshipEnded(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.user("a"), f.user("b"), f.user("c")
	id := f.session(data.SwipeRuleAll, f.scenes(5), a, b, c)
	// b and c are not friends: nothing to check between them
	f.svc.RelationChanged(b.ID, c.ID)
	if v, _ := f.svc.Get(a, id); len(v.Participants) != 3 {
		t.Fatalf("%d participants, want 3", len(v.Participants))
	}
	if _, err := f.social.RemoveFriend(context.Background(), b.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.RelationChanged(b.ID, a.ID)
	_, err := f.svc.Deck(b, id, 5)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)
	if v, _ := f.svc.Get(a, id); len(v.Participants) != 2 || !v.Running {
		t.Fatalf("session after the end of a friendship = %+v", v)
	}
	if len(f.world.of(b.ID, EventRemoved)) != 1 {
		t.Error("the former friend was not told")
	}
	_, err = f.svc.Invite(context.Background(), a, id, []uint{b.ID}, true)
	if apperrors.GetCode(err) != "SWIPE_INVITE_FRIENDS_ONLY" {
		t.Fatalf("invitation of a former friend: %v", err)
	}
}

func TestSwipe_InviteRules(t *testing.T) {
	f := newFixture(t)
	a, friend, stranger, shy, barred := f.user("a"), f.user("friend"), f.user("stranger"), f.user("shy"), f.user("barred")
	f.friends(a, friend, shy, barred)
	f.world.deny(barred.ID, core.PermSwipeUse)
	if err := data.NewPrivacyRepository(f.db).SaveSettings(context.Background(), shy.ID, map[string]string{core.PrivacySwipeInvites: string(core.AudiencePrivate)}, nil); err != nil {
		t.Fatal(err)
	}
	list, err := f.svc.Candidates(context.Background(), a, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint]string{}
	for _, c := range list {
		got[c.ID] = c.Reason
	}
	if want := map[uint]string{friend.ID: "", shy.ID: "privacy", barred.ID: "permission"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	f.playlists.scenes = f.scenes(5)
	for u, code := range map[uint]string{stranger.ID: "SWIPE_INVITE_FRIENDS_ONLY", shy.ID: "SWIPE_INVITE_NOT_ALLOWED", barred.ID: "SWIPE_INVITE_CANNOT_USE"} {
		_, err := f.svc.Create(context.Background(), a, CreateInput{ParticipantIDs: []uint{friend.ID, u}, Source: SourceInput{Kind: "playlist"}})
		if apperrors.GetCode(err) != code {
			t.Errorf("got %v, want %s", err, code)
		}
	}
	a.Access = accessOf(a.ID, core.PermSwipeInviteAny)
	if _, err := f.svc.Create(context.Background(), a, CreateInput{ParticipantIDs: []uint{stranger.ID}, Source: SourceInput{Kind: "playlist"}}); apperrors.GetCode(err) != "SWIPE_INVITE_NOT_ALLOWED" {
		t.Errorf("the privacy of a stranger was ignored: %v", err)
	}
}

func TestSwipe_TrashedScene(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	scenes := f.scenes(5)
	id := f.session(data.SwipeRuleAll, scenes, a, b)
	f.vote(a, id, scenes[0], yes)
	f.vote(b, id, scenes[0], yes)
	f.vote(a, id, scenes[1], yes)
	if err := f.db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id IN ?", scenes[:2]).Error; err != nil {
		t.Fatal(err)
	}
	f.world.reset()
	_, err := f.svc.Vote(b, id, scenes[1], yes)
	wantErr(t, err, apperrors.ErrSwipeSceneGone)
	d, err := f.svc.Deck(b, id, 10)
	if err != nil || d.Total != 3 || d.Voted != 0 || len(d.Cards) != 3 {
		t.Fatalf("deck with trashed scenes = %+v, %v", d, err)
	}
	for _, c := range d.Cards {
		if slices.Contains(scenes[:2], c.ID) {
			t.Errorf("trashed scene %d still dealt", c.ID)
		}
	}
	if got := f.matchIDs(a, id); len(got) != 0 {
		t.Fatalf("trashed match still shown: %v", got)
	}
	_, err = f.svc.OpenRoom(context.Background(), a, id, RoomInput{})
	wantErr(t, err, apperrors.ErrSwipeNoMatches)
	// Restored: everything is back
	if err := f.db.Exec("UPDATE scenes SET trashed_at = NULL WHERE id IN ?", scenes[:2]).Error; err != nil {
		t.Fatal(err)
	}
	if got := f.matchIDs(a, id); !slices.Equal(got, scenes[:1]) {
		t.Fatalf("restored match = %v", got)
	}
}

// keysOf lists every JSON key of a payload.
func keysOf(t *testing.T, payload any) (keys []string, raw string) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, child := range x {
				set[k] = true
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(v)
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, string(b)
}

// What alice gets must be the same whether bob refuses a card or likes it, as long as she has
// not liked it herself: her answers, her events, and the errors she can provoke.
func TestSwipe_NoLeakOfRefusals(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.user("a"), f.user("b"), f.user("c")
	scenes := f.scenes(5)
	f.friends(a, b, c)
	seen := map[int]string{}
	for _, bobVote := range []int{no, yes} {
		id := f.session(data.SwipeRuleAll, scenes, a, b, c)
		f.vote(b, id, scenes[0], bobVote)
		f.vote(a, id, scenes[1], yes)
		f.vote(b, id, scenes[1], bobVote)

		var log strings.Builder
		note := func(what string, payload any, err error) {
			keys, raw := keysOf(t, payload)
			if strings.Contains(raw, `"no"`) {
				t.Errorf("%s says no: %s", what, raw)
			}
			for _, forbidden := range []string{"votes", "voters", "likes", "refused", "no_count", "yes_count", "supers"} {
				if slices.Contains(keys, forbidden) {
					t.Errorf("%s has a %q field", what, forbidden)
				}
			}
			fmt.Fprintf(&log, "%s %s %v\n", what, raw, err)
		}
		for _, e := range f.world.of(a.ID, "") {
			note("event "+e.Type, e.Data, nil)
		}
		session, err := f.svc.Get(a, id)
		note("session", session, err)
		list, err := f.svc.List(a)
		note("list", list[0], err)
		matches, err := f.svc.Matches(a, id)
		note("matches", matches, err)
		deck, err := f.svc.Deck(a, id, 10)
		sort.Slice(deck.Cards, func(i, j int) bool { return deck.Cards[i].ID < deck.Cards[j].ID }) // her order is random per session
		note("deck", deck, err)
		cards, err := f.svc.InviteCards([]uuid.UUID{id}, a.Access)
		note("message card", cards[id], err)
		undo, err := f.svc.Undo(a, id, scenes[1])
		note("undo", undo, err)
		vote, err := f.svc.Vote(a, id, scenes[1], yes)
		note("vote", vote, err)
		_, err = f.svc.Vote(a, id, scenes[1], super)
		note("other vote", nil, err)
		out := strings.ReplaceAll(log.String(), id.String(), "<session>")
		seen[bobVote] = out
	}
	if seen[no] != seen[yes] {
		t.Errorf("alice can tell a refusal from a like:\n--- refused\n%s\n--- liked\n%s", seen[no], seen[yes])
	}
	if !strings.Contains(seen[no], EventProgress) {
		t.Error("no progress event recorded: the test checks nothing")
	}
}

func TestSwipe_EventsFollowPermissions(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	scenes := f.scenes(5)
	id := f.session(data.SwipeRuleAll, scenes, a, b)
	f.vote(a, id, scenes[0], yes)
	f.world.deny(a.ID, core.PermScenesView)
	f.world.reset()
	f.vote(b, id, scenes[0], yes)
	if n := len(f.world.of(a.ID, EventMatch)); n != 0 {
		t.Error("a scene was sent to a user who may no longer see scenes")
	}
	if n := len(f.world.of(b.ID, EventMatch)); n != 1 {
		t.Error("the other member was not told")
	}
}

func TestSwipe_ExtendEndExpireDelete(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	scenes := f.scenes(12)
	id := f.session(data.SwipeRuleAll, scenes[:5], a, b)
	ctx := context.Background()
	_, err := f.svc.Extend(ctx, a, id, 5)
	wantErr(t, err, apperrors.ErrSwipeNoMoreCards)
	f.playlists.scenes = scenes
	v, err := f.svc.Extend(ctx, a, id, 3)
	if err != nil || v.Cards != 8 {
		t.Fatalf("extended = %+v, %v", v, err)
	}
	if _, err = f.svc.Extend(ctx, a, id, 50); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Extend(ctx, b, id, 3)
	wantErr(t, err, apperrors.ErrSwipeCreatorOnly)
	for _, u := range []Actor{a, b} {
		d, err := f.svc.Deck(u, id, 50)
		if err != nil || d.Total != 12 || len(d.Cards) != 12 {
			t.Fatalf("deck = %+v, %v", d, err)
		}
		for i, c := range d.Cards {
			if first := slices.Contains(scenes[:5], c.ID); first != (i < 5) {
				t.Errorf("card %d: added cards are not last", i)
			}
		}
	}
	f.vote(a, id, scenes[0], yes)
	f.vote(b, id, scenes[0], yes)

	// Ended by its creator: no more votes, the matches stay
	v, err = f.svc.End(a, id)
	if err != nil || v.Running || v.EndReason != data.SwipeEndByCreator {
		t.Fatalf("ended = %+v, %v", v, err)
	}
	_, err = f.svc.Vote(b, id, scenes[1], yes)
	wantErr(t, err, apperrors.ErrSwipeOver)
	_, err = f.svc.Undo(b, id, scenes[0])
	wantErr(t, err, apperrors.ErrSwipeOver)
	if got := f.matchIDs(b, id); len(got) != 1 {
		t.Fatalf("matches after the end = %v", got)
	}
	if d, err := f.svc.Deck(b, id, 5); err != nil || len(d.Cards) != 0 {
		t.Fatalf("deck after the end = %+v, %v", d, err)
	}

	// Expired: over at once, closed by the sweep, deleted after the retention
	other := f.session(data.SwipeRuleAll, scenes[:5], a, b)
	f.now = f.now.Add(8 * 24 * time.Hour)
	_, err = f.svc.Vote(b, other, scenes[1], yes)
	wantErr(t, err, apperrors.ErrSwipeOver)
	if v, err := f.svc.Get(a, other); err != nil || v.Running || v.EndReason != data.SwipeEndExpired {
		t.Fatalf("expired = %+v, %v", v, err)
	}
	f.world.reset()
	f.svc.Sweep()
	if len(f.world.of(b.ID, EventSession)) != 1 {
		t.Error("the expiry was not announced")
	}
	f.svc.Sweep()
	if len(f.world.of(b.ID, EventSession)) != 1 {
		t.Error("the expiry was announced twice")
	}
	f.now = f.now.Add(31 * 24 * time.Hour)
	f.svc.Sweep()
	_, err = f.svc.Get(a, other)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)

	last := f.session(data.SwipeRuleAll, scenes[:5], a, b)
	if err := f.svc.Delete(a, last); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Get(b, last)
	wantErr(t, err, apperrors.ErrSwipeSessionNotFound)
}

func TestSwipe_Room(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	scenes := f.scenes(5)
	id := f.session(data.SwipeRuleAll, scenes, a, b)
	_, err := f.svc.OpenRoom(context.Background(), a, id, RoomInput{})
	wantErr(t, err, apperrors.ErrSwipeNoMatches)
	f.vote(a, id, scenes[0], yes)
	f.vote(b, id, scenes[0], yes)
	f.vote(a, id, scenes[1], super)
	f.vote(b, id, scenes[1], yes)
	f.world.sent = nil
	room, err := f.svc.OpenRoom(context.Background(), a, id, RoomInput{})
	if err != nil || room.Queued != 2 {
		t.Fatalf("room = %+v, %v", room, err)
	}
	items := f.world.created[0].Items
	if len(items) != 2 || items[0].SceneID != scenes[1] || items[1].SceneID != scenes[0] {
		t.Fatalf("queue = %+v, want the super liked one first", items)
	}
	if !slices.Equal(f.world.sent, []uint{b.ID}) {
		t.Errorf("room invitations sent to %v", f.world.sent)
	}
	v, err := f.svc.Get(b, id)
	if err != nil || v.Room == nil || v.Room.LobbyID != room.LobbyID || !v.Room.Joinable {
		t.Fatalf("room seen by b = %+v, %v", v.Room, err)
	}
	if _, err := f.svc.JoinRoom(b, id); err != nil || !slices.Equal(f.world.joined, []uint{b.ID}) {
		t.Fatalf("join room: %v, %v", f.world.joined, err)
	}
	// Into a room the user is in, only what is a match
	other := uuid.New()
	room, err = f.svc.OpenRoom(context.Background(), b, id, RoomInput{SceneIDs: []uint{scenes[0], scenes[2]}, LobbyID: other.String()})
	if err != nil || room.LobbyID != other.String() || len(f.world.added[0]) != 1 {
		t.Fatalf("added to a room = %+v, %v", room, err)
	}
	_, err = f.svc.OpenRoom(context.Background(), b, id, RoomInput{SceneIDs: []uint{scenes[2]}})
	wantErr(t, err, apperrors.ErrSwipeNoMatches)
}

func TestSwipe_SettingsAndLimits(t *testing.T) {
	f := newFixture(t)
	before, err := f.repo.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.repo.SaveSettings(before) })
	a, b, c := f.user("a"), f.user("b"), f.user("c")
	f.friends(a, b, c)
	f.playlists.scenes = f.scenes(5)
	st := data.DefaultSwipeSettings()
	st.MaxParticipants, st.MaxActiveSessions = 2, 1
	if _, err := f.svc.UpdateSettings(a, st); err != nil {
		t.Fatal(err)
	}
	create := func(ids ...uint) error {
		_, err := f.svc.Create(context.Background(), a, CreateInput{ParticipantIDs: ids, DeckSize: 5, Source: SourceInput{Kind: "playlist"}})
		return err
	}
	wantErr(t, create(b.ID, c.ID), apperrors.ErrSwipeParticipantsFull)
	if err := create(b.ID); err != nil {
		t.Fatal(err)
	}
	wantErr(t, create(b.ID), apperrors.ErrSwipeActiveLimit)

	st.Enabled = false
	if _, err := f.svc.UpdateSettings(a, st); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.List(a)
	wantErr(t, err, apperrors.ErrSwipeDisabled)
	if s, err := f.svc.Summary(b.ID); err != nil || s.Enabled || s.Invitations != 0 {
		t.Fatalf("summary while off = %+v, %v", s, err)
	}
	st.DefaultDeckSize = st.MaxDeckSize + 1
	if _, err := f.svc.UpdateSettings(a, st); !apperrors.IsValidation(err) {
		t.Fatalf("bad settings accepted: %v", err)
	}
}

func TestSwipe_DecksFromTheLibrary(t *testing.T) {
	f := newFixture(t)
	a, b := f.user("a"), f.user("b")
	f.friends(a, b)
	scenes := f.scenes(20)
	// Two near-identical copies, a scene b watched, a short one
	group := &data.DuplicateGroup{}
	if err := f.db.Create(group).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DELETE FROM duplicate_groups WHERE id = ?", group.ID) })
	if err := f.db.Exec(`INSERT INTO duplicate_group_members (group_id, scene_id, relation, ref_scene_id) VALUES (?, ?, 'identical', NULL), (?, ?, 'identical', ?)`,
		group.ID, scenes[0], group.ID, scenes[1], scenes[0]).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`INSERT INTO user_scene_watches (user_id, scene_id, watched_at) VALUES (?, ?, NOW())`, b.ID, scenes[2]).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`UPDATE scenes SET duration = 20 WHERE id = ?`, scenes[3]).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`INSERT INTO user_scene_likes (user_id, scene_id) VALUES (?, ?)`, a.ID, scenes[4]).Error; err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"library", "unwatched", "mix"} {
		v, err := f.svc.Create(context.Background(), a, CreateInput{ParticipantIDs: []uint{b.ID}, DeckSize: 200, Source: SourceInput{Kind: kind}})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		sess, err := f.repo.Get(uuid.MustParse(v.ID))
		if err != nil {
			t.Fatal(err)
		}
		deck, err := f.repo.DeckSceneIDs(sess.ID)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(deck, scenes[0]) && slices.Contains(deck, scenes[1]) {
			t.Errorf("%s: two copies of the same video", kind)
		}
		if slices.Contains(deck, scenes[3]) {
			t.Errorf("%s: a scene shorter than the default minimum", kind)
		}
		if kind == "unwatched" && slices.Contains(deck, scenes[2]) {
			t.Error("unwatched: a scene b watched")
		}
		if len(deck) == 0 {
			t.Errorf("%s: empty deck", kind)
		}
		if err := f.svc.Delete(a, uuid.MustParse(v.ID)); err != nil {
			t.Fatal(err)
		}
	}

}
