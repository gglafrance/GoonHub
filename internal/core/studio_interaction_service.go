package core

import (
	"goonhub/internal/data"

	"go.uber.org/zap"
)

type StudioInteractionService struct {
	entityInteractions
	repo data.StudioInteractionRepository
}

func NewStudioInteractionService(repo data.StudioInteractionRepository, logger *zap.Logger) *StudioInteractionService {
	return &StudioInteractionService{
		entityInteractions: entityInteractions{kind: "studio", store: repo, logger: logger},
		repo:               repo,
	}
}

func (s *StudioInteractionService) GetAllInteractions(userID, studioID uint) (*data.StudioInteractions, error) {
	interactions, err := s.repo.GetAllInteractions(userID, studioID)
	if err != nil {
		return nil, s.failed(err, userID, studioID, "failed to get studio interactions", "failed to get interactions")
	}
	return interactions, nil
}
