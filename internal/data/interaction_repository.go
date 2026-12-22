package data

import (
	"time"

	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SceneInteractions holds all interaction data for a scene
type SceneInteractions struct {
	Rating      float64
	Liked       bool
	JizzedCount int
}

type InteractionRepository interface {
	UpsertRating(userID, sceneID uint, rating float64) error
	DeleteRating(userID, sceneID uint) error
	GetRating(userID, sceneID uint) (*UserSceneRating, error)
	GetRatingsBySceneIDs(userID uint, sceneIDs []uint) (map[uint]float64, error)
	SetLike(userID, sceneID uint) error
	DeleteLike(userID, sceneID uint) error
	IsLiked(userID, sceneID uint) (bool, error)
	// IncrementJizzed adds one to the jizz count and records a dated event (now).
	IncrementJizzed(userID, sceneID uint) (int, error)
	// IncrementJizzedBulk adds one O to each live scene of sceneIDs (neither trashed nor
	// deleted, deduplicated) in one transaction, every dated event at the same time `at`.
	// Returns the new counts of the scenes changed; the other scenes are left out.
	IncrementJizzedBulk(userID uint, sceneIDs []uint, at time.Time) (map[uint]int, error)
	// UndoJizzedBulk removes, in one transaction, the O of each scene of sceneIDs recorded at
	// exactly `at` (its dated event and one from the count, the row going at 0). Returns the
	// new counts of the scenes changed (0 when the row went).
	UndoJizzedBulk(userID uint, sceneIDs []uint, at time.Time) (map[uint]int, error)
	// GetJizzEvents returns the user's dated jizz events on a scene, most recent first.
	GetJizzEvents(userID, sceneID uint) ([]UserSceneJizzEvent, error)
	// GetLastJizzTimes returns, for the given scenes, the user's most recent jizz time.
	GetLastJizzTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error)
	// SetJizzedCount sets the exact jizzed count (not an increment). A count <= 0 removes the record.
	SetJizzedCount(userID, sceneID uint, count int) error
	GetJizzedCount(userID, sceneID uint) (int, error)
	GetAllInteractions(userID, sceneID uint) (*SceneInteractions, error)
	GetLikedSceneIDs(userID uint) ([]uint, error)
	GetRatedSceneIDs(userID uint, minRating, maxRating float64) ([]uint, error)
	GetJizzedSceneIDs(userID uint, minCount, maxCount int) ([]uint, error)
	// GetWatchedSceneIDs returns the scenes the user has watched at least once.
	GetWatchedSceneIDs(userID uint) ([]uint, error)
	// GetMarkedSceneIDs returns the scenes on which the user sees markers (own or shared).
	GetMarkedSceneIDs(userID uint) ([]uint, error)
	GetLikesBySceneIDs(userID uint, sceneIDs []uint) (map[uint]bool, error)
	GetJizzCountsBySceneIDs(userID uint, sceneIDs []uint) (map[uint]int, error)
	// GetWatchedBySceneIDs returns the scenes of sceneIDs the user watched to the end at least once
	GetWatchedBySceneIDs(userID uint, sceneIDs []uint) (map[uint]bool, error)
	// GetLikeTimes returns, for the scenes of sceneIDs the user liked, when they liked them.
	GetLikeTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error)
	// GetWatchStats returns, for the scenes of sceneIDs the user watched, their views and last
	// watch.
	GetWatchStats(userID uint, sceneIDs []uint) (map[uint]SceneWatchStat, error)
	// The same sort keys for every scene the user has the interaction on (no scene list): one
	// query on the user's rows instead of long IN lists when most of the library is asked.
	GetUserRatings(userID uint) (map[uint]float64, error)
	GetUserLastJizzTimes(userID uint) (map[uint]time.Time, error)
	GetUserJizzCounts(userID uint) (map[uint]int, error)
	GetUserLikeTimes(userID uint) (map[uint]time.Time, error)
	GetUserWatchStats(userID uint) (map[uint]SceneWatchStat, error)

	// Reassignment methods (for duplicate resolution)
	ReassignInteractionsToScene(fromSceneID, toSceneID uint) error
}

type InteractionRepositoryImpl struct {
	DB *gorm.DB
}

func NewInteractionRepository(db *gorm.DB) *InteractionRepositoryImpl {
	return &InteractionRepositoryImpl{DB: db}
}

