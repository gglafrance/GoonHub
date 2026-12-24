package data

import (
	"errors"

	"gorm.io/gorm"
)

type ActorInteractionRepository interface {
	UpsertRating(userID, actorID uint, rating float64) error
	DeleteRating(userID, actorID uint) error
	GetRating(userID, actorID uint) (*UserActorRating, error)
	SetLike(userID, actorID uint) error
	DeleteLike(userID, actorID uint) error
	IsLiked(userID, actorID uint) (bool, error)
	GetAllInteractions(userID, actorID uint) (*ActorInteractions, error)
	GetLikedActorIDs(userID uint) ([]uint, error)
}

type ActorInteractionRepositoryImpl struct {
	entityInteractions[UserActorRating, UserActorLike]
}

func NewActorInteractionRepository(db *gorm.DB) *ActorInteractionRepositoryImpl {
	return &ActorInteractionRepositoryImpl{entityInteractions: entityInteractions[UserActorRating, UserActorLike]{
		db:     db,
		column: "actor_id",
		newRating: func(userID, actorID uint, rating float64) *UserActorRating {
			return &UserActorRating{UserID: userID, ActorID: actorID, Rating: rating}
		},
		newLike: func(userID, actorID uint) *UserActorLike {
			return &UserActorLike{UserID: userID, ActorID: actorID}
		},
	}}
}

func (r *ActorInteractionRepositoryImpl) GetAllInteractions(userID, actorID uint) (*ActorInteractions, error) {
	result := &ActorInteractions{}
	rating, err := r.GetRating(userID, actorID)
	if err == nil {
		result.Rating = rating.Rating
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if result.Liked, err = r.IsLiked(userID, actorID); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ActorInteractionRepositoryImpl) GetLikedActorIDs(userID uint) ([]uint, error) {
	return r.likedIDs(userID)
}

// Ensure ActorInteractionRepositoryImpl implements ActorInteractionRepository
var _ ActorInteractionRepository = (*ActorInteractionRepositoryImpl)(nil)
