package core

import (
	"goonhub/internal/data"

	"go.uber.org/zap"
)

type ActorInteractionService struct {
	entityInteractions
	repo data.ActorInteractionRepository
}

func NewActorInteractionService(repo data.ActorInteractionRepository, logger *zap.Logger) *ActorInteractionService {
	return &ActorInteractionService{
		entityInteractions: entityInteractions{kind: "actor", store: repo, logger: logger},
		repo:               repo,
	}
}

// GetRating returns the user's rating of the actor, 0 without rating.
func (s *ActorInteractionService) GetRating(userID, actorID uint) (float64, error) {
	record, err := s.repo.GetRating(userID, actorID)
	if err != nil {
		if data.IsNotFound(err) {
			return 0, nil
		}
		return 0, s.failed(err, userID, actorID, "failed to get actor rating", "failed to get rating")
	}
	return record.Rating, nil
}

func (s *ActorInteractionService) GetAllInteractions(userID, actorID uint) (*data.ActorInteractions, error) {
	interactions, err := s.repo.GetAllInteractions(userID, actorID)
	if err != nil {
		return nil, s.failed(err, userID, actorID, "failed to get actor interactions", "failed to get interactions")
	}
	return interactions, nil
}
