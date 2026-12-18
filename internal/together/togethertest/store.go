// Package togethertest provides in-memory fakes of the Goon2gether repositories for the
// tests of the hub and of the handlers.
package togethertest

import (
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/data"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Store is an in-memory data.LobbyRepository.
type Store struct {
	mu      sync.Mutex
	nextID  uint
	lobbies map[uint]*data.Lobby
	members map[uint]map[uint]*data.LobbyMember
	items   map[uint]*data.LobbyQueueItem
	history []data.LobbyHistoryEntry
	// Users maps user IDs to usernames (member queries); Scenes gives titles and durations.
	Users  map[uint]string
	Scenes map[uint]data.Scene
	// DeleteIdleCalls records the DeleteIdle cutoffs.
	DeleteIdleCalls []time.Time
}

// NewStore creates an empty store.
func NewStore() *Store {
	return &Store{
		lobbies: make(map[uint]*data.Lobby),
		members: make(map[uint]map[uint]*data.LobbyMember),
		items:   make(map[uint]*data.LobbyQueueItem),
		Users:   make(map[uint]string),
		Scenes:  make(map[uint]data.Scene),
	}
}

func (s *Store) id() uint {
	s.nextID++
	return s.nextID
}

// Lobby gives a copy of a stored lobby (nil if none).
func (s *Store) Lobby(id uint) *data.Lobby {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.lobbies[id]; ok {
		c := *l
		return &c
	}
	return nil
}

func (s *Store) Create(lobby *data.Lobby, host *data.LobbyMember, items []data.LobbyQueueItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lobbies {
		if l.InviteCode == lobby.InviteCode {
			return data.ErrInviteCodeTaken
		}
	}
	lobby.ID = s.id()
	if lobby.UUID == uuid.Nil {
		lobby.UUID = uuid.New()
	}
	lobby.CreatedAt = time.Now()
	c := *lobby
	s.lobbies[lobby.ID] = &c
	s.members[lobby.ID] = make(map[uint]*data.LobbyMember)
	if host != nil {
		host.LobbyID = lobby.ID
		m := *host
		s.members[lobby.ID][host.UserID] = &m
	}
	for i := range items {
		items[i].LobbyID = lobby.ID
		items[i].ID = s.id()
		it := items[i]
		s.items[it.ID] = &it
	}
	return nil
}

func (s *Store) GetByUUID(id uuid.UUID) (*data.Lobby, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lobbies {
		if l.UUID == id {
			c := *l
			return &c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (s *Store) GetByInviteCode(code string) (*data.Lobby, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lobbies {
		if l.InviteCode == code {
			c := *l
			return &c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (s *Store) List(userID uint, all bool) ([]data.LobbyListEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []data.LobbyListEntry
	for _, l := range s.lobbies {
		m := s.members[l.ID][userID]
		isMember := m != nil && m.BannedAt == nil
		if !all && l.Visibility != data.LobbyVisibilityPublic && !isMember {
			continue
		}
		e := data.LobbyListEntry{Lobby: *l, IsMember: isMember}
		if m != nil {
			e.MemberBannedAt = m.BannedAt
			e.MemberAnonymous = m.Anonymous
		}
		if l.HostUserID != nil {
			e.HostUsername = s.Users[*l.HostUserID]
		}
		for _, it := range s.items {
			if it.LobbyID == l.ID && it.Status == data.QueueItemQueued {
				e.QueueLength++
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastActiveAt.After(out[j].LastActiveAt) })
	return out, nil
}

func (s *Store) CountHostedBy(userID uint) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, l := range s.lobbies {
		if l.HostUserID != nil && *l.HostUserID == userID {
			n++
		}
	}
	return n, nil
}

func (s *Store) CountPublic() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, l := range s.lobbies {
		if l.Visibility == data.LobbyVisibilityPublic {
			n++
		}
	}
	return n, nil
}

func (s *Store) update(id uint, fn func(l *data.Lobby)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.lobbies[id]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	fn(l)
	return nil
}

func (s *Store) UpdateSettings(lobby *data.Lobby) error {
	return s.update(lobby.ID, func(l *data.Lobby) {
		l.Name, l.Visibility = lobby.Name, lobby.Visibility
		l.ControlOpen, l.QueueOpen, l.WaitForAll, l.MaxMembers = lobby.ControlOpen, lobby.QueueOpen, lobby.WaitForAll, lobby.MaxMembers
		l.AutoNext = lobby.AutoNext
	})
}

func (s *Store) SetHost(lobbyID uint, userID *uint) error {
	return s.update(lobbyID, func(l *data.Lobby) { l.HostUserID = userID })
}

func (s *Store) SetInviteCode(lobbyID uint, code string) error {
	return s.update(lobbyID, func(l *data.Lobby) { l.InviteCode = code })
}

func (s *Store) SavePlayback(lobbyID uint, p data.LobbyPlayback) error {
	return s.update(lobbyID, func(l *data.Lobby) {
		l.CurrentItemID, l.PositionS, l.PlaybackRate = p.ItemID, p.PositionS, p.Rate
		l.PlayStartedAt, l.PlayCompleted = p.PlayStartedAt, p.PlayCompleted
	})
}

func (s *Store) Touch(lobbyIDs []uint, at time.Time) error {
	for _, id := range lobbyIDs {
		_ = s.update(id, func(l *data.Lobby) { l.LastActiveAt = at })
	}
	return nil
}

func (s *Store) Delete(lobbyID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.lobbies, lobbyID)
	delete(s.members, lobbyID)
	for id, it := range s.items {
		if it.LobbyID == lobbyID {
			delete(s.items, id)
		}
	}
	kept := s.history[:0]
	for _, h := range s.history {
		if h.LobbyID != lobbyID {
			kept = append(kept, h)
		}
	}
	s.history = kept
	return nil
}

func (s *Store) DeleteIdle(before time.Time, keep []uint) (int64, error) {
	s.mu.Lock()
	s.DeleteIdleCalls = append(s.DeleteIdleCalls, before)
	kept := make(map[uint]bool, len(keep))
	for _, id := range keep {
		kept[id] = true
	}
	var del []uint
	for id, l := range s.lobbies {
		if !kept[id] && l.LastActiveAt.Before(before) {
			del = append(del, id)
		}
	}
	s.mu.Unlock()
	for _, id := range del {
		_ = s.Delete(id)
	}
	return int64(len(del)), nil
}

func (s *Store) ListMembers(lobbyID uint) ([]data.LobbyMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []data.LobbyMember
	for _, m := range s.members[lobbyID] {
		c := *m
		c.Username = s.Users[m.UserID]
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, nil
}

func (s *Store) GetMember(lobbyID, userID uint) (*data.LobbyMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.members[lobbyID][userID]; ok {
		c := *m
		c.Username = s.Users[userID]
		return &c, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (s *Store) AddMember(member *data.LobbyMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[member.LobbyID] == nil {
		s.members[member.LobbyID] = make(map[uint]*data.LobbyMember)
	}
	if _, ok := s.members[member.LobbyID][member.UserID]; !ok {
		c := *member
		s.members[member.LobbyID][member.UserID] = &c
	}
	return nil
}

func (s *Store) AddAnonymousMember(member *data.LobbyMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.lobbies[member.LobbyID]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	l.AnonSeq++
	n := l.AnonSeq
	member.Anonymous, member.AnonNumber = true, &n
	if s.members[member.LobbyID] == nil {
		s.members[member.LobbyID] = make(map[uint]*data.LobbyMember)
	}
	c := *member
	s.members[member.LobbyID][member.UserID] = &c
	return nil
}

func (s *Store) SetMemberControl(lobbyID, userID uint, canControl bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.members[lobbyID][userID]; ok {
		m.CanControl = canControl
	}
	return nil
}

func (s *Store) BanMember(lobbyID, userID uint, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[lobbyID] == nil {
		s.members[lobbyID] = make(map[uint]*data.LobbyMember)
	}
	m, ok := s.members[lobbyID][userID]
	if !ok {
		m = &data.LobbyMember{LobbyID: lobbyID, UserID: userID, JoinedAt: at}
		s.members[lobbyID][userID] = m
	}
	m.BannedAt, m.CanControl = &at, false
	return nil
}

func (s *Store) RemoveMember(lobbyID, userID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.members[lobbyID], userID)
	return nil
}

func (s *Store) ListQueue(lobbyID uint) ([]data.LobbyQueueItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []data.LobbyQueueItem
	for _, it := range s.items {
		if it.LobbyID != lobbyID {
			continue
		}
		c := *it
		c.SceneTitle = s.Scenes[it.SceneID].Title
		c.SceneDuration = s.Scenes[it.SceneID].Duration
		if it.AddedBy != nil {
			c.AddedByName = s.Users[*it.AddedBy]
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == data.QueueItemQueued
		}
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// Queue gives the stored queued item IDs in order (assertions).
func (s *Store) Queue(lobbyID uint) []uint {
	items, _ := s.ListQueue(lobbyID)
	var out []uint
	for _, it := range items {
		if it.Status == data.QueueItemQueued {
			out = append(out, it.ID)
		}
	}
	return out
}

func (s *Store) AddQueueItems(items []data.LobbyQueueItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range items {
		items[i].ID = s.id()
		it := items[i]
		s.items[it.ID] = &it
	}
	return nil
}

func (s *Store) DeleteQueueItem(lobbyID, itemID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.items[itemID]; ok && it.LobbyID == lobbyID {
		delete(s.items, itemID)
		for _, l := range s.lobbies {
			if l.CurrentItemID != nil && *l.CurrentItemID == itemID {
				l.CurrentItemID = nil
			}
		}
	}
	return nil
}

func (s *Store) SetQueueOrder(lobbyID uint, itemIDs []uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, id := range itemIDs {
		if it, ok := s.items[id]; ok && it.LobbyID == lobbyID {
			it.Status, it.Position = data.QueueItemQueued, i
		}
	}
	return nil
}

func (s *Store) ListHistory(lobbyID uint, limit int) ([]data.LobbyHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []data.LobbyHistoryEntry
	for i := len(s.history) - 1; i >= 0; i-- {
		h := s.history[i]
		if h.LobbyID != lobbyID {
			continue
		}
		if limit > 0 && len(out) >= limit {
			break
		}
		scene, ok := s.Scenes[h.SceneID]
		h.SceneTitle, h.SceneDuration = scene.Title, scene.Duration
		h.SceneAvailable = ok && scene.TrashedAt == nil
		if h.AddedBy != nil {
			h.AddedByName = s.Users[*h.AddedBy]
		}
		out = append(out, h)
	}
	return out, nil
}

func (s *Store) AddHistory(entry *data.LobbyHistoryEntry, keep int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.ID = s.id()
	s.history = append(s.history, *entry)
	if keep <= 0 {
		return nil
	}
	n := 0
	kept := make([]data.LobbyHistoryEntry, 0, len(s.history))
	for i := len(s.history) - 1; i >= 0; i-- {
		h := s.history[i]
		if h.LobbyID == entry.LobbyID {
			if n >= keep {
				continue
			}
			n++
		}
		kept = append(kept, h)
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	s.history = kept
	return nil
}

// History gives the stored history entries of a lobby, oldest first (assertions).
func (s *Store) History(lobbyID uint) []data.LobbyHistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []data.LobbyHistoryEntry
	for _, h := range s.history {
		if h.LobbyID == lobbyID {
			out = append(out, h)
		}
	}
	return out
}

// Scenes is an in-memory scene lookup.
type Scenes map[uint]data.Scene

func (m Scenes) GetByIDs(ids []uint) ([]data.Scene, error) {
	out := make([]data.Scene, 0, len(ids))
	for _, id := range ids {
		if s, ok := m[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// Emotes is an in-memory data.EmoteRepository.
type Emotes struct {
	mu     sync.Mutex
	nextID uint
	rows   map[uint]data.Emote
}

func NewEmotes() *Emotes { return &Emotes{rows: make(map[uint]data.Emote)} }

func (e *Emotes) List() ([]data.Emote, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]data.Emote, 0, len(e.rows))
	for _, r := range e.rows {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (e *Emotes) GetByID(id uint) (*data.Emote, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r, ok := e.rows[id]; ok {
		return &r, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (e *Emotes) Count() (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return int64(len(e.rows)), nil
}

func (e *Emotes) taken(name string, except uint) bool {
	for id, r := range e.rows {
		if id != except && strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func (e *Emotes) Create(emote *data.Emote) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.taken(emote.Name, 0) {
		return data.ErrEmoteNameTaken
	}
	e.nextID++
	emote.ID = e.nextID
	e.rows[emote.ID] = *emote
	return nil
}

func (e *Emotes) Rename(id uint, name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.rows[id]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	if e.taken(name, id) {
		return data.ErrEmoteNameTaken
	}
	r.Name = name
	e.rows[id] = r
	return nil
}

func (e *Emotes) Delete(id uint) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.rows[id]; !ok {
		return gorm.ErrRecordNotFound
	}
	delete(e.rows, id)
	return nil
}

var (
	_ data.LobbyRepository = (*Store)(nil)
	_ data.EmoteRepository = (*Emotes)(nil)
)

// Roulette is an in-memory data.RouletteRepository: canned tastes and candidates. Candidates
// and RandomCandidates give their lists without the excluded scenes, filtered on the tags and
// durations (the rating and watch filters are left to the repository integration test), and
// record the queries.
type Roulette struct {
	mu       sync.Mutex
	Profiles map[uint]data.TasteProfile
	Live     int
	Pool     []data.RouletteCandidate
	Random   []data.RouletteCandidate
	Tags     map[uint]string
	Queries  []data.RouletteQuery
	// Err makes every call fail
	Err error
	// Gate, when set before a spin, holds TasteProfiles until it is closed (a slow database)
	Gate chan struct{}
}

// NewRoulette creates an empty fake.
func NewRoulette() *Roulette {
	return &Roulette{Profiles: map[uint]data.TasteProfile{}, Tags: map[uint]string{}, Live: 1000}
}

func (r *Roulette) TasteProfiles(userIDs []uint, _ data.TasteLimits) ([]data.TasteProfile, int, error) {
	if r.Gate != nil {
		<-r.Gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, 0, r.Err
	}
	out := make([]data.TasteProfile, 0, len(userIDs))
	for _, id := range userIDs {
		p := r.Profiles[id]
		p.UserID = id
		out = append(out, p)
	}
	return out, r.Live, nil
}

func hasAny(ids []uint, want []uint) (all, anyOf bool) {
	set := make(map[uint]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	all = true
	for _, w := range want {
		if set[w] {
			anyOf = true
		} else {
			all = false
		}
	}
	return all, anyOf
}

func (r *Roulette) filter(list []data.RouletteCandidate, q data.RouletteQuery, n int) []data.RouletteCandidate {
	excluded := make(map[uint]bool, len(q.Exclude))
	for _, id := range q.Exclude {
		excluded[id] = true
	}
	var out []data.RouletteCandidate
	for _, c := range list {
		if excluded[c.SceneID] || (n > 0 && len(out) >= n) {
			continue
		}
		f := q.Filters
		if f.MinDuration > 0 && c.Duration < f.MinDuration || f.MaxDuration > 0 && c.Duration > f.MaxDuration {
			continue
		}
		if all, _ := hasAny(c.TagIDs, f.IncludeTags); !all {
			continue
		}
		if _, anyOf := hasAny(c.TagIDs, f.ExcludeTags); anyOf {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (r *Roulette) Candidates(q data.RouletteQuery) ([]data.RouletteCandidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	r.Queries = append(r.Queries, q)
	return r.filter(r.Pool, q, q.Limit), nil
}

func (r *Roulette) RandomCandidates(q data.RouletteQuery, n int, _ []float64) ([]data.RouletteCandidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return r.filter(r.Random, q, n), nil
}

func (r *Roulette) TagRefs(ids []uint) ([]data.TagRef, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []data.TagRef{}
	for _, id := range ids {
		if name, ok := r.Tags[id]; ok {
			out = append(out, data.TagRef{ID: id, Name: name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// LastQuery gives the last candidate query (zero value when none).
func (r *Roulette) LastQuery() data.RouletteQuery {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.Queries) == 0 {
		return data.RouletteQuery{}
	}
	return r.Queries[len(r.Queries)-1]
}

var _ data.RouletteRepository = (*Roulette)(nil)
