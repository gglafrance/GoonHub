package together

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/together/togethertest"

	"github.com/google/uuid"
)

// --- fixtures ---

func rouletteTestConfig() config.Goon2getherRouletteConfig {
	return config.Goon2getherRouletteConfig{
		Enabled: true, RevealDuration: 4 * time.Second, VetoWindow: 10 * time.Second,
		VetoWindowMin: 3 * time.Second, VetoWindowMax: 30 * time.Second, MaxVetoes: 3, DefaultVetoes: 1,
		CandidatePool: 10, CandidateLimit: 50, TasteScenes: 50, TasteTags: 10, TasteActors: 10,
		SharedMin: 1, LikedRating: 4, ExcludeRecent: 5, MaxDraws: 5, ReelSize: 6,
	}
}

type rouletteEnv struct {
	*env
	fake *togethertest.Roulette
}

// newRouletteEnv is the hub test environment with the roulette on: scenes 10 to 19 (titled
// "Scene N", 300 s, tag 1) are the candidates; the draws always pick the best ranked one (the
// lowest scene ID among equal scores). Every user may spin and veto.
func newRouletteEnv(t *testing.T, mutate ...func(*config.Goon2getherConfig)) *rouletteEnv {
	t.Helper()
	all := append([]func(*config.Goon2getherConfig){func(c *config.Goon2getherConfig) { c.Roulette = rouletteTestConfig() }}, mutate...)
	e := newEnv(t, all...)
	fake := togethertest.NewRoulette()
	scenes := e.hub.scenes.(togethertest.Scenes)
	for id := uint(10); id < 20; id++ {
		s := data.Scene{ID: id, Title: fmt.Sprintf("Scene %d", id), Duration: 300}
		scenes[id] = s
		e.store.Scenes[id] = s
		fake.Pool = append(fake.Pool, data.RouletteCandidate{SceneID: id, Title: s.Title, Duration: s.Duration, TagIDs: []uint{1}})
	}
	fake.Tags = map[uint]string{1: "One", 2: "Two"}
	e.hub.SetRoulette(fake)
	e.hub.rnd = func() float64 { return 0 }
	e.access.mu.Lock()
	for uid, perms := range e.access.perms {
		e.access.perms[uid] = append(append([]string{}, perms...), core.PermTogetherRouletteSpin, core.PermTogetherRouletteVeto)
	}
	e.access.mu.Unlock()
	return &rouletteEnv{env: e, fake: fake}
}

func (e *env) setPerms(user uint, perms ...string) {
	e.access.mu.Lock()
	e.access.perms[user] = perms
	e.access.mu.Unlock()
}

// roulette gives the roulette of the last roulette message (nil if none).
func roulette(msgs []map[string]any) map[string]any {
	if m := last(msgs, msgRoulette); m != nil {
		return m["roulette"].(map[string]any)
	}
	return nil
}

func round(r map[string]any) map[string]any {
	if r == nil || r["round"] == nil {
		return nil
	}
	return r["round"].(map[string]any)
}

func draw(r map[string]any) map[string]any {
	rd := round(r)
	if rd == nil || rd["draw"] == nil {
		return nil
	}
	return rd["draw"].(map[string]any)
}

func chatTexts(msgs []map[string]any) []string {
	var out []string
	for _, m := range msgs {
		if m["t"] == msgChat {
			out = append(out, m["message"].(map[string]any)["text"].(string))
		}
	}
	return out
}

func hasText(texts []string, want string) bool {
	for _, t := range texts {
		if t == want {
			return true
		}
	}
	return false
}

// spin spins as the client and gives the roulette broadcast it got.
func (e *rouletteEnv) spin(c *Client, extra map[string]any) map[string]any {
	e.t.Helper()
	drain(c)
	msg := map[string]any{"t": cmdRouletteSpin}
	for k, v := range extra {
		msg[k] = v
	}
	e.send(c, msg)
	msgs := drain(c)
	if errMsg := last(msgs, msgError); errMsg != nil {
		e.t.Fatalf("spin refused: %v", errMsg)
	}
	r := roulette(msgs)
	if round(r) == nil {
		e.t.Fatalf("no round after the spin: %v", msgs)
	}
	return r
}

