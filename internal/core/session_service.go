package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/lifecycle"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Session events published on the EventBus (docs/SESSIONS.md). They are broadcast for the
// server-side consumers (webhooks) and never reach the browsers (the SSE filter drops the
// "session:" family, it carries IP addresses).
const (
	// EventSessionCreated: a user signed in (one new session); data.new_device is true when
	// none of the user's stored sessions has the same device label.
	EventSessionCreated = "session:created"
	// EventSessionRevoked: sessions of one user were revoked (one event per user and action).
	EventSessionRevoked = "session:revoked"
)

// Revocation reasons (user_sessions.revoked_reason).
const (
	SessionRevokeLogout          = "logout"
	SessionRevokeByUser          = "revoked"
	SessionRevokeOthers          = "signed_out_others"
	SessionRevokeByAdmin         = "revoked_by_admin"
	SessionRevokePasswordChanged = "password_changed"
	SessionRevokePasswordReset   = "password_reset"
	SessionRevokeEveryone        = "sign_out_everyone"
)

// ErrSessionRevoked is returned for a token whose session is revoked or unknown.
var ErrSessionRevoked = errors.New("session revoked")

// Bounds of the stored client fields (user_sessions columns).
const (
	sessionMaxUserAgent = 512
	sessionMaxIP        = 64
	sessionMaxCountry   = 8
	// sessionAdminListMax caps the admin list of the sessions.
	sessionAdminListMax = 1000
	// sessionPruneAfter: a cached session unused for this long is dropped from memory.
	sessionPruneAfter = time.Hour
)

// SessionClient is the client of a request: what a session shows about its device.
type SessionClient struct {
	IP        string
	UserAgent string
	// Country is an ISO code from a trusted proxy header ("" = unknown)
	Country string
}

