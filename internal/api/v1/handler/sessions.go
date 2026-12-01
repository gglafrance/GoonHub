package handler

import (
	"net/http"
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// SessionHandler serves the active sessions (docs/SESSIONS.md): one's own devices under
// /auth/sessions, every user's under /admin/sessions.
type SessionHandler struct {
	sessions      *core.SessionService
	secureCookies bool
}

// NewSessionHandler creates the handler; secureCookies is the Secure flag of the cleared
// cookie when one revokes their current session.
func NewSessionHandler(sessions *core.SessionService, secureCookies bool) *SessionHandler {
	return &SessionHandler{sessions: sessions, secureCookies: secureCookies}
}

// requestSession returns the signed-in user and the session of the request.
func requestSession(c *gin.Context) (*core.UserPayload, bool) {
	payload, err := middleware.GetUserFromContext(c)
	if err != nil {
		response.Error(c, apperrors.NewUnauthorizedError("authentication required"))
		return nil, false
	}
	return payload, true
}

// clearAuthCookie signs the browser out (its session was revoked).
func (h *SessionHandler) clearAuthCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AuthCookieName,
		Value:    "",
		Path:     AuthCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteStrictMode,
	})
}

// ListOwn: GET /auth/sessions (sessions:view_own) -> {sessions, current_id}
func (h *SessionHandler) ListOwn(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	sessions, err := h.sessions.ListOwn(c.Request.Context(), payload.UserID, payload.SessionID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"sessions": sessions, "current_id": payload.SessionID})
}

// RevokeOwn: DELETE /auth/sessions/:id (sessions:revoke_own). Revoking the current session
// signs this browser out too.
func (h *SessionHandler) RevokeOwn(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if err := h.sessions.RevokeOwn(c.Request.Context(), payload.UserID, id); err != nil {
		response.Error(c, err)
		return
	}
	current := id == payload.SessionID
	if current {
		h.clearAuthCookie(c)
	}
	response.OK(c, gin.H{"revoked": 1, "current": current})
}

// RevokeOthers: POST /auth/sessions/revoke-others (sessions:revoke_own) -> {revoked}
func (h *SessionHandler) RevokeOthers(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	n, err := h.sessions.RevokeUserSessions(c.Request.Context(), payload.UserID, payload.SessionID, core.SessionRevokeOthers, payload.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"revoked": n})
}

// AdminList: GET /admin/sessions[?user_id=&limit=] (sessions:view_all) -> {sessions, total}
func (h *SessionHandler) AdminList(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	var userID uint64
	if raw := c.Query("user_id"); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || v == 0 {
			response.BadRequest(c, "invalid user_id")
			return
		}
		userID = v
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			response.BadRequest(c, "invalid limit")
			return
		}
		limit = v
	}
	sessions, total, err := h.sessions.ListAll(c.Request.Context(), uint(userID), limit, payload.SessionID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"sessions": sessions, "total": total})
}

// AdminRevoke: DELETE /admin/sessions/:id (sessions:revoke_all)
func (h *SessionHandler) AdminRevoke(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if err := h.sessions.AdminRevoke(c.Request.Context(), middleware.GetAccess(c), id); err != nil {
		response.Error(c, err)
		return
	}
	current := id == payload.SessionID
	if current {
		h.clearAuthCookie(c)
	}
	response.OK(c, gin.H{"revoked": 1, "current": current})
}

// AdminRevokeUser: DELETE /admin/users/:id/sessions (sessions:revoke_all) -> {revoked}. The
// actor's own current session is kept.
func (h *SessionHandler) AdminRevokeUser(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	userID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || userID == 0 {
		response.BadRequest(c, "invalid user ID")
		return
	}
	n, err := h.sessions.AdminRevokeUser(c.Request.Context(), middleware.GetAccess(c), uint(userID), payload.SessionID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"revoked": n})
}

type revokeEveryoneRequest struct {
	// Confirm must be true: the action signs every user out
	Confirm bool `json:"confirm"`
}

// RevokeEveryone: POST /admin/sessions/revoke-everyone {confirm: true}
// (sessions:revoke_everyone) -> {revoked}. The actor's current session is kept.
func (h *SessionHandler) RevokeEveryone(c *gin.Context) {
	payload, ok := requestSession(c)
	if !ok {
		return
	}
	var req revokeEveryoneRequest
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirm {
		response.BadRequest(c, "confirmation required: send {\"confirm\": true}")
		return
	}
	n, err := h.sessions.RevokeEveryone(c.Request.Context(), middleware.GetAccess(c), payload.SessionID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"revoked": n})
}
