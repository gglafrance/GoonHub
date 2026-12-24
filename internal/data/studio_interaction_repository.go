package data

import (
	"errors"

	"gorm.io/gorm"
)

type StudioInteractionRepository interface {
	UpsertRating(userID, studioID uint, rating float64) error
	DeleteRating(userID, studioID uint) error
	GetRating(userID, studioID uint) (*UserStudioRating, error)
	SetLike(userID, studioID uint) error
	DeleteLike(userID, studioID uint) error
	IsLiked(userID, studioID uint) (bool, error)
	GetAllInteractions(userID, studioID uint) (*StudioInteractions, error)
	GetLikedStudioIDs(userID uint) ([]uint, error)
}

type StudioInteractionRepositoryImpl struct {
	entityInteractions[UserStudioRating, UserStudioLike]
}

func NewStudioInteractionRepository(db *gorm.DB) *StudioInteractionRepositoryImpl {
	return &StudioInteractionRepositoryImpl{entityInteractions: entityInteractions[UserStudioRating, UserStudioLike]{
		db:     db,
		column: "studio_id",
		newRating: func(userID, studioID uint, rating float64) *UserStudioRating {
			return &UserStudioRating{UserID: userID, StudioID: studioID, Rating: rating}
		},
		newLike: func(userID, studioID uint) *UserStudioLike {
			return &UserStudioLike{UserID: userID, StudioID: studioID}
		},
	}}
}

func (r *StudioInteractionRepositoryImpl) GetAllInteractions(userID, studioID uint) (*StudioInteractions, error) {
	result := &StudioInteractions{}
	rating, err := r.GetRating(userID, studioID)
	if err == nil {
		result.Rating = rating.Rating
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if result.Liked, err = r.IsLiked(userID, studioID); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *StudioInteractionRepositoryImpl) GetLikedStudioIDs(userID uint) ([]uint, error) {
	return r.likedIDs(userID)
}

// Ensure StudioInteractionRepositoryImpl implements StudioInteractionRepository
var _ StudioInteractionRepository = (*StudioInteractionRepositoryImpl)(nil)