func (c SessionClient) normalized() SessionClient {
	return SessionClient{
		IP:        truncate(c.IP, sessionMaxIP),
		UserAgent: truncate(c.UserAgent, sessionMaxUserAgent),
		Country:   truncate(c.Country, sessionMaxCountry),
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// SessionConfig tunes the sessions (config auth.sessions).
type SessionConfig struct {
	// TouchInterval: a session's last activity is saved at most this often
	TouchInterval time.Duration
	// CacheTTL: a cached session state is read again from the database after this long (a
	// change made outside the API applies within it)
	CacheTTL time.Duration
	// Retention: revoked and expired sessions are kept this long, then deleted
	Retention time.Duration
	// CleanupInterval: period of the deletion of the stale sessions
	CleanupInterval time.Duration
	// FlushInterval: period of the batched saves of the last activities
	FlushInterval time.Duration
	// CountryHeader: request header holding the client's country, set by a trusted proxy
	// (e.g. CF-IPCountry); "" = none
	CountryHeader string
}

func (c SessionConfig) withDefaults() SessionConfig {
	if c.TouchInterval <= 0 {
		c.TouchInterval = 5 * time.Minute
	}
	if c.CacheTTL <= 0 {
		c.CacheTTL = time.Minute
	}
	if c.Retention < 0 {
		c.Retention = 0
	}
	if c.CleanupInterval <= 0 {
		c.CleanupInterval = time.Hour
	}
	if c.FlushInterval <= 0 {
		c.FlushInterval = 30 * time.Second
	}
	return c
}

// sessionRBAC is what the session administration needs from the RBAC (RBACService).
type sessionRBAC interface {
	CheckManageableUser(actor *UserAccess, target *data.User, allowSelf bool) error
	SuperuserRoleNames() []string
}

// sessionEntry is the cached state of a session. id 0 is a negative entry: no such session.
type sessionEntry struct {
	id        uint
	publicID  uuid.UUID
	userID    uint
	revoked   bool
	expiresAt time.Time
	// loadedAt: read from the database at; usedAt: last request
	loadedAt time.Time
	usedAt   time.Time
	// seenAt: last request (memory); savedAt: last activity saved or queued
	seenAt  time.Time
	savedAt time.Time
}

// sessionWatch is an open connection (SSE stream, WebSocket) of a session.
type sessionWatch struct {
	ch chan struct{}
}

// SessionView is a session as the API shows it.
type SessionView struct {
	ID       string `json:"id"`
	UserID   uint   `json:"user_id"`
	Username string `json:"username,omitempty"`
	// Current: the session of the request
	Current bool `json:"current"`
	SessionDevice
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	Country    string    `json:"country,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	// Legacy: signed in before the sessions were tracked (the device was first seen after
	// the update)
	Legacy bool `json:"legacy"`
}

// SessionService tracks the sessions (one per issued token): validation with an in-memory
// cache, throttled last activity, revocation (which also closes the session's live
// connections), listing and cleanup. See docs/SESSIONS.md.
type SessionService struct {
	repo    data.SessionRepository
	revoked data.RevokedTokenRepository
	users   data.UserRepository
	rbac    sessionRBAC
	events  *EventBus
	cfg     SessionConfig
	logger  *zap.Logger
	now     func() time.Time

	mu sync.Mutex
	// entries by key: "sid:<public id>" and, for the adopted legacy tokens, "tok:<hash>"
	// (both keys share the entry)
	entries  map[string]*sessionEntry
	pending  map[uint]data.SessionTouch
	watchers map[uuid.UUID]map[*sessionWatch]struct{}

	lifecycle *lifecycle.Manager
	startOnce sync.Once
	stopOnce  sync.Once
}

// NewSessionService creates the service. revoked (the revoked_tokens of the logouts made
// before the sessions) and rbac may be nil in tests.
func NewSessionService(repo data.SessionRepository, revoked data.RevokedTokenRepository, users data.UserRepository, rbac sessionRBAC, events *EventBus, cfg SessionConfig, logger *zap.Logger) *SessionService {
	return &SessionService{
		repo:      repo,
		revoked:   revoked,
		users:     users,
		rbac:      rbac,
		events:    events,
		cfg:       cfg.withDefaults(),
		logger:    logger.With(zap.String("component", "sessions")),
		now:       time.Now,
		entries:   make(map[string]*sessionEntry),
		pending:   make(map[uint]data.SessionTouch),
		watchers:  make(map[uuid.UUID]map[*sessionWatch]struct{}),
		lifecycle: lifecycle.NewManager(logger),
	}
}

// CountryHeader is the request header holding the client's country ("" = none).
func (s *SessionService) CountryHeader() string { return s.cfg.CountryHeader }

func sidKey(id uuid.UUID) string { return "sid:" + id.String() }
func tokKey(hash string) string  { return "tok:" + hash }

func entryFromRow(row *data.UserSession, now time.Time) *sessionEntry {
	return &sessionEntry{
		id:        row.ID,
		publicID:  row.PublicID,
		userID:    row.UserID,
		revoked:   row.RevokedAt != nil,
		expiresAt: row.ExpiresAt,
		loadedAt:  now,
		usedAt:    now,
		seenAt:    row.LastSeenAt,
		savedAt:   row.LastSeenAt,
	}
}

// --- creation and validation ---

// Create records a new session of a user (login) and returns its public ID, the token's sid.
func (s *SessionService) Create(ctx context.Context, user *data.User, issuedAt, expiresAt time.Time, client SessionClient) (uuid.UUID, error) {
	client = client.normalized()
	device := ParseUserAgent(client.UserAgent)
	newDevice := true
	if agents, err := s.repo.ListUserAgents(ctx, user.ID); err != nil {
		s.logger.Warn("Failed to read the user's devices", zap.Uint("user_id", user.ID), zap.Error(err))
		newDevice = false
	} else {
		for _, ua := range agents {
			if ParseUserAgent(ua).Label == device.Label {
				newDevice = false
				break
			}
		}
	}
	row := &data.UserSession{
		PublicID:   uuid.New(),
		UserID:     user.ID,
		CreatedAt:  issuedAt,
		LastSeenAt: issuedAt,
		ExpiresAt:  expiresAt,
		IPAddress:  client.IP,
		UserAgent:  client.UserAgent,
		Country:    client.Country,
	}
	if err := s.repo.Create(ctx, row); err != nil {
		return uuid.Nil, err
	}
	s.mu.Lock()
	s.entries[sidKey(row.PublicID)] = entryFromRow(row, s.now())
	s.mu.Unlock()

	if s.events != nil {
		s.events.Publish(SceneEvent{Type: EventSessionCreated, Data: map[string]any{
			"session_id":  row.PublicID.String(),
			"user_id":     user.ID,
			"username":    user.Username,
			"device":      device.Label,
			"browser":     device.Browser,
			"os":          device.OS,
			"device_type": device.Type,
			"ip":          client.IP,
			"country":     client.Country,
			"new_device":  newDevice,
			"created_at":  issuedAt.UTC(),
		}})
	}
	return row.PublicID, nil
}

// Authenticate checks the session of a decrypted, unexpired token and records the activity.
// A token without a session ID (issued before the sessions) is adopted: its session is
// created from the token hash on its first request. payload.SessionID is set to the session.
// Cheap on the hot path: the state is cached, the activity is saved in batches.
func (s *SessionService) Authenticate(ctx context.Context, payload *UserPayload, tokenHash string, client SessionClient) error {
	client = client.normalized()
	var (
		e   *sessionEntry
		err error
	)
	if payload.SessionID != "" {
		pid, perr := uuid.Parse(payload.SessionID)
		if perr != nil {
			return ErrSessionRevoked
		}
		e, err = s.entryBySID(ctx, pid)
	} else {
		e, err = s.entryByToken(ctx, payload, tokenHash, client)
	}
	if err != nil {
		return err
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.id == 0 || e.revoked || e.userID != payload.UserID {
		return ErrSessionRevoked
	}
	e.usedAt = now
	if now.After(e.seenAt) {
		e.seenAt = now
	}
	if now.Sub(e.savedAt) >= s.cfg.TouchInterval {
		e.savedAt = now
		s.pending[e.id] = data.SessionTouch{ID: e.id, At: now, IP: client.IP, UserAgent: client.UserAgent}
	}
	payload.SessionID = e.publicID.String()
	return nil
}

// cached returns a fresh cached entry, and the stale one (to keep its memory state, or to
// serve when the database fails).
func (s *SessionService) cached(key string) (fresh, stale *sessionEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[key]
	if e == nil {
		return nil, nil
	}
	if s.now().Sub(e.loadedAt) < s.cfg.CacheTTL {
		return e, nil
	}
	return nil, e
}

// store caches a freshly loaded entry under its keys, keeping the activity known in memory.
func (s *SessionService) store(e *sessionEntry, keys ...string) *sessionEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		if old := s.entries[k]; old != nil && old.id == e.id {
			if old.seenAt.After(e.seenAt) {
				e.seenAt = old.seenAt
			}
			if old.savedAt.After(e.savedAt) {
				e.savedAt = old.savedAt
			}
			// a revocation applied in memory wins over a read that raced with it
			e.revoked = e.revoked || old.revoked
		}
	}
	for _, k := range keys {
		s.entries[k] = e
	}
	return e
}

func (s *SessionService) entryBySID(ctx context.Context, pid uuid.UUID) (*sessionEntry, error) {
	key := sidKey(pid)
	fresh, stale := s.cached(key)
	if fresh != nil {
		return fresh, nil
	}
	row, err := s.repo.GetByPublicID(ctx, pid)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.store(&sessionEntry{publicID: pid, loadedAt: s.now()}, key), nil
	}
	if err != nil {
		if stale != nil {
			s.logger.Warn("Session check failed, using the cached state", zap.Error(err))
			return stale, nil
		}
		return nil, fmt.Errorf("failed to check session: %w", err)
	}
	return s.store(entryFromRow(row, s.now()), key), nil
}

func (s *SessionService) entryByToken(ctx context.Context, payload *UserPayload, tokenHash string, client SessionClient) (*sessionEntry, error) {
	key := tokKey(tokenHash)
	fresh, stale := s.cached(key)
	if fresh != nil {
		return fresh, nil
	}
	now := s.now()
	// a legacy token logged out before the sessions existed
	if s.revoked != nil {
		isRevoked, err := s.revoked.IsRevoked(tokenHash)
		if err != nil {
			if stale != nil {
				return stale, nil
			}
			return nil, fmt.Errorf("failed to check token revocation: %w", err)
		}
		if isRevoked {
			return s.store(&sessionEntry{loadedAt: now}, key), nil
		}
	}
	row, err := s.repo.GetByTokenHash(ctx, tokenHash)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash := tokenHash
		row, err = s.repo.AdoptLegacy(ctx, &data.UserSession{
			PublicID:   uuid.New(),
			UserID:     payload.UserID,
			TokenHash:  &hash,
			Legacy:     true,
			CreatedAt:  time.Unix(payload.IssuedAt, 0),
			LastSeenAt: now,
			ExpiresAt:  time.Unix(payload.ExpiresAt, 0),
			IPAddress:  client.IP,
			UserAgent:  client.UserAgent,
			Country:    client.Country,
		})
		if err == nil {
			s.logger.Info("Adopted a session issued before session tracking",
				zap.Uint("user_id", payload.UserID), zap.String("session_id", row.PublicID.String()))
		}
	}
	if err != nil {
		if stale != nil {
			s.logger.Warn("Session check failed, using the cached state", zap.Error(err))
			return stale, nil
		}
		return nil, fmt.Errorf("failed to check session: %w", err)
	}
	return s.store(entryFromRow(row, now), key, sidKey(row.PublicID)), nil
}

// --- live connections ---

// Watch registers a live connection (SSE stream, WebSocket) of a session: the channel is
// closed when the session is revoked. release must be called when the connection ends.
func (s *SessionService) Watch(sessionID string) (<-chan struct{}, func()) {
	w := &sessionWatch{ch: make(chan struct{})}
	pid, err := uuid.Parse(sessionID)
	if err != nil {
		return w.ch, func() {}
	}
	s.mu.Lock()
	if e := s.entries[sidKey(pid)]; e != nil && e.revoked {
		s.mu.Unlock()
		close(w.ch)
		return w.ch, func() {}
	}
	set := s.watchers[pid]
	if set == nil {
		set = make(map[*sessionWatch]struct{})
		s.watchers[pid] = set
	}
	set[w] = struct{}{}
	s.mu.Unlock()
	return w.ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if set := s.watchers[pid]; set != nil {
			delete(set, w)
			if len(set) == 0 {
				delete(s.watchers, pid)
			}
		}
	}
}

// --- revocation ---

// revoke revokes the selected sessions, applies it to the cache and the live connections
// at once, and publishes one event per user. It returns the revoked sessions.
func (s *SessionService) revoke(ctx context.Context, sel data.SessionSelector, reason string, by uint) ([]data.RevokedSession, error) {
	var byPtr *uint
	if by != 0 {
		byPtr = &by
	}
	now := s.now()
	rows, err := s.repo.Revoke(ctx, sel, reason, byPtr, now)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to revoke sessions", err)
	}
	if len(rows) == 0 {
		return rows, nil
	}
	byUser := make(map[uint][]string)
	s.mu.Lock()
	for _, r := range rows {
		key := sidKey(r.PublicID)
		if e := s.entries[key]; e != nil {
			e.revoked = true
		} else {
			s.entries[key] = &sessionEntry{id: r.ID, publicID: r.PublicID, userID: r.UserID, revoked: true, loadedAt: now, usedAt: now}
		}
		delete(s.pending, r.ID)
		for w := range s.watchers[r.PublicID] {
			close(w.ch)
		}
		delete(s.watchers, r.PublicID)
		byUser[r.UserID] = append(byUser[r.UserID], r.PublicID.String())
	}
	s.mu.Unlock()

	s.logger.Info("Sessions revoked", zap.Int("count", len(rows)), zap.String("reason", reason), zap.Uint("by_user_id", by))
	if s.events != nil {
		userIDs := make([]uint, 0, len(byUser))
		for id := range byUser {
			userIDs = append(userIDs, id)
		}
		sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })
		for _, uid := range userIDs {
			s.events.Publish(SceneEvent{Type: EventSessionRevoked, Data: map[string]any{
				"user_id":     uid,
				"session_ids": byUser[uid],
				"count":       len(byUser[uid]),
				"reason":      reason,
				"by_user_id":  by,
			}})
		}
	}
	return rows, nil
}

// activeSession returns the stored session of a public ID (404 when unknown or not active).
func (s *SessionService) activeSession(ctx context.Context, sessionID string) (*data.UserSession, error) {
	pid, err := uuid.Parse(sessionID)
	if err != nil {
		return nil, apperrors.NewNotFoundError("session", sessionID)
	}
	row, err := s.repo.GetByPublicID(ctx, pid)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewNotFoundError("session", sessionID)
	}
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read session", err)
	}
	if row.RevokedAt != nil || !row.ExpiresAt.After(s.now()) {
		return nil, apperrors.NewNotFoundError("session", sessionID)
	}
	return row, nil
}

// sessionIDOf returns the row ID of a public session ID (0 when unknown).
func (s *SessionService) sessionIDOf(sessionID string) uint {
	pid, err := uuid.Parse(sessionID)
	if err != nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.entries[sidKey(pid)]; e != nil {
		return e.id
	}
	return 0
}

// exceptSession returns the row ID of a session to keep, read from the database when it is
// not cached (0 when there is none).
func (s *SessionService) exceptSession(ctx context.Context, sessionID string) uint {
	if sessionID == "" {
		return 0
	}
	if id := s.sessionIDOf(sessionID); id != 0 {
		return id
	}
	pid, err := uuid.Parse(sessionID)
	if err != nil {
		return 0
	}
	row, err := s.repo.GetByPublicID(ctx, pid)
	if err != nil {
		return 0
	}
	return row.ID
}

// RevokeSessionOf ends the session of a request (logout).
func (s *SessionService) RevokeSessionOf(ctx context.Context, payload *UserPayload) error {
	if payload == nil || payload.SessionID == "" {
		return nil
	}
	id := s.exceptSession(ctx, payload.SessionID)
	if id == 0 {
		return nil
	}
	_, err := s.revoke(ctx, data.SessionSelector{IDs: []uint{id}, UserID: payload.UserID}, SessionRevokeLogout, payload.UserID)
	return err
}

// RevokeOwn revokes one session of a user (404 when it is not theirs).
func (s *SessionService) RevokeOwn(ctx context.Context, userID uint, sessionID string) error {
	row, err := s.activeSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if row.UserID != userID {
		return apperrors.NewNotFoundError("session", sessionID)
	}
	_, err = s.revoke(ctx, data.SessionSelector{IDs: []uint{row.ID}}, SessionRevokeByUser, userID)
	return err
}

// RevokeUserSessions revokes every session of a user except keepSessionID ("" = all of
// them). Used by the password changes and resets.
func (s *SessionService) RevokeUserSessions(ctx context.Context, userID uint, keepSessionID, reason string, by uint) (int, error) {
	rows, err := s.revoke(ctx, data.SessionSelector{UserID: userID, ExceptID: s.exceptSession(ctx, keepSessionID)}, reason, by)
	return len(rows), err
}

// AdminRevoke revokes a session of any user (sessions:revoke_all). A non-superuser actor
// cannot revoke the sessions of a superuser account.
func (s *SessionService) AdminRevoke(ctx context.Context, actor *UserAccess, sessionID string) error {
	if actor == nil {
		return errNoActor()
	}
	row, err := s.activeSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if err := s.checkTarget(actor, row.UserID); err != nil {
		return err
	}
	_, err = s.revoke(ctx, data.SessionSelector{IDs: []uint{row.ID}}, SessionRevokeByAdmin, actor.UserID)
	return err
}

// AdminRevokeUser revokes every session of a user (sessions:revoke_all), except the actor's
// own current session when the user is the actor.
func (s *SessionService) AdminRevokeUser(ctx context.Context, actor *UserAccess, userID uint, actorSessionID string) (int, error) {
	if actor == nil {
		return 0, errNoActor()
	}
	if err := s.checkTarget(actor, userID); err != nil {
		return 0, err
	}
	keep := ""
	if userID == actor.UserID {
		keep = actorSessionID
	}
	return s.RevokeUserSessions(ctx, userID, keep, SessionRevokeByAdmin, actor.UserID)
}

// RevokeEveryone signs every user out (sessions:revoke_everyone) except the actor's current
// session. A non-superuser actor keeps the superuser accounts signed in.
func (s *SessionService) RevokeEveryone(ctx context.Context, actor *UserAccess, actorSessionID string) (int, error) {
	if actor == nil {
		return 0, errNoActor()
	}
	sel := data.SessionSelector{All: true, ExceptID: s.exceptSession(ctx, actorSessionID)}
	if !actor.Superuser && s.rbac != nil {
		sel.ExceptRoles = s.rbac.SuperuserRoleNames()
	}
	rows, err := s.revoke(ctx, sel, SessionRevokeEveryone, actor.UserID)
	return len(rows), err
}

// checkTarget applies the delegation rules to the owner of sessions (docs/RBAC.md).
func (s *SessionService) checkTarget(actor *UserAccess, userID uint) error {
	if s.users == nil {
		return nil
	}
	target, err := s.users.GetByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("user", userID)
		}
		return apperrors.NewInternalError("failed to read user", err)
	}
	if s.rbac == nil {
		return nil
	}
	return s.rbac.CheckManageableUser(actor, target, true)
}

// --- listing ---

// ListOwn lists the active sessions of a user; currentSessionID is marked as the current one.
func (s *SessionService) ListOwn(ctx context.Context, userID uint, currentSessionID string) ([]SessionView, error) {
	rows, _, err := s.repo.ListActive(ctx, data.SessionListFilter{UserID: userID, Now: s.now()})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list sessions", err)
	}
	return s.views(rows, currentSessionID, false), nil
}

// ListAll lists the active sessions of every user, or of one (userID), for the
// administrators, with the total count. limit is capped to sessionAdminListMax.
func (s *SessionService) ListAll(ctx context.Context, userID uint, limit int, currentSessionID string) ([]SessionView, int64, error) {
	if limit <= 0 || limit > sessionAdminListMax {
		limit = sessionAdminListMax
	}
	rows, total, err := s.repo.ListActive(ctx, data.SessionListFilter{UserID: userID, Limit: limit, Now: s.now()})
	if err != nil {
		return nil, 0, apperrors.NewInternalError("failed to list sessions", err)
	}
	return s.views(rows, currentSessionID, true), total, nil
}

func (s *SessionService) views(rows []data.UserSessionWithUser, currentSessionID string, withUser bool) []SessionView {
	out := make([]SessionView, 0, len(rows))
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range rows {
		v := SessionView{
			ID:            r.PublicID.String(),
			UserID:        r.UserID,
			Current:       currentSessionID != "" && r.PublicID.String() == currentSessionID,
			SessionDevice: ParseUserAgent(r.UserAgent),
			UserAgent:     r.UserAgent,
			IP:            r.IPAddress,
			Country:       r.Country,
			CreatedAt:     r.CreatedAt,
			LastSeenAt:    r.LastSeenAt,
			ExpiresAt:     r.ExpiresAt,
			Legacy:        r.Legacy,
		}
		if withUser {
			v.Username = r.Username
		}
		// the activity not saved yet (throttled) is known in memory
		if e := s.entries[sidKey(r.PublicID)]; e != nil && e.seenAt.After(v.LastSeenAt) {
			v.LastSeenAt = e.seenAt
		}
		out = append(out, v)
	}
	return out
}

// --- background: activity saves and cleanup ---

// Flush saves the queued last activities (one statement).
func (s *SessionService) Flush(ctx context.Context) {
	s.mu.Lock()
	if len(s.pending) == 0 {
		s.mu.Unlock()
		return
	}
	batch := make([]data.SessionTouch, 0, len(s.pending))
	for _, t := range s.pending {
		batch = append(batch, t)
	}
	s.pending = make(map[uint]data.SessionTouch)
	s.mu.Unlock()
	sort.Slice(batch, func(i, j int) bool { return batch[i].ID < batch[j].ID })
	if err := s.repo.Touch(ctx, batch); err != nil {
		s.logger.Warn("Failed to save session activity", zap.Int("sessions", len(batch)), zap.Error(err))
	}
}

// prune drops the cached sessions unused for sessionPruneAfter (they are read again when
// they come back).
func (s *SessionService) prune() {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.entries {
		if now.Sub(e.usedAt) > sessionPruneAfter && now.Sub(e.loadedAt) > sessionPruneAfter {
			delete(s.entries, k)
		}
	}
}

// Cleanup deletes the sessions expired or revoked longer than the retention ago, and the
// expired revoked_tokens.
func (s *SessionService) Cleanup(ctx context.Context) {
	cutoff := s.now().Add(-s.cfg.Retention)
	if n, err := s.repo.DeleteStale(ctx, cutoff); err != nil {
		s.logger.Warn("Failed to delete stale sessions", zap.Error(err))
	} else if n > 0 {
		s.logger.Info("Deleted stale sessions", zap.Int64("count", n), zap.Duration("retention", s.cfg.Retention))
	}
	if s.revoked != nil {
		if err := s.revoked.CleanupExpired(); err != nil {
			s.logger.Warn("Failed to delete expired revoked tokens", zap.Error(err))
		}
	}
}

// Start runs the activity saves and the cleanup until Stop.
func (s *SessionService) Start() {
	s.startOnce.Do(func() {
		s.lifecycle.Go("sessions-flush", func(done <-chan struct{}) {
			ticker := time.NewTicker(s.cfg.FlushInterval)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					s.Flush(ctx)
					cancel()
					s.prune()
				}
			}
		})
		s.lifecycle.Go("sessions-cleanup", func(done <-chan struct{}) {
			ticker := time.NewTicker(s.cfg.CleanupInterval)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
					s.Cleanup(ctx)
					cancel()
				}
			}
		})
	})
}

// Stop ends the loops and saves the queued activities.
func (s *SessionService) Stop() {
	s.stopOnce.Do(func() {
		if err := s.lifecycle.Shutdown(5 * time.Second); err != nil {
			s.logger.Warn("Session loops did not stop in time", zap.Error(err))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s.Flush(ctx)
	})
}
