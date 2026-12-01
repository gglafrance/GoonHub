package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"goonhub/internal/data"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/o1egl/paseto"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// loginAttempt tracks failed login attempts for a username
type loginAttempt struct {
	count    int
	lockedAt time.Time
}

// AccountLockout manages per-user failed login tracking
type AccountLockout struct {
	mu        sync.RWMutex
	attempts  map[string]*loginAttempt
	threshold int
	duration  time.Duration
}

// NewAccountLockout creates a new account lockout tracker
func NewAccountLockout(threshold int, duration time.Duration) *AccountLockout {
	return &AccountLockout{
		attempts:  make(map[string]*loginAttempt),
		threshold: threshold,
		duration:  duration,
	}
}

// IsLocked checks if the username is currently locked out
func (l *AccountLockout) IsLocked(username string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()

	attempt, exists := l.attempts[username]
	if !exists {
		return false
	}

	if attempt.count < l.threshold {
		return false
	}

	// Check if lockout has expired
	if time.Since(attempt.lockedAt) > l.duration {
		return false
	}

	return true
}

// RecordFailure records a failed login attempt, returns true if account becomes locked
func (l *AccountLockout) RecordFailure(username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, exists := l.attempts[username]
	if !exists {
		attempt = &loginAttempt{}
		l.attempts[username] = attempt
	}

	// If lockout expired, reset the counter
	if attempt.count >= l.threshold && time.Since(attempt.lockedAt) > l.duration {
		attempt.count = 0
	}

	attempt.count++

	if attempt.count >= l.threshold {
		attempt.lockedAt = time.Now()
		return true
	}

	return false
}

// RecordSuccess clears failed attempts on successful login
func (l *AccountLockout) RecordSuccess(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, username)
}

// Cleanup removes expired lockout entries
func (l *AccountLockout) Cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	for username, attempt := range l.attempts {
		// Remove entries that have expired their lockout and have been idle
		if attempt.count >= l.threshold && now.Sub(attempt.lockedAt) > l.duration*2 {
			delete(l.attempts, username)
		} else if attempt.count < l.threshold && now.Sub(attempt.lockedAt) > l.duration {
			// Remove entries with few attempts that are old
			delete(l.attempts, username)
		}
	}
}

// GetRemainingLockoutTime returns how long until the lockout expires
func (l *AccountLockout) GetRemainingLockoutTime(username string) time.Duration {
	l.mu.RLock()
	defer l.mu.RUnlock()

	attempt, exists := l.attempts[username]
	if !exists || attempt.count < l.threshold {
		return 0
	}

	remaining := l.duration - time.Since(attempt.lockedAt)
	if remaining < 0 {
		return 0
	}
	return remaining
}

type AuthService struct {
	repo        data.UserRepository
	revokedRepo data.RevokedTokenRepository
	pasetoKey   []byte
	tokenTTL    time.Duration
	logger      *zap.Logger
	v2          *paseto.V2
	lockout     *AccountLockout
	// sessions tracks one session per token (docs/SESSIONS.md); nil = tokens only (tests)
	sessions *SessionService
}

