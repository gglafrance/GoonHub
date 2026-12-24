package core

import (
	"fmt"
	"math"

	"go.uber.org/zap"
)

// entityInteractionStore is what the actor and studio interaction repositories have in common.
type entityInteractionStore interface {
	UpsertRating(userID, entityID uint, rating float64) error
	DeleteRating(userID, entityID uint) error
	SetLike(userID, entityID uint) error
	DeleteLike(userID, entityID uint) error
	IsLiked(userID, entityID uint) (bool, error)
}

// entityInteractions holds the ratings and likes shared by the actor and studio interaction
// services. kind ("actor", "studio") names the entity in the logs and errors.
type entityInteractions struct {
	kind   string
	store  entityInteractionStore
	logger *zap.Logger
}

// failed logs a storage failure and returns it as "<text>: <cause>".
func (s *entityInteractions) failed(err error, userID, entityID uint, log, text string) error {
	s.logger.Error(log, zap.Uint("userID", userID), zap.Uint(s.kind+"ID", entityID), zap.Error(err))
	return fmt.Errorf("%s: %w", text, err)
}

// validateRating accepts 0.5 to 5.0 in steps of 0.5.
func validateRating(rating float64) error {
	if rating < 0.5 || rating > 5.0 {
		return fmt.Errorf("rating must be between 0.5 and 5.0")
	}
	// Multiply by 2 and check if it's a whole number
	doubled := rating * 2
	if math.Abs(doubled-math.Round(doubled)) > 0.001 {
		return fmt.Errorf("rating must be in 0.5 increments")
	}
	return nil
}

func (s *entityInteractions) SetRating(userID, entityID uint, rating float64) error {
	if err := validateRating(rating); err != nil {
		return err
	}
	if err := s.store.UpsertRating(userID, entityID, rating); err != nil {
		return s.failed(err, userID, entityID, "failed to set "+s.kind+" rating", "failed to set rating")
	}
	return nil
}

func (s *entityInteractions) ClearRating(userID, entityID uint) error {
	if err := s.store.DeleteRating(userID, entityID); err != nil {
		return s.failed(err, userID, entityID, "failed to clear "+s.kind+" rating", "failed to clear rating")
	}
	return nil
}

// ToggleLike likes or unlikes the entity and returns the new state.
func (s *entityInteractions) ToggleLike(userID, entityID uint) (bool, error) {
	liked, err := s.IsLiked(userID, entityID)
	if err != nil {
		return false, err
	}
	if liked {
		if err := s.store.DeleteLike(userID, entityID); err != nil {
			return false, s.failed(err, userID, entityID, "failed to unlike "+s.kind, "failed to unlike "+s.kind)
		}
		return false, nil
	}
	if err := s.store.SetLike(userID, entityID); err != nil {
		return false, s.failed(err, userID, entityID, "failed to like "+s.kind, "failed to like "+s.kind)
	}
	return true, nil
}

func (s *entityInteractions) IsLiked(userID, entityID uint) (bool, error) {
	liked, err := s.store.IsLiked(userID, entityID)
	if err != nil {
		return false, s.failed(err, userID, entityID, "failed to check "+s.kind+" like status", "failed to check like status")
	}
	return liked, nil
}
