package data

import (
	"time"

	"github.com/lib/pq"
)

// SceneAlternativeTitle is the name of the file of a deleted copy of a scene (file name
// without its extension). It is recorded right before the copy's file is deleted, so that the
// information of the name is never lost.
type SceneAlternativeTitle struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	SceneID   uint      `gorm:"not null" json:"scene_id"`
	Title     string    `gorm:"not null" json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

func (SceneAlternativeTitle) TableName() string {
	return "scene_alternative_titles"
}

// RecordAlternativeTitle adds a title to a scene. created is false when the scene already had
// that title (the existing row is left as it is, id is then 0).
func (r *SceneCopyRepositoryImpl) RecordAlternativeTitle(sceneID uint, title string) (id uint, created bool, err error) {
	var ids []uint
	if err := r.DB.Raw(`INSERT INTO scene_alternative_titles (scene_id, title) VALUES (?, ?)
		ON CONFLICT (scene_id, title) DO NOTHING RETURNING id`, sceneID, title).Scan(&ids).Error; err != nil {
		return 0, false, err
	}
	if len(ids) == 0 {
		return 0, false, nil
	}
	return ids[0], true, nil
}

// DeleteAlternativeTitle removes one alternative title.
func (r *SceneCopyRepositoryImpl) DeleteAlternativeTitle(id uint) error {
	return r.DB.Delete(&SceneAlternativeTitle{}, id).Error
}

// ListAlternativeTitles returns the alternative titles of a scene, oldest first.
func (r *SceneCopyRepositoryImpl) ListAlternativeTitles(sceneID uint) ([]SceneAlternativeTitle, error) {
	titles := []SceneAlternativeTitle{}
	if err := r.DB.Where("scene_id = ?", sceneID).Order("created_at, id").Find(&titles).Error; err != nil {
		return nil, err
	}
	return titles, nil
}

// ListAlternativeTitlesOfScenes returns the alternative titles of the given scenes, by scene
// (scenes without any are absent from the map).
func (r *SceneCopyRepositoryImpl) ListAlternativeTitlesOfScenes(sceneIDs []uint) (map[uint][]string, error) {
	out := make(map[uint][]string)
	if len(sceneIDs) == 0 {
		return out, nil
	}
	ids := make([]int64, len(sceneIDs))
	for i, id := range sceneIDs {
		ids[i] = int64(id)
	}
	var rows []SceneAlternativeTitle
	if err := r.DB.Where("scene_id = ANY(?)", pq.Array(ids)).Order("scene_id, created_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.SceneID] = append(out[row.SceneID], row.Title)
	}
	return out, nil
}
