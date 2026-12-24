package handler

import (
	"net/http"

	"goonhub/internal/api/v1/request"

	"github.com/gin-gonic/gin"
)

// entityInteractionHandler serves the ratings and likes shared by the actor and studio
// interaction handlers, on the entity of the :uuid path parameter.
type entityInteractionHandler struct {
	kind    string // "actor", "studio"
	service interface {
		SetRating(userID, entityID uint, rating float64) error
		ClearRating(userID, entityID uint) error
		ToggleLike(userID, entityID uint) (bool, error)
	}
	// find returns the ID of the entity with this UUID
	find func(uuid string) (uint, error)
}

// target returns the signed-in user and the entity. Any failure to read the entity answers 404.
func (h *entityInteractionHandler) target(c *gin.Context) (userID, entityID uint, ok bool) {
	if userID, ok = currentUserID(c); !ok {
		return 0, 0, false
	}
	entityID, err := h.find(c.Param("uuid"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": capitalized(h.kind) + " not found"})
		return 0, 0, false
	}
	return userID, entityID, true
}

func (h *entityInteractionHandler) SetRating(c *gin.Context) {
	userID, entityID, ok := h.target(c)
	if !ok {
		return
	}

	var req request.SetRatingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid rating value"})
		return
	}

	if err := h.service.SetRating(userID, entityID, req.Rating); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"rating": req.Rating})
}

func (h *entityInteractionHandler) DeleteRating(c *gin.Context) {
	userID, entityID, ok := h.target(c)
	if !ok {
		return
	}

	if err := h.service.ClearRating(userID, entityID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete rating"})
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *entityInteractionHandler) ToggleLike(c *gin.Context) {
	userID, entityID, ok := h.target(c)
	if !ok {
		return
	}

	liked, err := h.service.ToggleLike(userID, entityID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to toggle like"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"liked": liked})
}
