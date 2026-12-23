package data

import (
	"fmt"

	"gorm.io/gorm"
)

const (
	// recentWatchesMaxScenes: past this many scenes, grouping the whole history is cheaper than
	// reading it from the newest watch
	recentWatchesMaxScenes = 1000
	// recentWatchesMaxRows bounds the newest watches read before grouping the whole history
	recentWatchesMaxRows = 8000
)

// recentWatches returns the latest watch of each of the first n scenes of the user, the most
// recently watched scene first (all of them when the user has fewer). It reads the history from
// its newest watch (idx_user_scene_watches_user_date) until n scenes are seen, instead of grouping
// all of it. where is an additional condition on user_scene_watches w. ok is false when the scenes
// were not found within the bounds: the caller then reads the whole history.
func recentWatches(db *gorm.DB, userID uint, n int, where string) (watches []UserSceneWatch, ok bool, err error) {
	return recentWatchesBy(db, "w.watched_at DESC, w.id DESC", userID, n, where)
}

// recentWatchesBy is recentWatches with the order of the watches made at the same time.
func recentWatchesBy(db *gorm.DB, order string, userID uint, n int, where string) (watches []UserSceneWatch, ok bool, err error) {
	if n <= 0 || n > recentWatchesMaxScenes {
		return nil, false, nil
	}
	if where != "" {
		where = " AND " + where
	}
	query := fmt.Sprintf(`
		SELECT id, user_id, scene_id, watched_at, watch_duration, last_position, completed, created_at, updated_at
		FROM user_scene_watches w WHERE w.user_id = ?%s
		ORDER BY %s LIMIT ?`, where, order)
	for rows := 2*n + 50; rows <= recentWatchesMaxRows; rows *= 4 {
		var page []UserSceneWatch
		if err := db.Raw(query, userID, rows).Scan(&page).Error; err != nil {
			return nil, false, err
		}
		seen := make(map[uint]struct{}, n)
		watches = make([]UserSceneWatch, 0, n)
		for _, w := range page {
			if _, dup := seen[w.SceneID]; dup {
				continue
			}
			seen[w.SceneID] = struct{}{}
			if watches = append(watches, w); len(watches) == n {
				return watches, true, nil
			}
		}
		if len(page) < rows {
			return watches, true, nil
		}
	}
	return nil, false, nil
}

// sceneIDsOfWatches returns the scene of each watch, in order.
func sceneIDsOfWatches(watches []UserSceneWatch) []uint {
	ids := make([]uint, len(watches))
	for i, w := range watches {
		ids[i] = w.SceneID
	}
	return ids
}
