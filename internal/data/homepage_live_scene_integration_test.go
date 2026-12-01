package data

import (
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the live scene checks of the widget queries (idx_scenes_gone anti joins,
// idx_scenes_live counts, ID-first random picks), on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN): a soft deleted scene is excluded like a trashed one.
func TestHomepageLiveSceneChecks(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	userID := f.user.ID
	suffix := f.tags[0].Name[len("import-a-"):]
	root := "/import-test/" + suffix

	base := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	var scenes []*Scene
	for i, name := range []string{"a", "b", "c", "d", "deleted", "trashed"} {
		s := &Scene{Title: name, StoredPath: root + "/" + name + ".mp4", Duration: 30 + i, Height: 4320,
			ThumbnailPath: "t.webp", PreviewVideoPath: "p.mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		if err := db.Model(s).UpdateColumn("created_at", base.Add(time.Duration(i)*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
		scenes = append(scenes, s)
	}
	deleted, trashed := scenes[4], scenes[5]
	now := time.Now()
	if err := db.Model(deleted).UpdateColumn("deleted_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(trashed).UpdateColumn("trashed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	// Watches: deleted and trashed are the most recent ones, then d, c (b, a never watched)
	for i, s := range []*Scene{scenes[2], scenes[3], deleted, trashed} {
		if err := db.Create(&UserSceneWatch{UserID: userID, SceneID: s.ID, WatchedAt: now.Add(time.Duration(i-10) * time.Minute)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []*Scene{scenes[0], deleted, trashed} {
		if err := db.Create(&UserSceneLike{UserID: userID, SceneID: s.ID}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&UserSceneMarker{UserID: userID, SceneID: s.ID, Timestamp: 1, Label: "Live-" + suffix}).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		db.Where("user_id = ?", userID).Delete(&UserSceneWatch{})
		db.Where("user_id = ?", userID).Delete(&UserSceneLike{})
		db.Where("user_id = ?", userID).Delete(&UserSceneMarker{})
	})

	q := NewHomepageSceneQueries(db)
	folder := HomepageSceneFilter{Folder: root, MinHeight: 4320}

	t.Run("scene IDs count every match, not only the page", func(t *testing.T) {
		ids, total, err := q.SceneIDs(userID, folder, false, HomepageSceneOrderRandom, 2)
		if err != nil {
			t.Fatal(err)
		}
		if total != 4 || len(ids) != 2 {
			t.Fatalf("got %v (total %d), want 2 of 4", ids, total)
		}
		ids, total, err = q.SceneIDs(userID, folder, false, HomepageSceneOrderNewest, 3)
		if err != nil || total != 4 || len(ids) != 3 || ids[0] != scenes[3].ID || ids[1] != scenes[2].ID || ids[2] != scenes[1].ID {
			t.Fatalf("newest: got %v (total %d, err %v)", ids, total, err)
		}
		ids, total, err = q.SceneIDs(userID, folder, true, HomepageSceneOrderRandom, 0)
		if err != nil || total != 2 || len(ids) != 0 {
			t.Fatalf("count only: got %v (total %d, err %v)", ids, total, err)
		}
		ids, total, err = q.SceneIDs(userID, HomepageSceneFilter{Folder: root + "/none"}, false, HomepageSceneOrderRandom, 5)
		if err != nil || total != 0 || ids == nil || len(ids) != 0 {
			t.Fatalf("no match: got %v (total %d, err %v)", ids, total, err)
		}
	})

	t.Run("recently watched skips deleted and trashed scenes", func(t *testing.T) {
		ids, err := q.RecentlyWatchedSceneIDs(userID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) != 2 || ids[0] != scenes[3].ID || ids[1] != scenes[2].ID {
			t.Fatalf("got %v, want [d c]", ids)
		}
	})

	t.Run("rediscover keeps live liked scenes only", func(t *testing.T) {
		rows, err := q.RediscoverScenes(userID, RediscoverOptions{NotWatchedSince: now, IncludeLiked: true}, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].SceneID != scenes[0].ID || !rows[0].Liked || rows[0].Views != 0 || rows[0].LastWatched != nil {
			t.Fatalf("got %+v, want scene a only", rows)
		}
	})

	t.Run("display picks keep the source order and skip gone scenes", func(t *testing.T) {
		dq := NewDisplayWidgetQueries(db)
		liked, err := dq.SourceScenes(userID, WidgetSourceLiked, true, 10)
		if err != nil || len(liked) != 1 || liked[0].ID != scenes[0].ID {
			t.Fatalf("liked: got %v (err %v)", liked, err)
		}
		latest, err := dq.SourceScenes(userID, WidgetSourceLatest, false, 50)
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i < len(latest); i++ {
			if latest[i].CreatedAt.After(latest[i-1].CreatedAt) {
				t.Fatalf("latest not ordered by creation: %v then %v", latest[i-1].CreatedAt, latest[i].CreatedAt)
			}
		}
		for _, s := range latest {
			if s.ID == deleted.ID || s.ID == trashed.ID {
				t.Fatalf("latest lists gone scene %d", s.ID)
			}
		}
	})

	t.Run("markers of gone scenes are skipped", func(t *testing.T) {
		markers, err := ListWidgetMarkers(db, userID, WidgetMarkerQuery{Labels: []string{"Live-" + suffix}, Order: "random", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(markers) != 1 || markers[0].SceneID != scenes[0].ID || markers[0].SceneTitle != "a" {
			t.Fatalf("got %+v, want the marker of scene a", markers)
		}
	})
}
