package data

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// entityInteractions stores the rating (rows R) and the like (rows L) a user gives to the
// entities of one kind, for the actor and studio interaction repositories. column is the
// foreign key to the entity in both tables.
type entityInteractions[R, L any] struct {
	db        *gorm.DB
	column    string
	newRating func(userID, entityID uint, rating float64) *R
	newLike   func(userID, entityID uint) *L
}

func (e *entityInteractions[R, L]) of(userID, entityID uint) *gorm.DB {
	return e.db.Where("user_id = ? AND "+e.column+" = ?", userID, entityID)
}

func (e *entityInteractions[R, L]) key() []clause.Column {
	return []clause.Column{{Name: "user_id"}, {Name: e.column}}
}

func (e *entityInteractions[R, L]) UpsertRating(userID, entityID uint, rating float64) error {
	return e.db.Clauses(clause.OnConflict{
		Columns:   e.key(),
		DoUpdates: clause.AssignmentColumns([]string{"rating", "updated_at"}),
	}).Create(e.newRating(userID, entityID, rating)).Error
}

func (e *entityInteractions[R, L]) DeleteRating(userID, entityID uint) error {
	return e.of(userID, entityID).Delete(new(R)).Error
}

func (e *entityInteractions[R, L]) GetRating(userID, entityID uint) (*R, error) {
	var rating R
	if err := e.of(userID, entityID).First(&rating).Error; err != nil {
		return nil, err
	}
	return &rating, nil
}

func (e *entityInteractions[R, L]) SetLike(userID, entityID uint) error {
	return e.db.Clauses(clause.OnConflict{Columns: e.key(), DoNothing: true}).Create(e.newLike(userID, entityID)).Error
}

func (e *entityInteractions[R, L]) DeleteLike(userID, entityID uint) error {
	return e.of(userID, entityID).Delete(new(L)).Error
}

func (e *entityInteractions[R, L]) IsLiked(userID, entityID uint) (bool, error) {
	var count int64
	if err := e.of(userID, entityID).Model(new(L)).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// likedIDs returns the entities the user likes.
func (e *entityInteractions[R, L]) likedIDs(userID uint) ([]uint, error) {
	var ids []uint
	if err := e.db.Model(new(L)).Where("user_id = ?", userID).Pluck(e.column, &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}
