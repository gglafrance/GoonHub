package core

import (
	"fmt"
	"math"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

type InteractionService struct {
	repo   data.InteractionRepository
	logger *zap.Logger
	// activity records likes, ratings and O for the friends feed (nil: not recorded)
	activity *ActivityService
}

// SetActivity wires the friends activity feed (docs/ACTIVITY_FEED.md).
func (s *InteractionService) SetActivity(a *ActivityService) { s.activity = a }

func NewInteractionService(repo data.InteractionRepository, logger *zap.Logger) *InteractionService {
	return &InteractionService{
		repo:   repo,
		logger: logger,
	}
}

func (s *InteractionService) SetRating(userID, sceneID uint, rating float64) error {
	if rating < 0.5 || rating > 5.0 {
		return fmt.Errorf("rating must be between 0.5 and 5.0")
	}

	// Validate 0.5 increments: multiply by 2 and check if it's a whole number
	doubled := rating * 2
	if math.Abs(doubled-math.Round(doubled)) > 0.001 {
		return fmt.Errorf("rating must be in 0.5 increments")
	}

	if err := s.repo.UpsertRating(userID, sceneID, rating); err != nil {
		s.logger.Error("failed to set rating", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return fmt.Errorf("failed to set rating: %w", err)
	}
	s.activity.SceneRated(userID, sceneID, rating)

	return nil
}

func (s *InteractionService) ClearRating(userID, sceneID uint) error {
	if err := s.repo.DeleteRating(userID, sceneID); err != nil {
		s.logger.Error("failed to clear rating", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return fmt.Errorf("failed to clear rating: %w", err)
	}
	s.activity.RatingCleared(userID, sceneID)
	return nil
}

func (s *InteractionService) GetRating(userID, sceneID uint) (float64, error) {
	record, err := s.repo.GetRating(userID, sceneID)
	if err != nil {
		if data.IsNotFound(err) {
			return 0, nil
		}
		s.logger.Error("failed to get rating", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return 0, fmt.Errorf("failed to get rating: %w", err)
	}
	return record.Rating, nil
}

func (s *InteractionService) ToggleLike(userID, sceneID uint) (bool, error) {
	liked, err := s.repo.IsLiked(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to check like status", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return false, fmt.Errorf("failed to check like status: %w", err)
	}

	if liked {
		if err := s.repo.DeleteLike(userID, sceneID); err != nil {
			s.logger.Error("failed to unlike scene", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
			return false, fmt.Errorf("failed to unlike scene: %w", err)
		}
		s.activity.SceneUnliked(userID, sceneID)
		return false, nil
	}

	if err := s.repo.SetLike(userID, sceneID); err != nil {
		s.logger.Error("failed to like scene", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return false, fmt.Errorf("failed to like scene: %w", err)
	}
	s.activity.SceneLiked(userID, sceneID)
	return true, nil
}

func (s *InteractionService) IsLiked(userID, sceneID uint) (bool, error) {
	liked, err := s.repo.IsLiked(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to check like status", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return false, fmt.Errorf("failed to check like status: %w", err)
	}
	return liked, nil
}

func (s *InteractionService) IncrementJizzed(userID, sceneID uint) (int, error) {
	count, err := s.repo.IncrementJizzed(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to increment jizzed", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return 0, fmt.Errorf("failed to increment jizzed: %w", err)
	}
	s.activity.SceneJizzed(userID, sceneID)
	return count, nil
}

// JizzBulkMax bounds the scenes of one bulk O (the "O all" of a mosaic: its tile cap).
const JizzBulkMax = MosaicMaxTiles

// JizzBulkUndoWindow is how long a bulk O can be undone.
const JizzBulkUndoWindow = 10 * time.Minute

// JizzBulkResult is the result of a bulk O or of its undo.
type JizzBulkResult struct {
	// JizzedAt is the time of the O (the undo names it)
	JizzedAt time.Time
	// Counts are the new counts of the scenes changed (0: no O left)
	Counts map[uint]int
	// Applied are the scenes changed, in the order asked; Skipped the others (gone,
	// trashed, or nothing to undo)
	Applied []uint
	Skipped []uint
}

func uniqueSceneIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func checkJizzBulk(ids []uint) error {
	if len(ids) == 0 {
		return apperrors.NewValidationErrorWithField("scene_ids", "give at least one scene")
	}
	if len(ids) > JizzBulkMax {
		return apperrors.NewValidationErrorWithField("scene_ids", fmt.Sprintf("at most %d scenes at once", JizzBulkMax))
	}
	return nil
}

func splitApplied(ids []uint, counts map[uint]int) (applied, skipped []uint) {
	applied, skipped = []uint{}, []uint{}
	for _, id := range ids {
		if _, ok := counts[id]; ok {
			applied = append(applied, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	return applied, skipped
}

// IncrementJizzedBulk adds one O to each scene (deduplicated, at most JizzBulkMax) in one
// transaction, every dated O at the same time. Scenes gone or trashed are skipped (reported).
// The friends feed gets one O per scene, grouped into one entry, with a single push.
func (s *InteractionService) IncrementJizzedBulk(userID uint, sceneIDs []uint) (*JizzBulkResult, error) {
	ids := uniqueSceneIDs(sceneIDs)
	if err := checkJizzBulk(ids); err != nil {
		return nil, err
	}
	// The database keeps microseconds: the time sent back must find the rows again (undo)
	at := time.Now().UTC().Truncate(time.Microsecond)
	counts, err := s.repo.IncrementJizzedBulk(userID, ids, at)
	if err != nil {
		s.logger.Error("failed to increment jizzed in bulk", zap.Uint("userID", userID), zap.Error(err))
		return nil, apperrors.NewInternalError("failed to add the O", err)
	}
	applied, skipped := splitApplied(ids, counts)
	s.activity.ScenesJizzed(userID, applied)
	return &JizzBulkResult{JizzedAt: at, Counts: counts, Applied: applied, Skipped: skipped}, nil
}

// UndoJizzedBulk removes the O a bulk O recorded at `at` on these scenes (exactly those: their
// dated O at that time), within JizzBulkUndoWindow. The feed activities lose them too.
func (s *InteractionService) UndoJizzedBulk(userID uint, sceneIDs []uint, at time.Time) (*JizzBulkResult, error) {
	ids := uniqueSceneIDs(sceneIDs)
	if err := checkJizzBulk(ids); err != nil {
		return nil, err
	}
	if at.IsZero() {
		return nil, apperrors.NewValidationErrorWithField("jizzed_at", "jizzed_at is required")
	}
	now := time.Now()
	if at.After(now.Add(time.Minute)) || now.Sub(at) > JizzBulkUndoWindow {
		return nil, apperrors.NewValidationErrorWithField("jizzed_at", "this O can no longer be undone")
	}
	at = at.UTC().Truncate(time.Microsecond)
	counts, err := s.repo.UndoJizzedBulk(userID, ids, at)
	if err != nil {
		s.logger.Error("failed to undo a bulk jizz", zap.Uint("userID", userID), zap.Error(err))
		return nil, apperrors.NewInternalError("failed to undo the O", err)
	}
	applied, skipped := splitApplied(ids, counts)
	for _, id := range applied {
		s.activity.JizzUndone(userID, id)
	}
	return &JizzBulkResult{JizzedAt: at, Counts: counts, Applied: applied, Skipped: skipped}, nil
}

// JizzHistoryLimit caps the dated o returned with the jizz count.
const JizzHistoryLimit = 50

// JizzHistory is the dated o of a scene for a user (most recent first).
type JizzHistory struct {
	Events []time.Time
	// Total is the number of dated events (Events is capped at JizzHistoryLimit)
	Total int
}

// GetJizzHistory returns the user's dated o on a scene, most recent first.
func (s *InteractionService) GetJizzHistory(userID, sceneID uint) (*JizzHistory, error) {
	events, err := s.repo.GetJizzEvents(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to get jizz history", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return nil, fmt.Errorf("failed to get jizz history: %w", err)
	}
	history := &JizzHistory{Events: []time.Time{}, Total: len(events)}
	for i, e := range events {
		if i >= JizzHistoryLimit {
			break
		}
		history.Events = append(history.Events, e.JizzedAt)
	}
	return history, nil
}

func (s *InteractionService) GetJizzedCount(userID, sceneID uint) (int, error) {
	count, err := s.repo.GetJizzedCount(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to get jizzed count", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return 0, fmt.Errorf("failed to get jizzed count: %w", err)
	}
	return count, nil
}

func (s *InteractionService) GetAllInteractions(userID, sceneID uint) (*data.SceneInteractions, error) {
	interactions, err := s.repo.GetAllInteractions(userID, sceneID)
	if err != nil {
		s.logger.Error("failed to get interactions", zap.Uint("userID", userID), zap.Uint("sceneID", sceneID), zap.Error(err))
		return nil, fmt.Errorf("failed to get interactions: %w", err)
	}
	return interactions, nil
}
