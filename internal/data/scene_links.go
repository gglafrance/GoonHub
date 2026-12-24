package data

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func newSceneTag(sceneID, tagID uint) SceneTag { return SceneTag{SceneID: sceneID, TagID: tagID} }

func newSceneActor(sceneID, actorID uint) SceneActor {
	return SceneActor{SceneID: sceneID, ActorID: actorID}
}

// sceneLinkBatch bounds the links per INSERT: PostgreSQL takes at most 65535 parameters per
// statement, two per link.
const sceneLinkBatch = 10000

// sceneLinks links every scene to every entity (T is SceneTag or SceneActor).
func sceneLinks[T any](sceneIDs, entityIDs []uint, link func(sceneID, entityID uint) T) []T {
	links := make([]T, 0, len(sceneIDs)*len(entityIDs))
	for _, sceneID := range sceneIDs {
		for _, entityID := range entityIDs {
			links = append(links, link(sceneID, entityID))
		}
	}
	return links
}

// addSceneLinks links the scenes to the entities, skipping the existing links (all or nothing).
func addSceneLinks[T any](db *gorm.DB, sceneIDs, entityIDs []uint, link func(sceneID, entityID uint) T) error {
	if len(sceneIDs) == 0 || len(entityIDs) == 0 {
		return nil
	}
	links := sceneLinks(sceneIDs, entityIDs, link)
	return db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&links, sceneLinkBatch).Error
}

// replaceSceneLinks replaces all the links of the scenes by links to the entities, in one
// transaction.
func replaceSceneLinks[T any](db *gorm.DB, sceneIDs, entityIDs []uint, link func(sceneID, entityID uint) T) error {
	if len(sceneIDs) == 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("scene_id IN ?", sceneIDs).Delete(new(T)).Error; err != nil {
			return err
		}
		if len(entityIDs) == 0 {
			return nil
		}
		links := sceneLinks(sceneIDs, entityIDs, link)
		return tx.CreateInBatches(&links, sceneLinkBatch).Error
	})
}
