package handler

import (
	"net/http"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

type StudioInteractionHandler struct {
	Service *core.StudioInteractionService
	entity  entityInteractionHandler
}

func NewStudioInteractionHandler(service *core.StudioInteractionService, studioRepo data.StudioRepository) *StudioInteractionHandler {
	return &StudioInteractionHandler{
		Service: service,
		entity: entityInteractionHandler{
			kind:    "studio",
			service: service,
			find: func(uuid string) (uint, error) {
				studio, err := studioRepo.GetByUUID(uuid)
				if err != nil {
					return 0, err
				}
				return studio.ID, nil
			},
		},
	}
}

func (h *StudioInteractionHandler) GetInteractions(c *gin.Context) {
	userID, studioID, ok := h.entity.target(c)
	if !ok {
		return
	}

	interactions, err := h.Service.GetAllInteractions(userID, studioID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get interactions"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"rating": interactions.Rating,
		"liked":  interactions.Liked,
	})
}

func (h *StudioInteractionHandler) SetRating(c *gin.Context)    { h.entity.SetRating(c) }
func (h *StudioInteractionHandler) DeleteRating(c *gin.Context) { h.entity.DeleteRating(c) }
func (h *StudioInteractionHandler) ToggleLike(c *gin.Context)   { h.entity.ToggleLike(c) }
