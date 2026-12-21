package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/swipe"
)

// SwipeHandler serves Swipe Match (docs/SWIPE_MATCH.md). Every route needs swipe:use and
// scenes:view (routes.go); the service only answers about the sessions of the signed-in user
// and never tells how somebody else voted.
type SwipeHandler struct {
	Service *swipe.Service
}

func NewSwipeHandler(service *swipe.Service) *SwipeHandler { return &SwipeHandler{Service: service} }

// RegisterSwipeRoutes adds the routes to the protected API.
func (h *SwipeHandler) RegisterSwipeRoutes(protected *gin.RouterGroup, perm func(string) gin.HandlerFunc) {
	g := protected.Group("/swipe", perm(core.PermSwipeUse), perm(core.PermScenesView))
	g.GET("/config", h.Config)
	g.GET("/summary", h.Summary)
	g.GET("/candidates", h.Candidates)
	g.GET("/sessions", h.List)
	g.POST("/sessions", perm(core.PermSwipeCreate), h.Create)

	s := g.Group("/sessions/:id")
	s.GET("", h.Get)
	s.DELETE("", h.Delete)
	s.POST("/end", h.End)
	s.POST("/extend", perm(core.PermSwipeCreate), h.Extend)
	s.POST("/join", h.Join)
	s.POST("/leave", h.Leave)
	s.POST("/participants", perm(core.PermSwipeInvite), h.Invite)
	s.DELETE("/participants/:userId", h.RemoveParticipant)
	s.GET("/deck", h.Deck)
	s.PUT("/votes/:sceneId", h.Vote)
	s.POST("/undo", h.Undo)
	s.GET("/matches", h.Matches)
	s.POST("/room", h.OpenRoom)
	s.POST("/room/join", h.JoinRoom)

	admin := protected.Group("/admin/swipe-settings", perm(core.PermSwipeConfigure))
	admin.GET("", h.Settings)
	admin.PUT("", h.UpdateSettings)
}

func swipeActor(c *gin.Context) (swipe.Actor, bool) {
	payload, err := middleware.GetUserFromContext(c)
	access := middleware.GetAccess(c)
	if err != nil || access == nil {
		response.Error(c, apperrors.NewUnauthorizedError("authentication required"))
		return swipe.Actor{}, false
	}
	return swipe.Actor{ID: payload.UserID, Username: payload.Username, Access: access}, true
}

// session reads the user and the session of the route.
func (h *SwipeHandler) session(c *gin.Context) (swipe.Actor, uuid.UUID, bool) {
	a, ok := swipeActor(c)
	if !ok {
		return a, uuid.Nil, false
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.ErrSwipeSessionNotFound)
		return a, uuid.Nil, false
	}
	return a, id, true
}

func bindSwipe(c *gin.Context, into any) bool {
	if err := c.ShouldBindJSON(into); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return false
	}
	return true
}

func swipeUint(c *gin.Context, name string, notFound error) (uint, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 32)
	if err != nil || v == 0 {
		response.Error(c, notFound)
		return 0, false
	}
	return uint(v), true
}

// reply sends the value, or the error.
func reply(c *gin.Context, value any, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, value)
}

// Config is GET /swipe/config: the limits of the creation form.
func (h *SwipeHandler) Config(c *gin.Context) {
	v, err := h.Service.Config()
	reply(c, v, err)
}

// Summary is GET /swipe/summary: {enabled, invitations}, for the navigation.
func (h *SwipeHandler) Summary(c *gin.Context) {
	if a, ok := swipeActor(c); ok {
		v, err := h.Service.Summary(a.ID)
		reply(c, v, err)
	}
}

// Candidates is GET /swipe/candidates?q=&session=: the people one may invite.
func (h *SwipeHandler) Candidates(c *gin.Context) {
	a, ok := swipeActor(c)
	if !ok {
		return
	}
	var session *uuid.UUID
	if raw := c.Query("session"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, apperrors.ErrSwipeSessionNotFound)
			return
		}
		session = &id
	}
	users, err := h.Service.Candidates(c.Request.Context(), a, c.Query("q"), session)
	reply(c, gin.H{"users": users}, err)
}

// List is GET /swipe/sessions: the user's sessions, the running ones first.
func (h *SwipeHandler) List(c *gin.Context) {
	if a, ok := swipeActor(c); ok {
		v, err := h.Service.List(a)
		reply(c, gin.H{"sessions": v}, err)
	}
}

// Create is POST /swipe/sessions: 201 with the session.
func (h *SwipeHandler) Create(c *gin.Context) {
	a, ok := swipeActor(c)
	if !ok {
		return
	}
	var req swipe.CreateInput
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.Create(c.Request.Context(), a, req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, v)
}

