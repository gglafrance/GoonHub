package core

import (
	"errors"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/pkg/glicko"
)

// DuelService runs the duels of a user (docs/DUELS.md): two items side by side, the better one
// is kept, and a personal rating of each item comes out of the answers (pkg/glicko).
//   - A session freezes its pool, so that finding a pair reads only these items; the items that
//     were trashed, hidden or are not shared anymore are left out each time.
//   - Every answer is stored with the ratings before it: undoing gives them back exactly.
//   - Answers of the same user and type are counted one after the other, whatever the number of
//     tabs; the same answer sent twice (client_id) counts once.
//   - Nothing here changes the star ratings, except the conversion the user asks for.
type DuelService struct {
	repo   data.DuelRepository
	pools  *RankedPools
	logger *zap.Logger
	rng    func() *rand.Rand
}

const (
	// duelSessionsKept is how many sessions a user keeps; the duels of the older ones still count
	duelSessionsKept = 30
	// duelNextMax is the most pairs given at once (the one shown and those preloaded)
	duelNextMax = 5
	// duelCooldown is the number of last duels whose items are not shown again at once
	duelCooldown = 6
	// rankingPageMax is the most items of a page of the ranking
	rankingPageMax = 100
)

// NewDuelService creates the service.
func NewDuelService(repo data.DuelRepository, pools *RankedPools, logger *zap.Logger) *DuelService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &DuelService{repo: repo, pools: pools, logger: logger, rng: func() *rand.Rand {
		return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}}
}

// DuelSessionInput starts duels.
type DuelSessionInput struct {
	ItemType string
	Mode     string
	Pool     data.ItemPool
	// Size and Seeded are for a tournament: 8, 16 or 32 entrants, the best ranked ones of the
	// pool or drawn at random
	Size   int
	Seeded bool
}

// DuelSessionView is a session with its state.
type DuelSessionView struct {
	data.DuelSession
	// Duels counts the answers that count in the ratings
	Duels int64
	// Progress of the ranking of the pool; nil in the listings
	Progress *DuelProgress
	// Cards of the entrants of a tournament, by id (absent: not available anymore)
	Cards map[uint]data.ItemCard
}

// DuelSide is an item of a pair.
type DuelSide struct {
	Card data.ItemCard
	// Duels and Reliable tell how much is known of it
	Duels    int
	Reliable bool
}

// DuelPair is a pair to show. Match is its number in a tournament.
type DuelPair struct {
	Left  DuelSide
	Right DuelSide
	Match *int
}

// DuelNextInput asks for pairs: Exclude are those the client already has, AllowRepeats offers
// again the oldest ones once everything was compared.
type DuelNextInput struct {
	Count        int
	Exclude      [][2]uint
	AllowRepeats bool
}

// DuelNext is the answer: no pair and Exhausted when everything was compared, no pair and a
// finished session when the tournament is over.
type DuelNext struct {
	Pairs     []DuelPair
	Exhausted bool
	Session   DuelSessionView
}

// DuelAnswerInput is an answer to a pair.
type DuelAnswerInput struct {
	ClientID uuid.UUID
	LeftID   uint
	RightID  uint
	Result   string
}

// DuelRatingChange is what an answer did to an item.
type DuelRatingChange struct {
	ItemID uint
	Before float64
	After  float64
}

// DuelAnswered is a recorded answer.
type DuelAnswered struct {
	DuelID  uint
	Left    DuelRatingChange
	Right   DuelRatingChange
	Session DuelSessionView
}

// DuelUndone is an answer taken back: its pair, to show it again.
type DuelUndone struct {
	Result string
	Pair   *DuelPair
	// Session after the undo (the bracket of a tournament)
	Session DuelSessionView
}

func (s *DuelService) sessionError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.ErrDuelSessionNotFound
	}
	return apperrors.NewInternalError("failed to read the duels", err)
}

func parseDuelSession(rawID string) (uuid.UUID, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return uuid.Nil, apperrors.NewValidationErrorWithField("uuid", "invalid session id")
	}
	return id, nil
}

func (s *DuelService) session(viewer *UserAccess, rawID string) (*data.DuelSession, error) {
	id, err := parseDuelSession(rawID)
	if err != nil {
		return nil, err
	}
	session, err := s.repo.GetSession(viewer.UserID, id)
	if err != nil {
		return nil, s.sessionError(err)
	}
	return session, nil
}

// duelState is what is known of the items of a session that can be shown.
type duelState struct {
	items   []uint
	ratings map[uint]data.DuelRating
	stars   map[uint]float64
}