func (r *InteractionRepositoryImpl) UpsertRating(userID, sceneID uint, rating float64) error {
	record := UserSceneRating{
		UserID:  userID,
		SceneID: sceneID,
		Rating:  rating,
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "scene_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"rating", "updated_at"}),
	}).Create(&record).Error
}

func (r *InteractionRepositoryImpl) DeleteRating(userID, sceneID uint) error {
	return r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).Delete(&UserSceneRating{}).Error
}

func (r *InteractionRepositoryImpl) GetRating(userID, sceneID uint) (*UserSceneRating, error) {
	var rating UserSceneRating
	err := r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).First(&rating).Error
	if err != nil {
		return nil, err
	}
	return &rating, nil
}

func (r *InteractionRepositoryImpl) GetRatingsBySceneIDs(userID uint, sceneIDs []uint) (map[uint]float64, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]float64), nil
	}
	return r.ratings(userID, sceneIDs)
}

func (r *InteractionRepositoryImpl) SetLike(userID, sceneID uint) error {
	like := UserSceneLike{
		UserID:  userID,
		SceneID: sceneID,
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "scene_id"}},
		DoNothing: true,
	}).Create(&like).Error
}

func (r *InteractionRepositoryImpl) DeleteLike(userID, sceneID uint) error {
	return r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).Delete(&UserSceneLike{}).Error
}

func (r *InteractionRepositoryImpl) IsLiked(userID, sceneID uint) (bool, error) {
	var count int64
	err := r.DB.Model(&UserSceneLike{}).Where("user_id = ? AND scene_id = ?", userID, sceneID).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *InteractionRepositoryImpl) IncrementJizzed(userID, sceneID uint) (int, error) {
	var count int
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		record := UserSceneJizzed{
			UserID:  userID,
			SceneID: sceneID,
			Count:   1,
		}
		result := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "scene_id"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"count":      gorm.Expr("user_scene_jizzed.count + 1"),
				"updated_at": gorm.Expr("NOW()"),
			}),
		}).Create(&record)
		if result.Error != nil {
			return result.Error
		}
		event := UserSceneJizzEvent{UserID: userID, SceneID: sceneID, JizzedAt: time.Now().UTC()}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&event).Error; err != nil {
			return err
		}

		// Fetch the current count
		var updated UserSceneJizzed
		if err := tx.Where("user_id = ? AND scene_id = ?", userID, sceneID).First(&updated).Error; err != nil {
			return err
		}
		count = updated.Count
		return nil
	})
	return count, err
}

func (r *InteractionRepositoryImpl) IncrementJizzedBulk(userID uint, sceneIDs []uint, at time.Time) (map[uint]int, error) {
	counts := map[uint]int{}
	ids := uniqueUints(sceneIDs)
	if len(ids) == 0 {
		return counts, nil
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		// The live scenes, kept so (no trash nor deletion) until the end of the transaction
		var live []uint
		if err := tx.Raw(`SELECT id FROM scenes WHERE id IN ? AND deleted_at IS NULL AND trashed_at IS NULL
			ORDER BY id FOR SHARE`, ids).Scan(&live).Error; err != nil {
			return err
		}
		if len(live) == 0 {
			return nil
		}
		records := make([]UserSceneJizzed, len(live))
		events := make([]UserSceneJizzEvent, len(live))
		for i, id := range live {
			records[i] = UserSceneJizzed{UserID: userID, SceneID: id, Count: 1}
			events[i] = UserSceneJizzEvent{UserID: userID, SceneID: id, JizzedAt: at}
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "scene_id"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"count":      gorm.Expr("user_scene_jizzed.count + 1"),
				"updated_at": gorm.Expr("NOW()"),
			}),
		}).Create(&records).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&events).Error; err != nil {
			return err
		}
		var rows []UserSceneJizzed
		if err := tx.Where("user_id = ? AND scene_id IN ?", userID, live).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			counts[row.SceneID] = row.Count
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