// Get is GET /swipe/sessions/:id.
func (h *SwipeHandler) Get(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		v, err := h.Service.Get(a, id)
		reply(c, v, err)
	}
}

// Delete is DELETE /swipe/sessions/:id (its creator).
func (h *SwipeHandler) Delete(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		if err := h.Service.Delete(a, id); err != nil {
			response.Error(c, err)
			return
		}
		response.NoContent(c)
	}
}

// End is POST /swipe/sessions/:id/end (its creator).
func (h *SwipeHandler) End(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		v, err := h.Service.End(a, id)
		reply(c, v, err)
	}
}

// Extend is POST /swipe/sessions/:id/extend {count} (its creator): more cards.
func (h *SwipeHandler) Extend(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	var req request.SwipeExtendRequest
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.Extend(c.Request.Context(), a, id, req.Count)
	reply(c, v, err)
}

// Join is POST /swipe/sessions/:id/join: accept the invitation.
func (h *SwipeHandler) Join(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		v, err := h.Service.Join(a, id)
		reply(c, v, err)
	}
}

// Leave is POST /swipe/sessions/:id/leave: leave, or decline the invitation.
func (h *SwipeHandler) Leave(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		if err := h.Service.Leave(a, id); err != nil {
			response.Error(c, err)
			return
		}
		response.NoContent(c)
	}
}

// Invite is POST /swipe/sessions/:id/participants {user_ids, send_message} (its creator).
func (h *SwipeHandler) Invite(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	var req request.SwipeInviteRequest
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.Invite(c.Request.Context(), a, id, req.UserIDs, req.SendMessage == nil || *req.SendMessage)
	reply(c, v, err)
}

// RemoveParticipant is DELETE /swipe/sessions/:id/participants/:userId (its creator).
func (h *SwipeHandler) RemoveParticipant(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	userID, ok := swipeUint(c, "userId", apperrors.NewNotFoundError("participant", c.Param("userId")))
	if !ok {
		return
	}
	v, err := h.Service.RemoveParticipant(a, id, userID)
	reply(c, v, err)
}

// Deck is GET /swipe/sessions/:id/deck?limit=: the user's next cards.
func (h *SwipeHandler) Deck(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		limit, _ := strconv.Atoi(c.Query("limit"))
		v, err := h.Service.Deck(a, id, limit)
		reply(c, v, err)
	}
}

// Vote is PUT /swipe/sessions/:id/votes/:sceneId {vote: no|yes|super}. Safe to send again.
func (h *SwipeHandler) Vote(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	sceneID, ok := swipeUint(c, "sceneId", apperrors.ErrSwipeCardNotFound)
	if !ok {
		return
	}
	var req request.SwipeVoteRequest
	if !bindSwipe(c, &req) {
		return
	}
	vote, ok := swipe.ParseVote(req.Vote)
	if !ok {
		response.Error(c, apperrors.NewValidationErrorWithField("vote", "vote must be no, yes or super"))
		return
	}
	v, err := h.Service.Vote(a, id, sceneID, vote)
	reply(c, v, err)
}

// Undo is POST /swipe/sessions/:id/undo {scene_id}: take back the last vote.
func (h *SwipeHandler) Undo(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	var req request.SwipeUndoRequest
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.Undo(a, id, req.SceneID)
	reply(c, v, err)
}

// Matches is GET /swipe/sessions/:id/matches, ranked.
func (h *SwipeHandler) Matches(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		v, err := h.Service.Matches(a, id)
		reply(c, gin.H{"matches": v}, err)
	}
}

// OpenRoom is POST /swipe/sessions/:id/room {scene_ids, lobby_id}: watch the matches together.
func (h *SwipeHandler) OpenRoom(c *gin.Context) {
	a, id, ok := h.session(c)
	if !ok {
		return
	}
	var req swipe.RoomInput
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.OpenRoom(c.Request.Context(), a, id, req)
	reply(c, v, err)
}

// JoinRoom is POST /swipe/sessions/:id/room/join: become a member of the room.
func (h *SwipeHandler) JoinRoom(c *gin.Context) {
	if a, id, ok := h.session(c); ok {
		v, err := h.Service.JoinRoom(a, id)
		reply(c, v, err)
	}
}

// Settings is GET /admin/swipe-settings (swipe:configure).
func (h *SwipeHandler) Settings(c *gin.Context) {
	v, err := h.Service.Settings()
	reply(c, v, err)
}

// UpdateSettings is PUT /admin/swipe-settings (swipe:configure): every field.
func (h *SwipeHandler) UpdateSettings(c *gin.Context) {
	a, ok := swipeActor(c)
	if !ok {
		return
	}
	var req data.SwipeSettings
	if !bindSwipe(c, &req) {
		return
	}
	v, err := h.Service.UpdateSettings(a, req)
	reply(c, v, err)
}
