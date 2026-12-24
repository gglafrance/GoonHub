package handler

import (
	"net/http"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

type ActorInteractionHandler struct {
	Service *core.ActorInteractionService
	entity  entityInteractionHandler
}

func NewActorInteractionHandler(service *core.ActorInteractionService, actorRepo data.ActorRepository) *ActorInteractionHandler {
	return &ActorInteractionHandler{
		Service: service,
		entity: entityInteractionHandler{
			kind:    "actor",
			service: service,
			find: func(uuid string) (uint, error) {
				actor, err := actorRepo.GetByUUID(uuid)
				if err != nil {
					return 0, err
				}
				return actor.ID, nil
			},
		},
	}
}

func (h *ActorInteractionHandler) GetInteractions(c *gin.Context) {
	userID, actorID, ok := h.entity.target(c)
	if !ok {
		return
	}

	interactions, err := h.Service.GetAllInteractions(userID, actorID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get interactions"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"rating": interactions.Rating,
		"liked":  interactions.Liked,
	})
}

func (h *ActorInteractionHandler) SetRating(c *gin.Context)    { h.entity.SetRating(c) }
func (h *ActorInteractionHandler) DeleteRating(c *gin.Context) { h.entity.DeleteRating(c) }
func (h *ActorInteractionHandler) ToggleLike(c *gin.Context)   { h.entity.ToggleLike(c) }