func (r *InteractionRepositoryImpl) UndoJizzedBulk(userID uint, sceneIDs []uint, at time.Time) (map[uint]int, error) {
	counts := map[uint]int{}
	ids := uniqueUints(sceneIDs)
	if len(ids) == 0 {
		return counts, nil
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var removed []uint
		if err := tx.Raw(`DELETE FROM user_scene_jizz_events
			WHERE user_id = ? AND scene_id IN ? AND jizzed_at = ? RETURNING scene_id`,
			userID, ids, at).Scan(&removed).Error; err != nil {
			return err
		}
		removed = uniqueUints(removed)
		if len(removed) == 0 {
			return nil
		}
		if err := tx.Exec(`UPDATE user_scene_jizzed SET count = count - 1, updated_at = NOW()
			WHERE user_id = ? AND scene_id IN ?`, userID, removed).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND scene_id IN ? AND count <= 0", userID, removed).
			Delete(&UserSceneJizzed{}).Error; err != nil {
			return err
		}
		for _, id := range removed {
			counts[id] = 0
		}
		var rows []UserSceneJizzed
		if err := tx.Where("user_id = ? AND scene_id IN ?", userID, removed).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			counts[row.SceneID] = row.Count
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

func (r *InteractionRepositoryImpl) GetJizzEvents(userID, sceneID uint) ([]UserSceneJizzEvent, error) {
	var events []UserSceneJizzEvent
	err := r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).
		Order("jizzed_at DESC").
		Find(&events).Error
	return events, err
}

func (r *InteractionRepositoryImpl) GetLastJizzTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]time.Time), nil
	}
	return r.lastJizzTimes(userID, sceneIDs)
}

func (r *InteractionRepositoryImpl) SetJizzedCount(userID, sceneID uint, count int) error {
	if count <= 0 {
		return r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).Delete(&UserSceneJizzed{}).Error
	}
	record := UserSceneJizzed{
		UserID:  userID,
		SceneID: sceneID,
		Count:   count,
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "scene_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"count":      count,
			"updated_at": gorm.Expr("NOW()"),
		}),
	}).Create(&record).Error
}

func (r *InteractionRepositoryImpl) GetJizzedCount(userID, sceneID uint) (int, error) {
	var record UserSceneJizzed
	err := r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, err
	}
	return record.Count, nil
}

func (r *InteractionRepositoryImpl) GetAllInteractions(userID, sceneID uint) (*SceneInteractions, error) {
	result := &SceneInteractions{}

	// Get rating
	var rating UserSceneRating
	err := r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).First(&rating).Error
	if err == nil {
		result.Rating = rating.Rating
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// Check if liked
	var likeCount int64
	err = r.DB.Model(&UserSceneLike{}).Where("user_id = ? AND scene_id = ?", userID, sceneID).Count(&likeCount).Error
	if err != nil {
		return nil, err
	}
	result.Liked = likeCount > 0

	// Get jizzed count
	var jizzed UserSceneJizzed
	err = r.DB.Where("user_id = ? AND scene_id = ?", userID, sceneID).First(&jizzed).Error
	if err == nil {
		result.JizzedCount = jizzed.Count
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return result, nil
}

// Ensure gorm.ErrRecordNotFound is accessible for callers
func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func (r *InteractionRepositoryImpl) GetLikedSceneIDs(userID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.Model(&UserSceneLike{}).
		Where("user_id = ?", userID).
		Pluck("scene_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *InteractionRepositoryImpl) GetRatedSceneIDs(userID uint, minRating, maxRating float64) ([]uint, error) {
	var ids []uint
	query := r.DB.Model(&UserSceneRating{}).Where("user_id = ?", userID)

	if minRating > 0 {
		query = query.Where("rating >= ?", minRating)
	}
	if maxRating > 0 {
		query = query.Where("rating <= ?", maxRating)
	}

	err := query.Pluck("scene_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *InteractionRepositoryImpl) GetJizzedSceneIDs(userID uint, minCount, maxCount int) ([]uint, error) {
	var ids []uint
	query := r.DB.Model(&UserSceneJizzed{}).Where("user_id = ?", userID)

	if minCount > 0 {
		query = query.Where("count >= ?", minCount)
	}
	if maxCount > 0 {
		query = query.Where("count <= ?", maxCount)
	}

	err := query.Pluck("scene_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *InteractionRepositoryImpl) GetWatchedSceneIDs(userID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.Raw("SELECT DISTINCT scene_id FROM user_scene_watches WHERE user_id = ?", userID).
		Scan(&ids).Error
	return ids, err
}

func (r *InteractionRepositoryImpl) GetMarkedSceneIDs(userID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.Raw("SELECT DISTINCT scene_id FROM user_scene_markers WHERE "+VisibleMarkersSQL(""), userID).
		Scan(&ids).Error
	return ids, err
}

func (r *InteractionRepositoryImpl) GetLikesBySceneIDs(userID uint, sceneIDs []uint) (map[uint]bool, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]bool), nil
	}

	var likes []UserSceneLike
	err := r.DB.Where("user_id = ? AND scene_id IN ?", userID, sceneIDs).Find(&likes).Error
	if err != nil {
		return nil, err
	}

	result := make(map[uint]bool)
	for _, l := range likes {
		result[l.SceneID] = true
	}
	return result, nil
}

func (r *InteractionRepositoryImpl) GetWatchedBySceneIDs(userID uint, sceneIDs []uint) (map[uint]bool, error) {
	result := make(map[uint]bool)
	if len(sceneIDs) == 0 {
		return result, nil
	}
	var ids []uint
	err := r.DB.Model(&UserSceneWatch{}).
		Where("user_id = ? AND scene_id IN ? AND completed", userID, sceneIDs).
		Distinct("scene_id").
		Pluck("scene_id", &ids).Error
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		result[id] = true
	}
	return result, nil
}