func (e *env) liveRoulette(id uuid.UUID) *rouletteState {
	l := e.loaded(id)
	l.mu.Lock()
	defer l.mu.Unlock()
	rs := l.roulette
	return &rs
}

// --- tests ---

func TestRouletteSpinDrawsThenQueuesNext(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1, 2)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)
	drain(guest)
	start := e.clock.now()

	r := e.spin(host, nil)
	rd, d := round(r), draw(r)
	if rd["phase"] != roulettePhaseVeto || rd["then"] != rouletteThenNext || rd["taste"] != tasteNone {
		t.Fatalf("round %v", rd)
	}
	if by := rd["spun_by"].(map[string]any); by["username"] != "alice" || by["id"] != float64(alice) {
		t.Fatalf("spun by %v", by)
	}
	if d["scene_id"] != float64(10) || d["title"] != "Scene 10" {
		t.Fatalf("draw %v", d)
	}
	reel := d["reel"].([]any)
	winner := int(d["winner"].(float64))
	if len(reel) != 6 || reel[winner].(map[string]any)["scene_id"] != float64(10) {
		t.Fatalf("reel %v winner %d", reel, winner)
	}
	if d["at"] != float64(start.UnixMilli()) || d["reveal_until"] != float64(start.Add(4*time.Second).UnixMilli()) ||
		d["veto_until"] != float64(start.Add(14*time.Second).UnixMilli()) {
		t.Fatalf("draw timing %v", d)
	}
	// Everyone gets it, with the system message
	got := drain(guest)
	if draw(roulette(got)) == nil || !hasText(chatTexts(got), "alice spins the roulette") {
		t.Fatalf("guest messages %v", got)
	}
	// The members present are asked about, the queue is not drawn again
	q := e.fake.LastQuery()
	if !reflect.DeepEqual(q.UserIDs, []uint{alice, bob}) || !reflect.DeepEqual(q.Exclude, []uint{1, 2}) || q.Limit != 50 {
		t.Fatalf("query %+v", q)
	}
	if q.Filters.Watched != data.RouletteWatchedNotAll {
		t.Fatalf("default watched filter %q", q.Filters.Watched)
	}

	// Still in the veto window: nothing happens
	e.clock.advance(13 * time.Second)
	e.hub.Tick()
	if len(e.queued(id)) != 2 {
		t.Fatalf("queued before the end of the window: %v", e.queued(id))
	}
	// Window over: the scene plays next
	e.clock.advance(time.Second)
	drain(host)
	e.hub.Tick()
	msgs := drain(host)
	if rd := round(roulette(msgs)); rd["phase"] != roulettePhaseAccepted || rd["ended_at"] == nil {
		t.Fatalf("round after the window %v", rd)
	}
	if !hasText(chatTexts(msgs), "The roulette picked Scene 10: it plays next") {
		t.Fatalf("chat %v", chatTexts(msgs))
	}
	queue := e.queued(id)
	l := e.loaded(id)
	l.mu.Lock()
	scenes := []uint{l.queue[0].sceneID, l.queue[1].sceneID, l.queue[2].sceneID}
	added := l.queue[1]
	l.mu.Unlock()
	if !reflect.DeepEqual(scenes, []uint{1, 10, 2}) {
		t.Fatalf("queue scenes %v", scenes)
	}
	if added.addedBy == nil || *added.addedBy != alice {
		t.Fatalf("added by %+v", added)
	}
	if !reflect.DeepEqual(e.store.Queue(e.rowID(id)), queue) {
		t.Fatalf("stored queue %v, live %v", e.store.Queue(e.rowID(id)), queue)
	}
	// A new spin is possible, and does not draw what is queued now
	e.spin(host, nil)
	if ex := e.fake.LastQuery().Exclude; !reflect.DeepEqual(ex, []uint{1, 10, 2}) {
		t.Fatalf("exclude after the accept %v", ex)
	}
}

