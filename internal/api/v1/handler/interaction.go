package handler

import (
	"goonhub/internal/api/v1/request"
	"goonhub/internal/core"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type InteractionHandler struct {
	Service *core.InteractionService
}

func NewInteractionHandler(service *core.InteractionService) *InteractionHandler {
	return &InteractionHandler{Service: service}
}

func (h *InteractionHandler) GetRating(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	rating, err := h.Service.GetRating(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get rating"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"rating": rating})
}

func (h *InteractionHandler) SetRating(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	var req request.SetRatingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid rating value"})
		return
	}

	if err := h.Service.SetRating(userID, sceneID, req.Rating); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"rating": req.Rating})
}

func (h *InteractionHandler) DeleteRating(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	if err := h.Service.ClearRating(userID, sceneID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete rating"})
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *InteractionHandler) GetLike(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	liked, err := h.Service.IsLiked(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get like status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"liked": liked})
}

func (h *InteractionHandler) ToggleLike(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	liked, err := h.Service.ToggleLike(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to toggle like"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"liked": liked})
}

func (h *InteractionHandler) GetJizzed(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	count, err := h.Service.GetJizzedCount(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get jizzed count"})
		return
	}

	h.respondJizzed(c, userID, sceneID, count)
}

// respondJizzed returns the jizz count with the dated o history (most recent first).
func (h *InteractionHandler) respondJizzed(c *gin.Context, userID, sceneID uint, count int) {
	history, err := h.Service.GetJizzHistory(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get jizz history"})
		return
	}
	events := make([]gin.H, len(history.Events))
	var last *time.Time
	for i, at := range history.Events {
		events[i] = gin.H{"jizzed_at": at.UTC().Format(time.RFC3339)}
		if i == 0 {
			t := at
			last = &t
		}
	}
	resp := gin.H{"count": count, "history": events, "history_total": history.Total, "last_jizzed_at": nil}
	if last != nil {
		resp["last_jizzed_at"] = last.UTC().Format(time.RFC3339)
	}
	c.JSON(http.StatusOK, resp)
}

func (h *InteractionHandler) ToggleJizzed(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	count, err := h.Service.IncrementJizzed(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to increment jizzed"})
		return
	}

	h.respondJizzed(c, userID, sceneID, count)
}

func (h *InteractionHandler) GetInteractions(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	interactions, err := h.Service.GetAllInteractions(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get interactions"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"rating":       interactions.Rating,
		"liked":        interactions.Liked,
		"jizzed_count": interactions.JizzedCount,
	})
}
