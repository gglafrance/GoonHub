package data

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the list and filter queries counting or listing values over the scenes
// (filters, actors, tags, explorer, markers), on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN). The database may hold other rows, so only the fixture's
// rows are checked. The fixture mixes live, trashed and deleted scenes: the counts must skip
// the deleted scenes everywhere, and the trashed ones where the query did before.
func TestListingAggregatesQueries(t *testing.T) {
	db := importTestDB(t)
	suffix := uuid.NewString()[:8]
	base := "/listing-test/" + suffix
	storage := StoragePath{Name: "listing " + suffix, Path: base + "/lib"}
	if err := db.Create(&storage).Error; err != nil {
		t.Fatalf("create storage path: %v", err)
	}
	user := User{Username: "listing-test-" + suffix, Password: "x", Role: "admin"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	gender := "g-" + suffix
	actors := map[string]*Actor{}
	for _, key := range []string{"live", "dead", "trashed", "none"} {
		a := &Actor{Name: "listing-" + key + "-" + suffix, Gender: gender}
		if err := db.Create(a).Error; err != nil {
			t.Fatalf("create actor: %v", err)
		}
		actors[key] = a
	}
	tags := map[string]*Tag{}
	for _, key := range []string{"live", "dead"} {
		tag := &Tag{Name: "listing-" + key + "-" + suffix, Color: "#FFFFFF"}
		if err := db.Create(tag).Error; err != nil {
			t.Fatalf("create tag: %v", err)
		}
		tags[key] = tag
	}
	t.Cleanup(func() {
		for _, err := range []error{
			db.Where("user_id = ?", user.ID).Delete(&UserSceneMarker{}).Error,
			db.Unscoped().Where("stored_path LIKE ?", base+"/%").Delete(&Scene{}).Error,
			db.Unscoped().Where("gender = ?", gender).Delete(&Actor{}).Error,
			db.Where("name LIKE ?", "listing-%-"+suffix).Delete(&Tag{}).Error,
			db.Delete(&storage).Error,
			db.Delete(&user).Error,
		} {
			if err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	liveStudio, deadStudio := "listing-live-studio-"+suffix, "listing-dead-studio-"+suffix
	spID := storage.ID
	scene := func(rel, title, studio string, duration int, size int64) *Scene {
		t.Helper()
		s := &Scene{Title: title, StoredPath: storage.Path + "/" + rel, Studio: studio, Duration: duration, Size: size,
			StoragePathID: &spID, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	liveB := scene("b.mp4", "listing-"+suffix+" B", liveStudio, 10, 100)
	liveA := scene("a.mp4", "listing-"+suffix+" A", "", 20, 200)
	subX := scene("sub1/x.mp4", "listing-"+suffix+" X", "", 30, 300)
	scene("sub1/deeper/y.mp4", "listing-"+suffix+" Y", "", 40, 400)
	scene("Sub2/z.mp4", "listing-"+suffix+" Z", "", 50, 500)
	trashed := scene("t.mp4", "listing-"+suffix+" T", "", 1, 1)
	trashedSub := scene("sub1/t2.mp4", "listing-"+suffix+" T2", "", 1, 1)
	deleted := scene("d.mp4", "listing-"+suffix+" D", deadStudio, 1, 1)
	deletedSub := scene("sub1/d2.mp4", "listing-"+suffix+" D2", "", 1, 1)
	now := time.Now()
	if err := db.Model(&Scene{}).Where("id IN ?", []uint{trashed.ID, trashedSub.ID}).Update("trashed_at", &now).Error; err != nil {
		t.Fatalf("trash scenes: %v", err)
	}
	if err := db.Delete(&Scene{}, []uint{deleted.ID, deletedSub.ID}).Error; err != nil {
		t.Fatalf("delete scenes: %v", err)
	}
	for _, sa := range []SceneActor{
		{SceneID: liveB.ID, ActorID: actors["live"].ID}, {SceneID: deleted.ID, ActorID: actors["live"].ID},
		{SceneID: deleted.ID, ActorID: actors["dead"].ID},
		{SceneID: trashed.ID, ActorID: actors["trashed"].ID},
	} {
		if err := db.Create(&sa).Error; err != nil {
			t.Fatalf("scene actor: %v", err)
		}
	}
	for _, st := range []SceneTag{
		{SceneID: liveB.ID, TagID: tags["live"].ID}, {SceneID: trashed.ID, TagID: tags["live"].ID}, {SceneID: deleted.ID, TagID: tags["live"].ID},
		{SceneID: deleted.ID, TagID: tags["dead"].ID},
	} {
		if err := db.Create(&st).Error; err != nil {
			t.Fatalf("scene tag: %v", err)
		}
	}

	sceneRepo := NewSceneRepository(db)
	t.Run("distinct studios skip deleted scenes", func(t *testing.T) {
		got, err := sceneRepo.GetDistinctStudios()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got, liveStudio) || slices.Contains(got, deadStudio) || slices.Contains(got, "") || !slices.IsSorted(got) {
			t.Fatalf("unexpected studios: %v", got)
		}
	})
	t.Run("distinct actors have a scene that is not deleted", func(t *testing.T) {
		got, err := sceneRepo.GetDistinctActors()
		if err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]bool{"live": true, "trashed": true, "dead": false, "none": false} {
			if slices.Contains(got, actors[key].Name) != want {
				t.Errorf("actor %s listed = %v, want %v", key, !want, want)
			}
		}
	})

	t.Run("actor list counts the scenes that are not deleted", func(t *testing.T) {
		repo := NewActorRepository(db)
		want := map[string]int64{"live": 1, "dead": 0, "trashed": 1, "none": 0}
		for _, sort := range []string{"name_asc", "name_desc", "scene_count_asc", "scene_count_desc", "created_at_desc"} {
			got, total, err := repo.List(1, 10, sort, []string{gender})
			if err != nil {
				t.Fatal(err)
			}
			if total != 4 || len(got) != 4 {
				t.Fatalf("%s: got %d actors, total %d", sort, len(got), total)
			}
			for _, a := range got {
				key := a.Name[len("listing-") : len(a.Name)-len(suffix)-1]
				if a.SceneCount != want[key] {
					t.Errorf("%s: actor %s count %d, want %d", sort, key, a.SceneCount, want[key])
				}
			}
			if sort == "name_asc" && (got[0].Name != actors["dead"].Name || got[3].Name != actors["trashed"].Name) {
				t.Errorf("name_asc order: %s .. %s", got[0].Name, got[3].Name)
			}
			if sort == "scene_count_desc" && got[0].SceneCount != 1 {
				t.Errorf("scene_count_desc starts with %d", got[0].SceneCount)
			}
		}
		page, _, err := repo.List(2, 3, "name_asc", []string{gender})
		if err != nil {
			t.Fatal(err)
		}
		if len(page) != 1 || page[0].Name != actors["trashed"].Name || page[0].SceneCount != 1 {
			t.Fatalf("second page: %+v", page)
		}
	})

	t.Run("tag counts skip deleted scenes", func(t *testing.T) {
		got, err := NewTagRepository(db).ListWithCounts()
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int64{}
		for _, tag := range got {
			counts[tag.Name] = tag.SceneCount
		}
		if c, ok := counts[tags["live"].Name]; !ok || c != 2 {
			t.Errorf("live tag count %d (listed %v), want 2", c, ok)
		}
		if c, ok := counts[tags["dead"].Name]; !ok || c != 0 {
			t.Errorf("dead tag count %d (listed %v), want 0", c, ok)
		}
	})

	explorer := NewExplorerRepository(db)
	t.Run("storage path counts skip trashed and deleted scenes", func(t *testing.T) {
		got, err := explorer.GetStoragePathsWithCounts()
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(got, func(p StoragePathWithCount) bool { return p.ID == storage.ID })
		if i < 0 || got[i].SceneCount != 5 {
			t.Fatalf("storage path counts: %+v", got)
		}
		count, err := explorer.GetSceneCountByStoragePath(storage.ID)
		if err != nil || count != 5 {
			t.Fatalf("GetSceneCountByStoragePath = %d, %v", count, err)
		}
	})
	t.Run("folder scenes are the direct live children, paginated by title", func(t *testing.T) {
		var titles []string
		for page := 1; page <= 3; page++ {
			got, total, err := explorer.GetScenesByFolder(storage.ID, "/", page, 1)
			if err != nil {
				t.Fatal(err)
			}
			if total != 2 {
				t.Fatalf("root total %d, want 2", total)
			}
			for _, s := range got {
				titles = append(titles, s.Title)
			}
		}
		if !slices.Equal(titles, []string{liveA.Title, liveB.Title}) {
			t.Fatalf("root scenes %v", titles)
		}
		got, total, err := explorer.GetScenesByFolder(storage.ID, "sub1", 1, 10)
		if err != nil || total != 1 || len(got) != 1 || got[0].ID != subX.ID {
			t.Fatalf("sub1 scenes %+v, total %d, %v", got, total, err)
		}
		got, total, err = explorer.GetScenesByFolder(storage.ID, "missing", 1, 10)
		if err != nil || total != 0 || len(got) != 0 {
			t.Fatalf("missing folder scenes %+v, total %d, %v", got, total, err)
		}
		ids, err := explorer.GetSceneIDsByFolder(storage.ID, "sub1", true)
		if err != nil || len(ids) != 2 {
			t.Fatalf("recursive sub1 ids %v, %v", ids, err)
		}
	})
	t.Run("subfolders aggregate the live scenes below them", func(t *testing.T) {
		got, err := explorer.GetSubfolders(storage.ID, "/")
		if err != nil {
			t.Fatal(err)
		}
		want := []FolderInfo{
			{Name: "sub1", Path: "sub1", SceneCount: 2, TotalDuration: 70, TotalSize: 700},
			{Name: "Sub2", Path: "Sub2", SceneCount: 1, TotalDuration: 50, TotalSize: 500},
		}
		if !slices.Equal(got, want) {
			t.Fatalf("subfolders %+v, want %+v", got, want)
		}
		got, err = explorer.GetSubfolders(storage.ID, "sub1")
		if err != nil || len(got) != 1 || got[0].Name != "deeper" || got[0].Path != "sub1/deeper" || got[0].SceneCount != 1 {
			t.Fatalf("sub1 subfolders %+v, %v", got, err)
		}
	})

	t.Run("marker listings carry the scene title", func(t *testing.T) {
		for _, m := range []*UserSceneMarker{
			{UserID: user.ID, SceneID: liveB.ID, Timestamp: 1, Label: "listing-label", Color: "#FFFFFF"},
			{UserID: user.ID, SceneID: trashed.ID, Timestamp: 2, Label: "listing-label", Color: "#FFFFFF"},
			{UserID: user.ID, SceneID: deleted.ID, Timestamp: 3, Label: "listing-label", Color: "#FFFFFF"},
		} {
			if err := db.Create(m).Error; err != nil {
				t.Fatalf("create marker: %v", err)
			}
		}
		repo := NewMarkerRepository(db)
		all, total, err := repo.GetAllMarkersForUser(user.ID, 0, 10, MarkerListOptions{SortBy: "recent", Query: "listing-" + suffix})
		if err != nil {
			t.Fatal(err)
		}
		if total != 3 || len(all) != 3 || all[0].SceneTitle != deleted.Title || all[2].SceneTitle != liveB.Title {
			t.Fatalf("all markers %+v, total %d", all, total)
		}
		live, total, err := repo.GetAllMarkersForUser(user.ID, 0, 10, MarkerListOptions{SortBy: "recent", Query: "listing-" + suffix, LiveScenesOnly: true})
		if err != nil || total != 1 || len(live) != 1 || live[0].SceneTitle != liveB.Title {
			t.Fatalf("live markers %+v, total %d, %v", live, total, err)
		}
		byLabel, total, err := repo.GetMarkersByLabelForUser(user.ID, "listing-label", 0, 2, MarkerListOptions{Query: "listing-" + suffix})
		if err != nil || total != 3 || len(byLabel) != 2 || byLabel[0].SceneTitle != deleted.Title || byLabel[1].SceneTitle != trashed.Title {
			t.Fatalf("markers by label %+v, total %d, %v", byLabel, total, err)
		}
	})
}