func TestRouletteVetoDrawsAgain(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)
	r := e.spin(host, nil)
	first := draw(r)["id"]

	e.clock.advance(5 * time.Second)
	drain(guest)
	e.send(guest, map[string]any{"t": cmdRouletteVeto, "draw": first})
	msgs := drain(guest)
	r = roulette(msgs)
	d := draw(r)
	if d["scene_id"] != float64(11) || d["id"] == first || round(r)["draws"] != float64(2) {
		t.Fatalf("redraw %v", round(r))
	}
	// The new draw has a whole window again
	if d["veto_until"] != float64(e.clock.now().Add(14*time.Second).UnixMilli()) {
		t.Fatalf("window of the redraw %v", d)
	}
	vetoes := round(r)["vetoes"].([]any)
	v := vetoes[0].(map[string]any)
	if len(vetoes) != 1 || v["scene_id"] != float64(10) || v["by"].(map[string]any)["username"] != "bob" {
		t.Fatalf("vetoes %v", vetoes)
	}
	used := r["vetoes_used"].([]any)
	if len(used) != 1 || used[0].(map[string]any)["count"] != float64(1) {
		t.Fatalf("vetoes used %v", used)
	}
	if !hasText(chatTexts(msgs), "bob vetoed Scene 10") {
		t.Fatalf("chat %v", chatTexts(msgs))
	}

	// One veto per member and round by default
	e.expectError(guest, map[string]any{"t": cmdRouletteVeto, "draw": d["id"]}, ErrCodeNotAllowed)
	// The previous draw is over
	e.expectError(host, map[string]any{"t": cmdRouletteVeto, "draw": first}, ErrCodeInvalid)
	e.expectError(host, map[string]any{"t": cmdRouletteVeto}, ErrCodeInvalid)
	// alice still has hers
	e.send(host, map[string]any{"t": cmdRouletteVeto, "draw": d["id"]})
	d = draw(roulette(drain(host)))
	if d["scene_id"] != float64(12) {
		t.Fatalf("third draw %v", d)
	}
	// Too late once the window is over
	e.clock.advance(14 * time.Second)
	e.expectError(host, map[string]any{"t": cmdRouletteVeto, "draw": d["id"]}, ErrCodeInvalid)
}

func TestRouletteNeedsControlAndPermissions(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)

	// Spinning needs control of the lobby
	e.expectError(guest, map[string]any{"t": cmdRouletteSpin}, ErrCodeNotAllowed)
	e.send(host, map[string]any{"t": "grant_control", "user_id": bob})
	// ... and the permission
	e.setPerms(bob, core.PermTogetherUse, core.PermScenesView, core.PermTogetherRouletteVeto)
	e.expectError(guest, map[string]any{"t": cmdRouletteSpin}, ErrCodeNotAllowed)
	// The settings are the host's
	e.expectError(guest, map[string]any{"t": cmdRouletteSettings, "vetoes": 2}, ErrCodeNotAllowed)

	// Vetoing needs its permission
	r := e.spin(host, nil)
	e.setPerms(bob, core.PermTogetherUse, core.PermScenesView)
	e.expectError(guest, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]}, ErrCodeNotAllowed)
	// Cancelling needs control
	e.send(host, map[string]any{"t": "revoke_control", "user_id": bob})
	e.expectError(guest, map[string]any{"t": cmdRouletteCancel}, ErrCodeNotAllowed)
	// Spinning again during a round is refused
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeInvalid)
	drain(guest)
	e.send(host, map[string]any{"t": cmdRouletteCancel})
	msgs := drain(guest)
	if rd := round(roulette(msgs)); rd["phase"] != roulettePhaseCancelled {
		t.Fatalf("cancelled round %v", rd)
	}
	if !hasText(chatTexts(msgs), "alice stopped the roulette") {
		t.Fatalf("chat %v", chatTexts(msgs))
	}
	e.expectError(host, map[string]any{"t": cmdRouletteCancel}, ErrCodeInvalid)
	// Nothing is queued after a cancel
	e.clock.advance(time.Minute)
	e.hub.Tick()
	if len(e.queued(id)) != 1 {
		t.Fatalf("queue after a cancel %v", e.queued(id))
	}
}

