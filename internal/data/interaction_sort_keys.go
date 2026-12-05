package data

import "time"

// Keys of the user-specific scene sorts of the search (core/search_service.go and
// core/search_user_sorts.go): the user's rating, o count and last o of each scene, when they
// liked it, and how many times and when last they watched it. Each is read either for a list of
// scenes (the Get*BySceneIDs / GetLastJizzTimes / GetLikeTimes / GetWatchStats methods) or for
// every scene of the user (the GetUser* methods), with the same query and the same values.

// SceneWatchStat is a user's views of a scene and the date of the last one.
type SceneWatchStat struct {
	SceneID uint      `gorm:"column:scene_id"`
	Count   int64     `gorm:"column:views"`
	Last    time.Time `gorm:"column:last_watched"`
}

// sceneScope restricts a query on a user's interaction rows to sceneIDs (nil: all the user's
// scenes).
func sceneScope(sceneIDs []uint) (string, []interface{}) {
	if sceneIDs == nil {
		return "", nil
	}
	return " AND scene_id IN ?", []interface{}{sceneIDs}
}

func (r *InteractionRepositoryImpl) ratings(userID uint, sceneIDs []uint) (map[uint]float64, error) {
	q := r.DB.Where("user_id = ?", userID)
	if sceneIDs != nil {
		q = q.Where("scene_id IN ?", sceneIDs)
	}
	var ratings []UserSceneRating
	if err := q.Find(&ratings).Error; err != nil {
		return nil, err
	}
	result := make(map[uint]float64, len(ratings))
	for _, rating := range ratings {
		result[rating.SceneID] = rating.Rating
	}
	return result, nil
}

func (r *InteractionRepositoryImpl) jizzCounts(userID uint, sceneIDs []uint) (map[uint]int, error) {
	q := r.DB.Where("user_id = ?", userID)
	if sceneIDs != nil {
		q = q.Where("scene_id IN ?", sceneIDs)
	}
	var records []UserSceneJizzed
	if err := q.Find(&records).Error; err != nil {
		return nil, err
	}
	result := make(map[uint]int, len(records))
	for _, j := range records {
		result[j.SceneID] = j.Count
	}
	return result, nil
}

func (r *InteractionRepositoryImpl) lastJizzTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error) {
	type row struct {
		SceneID  uint
		LastJizz time.Time
	}
	scope, args := sceneScope(sceneIDs)
	var rows []row
	err := r.DB.Raw(`
		SELECT scene_id, MAX(jizzed_at) AS last_jizz
		FROM user_scene_jizz_events
		WHERE user_id = ?`+scope+`
		GROUP BY scene_id`, append([]interface{}{userID}, args...)...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[uint]time.Time, len(rows))
	for _, row := range rows {
		result[row.SceneID] = row.LastJizz
	}
	return result, nil
}

func (r *InteractionRepositoryImpl) likeTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error) {
	scope, args := sceneScope(sceneIDs)
	var rows []struct {
		SceneID uint      `gorm:"column:scene_id"`
		At      time.Time `gorm:"column:at"`
	}
	if err := r.DB.Raw(`SELECT scene_id, created_at AS at FROM user_scene_likes WHERE user_id = ?`+scope,
		append([]interface{}{userID}, args...)...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uint]time.Time, len(rows))
	for _, row := range rows {
		out[row.SceneID] = row.At
	}
	return out, nil
}

func (r *InteractionRepositoryImpl) watchStats(userID uint, sceneIDs []uint) (map[uint]SceneWatchStat, error) {
	scope, args := sceneScope(sceneIDs)
	var rows []SceneWatchStat
	if err := r.DB.Raw(`SELECT scene_id, COUNT(*) AS views, MAX(watched_at) AS last_watched FROM user_scene_watches
		WHERE user_id = ?`+scope+` GROUP BY scene_id`, append([]interface{}{userID}, args...)...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uint]SceneWatchStat, len(rows))
	for _, row := range rows {
		out[row.SceneID] = row
	}
	return out, nil
}

func (r *InteractionRepositoryImpl) GetLikeTimes(userID uint, sceneIDs []uint) (map[uint]time.Time, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]time.Time), nil
	}
	return r.likeTimes(userID, sceneIDs)
}

func (r *InteractionRepositoryImpl) GetWatchStats(userID uint, sceneIDs []uint) (map[uint]SceneWatchStat, error) {
	if len(sceneIDs) == 0 {
		return make(map[uint]SceneWatchStat), nil
	}
	return r.watchStats(userID, sceneIDs)
}

func (r *InteractionRepositoryImpl) GetUserRatings(userID uint) (map[uint]float64, error) {
	return r.ratings(userID, nil)
}

func (r *InteractionRepositoryImpl) GetUserJizzCounts(userID uint) (map[uint]int, error) {
	return r.jizzCounts(userID, nil)
}

func (r *InteractionRepositoryImpl) GetUserLastJizzTimes(userID uint) (map[uint]time.Time, error) {
	return r.lastJizzTimes(userID, nil)
}

func (r *InteractionRepositoryImpl) GetUserLikeTimes(userID uint) (map[uint]time.Time, error) {
	return r.likeTimes(userID, nil)
}

func (r *InteractionRepositoryImpl) GetUserWatchStats(userID uint) (map[uint]SceneWatchStat, error) {
	return r.watchStats(userID, nil)
}
