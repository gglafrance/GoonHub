package data

import (
	"fmt"
	"testing"

	"github.com/lib/pq"
)

// Integration test of the alternative titles (names of deleted copies): a title is recorded
// once per scene, the same title can belong to two scenes, they are listed oldest first, one
// can be removed, and deleting the scene removes them (CASCADE). Runs on the disposable import
// test database (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestSceneAlternativeTitles(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	suffix := f.tags[0].Name[len("import-a-"):]
	repo := NewSceneCopyRepository(db)

	scenes := make([]*Scene, 2)
	for i := range scenes {
		scenes[i] = &Scene{Title: fmt.Sprintf("alt-%d-%s", i, suffix), Size: 1000,
			StoredPath: fmt.Sprintf("/alt-test/%s/scene-%d.mp4", suffix, i), Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(scenes[i]).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
	}
	a, b := scenes[0], scenes[1]
	t.Cleanup(func() { db.Unscoped().Delete(&Scene{}, []uint{a.ID, b.ID}) })

	id1, created, err := repo.RecordAlternativeTitle(a.ID, "Liam Moore - Baby I made you breakfast")
	if err != nil || !created || id1 == 0 {
		t.Fatalf("record: id %d created %v err %v", id1, created, err)
	}
	if id, created, err := repo.RecordAlternativeTitle(a.ID, "Liam Moore - Baby I made you breakfast"); err != nil || created || id != 0 {
		t.Fatalf("recording the same title again: id %d created %v err %v", id, created, err)
	}
	if _, created, err := repo.RecordAlternativeTitle(a.ID, "second name"); err != nil || !created {
		t.Fatalf("record a second title: %v %v", created, err)
	}
	if _, created, err := repo.RecordAlternativeTitle(b.ID, "second name"); err != nil || !created {
		t.Fatalf("the same title on another scene: %v %v", created, err)
	}

	list, err := repo.ListAlternativeTitles(a.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].Title != "Liam Moore - Baby I made you breakfast" || list[1].Title != "second name" || list[0].CreatedAt.IsZero() {
		t.Fatalf("titles of a: %+v", list)
	}
	if empty, err := repo.ListAlternativeTitles(0); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("a scene without titles must give an empty list: %v (%v)", empty, err)
	}

	byScene, err := repo.ListAlternativeTitlesOfScenes([]uint{a.ID, b.ID, 0})
	if err != nil {
		t.Fatalf("list of scenes: %v", err)
	}
	if len(byScene) != 2 || len(byScene[a.ID]) != 2 || len(byScene[b.ID]) != 1 || byScene[a.ID][0] != "Liam Moore - Baby I made you breakfast" {
		t.Fatalf("titles by scene: %v", byScene)
	}
	if none, err := repo.ListAlternativeTitlesOfScenes(nil); err != nil || len(none) != 0 {
		t.Fatalf("no scenes: %v %v", none, err)
	}

	if err := repo.DeleteAlternativeTitle(id1); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if list, _ := repo.ListAlternativeTitles(a.ID); len(list) != 1 || list[0].Title != "second name" {
		t.Fatalf("after delete: %+v", list)
	}

	// Permanently deleting a scene removes its titles
	if err := db.Unscoped().Delete(&Scene{}, a.ID).Error; err != nil {
		t.Fatalf("delete scene: %v", err)
	}
	var count int64
	db.Model(&SceneAlternativeTitle{}).Where("scene_id = ?", a.ID).Count(&count)
	if count != 0 {
		t.Fatalf("%d titles left after the scene was deleted", count)
	}
}