func TestRouletteNeedsEveryoneToSeeScenes(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	e.setPerms(carol, core.PermTogetherUse)
	e.connect(id, carol)
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeNotAllowed)
	if e.liveRoulette(id).spinning {
		t.Fatal("still spinning after a refused spin")
	}
}

func TestRouletteSettingsAndPlayNow(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1, 2)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)

	for _, bad := range []map[string]any{
		{"vetoes": 4}, {"vetoes": -1}, {"veto_seconds": 2}, {"veto_seconds": 31},
		{"veto_scope": "forever"}, {"then": "later"},
	} {
		bad["t"] = cmdRouletteSettings
		e.expectError(host, bad, ErrCodeInvalid)
	}
	drain(guest)
	e.send(host, map[string]any{"t": cmdRouletteSettings, "vetoes": 0, "veto_seconds": 5, "then": "now", "veto_scope": "session"})
	s := roulette(drain(guest))["settings"].(map[string]any)
	if s["vetoes"] != float64(0) || s["veto_seconds"] != float64(5) || s["then"] != "now" || s["veto_scope"] != "session" {
		t.Fatalf("settings %v", s)
	}

	// Nobody can veto: the scene is accepted right after the reveal
	d := draw(e.spin(host, nil))
	if d["veto_until"] != d["reveal_until"] {
		t.Fatalf("veto window without vetoes %v", d)
	}
	e.expectError(guest, map[string]any{"t": cmdRouletteVeto, "draw": d["id"]}, ErrCodeNotAllowed)
	e.clock.advance(4 * time.Second)
	drain(host)
	e.hub.Tick()
	msgs := drain(host)
	st := e.state(id)
	l := e.loaded(id)
	l.mu.Lock()
	var scenes []uint
	for _, it := range l.queue {
		scenes = append(scenes, it.sceneID)
	}
	l.mu.Unlock()
	// Played at once: the item playing is dropped
	if !reflect.DeepEqual(scenes, []uint{10, 2}) || !st.playing || st.itemID != e.queued(id)[0] {
		t.Fatalf("after play now: scenes %v state %+v", scenes, st)
	}
	texts := chatTexts(msgs)
	if !hasText(texts, "The roulette picked Scene 10") || !hasText(texts, "Now playing: Scene 10") {
		t.Fatalf("chat %v", texts)
	}
}

func TestRouletteIntoAnEmptyQueuePlays(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic})
	host := e.connect(id, alice)
	e.spin(host, nil)
	e.clock.advance(14 * time.Second)
	drain(host)
	e.hub.Tick()
	st := e.state(id)
	if q := e.queued(id); len(q) != 1 || st.itemID != q[0] || !st.playing {
		t.Fatalf("queue %v state %+v", q, st)
	}
	if !hasText(chatTexts(drain(host)), "The roulette picked Scene 10: now playing") {
		t.Fatal("no system message")
	}
}

func TestRouletteSessionScope(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)
	e.send(host, map[string]any{"t": cmdRouletteSettings, "veto_scope": "session"})

	r := e.spin(host, nil)
	e.send(guest, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	e.clock.advance(time.Minute)
	e.hub.Tick()
	if rd := round(e.liveRouletteView(id)); rd["phase"] != roulettePhaseAccepted {
		t.Fatalf("round %v", rd)
	}
	// Next round: bob used his veto of the session
	r = e.spin(host, nil)
	if used := r["vetoes_used"].([]any); len(used) != 1 {
		t.Fatalf("vetoes used in the session %v", used)
	}
	e.expectError(guest, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]}, ErrCodeNotAllowed)
	// Per round, he has one again
	e.send(host, map[string]any{"t": cmdRouletteSettings, "veto_scope": "round"})
	drain(guest)
	e.send(guest, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	if last(drain(guest), msgError) != nil {
		t.Fatal("veto refused per round")
	}
}

func (e *env) liveRouletteView(id uuid.UUID) map[string]any {
	l := e.loaded(id)
	l.mu.Lock()
	v := l.rouletteView(false)
	l.mu.Unlock()
	b, err := json.Marshal(rouletteMsg{T: msgRoulette, Roulette: v})
	if err != nil {
		e.t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		e.t.Fatal(err)
	}
	return roulette([]map[string]any{m})
}

