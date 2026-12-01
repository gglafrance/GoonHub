package together

import (
	"errors"
	"math"
	"sort"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// The roulette (docs/GOON2GETHER.md "Roulette", protocol v5): a member with control spins, the
// server draws a scene from the shared tastes of the members present (scoring:
// roulette_score.go), every member may veto it during a short window (a veto draws again), then
// the scene is queued to play next or played at once, as the host chose. The state is in
// memory with the lobby (lost when it unloads, like the chat).

// Veto scopes: a member's vetoes count per round, or for the whole session of the lobby (while
// it is loaded).
const (
	vetoScopeRound   = "round"
	vetoScopeSession = "session"
)

// What happens to the accepted scene.
const (
	rouletteThenNext = "next" // queued to play right after the item playing
	rouletteThenNow  = "now"  // played at once (the item playing is dropped)
)

// Phases of a round.
const (
	roulettePhaseVeto      = "veto"      // a scene is drawn, members may veto it until veto_until
	roulettePhaseAccepted  = "accepted"  // the scene was queued or played
	roulettePhaseCancelled = "cancelled" // a member with control called it off
	roulettePhaseExhausted = "exhausted" // no candidate left (or the most draws reached)
	roulettePhaseFailed    = "failed"    // the scene could not be queued (queue full, storage error)
)

// Bounds of the filters of a spin.
const (
	maxRouletteIncludeTags = 10
	maxRouletteExcludeTags = 20
)

// Defaults of the roulette settings when the configuration leaves them unset.
const (
	defaultRouletteVetoWindow     = 10 * time.Second
	defaultRouletteVetoWindowMin  = 3 * time.Second
	defaultRouletteVetoWindowMax  = 30 * time.Second
	defaultRouletteCandidatePool  = 40
	defaultRouletteCandidateLimit = 300
	defaultRouletteTasteScenes    = 200
	defaultRouletteTasteTags      = 30
	defaultRouletteTasteActors    = 30
	defaultRouletteSharedMin      = 3
	defaultRouletteLikedRating    = 4.0
	defaultRouletteMaxDraws       = 20
	defaultRouletteReelSize       = 12
	// randomProbes: the random fallback reads the scenes at this many places of the ID range
	randomProbes = 4
)

// --- protocol shapes (version 5) ---

// RouletteConfig is the part of the roulette configuration the clients need.
type RouletteConfig struct {
	MaxVetoes      int   `json:"max_vetoes"`
	VetoMinSeconds int   `json:"veto_min_seconds"`
	VetoMaxSeconds int   `json:"veto_max_seconds"`
	RevealMs       int64 `json:"reveal_ms"`
}

// RouletteSettings are the roulette settings of a lobby (host).
type RouletteSettings struct {
	Vetoes      int    `json:"vetoes"`
	VetoScope   string `json:"veto_scope"`
	VetoSeconds int    `json:"veto_seconds"`
	Then        string `json:"then"`
}

// RouletteFilters are the filters of the last spin, as sent.
type RouletteFilters struct {
	IncludeTags []data.TagRef `json:"include_tags"`
	ExcludeTags []data.TagRef `json:"exclude_tags"`
	MinDuration *int          `json:"min_duration"`
	MaxDuration *int          `json:"max_duration"`
	MinRating   *float64      `json:"min_rating"`
	Watched     string        `json:"watched"`
}

// RouletteFiltersInput are the filters of a spin (roulette_spin).
type RouletteFiltersInput struct {
	IncludeTags []uint   `json:"include_tags"`
	ExcludeTags []uint   `json:"exclude_tags"`
	MinDuration *int     `json:"min_duration"`
	MaxDuration *int     `json:"max_duration"`
	MinRating   *float64 `json:"min_rating"`
	Watched     string   `json:"watched"`
}

// RouletteCard is a scene of the reveal reel.
type RouletteCard struct {
	SceneID uint   `json:"scene_id"`
	Title   string `json:"title"`
}

// RouletteDraw is the scene drawn, with its reel and timing (server Unix ms).
type RouletteDraw struct {
	ID          uint64         `json:"id"`
	SceneID     uint           `json:"scene_id"`
	Title       string         `json:"title"`
	Duration    int            `json:"duration"`
	Tags        []string       `json:"tags"`
	Actors      []string       `json:"actors"`
	Reel        []RouletteCard `json:"reel"`
	Winner      int            `json:"winner"`
	At          int64          `json:"at"`
	RevealUntil int64          `json:"reveal_until"`
	VetoUntil   int64          `json:"veto_until"`
}

// RouletteVeto is a veto of the round.
type RouletteVeto struct {
	By      MemberRef `json:"by"`
	SceneID uint      `json:"scene_id"`
	Title   string    `json:"title"`
	At      int64     `json:"at"`
}

// RouletteRound is a spin and its draws.
type RouletteRound struct {
	ID       uint64         `json:"id"`
	Phase    string         `json:"phase"`
	SpunBy   MemberRef      `json:"spun_by"`
	Then     string         `json:"then"`
	Taste    string         `json:"taste"`
	Draw     *RouletteDraw  `json:"draw"`
	Draws    int            `json:"draws"`
	MaxDraws int            `json:"max_draws"`
	Vetoes   []RouletteVeto `json:"vetoes"`
	EndedAt  *int64         `json:"ended_at"`
}

// RouletteVetoCount is how many vetoes a member used in the current scope (round or session).
type RouletteVetoCount struct {
	By    MemberRef `json:"by"`
	Count int       `json:"count"`
}

// RouletteState is the roulette of a lobby as sent.
type RouletteState struct {
	Settings   RouletteSettings    `json:"settings"`
	Filters    RouletteFilters     `json:"filters"`
	Round      *RouletteRound      `json:"round"`
	VetoesUsed []RouletteVetoCount `json:"vetoes_used"`
	// Spinning: a spin is being drawn (the candidates are read)
	Spinning bool `json:"spinning"`
}

type rouletteMsg struct {
	T        string        `json:"t"`
	Roulette RouletteState `json:"roulette"`
}

// --- live state (lobby lock held) ---

// rouletteState is the roulette of a loaded lobby.
type rouletteState struct {
	vetoes int
	scope  string
	window time.Duration
	then   string

	filters    data.RouletteFilters // of the last spin (tag IDs)
	includeRef []data.TagRef
	excludeRef []data.TagRef

	round    *rouletteRound
	session  map[uint]int     // vetoes used per user while the lobby is loaded
	vetoers  map[uint]reactor // who used vetoes (identity as when they vetoed)
	spinning bool
	lastSpin time.Time
	seq      uint64 // round and draw IDs
}

type rouletteRound struct {
	id      uint64
	spinner reactor
	then    string
	taste   sharedTaste
	pool    []scoredCandidate // candidates not drawn yet, best first
	draw    *rouletteDraw
	draws   int
	vetoes  []rouletteVeto
	used    map[uint]int // vetoes used per user in this round
	phase   string
	endedAt time.Time
}

type rouletteDraw struct {
	id          uint64
	cand        scoredCandidate
	reel        []RouletteCard
	winner      int
	tags        []string
	actors      []string
	at          time.Time
	revealUntil time.Time
	vetoUntil   time.Time
}

type rouletteVeto struct {
	by      reactor
	sceneID uint
	title   string
	at      time.Time
}

// rouletteConfig fills the unset roulette settings with their defaults.
func rouletteConfig(c *config.Goon2getherRouletteConfig) {
	if c.VetoWindowMin <= 0 {
		c.VetoWindowMin = defaultRouletteVetoWindowMin
	}
	if c.VetoWindowMax <= 0 {
		c.VetoWindowMax = defaultRouletteVetoWindowMax
	}
	if c.VetoWindowMax < c.VetoWindowMin {
		c.VetoWindowMax = c.VetoWindowMin
	}
	if c.VetoWindow <= 0 {
		c.VetoWindow = defaultRouletteVetoWindow
	}
	c.VetoWindow = min(max(c.VetoWindow, c.VetoWindowMin), c.VetoWindowMax)
	if c.MaxVetoes < 0 {
		c.MaxVetoes = 0
	}
	c.DefaultVetoes = min(max(c.DefaultVetoes, 0), c.MaxVetoes)
	if c.CandidatePool <= 0 {
		c.CandidatePool = defaultRouletteCandidatePool
	}
	if c.CandidateLimit <= 0 {
		c.CandidateLimit = defaultRouletteCandidateLimit
	}
	c.CandidateLimit = max(c.CandidateLimit, c.CandidatePool)
	if c.TasteScenes <= 0 {
		c.TasteScenes = defaultRouletteTasteScenes
	}
	if c.TasteTags <= 0 {
		c.TasteTags = defaultRouletteTasteTags
	}
	if c.TasteActors <= 0 {
		c.TasteActors = defaultRouletteTasteActors
	}
	if c.SharedMin <= 0 {
		c.SharedMin = defaultRouletteSharedMin
	}
	if c.LikedRating <= 0 || c.LikedRating > 5 {
		c.LikedRating = defaultRouletteLikedRating
	}
	if c.ExcludeRecent < 0 {
		c.ExcludeRecent = 0
	}
	if c.MaxDraws <= 0 {
		c.MaxDraws = defaultRouletteMaxDraws
	}
	if c.ReelSize <= 0 {
		c.ReelSize = defaultRouletteReelSize
	}
	if c.RevealDuration < 0 {
		c.RevealDuration = 0
	}
	if c.SpinCooldown < 0 {
		c.SpinCooldown = 0
	}
}

// newRouletteState is the roulette of a lobby just loaded: the default settings.
func newRouletteState(c config.Goon2getherRouletteConfig) rouletteState {
	return rouletteState{
		vetoes:  c.DefaultVetoes,
		scope:   vetoScopeRound,
		window:  c.VetoWindow,
		then:    rouletteThenNext,
		filters: data.RouletteFilters{Watched: data.RouletteWatchedNotAll},
		session: make(map[uint]int),
		vetoers: make(map[uint]reactor),
	}
}

// rouletteOn tells whether the roulette can be used on this server.
func (h *Hub) rouletteOn() bool { return h.cfg.Roulette.Enabled && h.roulette != nil }

// SetRoulette wires what the roulette reads its tastes and candidates from (nil: no roulette).
func (h *Hub) SetRoulette(src data.RouletteRepository) { h.roulette = src }

func (h *Hub) clientRouletteConfig() *RouletteConfig {
	if !h.rouletteOn() {
		return nil
	}
	c := h.cfg.Roulette
	return &RouletteConfig{
		MaxVetoes:      c.MaxVetoes,
		VetoMinSeconds: int(c.VetoWindowMin / time.Second),
		VetoMaxSeconds: int(c.VetoWindowMax / time.Second),
		RevealMs:       c.RevealDuration.Milliseconds(),
	}
}

// --- views ---

func (l *lobby) rouletteFiltersView() RouletteFilters {
	f := l.roulette.filters
	out := RouletteFilters{
		IncludeTags: append([]data.TagRef{}, l.roulette.includeRef...),
		ExcludeTags: append([]data.TagRef{}, l.roulette.excludeRef...),
		Watched:     f.Watched,
	}
	if out.Watched == "" {
		out.Watched = data.RouletteWatchedAny
	}
	if f.MinDuration > 0 {
		v := f.MinDuration
		out.MinDuration = &v
	}
	if f.MaxDuration > 0 {
		v := f.MaxDuration
		out.MaxDuration = &v
	}
	if f.MinRating > 0 {
		v := f.MinRating
		out.MinRating = &v
	}
	return out
}

// rouletteView is the roulette as sent: full (moderators) or with anonymous members redacted.
func (l *lobby) rouletteView(full bool) RouletteState {
	rs := &l.roulette
	out := RouletteState{
		Settings: RouletteSettings{
			Vetoes:      rs.vetoes,
			VetoScope:   rs.scope,
			VetoSeconds: int(rs.window / time.Second),
			Then:        rs.then,
		},
		Filters:    l.rouletteFiltersView(),
		VetoesUsed: []RouletteVetoCount{},
		Spinning:   rs.spinning,
	}
	if r := rs.round; r != nil {
		round := &RouletteRound{
			ID:       r.id,
			Phase:    r.phase,
			SpunBy:   r.spinner.ref(full),
			Then:     r.then,
			Taste:    r.taste.mode,
			Draws:    r.draws,
			MaxDraws: l.hub.cfg.Roulette.MaxDraws,
			Vetoes:   make([]RouletteVeto, 0, len(r.vetoes)),
		}
		for _, v := range r.vetoes {
			round.Vetoes = append(round.Vetoes, RouletteVeto{By: v.by.ref(full), SceneID: v.sceneID, Title: v.title, At: v.at.UnixMilli()})
		}
		if d := r.draw; d != nil {
			round.Draw = &RouletteDraw{
				ID:          d.id,
				SceneID:     d.cand.SceneID,
				Title:       d.cand.Title,
				Duration:    d.cand.Duration,
				Tags:        append([]string{}, d.tags...),
				Actors:      append([]string{}, d.actors...),
				Reel:        d.reel,
				Winner:      d.winner,
				At:          d.at.UnixMilli(),
				RevealUntil: d.revealUntil.UnixMilli(),
				VetoUntil:   d.vetoUntil.UnixMilli(),
			}
		}
		if !r.endedAt.IsZero() {
			ms := r.endedAt.UnixMilli()
			round.EndedAt = &ms
		}
		out.Round = round
	}
	used := rs.session
	if rs.scope == vetoScopeRound {
		used = nil
		if rs.round != nil {
			used = rs.round.used
		}
	}
	for uid, n := range used {
		if n <= 0 {
			continue
		}
		who, ok := rs.vetoers[uid]
		if !ok {
			continue
		}
		out.VetoesUsed = append(out.VetoesUsed, RouletteVetoCount{By: who.ref(full), Count: n})
	}
	sort.Slice(out.VetoesUsed, func(i, j int) bool {
		return out.VetoesUsed[i].By.Username < out.VetoesUsed[j].By.Username
	})
	return out
}

// rouletteSnapshot is the roulette for the welcome message (nil when it is off).
func (l *lobby) rouletteSnapshot(full bool) *RouletteState {
	if !l.hub.rouletteOn() {
		return nil
	}
	v := l.rouletteView(full)
	return &v
}

func (l *lobby) broadcastRoulette() {
	if !l.hub.rouletteOn() {
		return
	}
	l.broadcastSplit(func(full bool) any { return rouletteMsg{T: msgRoulette, Roulette: l.rouletteView(full)} })
}

// rouletteAnonymous tells whether the roulette names an anonymous member (hasAnonymous).
func (l *lobby) rouletteAnonymous() bool {
	for _, who := range l.roulette.vetoers {
		if who.anon > 0 {
			return true
		}
	}
	return l.roulette.round != nil && l.roulette.round.spinner.anon > 0
}

// asReactor is a member's identity for the roulette (anonymous number kept).
func asReactor(userID uint, username string, m *member) reactor {
	r := reactor{userID: userID, username: username}
	if m != nil {
		r.username = m.username
		r.anon = m.anon
	}
	return r
}

// --- spin ---

// spinRequest is what a draw needs, taken under the lobby lock.
type spinRequest struct {
	users   []uint // members present (online), real IDs also for anonymous members
	exclude []uint
	filters data.RouletteFilters
	spinner reactor
	then    string
}

// spinResult is the drawn pool, read without the lobby lock.
type spinResult struct {
	ranked     []scoredCandidate
	taste      sharedTaste
	includeRef []data.TagRef
	excludeRef []data.TagRef
}

// parseRouletteFilters checks the filters of a spin.
func parseRouletteFilters(in *RouletteFiltersInput) (data.RouletteFilters, error) {
	f := data.RouletteFilters{Watched: data.RouletteWatchedNotAll}
	if in == nil {
		return f, nil
	}
	inc, exc := uniqueIDs(in.IncludeTags), uniqueIDs(in.ExcludeTags)
	if len(inc) > maxRouletteIncludeTags || len(exc) > maxRouletteExcludeTags {
		return f, refuse(ErrCodeInvalid, "too many tags in the filters")
	}
	excluded := make(map[uint]bool, len(exc))
	for _, id := range exc {
		if id == 0 {
			return f, refuse(ErrCodeInvalid, "invalid tag")
		}
		excluded[id] = true
	}
	for _, id := range inc {
		if id == 0 {
			return f, refuse(ErrCodeInvalid, "invalid tag")
		}
		if excluded[id] {
			return f, refuse(ErrCodeInvalid, "a tag cannot be both included and excluded")
		}
	}
	f.IncludeTags, f.ExcludeTags = inc, exc
	if in.MinDuration != nil {
		if *in.MinDuration < 0 {
			return f, refuse(ErrCodeInvalid, "min_duration must not be negative")
		}
		f.MinDuration = *in.MinDuration
	}
	if in.MaxDuration != nil {
		if *in.MaxDuration < 0 {
			return f, refuse(ErrCodeInvalid, "max_duration must not be negative")
		}
		f.MaxDuration = *in.MaxDuration
	}
	if f.MinDuration > 0 && f.MaxDuration > 0 && f.MaxDuration < f.MinDuration {
		return f, refuse(ErrCodeInvalid, "max_duration must not be under min_duration")
	}
	if in.MinRating != nil && *in.MinRating != 0 {
		r := *in.MinRating
		if math.IsNaN(r) || r < 0.5 || r > 5 {
			return f, refuse(ErrCodeInvalid, "min_rating must be between 0.5 and 5")
		}
		f.MinRating = r
	}
	if !data.ValidRouletteWatched(in.Watched) {
		return f, refuse(ErrCodeInvalid, "watched must be any, not_all or none")
	}
	if in.Watched != "" {
		f.Watched = in.Watched
	}
	return f, nil
}

// roundActive tells whether a round waits for vetoes.
func (rs *rouletteState) roundActive() bool {
	return rs.round != nil && rs.round.phase == roulettePhaseVeto
}

// prepareSpin checks a spin and takes what the draw needs (lock held). The lobby is marked
// spinning until finishSpin.
func (l *lobby) prepareSpin(c *Client, in *inbound, now time.Time) (*spinRequest, error) {
	h := l.hub
	cfg := h.cfg.Roulette
	if !h.rouletteOn() {
		return nil, refuse(ErrCodeNotAllowed, "the roulette is off on this server")
	}
	if !h.hasPermission(c.userID, core.PermTogetherRouletteSpin) {
		return nil, refuse(ErrCodeNotAllowed, "you cannot spin the roulette")
	}
	m := l.members[c.userID]
	if m == nil || !l.canControl(c.userID) {
		return nil, refuse(ErrCodeNotAllowed, "you do not have control of the lobby")
	}
	rs := &l.roulette
	if rs.spinning || rs.roundActive() {
		return nil, refuse(ErrCodeInvalid, "the roulette is already spinning")
	}
	if cfg.SpinCooldown > 0 && !rs.lastSpin.IsZero() && now.Sub(rs.lastSpin) < cfg.SpinCooldown {
		return nil, refuse(ErrCodeRateLimited, "slow down")
	}
	filters := rs.filters
	if in.Filters != nil {
		f, err := parseRouletteFilters(in.Filters)
		if err != nil {
			return nil, err
		}
		filters = f
	}
	if limit := h.cfg.MaxQueueItems; limit > 0 && len(l.queue) >= limit && !(rs.then == rouletteThenNow && l.current() != nil) {
		return nil, refuse(ErrCodeQueueFull, "the queue is full")
	}
	// The drawn scene must be visible to everyone present
	online := l.onlineUsers()
	users := make([]uint, 0, len(online))
	for uid := range online {
		if !h.hasPermission(uid, core.PermScenesView) {
			return nil, refuse(ErrCodeNotAllowed, "a member present cannot view scenes: the roulette needs everyone to see the scene drawn")
		}
		users = append(users, uid)
	}
	sort.Slice(users, func(i, j int) bool { return users[i] < users[j] })

	// Not drawn: what is queued or suggested, and what the lobby played lately
	var exclude []uint
	for _, list := range [][]*item{l.queue, l.suggestions} {
		for _, it := range list {
			exclude = append(exclude, it.sceneID)
		}
	}
	for i, n := len(l.history)-1, 0; i >= 0 && n < cfg.ExcludeRecent; i, n = i-1, n+1 {
		exclude = append(exclude, l.history[i].it.sceneID)
	}
	rs.spinning = true
	rs.lastSpin = now
	return &spinRequest{
		users:   users,
		exclude: uniqueIDs(exclude),
		filters: filters,
		spinner: asReactor(c.userID, c.username, m),
		then:    rs.then,
	}, nil
}

// drawPool reads the tastes and candidates and ranks them (no lock held: database reads).
func (h *Hub) drawPool(req *spinRequest) (*spinResult, error) {
	cfg := h.cfg.Roulette
	src := h.roulette
	profiles, live, err := src.TasteProfiles(req.users, data.TasteLimits{
		Scenes:    cfg.TasteScenes,
		Tags:      cfg.TasteTags * 3, // more than kept: the IDF weighting reorders them
		Actors:    cfg.TasteActors,
		MinRating: cfg.LikedRating,
	})
	if err != nil {
		return nil, err
	}
	taste := sharedTasteOf(profiles, live, cfg.TasteTags, cfg.TasteActors, cfg.SharedMin)
	q := data.RouletteQuery{
		UserIDs: req.users,
		Tags:    taste.queryTags(req.filters.IncludeTags),
		Actors:  taste.actors,
		Scenes:  taste.scenes,
		Exclude: req.exclude,
		Filters: req.filters,
		Limit:   cfg.CandidateLimit,
	}
	cands, err := src.Candidates(q)
	if err != nil {
		return nil, err
	}
	if len(cands) < cfg.CandidatePool {
		// Too few from the tastes: random scenes matching the filters fill the pool
		fill := q
		fill.Exclude = append(append([]uint{}, req.exclude...), candidateIDs(cands)...)
		fractions := make([]float64, randomProbes)
		for i := range fractions {
			fractions[i] = h.rnd()
		}
		more, err := src.RandomCandidates(fill, cfg.CandidatePool-len(cands), fractions)
		if err != nil {
			return nil, err
		}
		cands = append(cands, more...)
	}
	res := &spinResult{ranked: rankCandidates(taste, cands, len(req.users)), taste: taste}
	if tagIDs := append(append([]uint{}, req.filters.IncludeTags...), req.filters.ExcludeTags...); len(tagIDs) > 0 {
		refs, err := src.TagRefs(tagIDs)
		if err != nil {
			return nil, err
		}
		inc := make(map[uint]bool, len(req.filters.IncludeTags))
		for _, id := range req.filters.IncludeTags {
			inc[id] = true
		}
		for _, r := range refs {
			if inc[r.ID] {
				res.includeRef = append(res.includeRef, r)
			} else {
				res.excludeRef = append(res.excludeRef, r)
			}
		}
	}
	return res, nil
}

func candidateIDs(cands []data.RouletteCandidate) []uint {
	out := make([]uint, len(cands))
	for i, c := range cands {
		out[i] = c.SceneID
	}
	return out
}

// receiveSpin runs roulette_spin: checked under the lobby lock, the candidates read without it
// (so the lobby and the tick are not held by the database), then the round starts under the
// lock again.
func (h *Hub) receiveSpin(c *Client, in *inbound) {
	l := c.lobby
	l.mu.Lock()
	if _, ok := l.clients[c]; !ok || l.closed {
		l.mu.Unlock()
		return
	}
	now := h.now()
	req, err := l.prepareSpin(c, in, now)
	if err != nil {
		l.refuseTo(c, err, in.Ref)
		l.mu.Unlock()
		return
	}
	l.activity(now)
	l.broadcastRoulette()
	l.mu.Unlock()

	res, drawErr := h.drawPool(req)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.roulette.spinning = false
	if l.closed || l.unloaded {
		return
	}
	_, present := l.clients[c]
	if drawErr != nil {
		h.logger.Error("Failed to draw the roulette", zap.Uint("lobby_id", l.row.ID), zap.Error(drawErr))
		if present {
			l.refuseTo(c, refuse(ErrCodeInternal, "the roulette could not be drawn"), in.Ref)
		}
		l.broadcastRoulette()
		return
	}
	if err := l.startRound(req, res, h.now()); err != nil {
		if present {
			l.refuseTo(c, err, in.Ref)
		}
		l.broadcastRoulette()
	}
}

// refuseTo answers a refused command (lock held).
func (l *lobby) refuseTo(c *Client, err error, ref string) {
	var ce *cmdError
	if !errors.As(err, &ce) {
		ce = refuse(ErrCodeInternal, "internal error")
	}
	l.sendTo(c, errorMsg{T: msgError, Code: ce.code, Message: ce.message, Ref: ref})
}

// startRound starts the round of a spin with its first draw (lock held).
func (l *lobby) startRound(req *spinRequest, res *spinResult, now time.Time) error {
	rs := &l.roulette
	// The filters of the spin become the lobby's (kept as they were when the draw failed)
	rs.filters, rs.includeRef, rs.excludeRef = req.filters, res.includeRef, res.excludeRef
	if len(res.ranked) == 0 {
		return refuse(ErrCodeNotFound, "no scene matches: try other filters")
	}
	rs.seq++
	r := &rouletteRound{
		id:      rs.seq,
		spinner: req.spinner,
		then:    req.then,
		taste:   res.taste,
		pool:    res.ranked,
		used:    make(map[uint]int),
		phase:   roulettePhaseVeto,
	}
	rs.round = r
	spinner := &member{userID: req.spinner.userID, username: req.spinner.username, anon: req.spinner.anon}
	l.systemAbout(spinner, " spins the roulette")
	l.rouletteDraw(r, now)
	l.broadcastRoulette()
	return nil
}

// rouletteDraw draws the next scene of a round from its pool (lock held). It ends the round as
// exhausted when there is no candidate left or the most draws were made.
func (l *lobby) rouletteDraw(r *rouletteRound, now time.Time) bool {
	cfg := l.hub.cfg.Roulette
	if len(r.pool) == 0 || r.draws >= cfg.MaxDraws {
		l.endRound(r, roulettePhaseExhausted, now)
		l.system("The roulette has no scene left: spin again, maybe with other filters")
		return false
	}
	idx := pickWeighted(r.pool, cfg.CandidatePool, l.hub.rnd())
	pool := r.pool[:min(len(r.pool), cfg.CandidatePool)]
	cand := r.pool[idx]
	reel, winner := buildReel(pool, cand, cfg.ReelSize, l.hub.rnd)
	tags, actors := r.taste.reasons(cand.RouletteCandidate)
	r.pool = append(r.pool[:idx:idx], r.pool[idx+1:]...)
	r.draws++
	l.roulette.seq++
	d := &rouletteDraw{
		id:          l.roulette.seq,
		cand:        cand,
		reel:        reel,
		winner:      winner,
		tags:        tags,
		actors:      actors,
		at:          now,
		revealUntil: now.Add(cfg.RevealDuration),
	}
	d.vetoUntil = d.revealUntil
	if l.anyoneCanVeto(r) {
		d.vetoUntil = d.revealUntil.Add(l.roulette.window)
	}
	r.draw = d
	return true
}

// endRound ends a round in a final phase.
func (l *lobby) endRound(r *rouletteRound, phase string, now time.Time) {
	r.phase = phase
	r.endedAt = now
}

// vetoesLeft is how many vetoes a user may still use (lock held).
func (l *lobby) vetoesLeft(userID uint) int {
	rs := &l.roulette
	used := rs.session[userID]
	if rs.scope == vetoScopeRound {
		used = 0
		if rs.round != nil {
			used = rs.round.used[userID]
		}
	}
	return max(rs.vetoes-used, 0)
}

// anyoneCanVeto tells whether a member present may veto: with none, the scene is accepted
// right after the reveal (lock held).
func (l *lobby) anyoneCanVeto(r *rouletteRound) bool {
	if l.roulette.vetoes <= 0 {
		return false
	}
	for uid := range l.onlineUsers() {
		if l.vetoesLeft(uid) > 0 && l.hub.hasPermission(uid, core.PermTogetherRouletteVeto) {
			return true
		}
	}
	return false
}

// cmdRouletteVeto vetoes the scene drawn: it is drawn again.
func (l *lobby) cmdRouletteVeto(c *Client, in *inbound, now time.Time) error {
	if !l.hub.rouletteOn() {
		return refuse(ErrCodeNotAllowed, "the roulette is off on this server")
	}
	if !l.hub.hasPermission(c.userID, core.PermTogetherRouletteVeto) {
		return refuse(ErrCodeNotAllowed, "you cannot veto the roulette")
	}
	rs := &l.roulette
	r := rs.round
	if !rs.roundActive() || r.draw == nil {
		return refuse(ErrCodeInvalid, "there is nothing to veto")
	}
	if in.Draw == nil || *in.Draw != r.draw.id || !now.Before(r.draw.vetoUntil) {
		return refuse(ErrCodeInvalid, "too late: this draw is over")
	}
	m := l.members[c.userID]
	if m == nil {
		return refuse(ErrCodeNotAllowed, "join the lobby first")
	}
	if l.vetoesLeft(c.userID) <= 0 {
		return refuse(ErrCodeNotAllowed, "you have no veto left")
	}
	who := asReactor(c.userID, c.username, m)
	d := r.draw
	r.vetoes = append(r.vetoes, rouletteVeto{by: who, sceneID: d.cand.SceneID, title: d.cand.Title, at: now})
	r.used[c.userID]++
	rs.session[c.userID]++
	rs.vetoers[c.userID] = who
	vetoed := &item{title: d.cand.Title}
	l.systemAbout(m, " vetoed "+itemTitle(vetoed))
	l.rouletteDraw(r, now)
	l.broadcastRoulette()
	return nil
}

// cmdRouletteCancel calls the running round off (control).
func (l *lobby) cmdRouletteCancel(c *Client, now time.Time) error {
	if !l.hub.rouletteOn() {
		return refuse(ErrCodeNotAllowed, "the roulette is off on this server")
	}
	if !l.canControl(c.userID) {
		return refuse(ErrCodeNotAllowed, "you do not have control of the lobby")
	}
	if !l.roulette.roundActive() {
		return refuse(ErrCodeInvalid, "the roulette is not spinning")
	}
	l.endRound(l.roulette.round, roulettePhaseCancelled, now)
	if m := l.members[c.userID]; m != nil {
		l.systemAbout(m, " stopped the roulette")
	}
	l.broadcastRoulette()
	return nil
}

// cmdRouletteSettings changes the roulette settings (host): vetoes per member, their scope,
// the veto window and what happens to the accepted scene.
func (l *lobby) cmdRouletteSettings(in *inbound) error {
	if !l.hub.rouletteOn() {
		return refuse(ErrCodeNotAllowed, "the roulette is off on this server")
	}
	cfg := l.hub.cfg.Roulette
	next := l.roulette
	if in.Vetoes != nil {
		if *in.Vetoes < 0 || *in.Vetoes > cfg.MaxVetoes {
			return refuse(ErrCodeInvalid, "vetoes is out of range")
		}
		next.vetoes = *in.Vetoes
	}
	if in.VetoScope != nil {
		if *in.VetoScope != vetoScopeRound && *in.VetoScope != vetoScopeSession {
			return refuse(ErrCodeInvalid, "veto_scope must be round or session")
		}
		next.scope = *in.VetoScope
	}
	if in.VetoSeconds != nil {
		w := time.Duration(*in.VetoSeconds) * time.Second
		if w < cfg.VetoWindowMin || w > cfg.VetoWindowMax {
			return refuse(ErrCodeInvalid, "veto_seconds is out of range")
		}
		next.window = w
	}
	if in.Then != nil {
		if *in.Then != rouletteThenNext && *in.Then != rouletteThenNow {
			return refuse(ErrCodeInvalid, "then must be next or now")
		}
		next.then = *in.Then
	}
	l.roulette = next
	l.broadcastRoulette()
	return nil
}

// --- accept (tick) ---

// rouletteTick accepts the scene drawn once its veto window is over (lock held).
func (l *lobby) rouletteTick(now time.Time) {
	rs := &l.roulette
	if !rs.roundActive() || rs.round.draw == nil || now.Before(rs.round.draw.vetoUntil) {
		return
	}
	l.acceptRoulette(rs.round, now)
	l.broadcastRoulette()
}

// acceptRoulette queues the scene drawn: to play next, or at once, as the round says. A scene
// that went to the trash meanwhile is drawn again.
func (l *lobby) acceptRoulette(r *rouletteRound, now time.Time) {
	d := r.draw
	scenes, err := l.hub.scenes.GetByIDs([]uint{d.cand.SceneID})
	if err != nil {
		l.hub.logger.Error("Failed to check the roulette scene", zap.Uint("lobby_id", l.row.ID), zap.Error(err))
		l.endRound(r, roulettePhaseFailed, now)
		l.system("The roulette could not queue its scene")
		return
	}
	if len(scenes) == 0 {
		l.rouletteDraw(r, now)
		return
	}
	scene := scenes[0]
	cur := l.current()
	if limit := l.hub.cfg.MaxQueueItems; limit > 0 && len(l.queue) >= limit && !(r.then == rouletteThenNow && cur != nil) {
		l.endRound(r, roulettePhaseFailed, now)
		l.system("The queue is full: the roulette could not add " + itemTitle(&item{title: scene.Title}))
		return
	}
	adder := r.spinner.userID
	row := data.LobbyQueueItem{
		LobbyID:  l.row.ID,
		SceneID:  scene.ID,
		Status:   data.QueueItemQueued,
		Position: len(l.queue),
		AddedBy:  &adder,
	}
	if r.spinner.anon > 0 {
		n := r.spinner.anon
		row.AddedByAnon = &n
	}
	rows := []data.LobbyQueueItem{row}
	if err := l.hub.store.AddQueueItems(rows); err != nil {
		l.hub.logger.Error("Failed to queue the roulette scene", zap.Uint("lobby_id", l.row.ID), zap.Error(err))
		l.endRound(r, roulettePhaseFailed, now)
		l.system("The roulette could not queue its scene")
		return
	}
	row = rows[0]
	row.SceneTitle, row.SceneDuration, row.AddedByName = scene.Title, scene.Duration, r.spinner.username
	it := itemFromRow(row)
	l.endRound(r, roulettePhaseAccepted, now)
	title := itemTitle(it)
	if r.then == rouletteThenNow {
		l.system("The roulette picked " + title)
		l.queue = append(l.queue, it)
		if err := l.playAdded(cur, []*item{it}, now); err != nil {
			l.hub.logger.Error("Failed to play the roulette scene", zap.Uint("lobby_id", l.row.ID), zap.Error(err))
		}
		return
	}
	var next []*item
	if cur != nil {
		next = append(next, cur, it)
		next = append(next, l.queue[1:]...)
	} else {
		next = append([]*item{it}, l.queue...)
	}
	if err := l.hub.store.SetQueueOrder(l.row.ID, itemIDs(next)); err != nil {
		l.hub.logger.Error("Failed to order the roulette scene", zap.Uint("lobby_id", l.row.ID), zap.Error(err))
	}
	l.queue = next
	if cur == nil {
		l.startItem(now, true)
		l.savePlayback()
		l.broadcastQueue()
		l.broadcastState()
		l.system("The roulette picked " + title + ": now playing")
		return
	}
	l.broadcastQueue()
	l.system("The roulette picked " + title + ": it plays next")
}