func (r *InteractionRepositoryImpl) GetJizzCountsBySceneIDs(userID uint, sceneIDs []uint) (map[uint]int, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]int), nil
	}
	return r.jizzCounts(userID, sceneIDs)
}

// ReassignInteractionsToScene moves user interactions (ratings, likes, O, duels, tier list
// entries) from one scene to another.
// For each interaction table, it inserts records that don't already exist on the
// target scene, then deletes the originals from the source scene.
func (r *InteractionRepositoryImpl) ReassignInteractionsToScene(fromSceneID, toSceneID uint) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		// Ratings: copy where user doesn't already have a rating on the target
		if err := tx.Exec(`
			INSERT INTO user_scene_ratings (user_id, scene_id, rating, created_at, updated_at)
			SELECT user_id, ?, rating, created_at, updated_at
			FROM user_scene_ratings
			WHERE scene_id = ?
			AND user_id NOT IN (SELECT user_id FROM user_scene_ratings WHERE scene_id = ?)
		`, toSceneID, fromSceneID, toSceneID).Error; err != nil {
			return err
		}
		if err := tx.Where("scene_id = ?", fromSceneID).Delete(&UserSceneRating{}).Error; err != nil {
			return err
		}

		// Likes: copy where user doesn't already have a like on the target
		if err := tx.Exec(`
			INSERT INTO user_scene_likes (user_id, scene_id, created_at)
			SELECT user_id, ?, created_at
			FROM user_scene_likes
			WHERE scene_id = ?
			AND user_id NOT IN (SELECT user_id FROM user_scene_likes WHERE scene_id = ?)
		`, toSceneID, fromSceneID, toSceneID).Error; err != nil {
			return err
		}
		if err := tx.Where("scene_id = ?", fromSceneID).Delete(&UserSceneLike{}).Error; err != nil {
			return err
		}

		// Jizzed: copy where user doesn't already have a jizz count on the target
		if err := tx.Exec(`
			INSERT INTO user_scene_jizzed (user_id, scene_id, count, created_at, updated_at)
			SELECT user_id, ?, count, created_at, updated_at
			FROM user_scene_jizzed
			WHERE scene_id = ?
			AND user_id NOT IN (SELECT user_id FROM user_scene_jizzed WHERE scene_id = ?)
		`, toSceneID, fromSceneID, toSceneID).Error; err != nil {
			return err
		}
		// Dated jizz events move to the target scene (duplicates of the same instant are dropped)
		if err := tx.Exec(`
			INSERT INTO user_scene_jizz_events (user_id, scene_id, jizzed_at, created_at)
			SELECT user_id, ?, jizzed_at, created_at
			FROM user_scene_jizz_events
			WHERE scene_id = ?
			ON CONFLICT (user_id, scene_id, jizzed_at) DO NOTHING
		`, toSceneID, fromSceneID).Error; err != nil {
			return err
		}
		if err := tx.Where("scene_id = ?", fromSceneID).Delete(&UserSceneJizzEvent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("scene_id = ?", fromSceneID).Delete(&UserSceneJizzed{}).Error; err != nil {
			return err
		}

		// Duels, hidden items and tier lists (docs/DUELS.md)
		return mergeRankedItem(tx, RankedScene, fromSceneID, toSceneID)
	})
}

// Ensure InteractionRepositoryImpl implements InteractionRepository
var _ InteractionRepository = (*InteractionRepositoryImpl)(nil)