func TestRouletteExhausted(t *testing.T) {
	e := newRouletteEnv(t)
	e.fake.Pool = e.fake.Pool[:1]
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	r := e.spin(host, nil)
	e.send(host, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	msgs := drain(host)
	if rd := round(roulette(msgs)); rd["phase"] != roulettePhaseExhausted {
		t.Fatalf("round %v", rd)
	}
	if !hasText(chatTexts(msgs), "The roulette has no scene left: spin again, maybe with other filters") {
		t.Fatalf("chat %v", chatTexts(msgs))
	}
	// Nothing at all: the spin is refused, no round
	e.fake.Pool = nil
	drain(host)
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeNotFound)
	if rs := e.liveRoulette(id); rs.spinning {
		t.Fatal("still spinning")
	}
}

func TestRouletteMaxDraws(t *testing.T) {
	e := newRouletteEnv(t, func(c *config.Goon2getherConfig) {
		c.Roulette.MaxDraws = 2
		c.Roulette.DefaultVetoes = 3
	})
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	r := e.spin(host, nil)
	e.send(host, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	r = roulette(drain(host))
	e.send(host, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	if rd := round(roulette(drain(host))); rd["phase"] != roulettePhaseExhausted || rd["draws"] != float64(2) {
		t.Fatalf("round %v", rd)
	}
}

func TestRouletteDrawsTheSharedTaste(t *testing.T) {
	e := newRouletteEnv(t)
	shared := []data.TasteItem{{ID: 5, Name: "Shared", Weight: 3, DF: 10}}
	e.fake.Profiles[alice] = data.TasteProfile{Scenes: []uint{100}, Tags: shared}
	e.fake.Profiles[bob] = data.TasteProfile{Scenes: []uint{101}, Tags: shared, Actors: []data.TasteItem{{ID: 7, Name: "Actor", Weight: 2}}}
	// Scene 15 has the shared tag: it ranks first
	for i := range e.fake.Pool {
		if e.fake.Pool[i].SceneID == 15 {
			e.fake.Pool[i].TagIDs = []uint{1, 5}
		}
	}
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	e.connect(id, bob)
	r := e.spin(host, nil)
	d := draw(r)
	if d["scene_id"] != float64(15) || round(r)["taste"] != tasteShared {
		t.Fatalf("draw %v taste %v", d, round(r)["taste"])
	}
	if tags := d["tags"].([]any); len(tags) != 1 || tags[0] != "Shared" {
		t.Fatalf("reasons %v", d["tags"])
	}
	q := e.fake.LastQuery()
	if len(q.Tags) != 1 || q.Tags[0].ID != 5 || len(q.Scenes) != 2 {
		t.Fatalf("query %+v", q)
	}
}

func TestRouletteRandomFillAndFilters(t *testing.T) {
	e := newRouletteEnv(t)
	random := e.fake.Pool
	e.fake.Pool = nil
	e.fake.Random = random
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	r := e.spin(host, map[string]any{"filters": map[string]any{
		"include_tags": []uint{1}, "exclude_tags": []uint{2}, "min_duration": 60, "max_duration": 600,
		"min_rating": 3.5, "watched": "none",
	}})
	if draw(r)["scene_id"] != float64(10) {
		t.Fatalf("random draw %v", draw(r))
	}
	f := e.fake.LastQuery().Filters
	if !reflect.DeepEqual(f.IncludeTags, []uint{1}) || !reflect.DeepEqual(f.ExcludeTags, []uint{2}) || f.MinDuration != 60 ||
		f.MaxDuration != 600 || f.MinRating != 3.5 || f.Watched != data.RouletteWatchedNone {
		t.Fatalf("filters %+v", f)
	}
	// The included tags are searched even far from the tastes
	if q := e.fake.LastQuery(); len(q.Tags) != 1 || q.Tags[0].Weight != includeTagWeight {
		t.Fatalf("query tags %+v", q.Tags)
	}
	// The filters are kept for everyone, with the tag names
	view := r["filters"].(map[string]any)
	inc := view["include_tags"].([]any)
	if len(inc) != 1 || inc[0].(map[string]any)["name"] != "One" || view["watched"] != "none" || view["min_rating"] != 3.5 {
		t.Fatalf("filters view %v", view)
	}

	e.send(host, map[string]any{"t": cmdRouletteCancel})
	for _, bad := range []map[string]any{
		{"include_tags": []uint{1}, "exclude_tags": []uint{1}},
		{"min_duration": -1},
		{"min_duration": 600, "max_duration": 60},
		{"min_rating": 6},
		{"min_rating": 0.2},
		{"watched": "sometimes"},
		{"include_tags": []uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}},
		{"include_tags": []uint{0}},
	} {
		e.expectError(host, map[string]any{"t": cmdRouletteSpin, "filters": bad}, ErrCodeInvalid)
	}
}

func TestRouletteExcludesRecentHistory(t *testing.T) {
	e := newRouletteEnv(t, withHistory(20), func(c *config.Goon2getherConfig) { c.Roulette.ExcludeRecent = 2 })
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic})
	host := e.connect(id, alice)
	l := e.loaded(id)
	l.mu.Lock()
	for _, s := range []uint{11, 12, 13} {
		l.history = append(l.history, &historyEntry{it: item{sceneID: s}})
	}
	l.mu.Unlock()
	e.spin(host, nil)
	if ex := e.fake.LastQuery().Exclude; !reflect.DeepEqual(ex, []uint{13, 12}) {
		t.Fatalf("excluded %v", ex)
	}
}

