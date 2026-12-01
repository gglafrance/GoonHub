package handler

import (
	"net/http"
	"strconv"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// InviteHandler serves the invitation links (docs/INVITES.md): the management routes (signed
// in, invites:create or invites:manage_all, ownership checked by the service) and the public
// ones used by the invite page (no session, rate limited per IP).
type InviteHandler struct {
	invites         *core.InviteService
	auth            *AuthHandler
	limiter         *middleware.IPRateLimiter
	logger          *zap.Logger
	maxItemsPerPage int
}

func NewInviteHandler(invites *core.InviteService, auth *AuthHandler, limiter *middleware.IPRateLimiter, logger *zap.Logger, maxItemsPerPage int) *InviteHandler {
	if maxItemsPerPage <= 0 {
		maxItemsPerPage = 100
	}
	return &InviteHandler{invites: invites, auth: auth, limiter: limiter, logger: logger, maxItemsPerPage: maxItemsPerPage}
}

const invitesDefaultPageSize = 20

// largest expires_in accepted before the service checks it (avoids a duration overflow)
const inviteMaxExpiresInSeconds = 1_000_000_000

// RateLimit limits the public invite routes per IP (invites.rate_per_minute).
func (h *InviteHandler) RateLimit() gin.HandlerFunc {
	return middleware.RateLimitMiddleware(h.limiter, h.logger)
}

// Options answers what the signed-in user may do with invites.
func (h *InviteHandler) Options(c *gin.Context) {
	opts, err := h.invites.Options(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, opts)
}

// List lists the signed-in user's invites (?scope=mine) or everyone's (?scope=all).
func (h *InviteHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(invitesDefaultPageSize)))
	page, limit = clampPagination(page, limit, invitesDefaultPageSize, h.maxItemsPerPage)
	scope := core.InviteScope(c.DefaultQuery("scope", string(core.InviteScopeMine)))
	out, err := h.invites.List(c.Request.Context(), middleware.GetAccess(c), scope, page, limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"invites": out.Invites, "total": out.Total, "page": page, "limit": limit})
}

// Create creates an invite and answers it with its code, shown only now.
func (h *InviteHandler) Create(c *gin.Context) {
	var req request.CreateInviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	in := core.CreateInviteInput{
		Role:       req.Role,
		MaxUses:    req.MaxUses,
		Note:       req.Note,
		Username:   req.Username,
		AutoFriend: req.AutoFriend,
	}
	if req.ExpiresIn != nil {
		if *req.ExpiresIn <= 0 || *req.ExpiresIn > inviteMaxExpiresInSeconds {
			response.Error(c, apperrors.NewValidationErrorWithField("expires_in", "the expiry must be between one minute and ten years"))
			return
		}
		d := time.Duration(*req.ExpiresIn) * time.Second
		in.ExpiresIn = &d
	}
	for _, p := range req.Permissions {
		in.Permissions = append(in.Permissions, data.InvitePermission{Permission: p.Permission, Effect: p.Effect})
	}
	created, err := h.invites.Create(c.Request.Context(), middleware.GetAccess(c), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, gin.H{"invite": created.Invite, "code": created.Code})
}

func inviteID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.Error(c, apperrors.NewValidationError("invalid invite ID"))
		return 0, false
	}
	return uint(id), true
}

// Revoke revokes an invite (own one, or any with invites:manage_all).
func (h *InviteHandler) Revoke(c *gin.Context) {
	id, ok := inviteID(c)
	if !ok {
		return
	}
	if err := h.invites.Revoke(c.Request.Context(), middleware.GetAccess(c), id); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"message": "Invite revoked"})
}

// Delete deletes an invite (own one, or any with invites:manage_all).
func (h *InviteHandler) Delete(c *gin.Context) {
	id, ok := inviteID(c)
	if !ok {
		return
	}
	if err := h.invites.Delete(c.Request.Context(), middleware.GetAccess(c), id); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"message": "Invite deleted"})
}

// Preview (public) answers who invites and what the sign-up form needs, or why the invite
// cannot be used.
func (h *InviteHandler) Preview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	preview, err := h.invites.Preview(c.Request.Context(), c.Param("code"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, preview)
}

// Accept (public) creates the account and signs it in (session cookie, as a login).
func (h *InviteHandler) Accept(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req request.AcceptInviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	user, err := h.invites.Accept(c.Request.Context(), c.Param("code"), req.Username, req.Password)
	if err != nil {
		response.Error(c, err)
		return
	}
	token, err := h.auth.AuthService.StartSession(user, h.auth.AuthService.Client(c.ClientIP(), c.Request.Header))
	if err != nil {
		// The account exists: the user can still sign in with the login page
		response.Error(c, apperrors.NewInternalError("account created, but signing in failed: sign in with your new account", err))
		return
	}
	h.auth.SetSessionCookie(c, token)
	c.JSON(http.StatusCreated, response.AuthResponse{User: response.UserSummary{ID: user.ID, Username: user.Username, Role: user.Role}})
}
