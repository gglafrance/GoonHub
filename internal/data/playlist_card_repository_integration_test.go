package data

import (
	"testing"
	"time"

	"github.com/lib/pq"
)

// Integration test of the batched card queries of the playlist list (one query per kind of
// data for all the playlists), on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestPlaylistCardQueries(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewPlaylistRepository(db)

	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	newScene := func(name string, duration int, thumb string) *Scene {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Duration: duration, ThumbnailPath: thumb,
			Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	s1 := newScene("s1", 100, "s1.webp")
	s2 := newScene("s2", 200, "")
	s3 := newScene("s3", 300, "s3.webp")
	s4 := newScene("s4", 400, "s4.webp")
	s5 := newScene("s5", 500, "s5.webp")
	s6 := newScene("s6", 600, "s6.webp")
	deleted := newScene("deleted", 1000, "d.webp")
	if err := db.Delete(deleted).Error; err != nil {
		t.Fatalf("soft delete scene: %v", err)
	}

	end := 50
	marker := &UserSceneMarker{UserID: f.user.ID, SceneID: s1.ID, Timestamp: 10, EndTimestamp: &end, Label: "Kiss", Color: "#FFFFFF", ThumbnailPath: "m.webp"}
	if err := db.Create(marker).Error; err != nil {
		t.Fatalf("create marker: %v", err)
	}
	t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&UserSceneMarker{}) })

	big := &Playlist{UserID: f.user.ID, Name: "big", Visibility: "public"}
	small := &Playlist{UserID: f.user.ID, Name: "small", Visibility: "private"}
	empty := &Playlist{UserID: f.user.ID, Name: "empty", Visibility: "private"}
	markers := &Playlist{UserID: f.user.ID, Name: "markers", Visibility: "private", Kind: PlaylistKindMarkers}
	for _, p := range []*Playlist{big, small, empty, markers} {
		if err := repo.Create(p); err != nil {
			t.Fatalf("create playlist: %v", err)
		}
	}
	t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&Playlist{}) })

	// big: the deleted scene and a scene without thumbnail come first, then 4 thumbnails
	// (one past the limit)
	if err := repo.AddScenes(big.ID, []uint{deleted.ID, s2.ID, s6.ID, s5.ID, s4.ID, s3.ID, s1.ID}, 0); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	if err := repo.AddScenes(small.ID, []uint{s3.ID}, 0); err != nil {
		t.Fatalf("AddScenes: %v", err)
	}
	if _, err := repo.AddMarkers(markers.ID, []uint{marker.ID}, 0, 0); err != nil {
		t.Fatalf("AddMarkers: %v", err)
	}
	if err := repo.SetPlaylistTags(big.ID, []uint{f.tags[1].ID, f.tags[0].ID}); err != nil {
		t.Fatalf("SetPlaylistTags: %v", err)
	}
	if err := repo.SetPlaylistTags(markers.ID, []uint{f.tags[1].ID}); err != nil {
		t.Fatalf("SetPlaylistTags: %v", err)
	}
	other := User{Username: f.user.Username + "-liker", Password: "x", Role: "user"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { db.Delete(&other) })
	for _, like := range []PlaylistLike{
		{UserID: f.user.ID, PlaylistID: big.ID, CreatedAt: time.Now()},
		{UserID: other.ID, PlaylistID: big.ID, CreatedAt: time.Now()},
		{UserID: other.ID, PlaylistID: small.ID, CreatedAt: time.Now()},
	} {
		if err := db.Create(&like).Error; err != nil {
			t.Fatalf("create like: %v", err)
		}
	}

	sceneIDs := []uint{big.ID, small.ID, empty.ID}
	t.Run("scene stats", func(t *testing.T) {
		stats, err := repo.GetSceneStatsMultiple(sceneIDs)
		if err != nil {
			t.Fatalf("GetSceneStatsMultiple: %v", err)
		}
		// Every row is counted, the deleted scene's duration is not summed
		if got := stats[big.ID]; got.SceneCount != 7 || got.TotalDuration != 2100 {
			t.Fatalf("big = %+v", got)
		}
		if got := stats[small.ID]; got.SceneCount != 1 || got.TotalDuration != 300 {
			t.Fatalf("small = %+v", got)
		}
		if _, ok := stats[empty.ID]; ok {
			t.Fatal("an empty playlist has no entry")
		}
	})

	t.Run("thumbnail scenes", func(t *testing.T) {
		refs, err := repo.GetThumbnailScenesMultiple(sceneIDs, 4)
		if err != nil {
			t.Fatalf("GetThumbnailScenesMultiple: %v", err)
		}
		want := []uint{s6.ID, s5.ID, s4.ID, s3.ID}
		got := refs[big.ID]
		if len(got) != len(want) {
			t.Fatalf("big thumbnails = %+v", got)
		}
		for i := range want {
			if got[i].ID != want[i] {
				t.Fatalf("big thumbnails = %+v, want %v", got, want)
			}
		}
		if got[0].ThumbnailPath != "s6.webp" {
			t.Fatalf("thumbnail path = %q", got[0].ThumbnailPath)
		}
		if len(refs[small.ID]) != 1 || refs[small.ID][0].ID != s3.ID || len(refs[empty.ID]) != 0 {
			t.Fatalf("thumbnails = %+v", refs)
		}
	})

	t.Run("marker stats and thumbnails", func(t *testing.T) {
		stats, err := repo.GetMarkerStatsMultiple([]uint{markers.ID, empty.ID}, 30)
		if err != nil {
			t.Fatalf("GetMarkerStatsMultiple: %v", err)
		}
		if got := stats[markers.ID]; got.MarkerCount != 1 || got.SceneCount != 1 || got.TotalDuration != 40 {
			t.Fatalf("stats = %+v", got)
		}
		refs, err := repo.GetThumbnailMarkersMultiple([]uint{markers.ID, empty.ID}, 4)
		if err != nil || len(refs[markers.ID]) != 1 || refs[markers.ID][0].ID != marker.ID || len(refs[empty.ID]) != 0 {
			t.Fatalf("marker thumbnails = %+v, %v", refs, err)
		}
	})

	t.Run("tags", func(t *testing.T) {
		tags, err := repo.GetPlaylistTagsMultiple([]uint{big.ID, markers.ID, empty.ID})
		if err != nil {
			t.Fatalf("GetPlaylistTagsMultiple: %v", err)
		}
		// By name, as GetPlaylistTags
		if len(tags[big.ID]) != 2 || tags[big.ID][0].ID != f.tags[0].ID || tags[big.ID][1].Name != f.tags[1].Name {
			t.Fatalf("big tags = %+v", tags[big.ID])
		}
		if len(tags[markers.ID]) != 1 || tags[markers.ID][0].ID != f.tags[1].ID || len(tags[empty.ID]) != 0 {
			t.Fatalf("tags = %+v", tags)
		}
		single, err := repo.GetPlaylistTags(big.ID)
		if err != nil || len(single) != 2 || single[0] != tags[big.ID][0] || single[1] != tags[big.ID][1] {
			t.Fatalf("GetPlaylistTags = %+v, %v", single, err)
		}
	})

	t.Run("likes", func(t *testing.T) {
		likes, err := repo.GetLikeInfoMultiple(f.user.ID, []uint{big.ID, small.ID, empty.ID})
		if err != nil {
			t.Fatalf("GetLikeInfoMultiple: %v", err)
		}
		if got := likes[big.ID]; got.LikeCount != 2 || !got.IsLiked {
			t.Fatalf("big likes = %+v", got)
		}
		if got := likes[small.ID]; got.LikeCount != 1 || got.IsLiked {
			t.Fatalf("small likes = %+v", got)
		}
		if got := likes[empty.ID]; got.LikeCount != 0 || got.IsLiked {
			t.Fatalf("empty likes = %+v", got)
		}
	})

	t.Run("empty input", func(t *testing.T) {
		stats, err := repo.GetSceneStatsMultiple(nil)
		if err != nil || len(stats) != 0 {
			t.Fatalf("stats = %+v, %v", stats, err)
		}
		likes, err := repo.GetLikeInfoMultiple(f.user.ID, nil)
		if err != nil || len(likes) != 0 {
			t.Fatalf("likes = %+v, %v", likes, err)
		}
	})

	t.Run("scenes all exist", func(t *testing.T) {
		sceneRepo := NewSceneRepository(db)
		for _, tt := range []struct {
			ids  []uint
			want bool
		}{
			{[]uint{s1.ID, s2.ID, s1.ID}, true},
			{[]uint{s1.ID, deleted.ID}, false},
			{[]uint{s1.ID, 0}, false},
		} {
			got, err := sceneRepo.AllExist(tt.ids)
			if err != nil || got != tt.want {
				t.Fatalf("AllExist(%v) = %v, %v; want %v", tt.ids, got, err, tt.want)
			}
			scenes, err := sceneRepo.GetByIDs(tt.ids)
			if err != nil || (len(scenes) == len(tt.ids)) != tt.want {
				t.Fatalf("GetByIDs(%v) disagrees: %d scenes, %v", tt.ids, len(scenes), err)
			}
		}
		trashedAt := time.Now()
		if err := db.Model(&Scene{}).Where("id = ?", s6.ID).Update("trashed_at", trashedAt).Error; err != nil {
			t.Fatal(err)
		}
		if got, err := sceneRepo.AllExist([]uint{s6.ID}); err != nil || got {
			t.Fatalf("a trashed scene does not exist for AllExist: %v, %v", got, err)
		}
	})

	t.Run("latest watches", func(t *testing.T) {
		watchRepo := NewWatchHistoryRepository(db)
		now := time.Now().Truncate(time.Second)
		for i, w := range []UserSceneWatch{
			{SceneID: s1.ID, WatchedAt: now.Add(-3 * time.Hour), LastPosition: 10},
			{SceneID: s1.ID, WatchedAt: now.Add(-1 * time.Hour), LastPosition: 20},
			{SceneID: s2.ID, WatchedAt: now.Add(-2 * time.Hour), LastPosition: 30},
			{SceneID: s3.ID, WatchedAt: now.Add(-4 * time.Hour), LastPosition: 40},
		} {
			w.UserID = f.user.ID
			if err := db.Create(&w).Error; err != nil {
				t.Fatalf("create watch %d: %v", i, err)
			}
		}
		t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&UserSceneWatch{}) })

		latest, err := watchRepo.ListUserLatestWatches(f.user.ID, 2)
		if err != nil {
			t.Fatalf("ListUserLatestWatches: %v", err)
		}
		page, total, err := watchRepo.ListUserHistory(f.user.ID, 1, 2)
		if err != nil || total != 3 {
			t.Fatalf("ListUserHistory: total %d, %v", total, err)
		}
		if len(latest) != 2 || latest[0].SceneID != s1.ID || latest[0].LastPosition != 20 || latest[1].SceneID != s2.ID {
			t.Fatalf("latest = %+v", latest)
		}
		for i := range latest {
			if latest[i].ID != page[i].ID {
				t.Fatalf("latest %+v differs from the first history page %+v", latest, page)
			}
		}
	})

	t.Run("actor names batch", func(t *testing.T) {
		sceneRepo := NewSceneRepository(db)
		before := time.Now()
		err := sceneRepo.UpdateActorsBatch([]SceneActorNames{
			{SceneID: s1.ID, Actors: []string{"A", "B"}},
			{SceneID: s2.ID, Actors: []string{}},
			{SceneID: deleted.ID, Actors: []string{"C"}},
		})
		if err != nil {
			t.Fatalf("UpdateActorsBatch: %v", err)
		}
		var got []Scene
		if err := db.Unscoped().Where("id IN ?", []uint{s1.ID, s2.ID, deleted.ID}).Order("id").Find(&got).Error; err != nil {
			t.Fatal(err)
		}
		if len(got[0].Actors) != 2 || got[0].Actors[1] != "B" || len(got[1].Actors) != 0 || got[0].UpdatedAt.Before(before.Add(-time.Second)) {
			t.Fatalf("scenes = %+v", got)
		}
		// As UpdateActors: a deleted scene is left alone
		if len(got[2].Actors) != 0 {
			t.Fatalf("deleted scene updated: %+v", got[2].Actors)
		}
	})

	t.Run("markers by ids", func(t *testing.T) {
		markerRepo := NewMarkerRepository(db)
		got, err := markerRepo.GetByIDs([]uint{marker.ID, 0})
		if err != nil || len(got) != 1 || got[0].ID != marker.ID || got[0].ThumbnailPath != "m.webp" {
			t.Fatalf("GetByIDs = %+v, %v", got, err)
		}
	})
}