func TestRouletteAnonymousIsRedacted(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic, ControlOpen: true}, 1)
	host := e.connect(id, alice)
	anon, err := e.hub.Connect(e.actor(bob), id, true)
	if err != nil {
		t.Fatal(err)
	}
	moderator := e.connect(id, mod)

	// The anonymous member spins and vetoes: "Anonymous #1" for the others, bob for moderators
	drain(host)
	drain(moderator)
	r := e.spin(anon, nil)
	e.send(anon, map[string]any{"t": cmdRouletteVeto, "draw": draw(r)["id"]})
	pub := roulette(drain(host))
	full := roulette(drain(moderator))
	by := round(pub)["spun_by"].(map[string]any)
	if by["id"] != nil || by["username"] != "Anonymous #1" || by["anon_number"] != float64(1) {
		t.Fatalf("spinner for a member %v", by)
	}
	v := round(pub)["vetoes"].([]any)[0].(map[string]any)["by"].(map[string]any)
	if v["id"] != nil || v["username"] != "Anonymous #1" {
		t.Fatalf("vetoer for a member %v", v)
	}
	u := pub["vetoes_used"].([]any)[0].(map[string]any)["by"].(map[string]any)
	if u["id"] != nil {
		t.Fatalf("vetoes used for a member %v", u)
	}
	if by := round(full)["spun_by"].(map[string]any); by["id"] != float64(bob) || by["anonymous"] != true {
		t.Fatalf("spinner for a moderator %v", by)
	}
	// The scene is added by "Anonymous #1"
	e.clock.advance(time.Minute)
	drain(host)
	e.hub.Tick()
	q := last(drain(host), msgQueue)
	items := q["queue"].([]any)
	added := items[len(items)-1].(map[string]any)["added_by"].(map[string]any)
	if added["id"] != nil || added["username"] != "Anonymous #1" {
		t.Fatalf("added by %v", added)
	}
	// The anonymous member's tastes count, by their real account
	if users := e.fake.LastQuery().UserIDs; !reflect.DeepEqual(users, []uint{alice, bob, mod}) {
		t.Fatalf("members asked %v", users)
	}
}

