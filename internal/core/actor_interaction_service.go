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

func (s *ActorInteractionService) GetAllInteractions(userID, actorID uint) (*data.ActorInteractions, error) {
	interactions, err := s.repo.GetAllInteractions(userID, actorID)
	if err != nil {
		return nil, s.failed(err, userID, actorID, "failed to get actor interactions", "failed to get interactions")
	}
	return interactions, nil
}
