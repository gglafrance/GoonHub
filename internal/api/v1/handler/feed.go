package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// FeedHandler serves the friends activity feed (docs/ACTIVITY_FEED.md). Every route needs
// feed:view (routes.go); what each activity shows is decided by its author's privacy and the
// viewer's permissions, in the service.
type FeedHandler struct {
	Service *core.ActivityService
}

func NewFeedHandler(service *core.ActivityService) *FeedHandler {
	return &FeedHandler{Service: service}
}

func feedViewer(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return nil, false
	}
	return access, true
}

// Feed is GET /social/feed?kinds=a,b&user_id=&include_own=&cursor=&limit=: a page of grouped
// activities, newest first ({items, next_cursor, has_people}).
func (h *FeedHandler) Feed(c *gin.Context) {
	viewer, ok := feedViewer(c)
	if !ok {
		return
	}
	params := core.FeedParams{Cursor: c.Query("cursor"), IncludeOwn: c.Query("include_own") == "true"}
	if raw := strings.TrimSpace(c.Query("kinds")); raw != "" {
		for _, k := range strings.Split(raw, ",") {
			if k = strings.TrimSpace(k); k != "" {
				params.Kinds = append(params.Kinds, k)
			}
		}
	}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			response.Error(c, apperrors.NewValidationErrorWithField("user_id", "invalid user id"))
			return
		}
		params.ActorID = uint(id)
	}
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			response.Error(c, apperrors.NewValidationErrorWithField("limit", "invalid limit"))
			return
		}
		params.Limit = n
	}
	page, err := h.Service.Feed(c.Request.Context(), viewer, params)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewFeedPageResponse(page))
}

// People is GET /social/feed/people: the followed users and friends (filter by person).
func (h *FeedHandler) People(c *gin.Context) {
	viewer, ok := feedViewer(c)
	if !ok {
		return
	}
	users, err := h.Service.People(c.Request.Context(), viewer.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"users": response.NewFeedPeopleResponse(users)})
}

// Unread is GET /social/feed/unread: {count} of new activities since the feed was last opened
// (capped at core.FeedUnreadCap).
func (h *FeedHandler) Unread(c *gin.Context) {
	viewer, ok := feedViewer(c)
	if !ok {
		return
	}
	n, err := h.Service.Unread(c.Request.Context(), viewer)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"count": n, "cap": core.FeedUnreadCap})
}

// Seen is POST /social/feed/seen: the feed was opened (unread back to 0, other tabs told).
func (h *FeedHandler) Seen(c *gin.Context) {
	viewer, ok := feedViewer(c)
	if !ok {
		return
	}
	if err := h.Service.MarkSeen(c.Request.Context(), viewer.UserID); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"count": 0})
}