func TestRouletteWelcomeAndOff(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	e.spin(host, nil)
	guest := e.connect(id, bob)
	w := last(drain(guest), msgWelcome)
	if w["v"] != float64(5) {
		t.Fatalf("version %v", w["v"])
	}
	cfg := w["config"].(map[string]any)["roulette"].(map[string]any)
	if cfg["max_vetoes"] != float64(3) || cfg["veto_min_seconds"] != float64(3) || cfg["veto_max_seconds"] != float64(30) || cfg["reveal_ms"] != float64(4000) {
		t.Fatalf("roulette config %v", cfg)
	}
	if d := draw(w["roulette"].(map[string]any)); d == nil || d["scene_id"] != float64(10) {
		t.Fatalf("welcome roulette %v", w["roulette"])
	}

	off := newRouletteEnv(t, func(c *config.Goon2getherConfig) { c.Roulette.Enabled = false })
	id = off.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host = off.connect(id, alice)
	w = last(drain(host), msgWelcome)
	if w["roulette"] != nil || w["config"].(map[string]any)["roulette"] != nil {
		t.Fatalf("roulette sent while off: %v", w["roulette"])
	}
	off.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeNotAllowed)
	off.expectError(host, map[string]any{"t": cmdRouletteVeto, "draw": 1}, ErrCodeNotAllowed)
	off.expectError(host, map[string]any{"t": cmdRouletteSettings, "vetoes": 1}, ErrCodeNotAllowed)
}

func TestRouletteDrawErrorAndCooldown(t *testing.T) {
	e := newRouletteEnv(t, func(c *config.Goon2getherConfig) { c.Roulette.SpinCooldown = 5 * time.Second })
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	e.fake.Err = errors.New("database down")
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeInternal)
	if e.liveRoulette(id).spinning {
		t.Fatal("still spinning after a failed draw")
	}
	e.fake.Err = nil
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeRateLimited)
	e.clock.advance(5 * time.Second)
	e.spin(host, nil)
}

func TestRouletteSceneGoneIsDrawnAgain(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1)
	host := e.connect(id, alice)
	e.spin(host, nil)
	// Scene 10 goes to the trash during the window: scene 11 is drawn instead
	delete(e.hub.scenes.(togethertest.Scenes), 10)
	e.clock.advance(14 * time.Second)
	drain(host)
	e.hub.Tick()
	r := roulette(drain(host))
	if round(r)["phase"] != roulettePhaseVeto || draw(r)["scene_id"] != float64(11) {
		t.Fatalf("after the scene went away %v", round(r))
	}
	if q := e.queued(id); len(q) != 1 {
		t.Fatalf("queued while drawing again: %v", q)
	}
}

func TestRouletteQueueFull(t *testing.T) {
	e := newRouletteEnv(t, func(c *config.Goon2getherConfig) { c.MaxQueueItems = 2 })
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic}, 1, 2)
	host := e.connect(id, alice)
	e.expectError(host, map[string]any{"t": cmdRouletteSpin}, ErrCodeQueueFull)
	// Playing at once replaces the item playing: allowed
	e.send(host, map[string]any{"t": cmdRouletteSettings, "then": "now"})
	e.spin(host, nil)
}

// queued gives the live queue item IDs.
func (e *env) queued(id uuid.UUID) []uint {
	q, _ := e.queue(id)
	return q
}

// The candidates are read without the lobby lock: the lobby and the tick go on meanwhile, and
// a second spin is refused until the first one is drawn.
func TestRouletteSpinDoesNotHoldTheLobby(t *testing.T) {
	e := newRouletteEnv(t)
	id := e.lobby(CreateInput{Visibility: data.LobbyVisibilityPublic, ControlOpen: true}, 1)
	host := e.connect(id, alice)
	guest := e.connect(id, bob)
	gate := make(chan struct{})
	e.fake.Gate = gate
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.send(host, map[string]any{"t": cmdRouletteSpin})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !e.liveRoulette(id).spinning {
		if time.Now().After(deadline) {
			t.Fatal("the spin never started")
		}
		time.Sleep(time.Millisecond)
	}
	e.hub.Tick()
	e.expectError(guest, map[string]any{"t": cmdRouletteSpin}, ErrCodeInvalid)
	e.send(guest, map[string]any{"t": "chat", "text": "still here"})
	close(gate)
	<-done
	if rs := e.liveRoulette(id); rs.spinning || !rs.roundActive() {
		t.Fatalf("after the draw: spinning %v round %+v", rs.spinning, rs.round)
	}
}
