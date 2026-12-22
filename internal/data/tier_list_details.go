package data

import (
	"fmt"

	"github.com/lib/pq"
)

// TierItemDetails is what the page of a tier list shows of an item besides its card
// (docs/TIER_LISTS.md): never any file information. The stars and the like are the reader's own,
// those of its scene for a marker.
type TierItemDetails struct {
	ID    uint
	Stars float64
	Liked bool
	// Views, Studio and Actors (the first ones by name) are those of the scene, or of the scene
	// of a marker
	Views  int64
	Studio string
	Actors pq.StringArray `gorm:"type:text[]"`
	// SceneCount is the number of live scenes of an actor or studio
	SceneCount int64
}

// tierItemMaxActors is how many actors of a scene are named.
const tierItemMaxActors = 6

// ItemDetails returns the details of some items for a reader, by id, in one query. The caller
// gives only items the reader may see.
func (r *TierListRepositoryImpl) ItemDetails(userID uint, itemType string, ids []uint) (map[uint]TierItemDetails, error) {
	out := make(map[uint]TierItemDetails, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	const ofScene = `s.view_count AS views, COALESCE(st.name, '') AS studio, COALESCE(r.rating, 0) AS stars, l.id IS NOT NULL AS liked,
		ARRAY(SELECT a.name FROM scene_actors sa JOIN actors a ON a.id = sa.actor_id AND a.deleted_at IS NULL
			WHERE sa.scene_id = s.id ORDER BY a.name LIMIT @actors) AS actors`
	const joinScene = ` LEFT JOIN studios st ON st.id = s.studio_id AND st.deleted_at IS NULL
		LEFT JOIN user_scene_ratings r ON r.scene_id = s.id AND r.user_id = @user
		LEFT JOIN user_scene_likes l ON l.scene_id = s.id AND l.user_id = @user`
	const liveScene = `s.deleted_at IS NULL AND s.trashed_at IS NULL`
	var sql string
	switch itemType {
	case RankedScene:
		sql = `SELECT s.id, ` + ofScene + ` FROM scenes s` + joinScene + ` WHERE s.id = ANY(@ids)`
	case RankedMarker:
		sql = `SELECT x.id, ` + ofScene + ` FROM user_scene_markers x JOIN scenes s ON s.id = x.scene_id` + joinScene + ` WHERE x.id = ANY(@ids)`
	case RankedActor:
		sql = `SELECT x.id, COALESCE(r.rating, 0) AS stars, l.id IS NOT NULL AS liked,
				(SELECT COUNT(*) FROM scene_actors sa JOIN scenes s ON s.id = sa.scene_id WHERE sa.actor_id = x.id AND ` + liveScene + `) AS scene_count
			FROM actors x LEFT JOIN user_actor_ratings r ON r.actor_id = x.id AND r.user_id = @user
			LEFT JOIN user_actor_likes l ON l.actor_id = x.id AND l.user_id = @user WHERE x.id = ANY(@ids)`
	case RankedStudio:
		sql = `SELECT x.id, COALESCE(r.rating, 0) AS stars, l.id IS NOT NULL AS liked,
				(SELECT COUNT(*) FROM scenes s WHERE s.studio_id = x.id AND ` + liveScene + `) AS scene_count
			FROM studios x LEFT JOIN user_studio_ratings r ON r.studio_id = x.id AND r.user_id = @user
			LEFT JOIN user_studio_likes l ON l.studio_id = x.id AND l.user_id = @user WHERE x.id = ANY(@ids)`
	default:
		return nil, fmt.Errorf("unknown item type %q", itemType)
	}
	var rows []TierItemDetails
	if err := r.DB.Raw(sql, map[string]any{"user": userID, "ids": uintsToInt64Array(ids), "actors": tierItemMaxActors}).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to read the details of the tier list items: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}