// playable returns the items of a session the viewer sees and did not hide, with their ratings.
func (s *DuelService) playable(viewer *UserAccess, itemType string, ids []uint) (*duelState, error) {
	live, err := s.repo.LiveItems(viewer.UserID, itemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	hidden, err := s.repo.Hidden(viewer.UserID, itemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the hidden items", err)
	}
	st := &duelState{items: make([]uint, 0, len(ids))}
	for _, id := range ids {
		if live[id] && !hidden[id] {
			st.items = append(st.items, id)
		}
	}
	if st.ratings, err = s.repo.Ratings(viewer.UserID, itemType, st.items); err != nil {
		return nil, apperrors.NewInternalError("failed to read the ratings of the duels", err)
	}
	if st.stars, err = s.repo.StarRatings(viewer.UserID, itemType, st.items); err != nil {
		return nil, apperrors.NewInternalError("failed to read the ratings", err)
	}
	return st, nil
}

func (st *duelState) rating(id uint) glicko.Rating {
	if r, ok := st.ratings[id]; ok {
		return glicko.Rating{Value: r.Rating, Deviation: r.Deviation}
	}
	return glicko.Seed(st.stars[id])
}

func (st *duelState) progress(settings *data.DuelSettingsRecord) *DuelProgress {
	items := make([]progressItem, len(st.items))
	for i, id := range st.items {
		items[i] = progressItem{duels: st.ratings[id].Duels, deviation: st.rating(id).Deviation}
	}
	p := duelProgress(items, settings.ReliableMinDuels, float64(settings.ReliableMaxDeviation))
	return &p
}

// copies returns the copy groups of the scenes of a state (none for the other types).
func (s *DuelService) copies(itemType string, ids []uint) (map[uint]uint, error) {
	if itemType != data.RankedScene {
		return nil, nil
	}
	groups, err := s.repo.CopyGroups(ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the copies", err)
	}
	return groups, nil
}

// PreviewPool counts the items of a pool that would be compared, without starting anything.
func (s *DuelService) PreviewPool(viewer *UserAccess, itemType string, pool data.ItemPool) (*ResolvedPool, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	resolved, _, err := s.resolve(viewer, itemType, pool, settings)
	return resolved, err
}

// resolve reads a pool without the hidden items.
func (s *DuelService) resolve(viewer *UserAccess, itemType string, pool data.ItemPool, settings *data.DuelSettingsRecord) (*ResolvedPool, *duelState, error) {
	resolved, err := s.pools.Resolve(viewer, itemType, pool, settings.MaxPoolItems)
	if err != nil {
		return nil, nil, err
	}
	st, err := s.playable(viewer, itemType, resolved.Items)
	if err != nil {
		return nil, nil, err
	}
	resolved.Items = st.items
	return resolved, st, nil
}

// Start resolves the pool and creates a session.
func (s *DuelService) Start(viewer *UserAccess, in DuelSessionInput) (*DuelSessionView, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	switch in.Mode {
	case "":
		in.Mode = data.DuelModeEndless
	case data.DuelModeEndless:
	case data.DuelModeBracket:
		if !validBracketSize(in.Size) {
			return nil, apperrors.NewValidationErrorWithField("size", "a tournament has 8, 16 or 32 entrants")
		}
	default:
		return nil, apperrors.NewValidationErrorWithField("mode", "the mode is endless or bracket")
	}
	pool, st, err := s.resolve(viewer, in.ItemType, in.Pool, settings)
	if err != nil {
		return nil, err
	}
	session := &data.DuelSession{UserID: viewer.UserID, ItemType: in.ItemType, Mode: in.Mode, Pool: pool.Pool, Label: pool.Label}
	items := pool.Items
	if in.Mode == data.DuelModeBracket {
		if items, err = s.entrants(in, st); err != nil {
			return nil, err
		}
		session.Bracket = newBracket(items, in.Seeded, s.rng())
	} else if len(items) < 2 {
		return nil, apperrors.ErrDuelPoolTooSmall(len(items), 2)
	}
	session.ItemIDs = make([]int64, len(items))
	for i, id := range items {
		session.ItemIDs[i] = int64(id)
	}
	if err := s.repo.CreateSession(session, duelSessionsKept); err != nil {
		return nil, apperrors.NewInternalError("failed to start the duels", err)
	}
	s.logger.Info("Duels started", zap.Uint("user_id", viewer.UserID), zap.String("type", in.ItemType),
		zap.String("mode", in.Mode), zap.String("source", in.Pool.Source), zap.Int("items", len(items)))
	return s.view(viewer, session, settings)
}

// entrants picks the entrants of a tournament, one per video: the best rated ones when seeded
// (best first), else drawn.
func (s *DuelService) entrants(in DuelSessionInput, st *duelState) ([]uint, error) {
	groups, err := s.copies(in.ItemType, st.items)
	if err != nil {
		return nil, err
	}
	items := append([]uint(nil), st.items...)
	if in.Seeded {
		sort.SliceStable(items, func(i, j int) bool { return st.rating(items[i]).Value > st.rating(items[j]).Value })
	} else {
		s.rng().Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	}
	seen := map[uint]bool{}
	out := make([]uint, 0, in.Size)
	for _, id := range items {
		if g := groups[id]; g != 0 {
			if seen[g] {
				continue
			}
			seen[g] = true
		}
		if out = append(out, id); len(out) == in.Size {
			return out, nil
		}
	}
	return nil, apperrors.ErrDuelPoolTooSmall(len(out), in.Size)
}

// view adds the state of a session.
func (s *DuelService) view(viewer *UserAccess, session *data.DuelSession, settings *data.DuelSettingsRecord) (*DuelSessionView, error) {
	st, err := s.playable(viewer, session.ItemType, session.Items())
	if err != nil {
		return nil, err
	}
	return s.viewWith(viewer, session, st, settings)
}

func (s *DuelService) viewWith(viewer *UserAccess, session *data.DuelSession, st *duelState, settings *data.DuelSettingsRecord) (*DuelSessionView, error) {
	counts, err := s.repo.SessionDuelCounts([]uint{session.ID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the duels", err)
	}
	v := &DuelSessionView{DuelSession: *session, Duels: counts[session.ID], Progress: st.progress(settings)}
	if session.Bracket != nil {
		if v.Cards, err = s.repo.ItemCards(viewer.UserID, session.ItemType, session.Bracket.Entrants, false); err != nil {
			return nil, apperrors.NewInternalError("failed to read the entrants", err)
		}
	}
	return v, nil
}

// Sessions lists the user's last sessions, most recently used first.
func (s *DuelService) Sessions(viewer *UserAccess) ([]DuelSessionView, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	sessions, err := s.repo.ListSessions(viewer.UserID, duelSessionsKept)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the duels", err)
	}
	ids := make([]uint, len(sessions))
	for i, session := range sessions {
		ids[i] = session.ID
	}
	counts, err := s.repo.SessionDuelCounts(ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the duels", err)
	}
	out := make([]DuelSessionView, len(sessions))
	for i, session := range sessions {
		out[i] = DuelSessionView{DuelSession: session, Duels: counts[session.ID]}
	}
	return out, nil
}

// Session returns one session with its progress.
func (s *DuelService) Session(viewer *UserAccess, rawID string) (*DuelSessionView, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	session, err := s.session(viewer, rawID)
	if err != nil {
		return nil, err
	}
	return s.view(viewer, session, settings)
}

// DeleteSession forgets a session; its answers still count.
func (s *DuelService) DeleteSession(viewer *UserAccess, rawID string) error {
	id, err := parseDuelSession(rawID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteSession(viewer.UserID, id); err != nil {
		return s.sessionError(err)
	}
	return nil
}

// Next returns the next pairs of a session.
func (s *DuelService) Next(viewer *UserAccess, rawID string, in DuelNextInput) (*DuelNext, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	session, err := s.session(viewer, rawID)
	if err != nil {
		return nil, err
	}
	st, err := s.playable(viewer, session.ItemType, session.Items())
	if err != nil {
		return nil, err
	}
	out := &DuelNext{}
	var pairs [][2]uint
	var match *int
	if session.Mode == data.DuelModeBracket {
		if session, err = s.settleBracket(viewer, session, st); err != nil {
			return nil, err
		}
		if m := bracketNext(session.Bracket); m >= 0 {
			left, right := bracketSides(session.Bracket, m)
			pairs, match = [][2]uint{{left, right}}, &m
		}
	} else {
		if pairs, err = s.endlessPairs(viewer, session, st, in); err != nil {
			return nil, err
		}
		out.Exhausted = len(pairs) == 0
	}
	if out.Pairs, err = s.pairs(viewer, session.ItemType, pairs, st, settings, match); err != nil {
		return nil, err
	}
	view, err := s.viewWith(viewer, session, st, settings)
	if err != nil {
		return nil, err
	}
	out.Session = *view
	return out, nil
}

// settleBracket gives their matches to the opponents of the entrants that went away.
func (s *DuelService) settleBracket(viewer *UserAccess, session *data.DuelSession, st *duelState) (*data.DuelSession, error) {
	playable := make(map[uint]bool, len(st.items))
	for _, id := range st.items {
		playable[id] = true
	}
	canPlay := func(id uint) bool { return playable[id] }
	probe := data.DuelBracket{Entrants: session.Bracket.Entrants, Winners: append([]uint(nil), session.Bracket.Winners...)}
	if !bracketWalkovers(&probe, canPlay) {
		return session, nil
	}
	updated, err := s.repo.SaveBracket(viewer.UserID, session.UUID, func(session *data.DuelSession, _ **int) error {
		bracketWalkovers(session.Bracket, canPlay)
		finishBracket(session)
		return nil
	})
	if err != nil {
		return nil, s.sessionError(err)
	}
	return updated, nil
}

// finishBracket dates the end of a tournament.
func finishBracket(session *data.DuelSession) {
	if bracketNext(session.Bracket) >= 0 {
		session.FinishedAt = nil
	} else if session.FinishedAt == nil {
		now := time.Now()
		session.FinishedAt = &now
	}
}

func (s *DuelService) endlessPairs(viewer *UserAccess, session *data.DuelSession, st *duelState, in DuelNextInput) ([][2]uint, error) {
	count := max(1, min(in.Count, duelNextMax))
	groups, err := s.copies(session.ItemType, st.items)
	if err != nil {
		return nil, err
	}
	// Few items: a shorter wait, or nothing else would be left
	recent, err := s.repo.RecentItems(viewer.UserID, session.ItemType, min(duelCooldown, len(st.items)/4))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the last duels", err)
	}
	cooldown := make(map[uint]bool, len(recent))
	for _, id := range recent {
		cooldown[id] = true
	}
	items := make([]pairingItem, len(st.items))
	for i, id := range st.items {
		items[i] = pairingItem{id: id, rating: st.rating(id), copyGroup: groups[id], cooldown: cooldown[id]}
	}
	exclude := make(map[pairKey]bool, len(in.Exclude))
	for i, p := range in.Exclude {
		if i >= 2*duelNextMax {
			break
		}
		exclude[newPairKey(p[0], p[1])] = true
	}
	opponents := func(ids []uint) (map[uint]map[uint]int64, error) {
		return s.repo.Opponents(viewer.UserID, session.ItemType, ids)
	}
	pick := pickPairs
	if in.AllowRepeats {
		pick = func(items []pairingItem, count int, exclude map[pairKey]bool, opponents opponentsReader, rng *rand.Rand) ([][2]uint, error) {
			fresh, err := pickPairs(items, count, exclude, opponents, rng)
			if err != nil || len(fresh) > 0 {
				return fresh, err
			}
			return pickRepeats(items, count, exclude, opponents, rng)
		}
	}
	pairs, err := pick(items, count, exclude, opponents, s.rng())
	if err != nil {
		return nil, apperrors.NewInternalError("failed to find the next pair", err)
	}
	return pairs, nil
}

// pairs adds the cards of the items; a pair whose item just went away is left out.
func (s *DuelService) pairs(viewer *UserAccess, itemType string, ids [][2]uint, st *duelState, settings *data.DuelSettingsRecord, match *int) ([]DuelPair, error) {
	out := make([]DuelPair, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	all := make([]uint, 0, 2*len(ids))
	for _, p := range ids {
		all = append(all, p[0], p[1])
	}
	cards, err := s.repo.ItemCards(viewer.UserID, itemType, all, true)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	rel := settings.Reliability()
	side := func(id uint) DuelSide {
		r := st.ratings[id]
		return DuelSide{Card: cards[id], Duels: r.Duels, Reliable: rel.Reached(r.Duels, st.rating(id).Deviation)}
	}
	for _, p := range ids {
		if cards[p[0]].ID == 0 || cards[p[1]].ID == 0 {
			continue
		}
		out = append(out, DuelPair{Left: side(p[0]), Right: side(p[1]), Match: match})
	}
	return out, nil
}

// Answer records an answer.
func (s *DuelService) Answer(viewer *UserAccess, rawID string, in DuelAnswerInput) (*DuelAnswered, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	if in.ClientID == uuid.Nil {
		return nil, apperrors.NewValidationErrorWithField("client_id", "required")
	}
	if !data.ValidDuelResult(in.Result) {
		return nil, apperrors.NewValidationErrorWithField("result", "the result is left, right, tie, skip, hide_left or hide_right")
	}
	session, err := s.session(viewer, rawID)
	if err != nil {
		return nil, err
	}
	known := map[uint]bool{}
	for _, id := range session.Items() {
		known[id] = true
	}
	if in.LeftID == in.RightID || !known[in.LeftID] || !known[in.RightID] {
		return nil, apperrors.NewValidationErrorWithField("left_id", "these two items are not compared here")
	}
	live, err := s.repo.LiveItems(viewer.UserID, session.ItemType, []uint{in.LeftID, in.RightID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	if !live[in.LeftID] || !live[in.RightID] {
		return nil, apperrors.ErrDuelItemGone
	}
	var mutate data.SessionMutation
	if session.Mode == data.DuelModeBracket {
		if in.Result != data.DuelLeft && in.Result != data.DuelRight {
			return nil, apperrors.NewValidationErrorWithField("result", "a match has a winner: left or right")
		}
		mutate = func(session *data.DuelSession, match **int) error { return answerMatch(session, match, in) }
	}
	out, err := s.repo.Record(data.DuelAnswer{
		UserID: viewer.UserID, ItemType: session.ItemType, SessionUUID: session.UUID,
		ClientID: in.ClientID, LeftID: in.LeftID, RightID: in.RightID, Result: in.Result,
	}, mutate)
	if err != nil {
		var conflict *apperrors.ConflictError
		if errors.As(err, &conflict) {
			return nil, err
		}
		return nil, s.sessionError(err)
	}
	return answered(out), nil
}

// answerMatch gives the next match of a bracket to the winner of an answer.
func answerMatch(session *data.DuelSession, match **int, in DuelAnswerInput) error {
	m := bracketNext(session.Bracket)
	if m < 0 {
		return apperrors.ErrDuelMatchDecided
	}
	left, right := bracketSides(session.Bracket, m)
	if left != in.LeftID || right != in.RightID {
		return apperrors.ErrDuelMatchDecided
	}
	session.Bracket.Winners[m] = right
	if in.Result == data.DuelLeft {
		session.Bracket.Winners[m] = left
	}
	*match = &m
	finishBracket(session)
	return nil
}

// answered computes what an answer did from the ratings stored with it.
func answered(out *data.DuelOutcome) *DuelAnswered {
	d := out.Duel
	left := glicko.Rating{Value: d.LeftRating, Deviation: d.LeftDeviation}
	right := glicko.Rating{Value: d.RightRating, Deviation: d.RightDeviation}
	newLeft, newRight := left, right
	switch d.Result {
	case data.DuelLeft:
		newLeft, newRight = glicko.Update(left, right, glicko.Win)
	case data.DuelRight:
		newLeft, newRight = glicko.Update(left, right, glicko.Loss)
	case data.DuelTie:
		newLeft, newRight = glicko.Update(left, right, glicko.Draw)
	}
	return &DuelAnswered{
		DuelID:  d.ID,
		Left:    DuelRatingChange{ItemID: d.LeftID, Before: math.Round(left.Value), After: math.Round(newLeft.Value)},
		Right:   DuelRatingChange{ItemID: d.RightID, Before: math.Round(right.Value), After: math.Round(newRight.Value)},
		Session: DuelSessionView{DuelSession: out.Session},
	}
}

// Undo takes an answer of a session back: the given one, or the last (0).
func (s *DuelService) Undo(viewer *UserAccess, rawID string, duelID uint) (*DuelUndone, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	session, err := s.session(viewer, rawID)
	if err != nil {
		return nil, err
	}
	var mutate data.SessionMutation
	if session.Mode == data.DuelModeBracket {
		mutate = func(session *data.DuelSession, match **int) error {
			if *match != nil {
				bracketClear(session.Bracket, **match)
			}
			finishBracket(session)
			return nil
		}
	}
	out, err := s.repo.Undo(viewer.UserID, session.UUID, duelID, mutate)
	if errors.Is(err, data.ErrDuelNotLast) {
		return nil, apperrors.ErrDuelUndoOrder
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrDuelNothingToUndo
	}
	if err != nil {
		return nil, apperrors.NewInternalError("failed to undo the duel", err)
	}
	st, err := s.playable(viewer, session.ItemType, out.Session.Items())
	if err != nil {
		return nil, err
	}
	view, err := s.viewWith(viewer, &out.Session, st, settings)
	if err != nil {
		return nil, err
	}
	pairs, err := s.pairs(viewer, session.ItemType, [][2]uint{{out.Duel.LeftID, out.Duel.RightID}}, st, settings, out.Duel.MatchIndex)
	if err != nil {
		return nil, err
	}
	undone := &DuelUndone{Result: out.Duel.Result, Session: *view}
	if len(pairs) > 0 {
		undone.Pair = &pairs[0]
	}
	return undone, nil
}