type UserPayload struct {
	UserID    uint   `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	// SessionID is the public ID of the token's session (user_sessions.public_id). Empty in
	// the tokens issued before the sessions; Authenticate fills it once the token is adopted.
	SessionID string `json:"sid,omitempty"`
}

// ErrPasetoKeyTooShort is returned when the PASETO secret is less than 32 bytes
var ErrPasetoKeyTooShort = fmt.Errorf("PASETO secret must be at least 32 bytes (or 64 hex characters)")

func NewAuthService(repo data.UserRepository, revokedRepo data.RevokedTokenRepository, pasetoSecret string, tokenTTL time.Duration, lockoutThreshold int, lockoutDuration time.Duration, logger *zap.Logger) (*AuthService, error) {
	// PASETO v2 requires exactly 32 bytes for the symmetric key.
	// The secret may be:
	// - A 64-character hex string (32 bytes hex-encoded) - decode it
	// - A 32-byte raw string - use directly
	// SECURITY: Reject secrets shorter than 32 bytes to prevent weak key usage
	var key []byte
	if len(pasetoSecret) == 64 {
		// Assume hex-encoded, try to decode
		decoded, err := hex.DecodeString(pasetoSecret)
		if err == nil && len(decoded) == 32 {
			key = decoded
		} else {
			// Not valid hex, use first 32 bytes
			key = []byte(pasetoSecret)[:32]
		}
	} else if len(pasetoSecret) >= 32 {
		// Use first 32 bytes
		key = []byte(pasetoSecret)[:32]
	} else {
		// SECURITY: Reject short secrets - padding with zeros is cryptographically weak
		return nil, ErrPasetoKeyTooShort
	}

	return &AuthService{
		repo:        repo,
		revokedRepo: revokedRepo,
		pasetoKey:   key,
		tokenTTL:    tokenTTL,
		logger:      logger,
		v2:          paseto.NewV2(),
		lockout:     NewAccountLockout(lockoutThreshold, lockoutDuration),
	}, nil
}

// ErrInvalidCredentials is returned for all authentication failures to prevent user enumeration
var ErrInvalidCredentials = fmt.Errorf("invalid credentials")

// SetSessions turns the session tracking on: each login creates a session, each request
// checks it (docs/SESSIONS.md).
func (s *AuthService) SetSessions(sessions *SessionService) {
	s.sessions = sessions
}

// Sessions returns the session service (nil when the sessions are not tracked).
func (s *AuthService) Sessions() *SessionService {
	return s.sessions
}

// Client describes the client of a request for its session: IP, user agent, and the country
// from the trusted proxy header when one is configured.
func (s *AuthService) Client(ip string, header http.Header) SessionClient {
	client := SessionClient{IP: ip, UserAgent: header.Get("User-Agent")}
	if s.sessions != nil {
		if name := s.sessions.CountryHeader(); name != "" {
			client.Country = strings.ToUpper(strings.TrimSpace(header.Get(name)))
		}
	}
	return client
}

func (s *AuthService) Login(username, password string) (string, *data.User, error) {
	return s.LoginFrom(username, password, SessionClient{})
}

// LoginFrom checks the credentials and issues a token; with the session tracking on, the
// token's session is created for the client.
func (s *AuthService) LoginFrom(username, password string, client SessionClient) (string, *data.User, error) {
	// Check if account is locked out
	// SECURITY: Return generic error to prevent timing attacks and lockout enumeration
	if s.lockout.IsLocked(username) {
		remaining := s.lockout.GetRemainingLockoutTime(username)
		s.logger.Warn("Login attempt on locked account",
			zap.String("username", username),
			zap.Duration("remaining_lockout", remaining),
		)
		return "", nil, ErrInvalidCredentials
	}

	user, err := s.repo.GetByUsername(username)
	if err != nil {
		// Use constant-time-ish behavior: still record failure and log generically
		s.lockout.RecordFailure(username)
		s.logger.Debug("Login failed", zap.String("username", username))
		return "", nil, ErrInvalidCredentials
	}

	if err := s.checkPassword(user.Password, password); err != nil {
		locked := s.lockout.RecordFailure(username)
		if locked {
			s.logger.Warn("Account locked due to failed attempts", zap.String("username", username))
		} else {
			s.logger.Debug("Login failed", zap.String("username", username))
		}
		return "", nil, ErrInvalidCredentials
	}

	// Clear failed attempts on successful login
	s.lockout.RecordSuccess(username)

	token, err := s.generateToken(user, client)
	if err != nil {
		s.logger.Error("Failed to generate token", zap.Error(err))
		return "", nil, fmt.Errorf("failed to generate token")
	}

	if err := s.repo.UpdateLastLogin(user.ID); err != nil {
		s.logger.Warn("Failed to update last login time", zap.Uint("user_id", user.ID), zap.Error(err))
	}

	s.logger.Info("User logged in", zap.String("username", username), zap.Uint("user_id", user.ID))
	return token, user, nil
}

// StartSession issues a session token for a user who just proved who they are another way
// than a password login (an account created through an invite, docs/INVITES.md) and records
// the login time.
// The session is tracked like a login's (docs/SESSIONS.md).
func (s *AuthService) StartSession(user *data.User, client SessionClient) (string, error) {
	token, err := s.generateToken(user, client)
	if err != nil {
		s.logger.Error("Failed to generate token", zap.Error(err))
		return "", fmt.Errorf("failed to generate token")
	}
	if err := s.repo.UpdateLastLogin(user.ID); err != nil {
		s.logger.Warn("Failed to update last login time", zap.Uint("user_id", user.ID), zap.Error(err))
	}
	return token, nil
}

// StartLockoutCleanup starts a background goroutine to clean up old lockout entries
func (s *AuthService) StartLockoutCleanup(interval time.Duration, done <-chan struct{}) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.lockout.Cleanup()
			case <-done:
				return
			}
		}
	}()
}

// ValidateToken decrypts the token and checks its expiry before looking it up in the revoked
// tokens: a garbled, forged or expired token is refused without a database query. The outcome
// is the same as checking the revocation first: only a token that decrypts can be revoked
// (RevokeToken), and a revocation is only kept until the token expires.
func (s *AuthService) ValidateToken(token string) (*UserPayload, error) {
	return s.ValidateRequest(context.Background(), token, SessionClient{})
}

// ValidateRequest validates the token of a request. With the session tracking on, the
// token's session must be active (a revoked session is refused), its activity is recorded
// for the client, and a token issued before the sessions is adopted (docs/SESSIONS.md): the
// revocation check is then served from memory, not from the database.
func (s *AuthService) ValidateRequest(ctx context.Context, token string, client SessionClient) (*UserPayload, error) {
	var payload UserPayload

	err := s.v2.Decrypt(token, s.pasetoKey, &payload, nil)
	if err != nil {
		s.logger.Error("Invalid token", zap.Error(err))
		return nil, fmt.Errorf("invalid token")
	}

	now := time.Now()
	if now.Unix() > payload.ExpiresAt {
		s.logger.Warn("Token expired", zap.Int64("expired_at", payload.ExpiresAt), zap.Int64("current", now.Unix()))
		return nil, fmt.Errorf("token expired")
	}

	tokenHash := s.hashToken(token)
	if s.sessions != nil {
		if err := s.sessions.Authenticate(ctx, &payload, tokenHash, client); err != nil {
			if errors.Is(err, ErrSessionRevoked) {
				s.logger.Debug("Session is revoked", zap.Uint("user_id", payload.UserID), zap.String("session_id", payload.SessionID))
				return nil, fmt.Errorf("token is revoked")
			}
			s.logger.Error("Failed to check session", zap.Error(err))
			return nil, fmt.Errorf("failed to validate token")
		}
		return &payload, nil
	}
	isRevoked, err := s.revokedRepo.IsRevoked(tokenHash)
	if err != nil {
		s.logger.Error("Failed to check token revocation", zap.Error(err))
		return nil, fmt.Errorf("failed to validate token")
	}
	if isRevoked {
		s.logger.Warn("Token is revoked", zap.String("token_hash", tokenHash))
		return nil, fmt.Errorf("token is revoked")
	}

	return &payload, nil
}

// RevokeToken revokes a token (logout): its session with the session tracking on, and the
// token hash itself for the tokens without a session ID.
func (s *AuthService) RevokeToken(token string, reason string) error {
	tokenHash := s.hashToken(token)

	var payload UserPayload
	if err := s.v2.Decrypt(token, s.pasetoKey, &payload, nil); err == nil {
		if s.sessions != nil {
			legacy := payload.SessionID == ""
			if legacy {
				// the (adopted) session of a token issued before the sessions; none when
				// the token is already refused
				if live, verr := s.ValidateToken(token); verr == nil {
					payload.SessionID = live.SessionID
				}
			}
			if err := s.sessions.RevokeSessionOf(context.Background(), &payload); err != nil {
				return fmt.Errorf("failed to revoke session: %w", err)
			}
			if !legacy {
				s.logger.Info("Session revoked", zap.String("session_id", payload.SessionID), zap.String("reason", reason))
				return nil
			}
		}
		revokedToken := &data.RevokedToken{
			TokenHash: tokenHash,
			ExpiresAt: time.Unix(payload.ExpiresAt, 0),
			Reason:    reason,
		}
		if err := s.revokedRepo.Create(revokedToken); err != nil {
			return fmt.Errorf("failed to revoke token: %w", err)
		}
		s.logger.Info("Token revoked", zap.String("token_hash", tokenHash), zap.String("reason", reason))
	}
	return nil
}

func (s *AuthService) hashToken(token string) string {
	hasher := sha256.New()
	hasher.Write([]byte(token))
	return hex.EncodeToString(hasher.Sum(nil))
}

func (s *AuthService) hashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hashedPassword), nil
}

func (s *AuthService) checkPassword(hashedPassword, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
}

// generateToken issues a token; with the session tracking on, its session is created first
// and its ID goes in the token (sid).
func (s *AuthService) generateToken(user *data.User, client SessionClient) (string, error) {
	now := time.Now()
	payload := UserPayload{
		UserID:    user.ID,
		Username:  user.Username,
		Role:      user.Role,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(s.tokenTTL).Unix(),
	}
	if s.sessions != nil {
		sid, err := s.sessions.Create(context.Background(), user, time.Unix(payload.IssuedAt, 0), time.Unix(payload.ExpiresAt, 0), client)
		if err != nil {
			return "", fmt.Errorf("failed to create session: %w", err)
		}
		payload.SessionID = sid.String()
	}

	token, err := s.v2.Encrypt(s.pasetoKey, payload, nil)
	if err != nil {
		return "", fmt.Errorf("failed to encrypt token: %w", err)
	}

	return token, nil
}
