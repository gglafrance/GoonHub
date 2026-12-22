package data

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"

	"goonhub/internal/pmv"
	"goonhub/pkg/beat"
)

// Integration test of the PMV repository (docs/PMV.md), on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN): storage and project limits under concurrency, JSON round
// trips, versions, audiences, broken scenes and the sources of the generator.
func TestPMVRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewPMVRepository(db)
	suffix := uuid.NewString()[:8]
	owner := f.user.ID

	user := func(name string, share bool) uint {
		u := User{Username: "pmv-" + name + "-" + suffix, Password: "x", Role: "user", ShareMarkers: share}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		t.Cleanup(func() { db.Delete(&User{}, u.ID) })
		return u.ID
	}
	friend, follower, sharer := user("friend", false), user("follower", false), user("sharer", true)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Exec(`INSERT INTO user_friendships (user_low_id, user_high_id) VALUES (LEAST(?::bigint, ?::bigint), GREATEST(?::bigint, ?::bigint))`, owner, friend, owner, friend).Error)
	must(db.Exec(`INSERT INTO user_follows (follower_id, followed_id) VALUES (?, ?)`, follower, owner).Error)
	t.Cleanup(func() {
		db.Where("user_id = ?", owner).Delete(&PMVProject{})
		db.Where("user_id = ?", owner).Delete(&PMVTrack{})
	})

	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	scene := func(name string, duration int) uint {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Duration: duration, Width: 1920, Height: 1080, VideoCodec: "h264", AudioCodec: "aac", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		must(db.Create(s).Error)
		return s.ID
	}
	a, b, gone := scene("pmv-a", 600), scene("pmv-b", 1000), scene("pmv-gone", 300)

	t.Run("settings", func(t *testing.T) {
		before, err := repo.GetSettings()
		must(err)
		t.Cleanup(func() { _ = repo.UpdateSettings(before) })
		s := *before
		s.Enabled, s.MaxTrackMB, s.MaxProjectsPerUser = false, 12, 0
		must(repo.UpdateSettings(&s))
		got, err := repo.GetSettings()
		must(err)
		if got.Enabled || got.MaxTrackMB != 12 || got.MaxProjectsPerUser != 0 || got.MaxCutsPerProject != before.MaxCutsPerProject {
			t.Errorf("settings = %+v", got)
		}
	})

	track := &PMVTrack{UserID: owner, Name: "Song", Filename: suffix + "-0.m4a", SizeBytes: 100, Duration: 10,
		Analysis: PMVJSON[beat.Analysis]{V: beat.Analysis{Version: 1, BPM: 120, Beats: []float64{0.5, 1}, Peaks: []int{1, 2}}},
		Rhythm:   PMVJSON[pmv.Rhythm]{V: pmv.Rhythm{BPM: 120, Beats: []float64{0.5, 1}, BeatsPerBar: 4}}}

	t.Run("tracks", func(t *testing.T) {
		must(repo.CreateTrack(track, 250))
		// One of the two fits in what is left
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = repo.CreateTrack(&PMVTrack{UserID: owner, Name: "Race", Filename: suffix + "-r", SizeBytes: 100, Duration: 5}, 250)
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || (!errors.Is(errs[0], ErrPMVStorageLimit) && !errors.Is(errs[1], ErrPMVStorageLimit)) {
			t.Errorf("concurrent uploads: %v", errs)
		}
		if used, _ := repo.TrackStorage(owner); used != 200 {
			t.Errorf("storage = %d", used)
		}
		got, err := repo.GetTrack(owner, track.UUID)
		must(err)
		if !reflect.DeepEqual(got.Analysis, track.Analysis) || !reflect.DeepEqual(got.Rhythm, track.Rhythm) {
			t.Errorf("round trip = %+v", got)
		}
		if _, err := repo.GetTrack(friend, track.UUID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("another user's track: %v", err)
		}
		got.Name, got.Rhythm.V.BPM = "Renamed", 60
		must(repo.UpdateTrack(got))
		list, err := repo.ListTracks(owner)
		must(err)
		if len(list) != 2 || list[1].Name != "Renamed" || list[1].BPM != 60 {
			t.Errorf("list = %+v", list)
		}
		files, _ := repo.TrackFiles()
		if !files[track.Filename] {
			t.Error("file missing from the list")
		}
	})

	cuts := []pmv.Cut{
		{ID: "a", SceneID: b, In: 1, Out: 3, Start: 0, End: 2, Locked: true},
		{ID: "b", SceneID: gone, In: 5, Out: 8, Start: 2, End: 5},
		{ID: "c", SceneID: b, In: 9, Out: 14, Start: 5, End: 10},
	}
	project := &PMVProject{UserID: owner, TrackID: track.ID, Name: "First",
		Sources:  PMVJSON[[]PMVSource]{V: []PMVSource{{Kind: PMVSourceMarkers, Labels: []string{"x"}}}},
		Settings: PMVJSON[pmv.Settings]{V: pmv.DefaultSettings()}, Cuts: PMVJSON[[]pmv.Cut]{V: cuts}}

	t.Run("projects", func(t *testing.T) {
		must(repo.CreateProject(project, 2))
		must(repo.CreateProject(&PMVProject{UserID: owner, TrackID: track.ID, Name: "Empty", Settings: PMVJSON[pmv.Settings]{V: pmv.DefaultSettings()}}, 2))
		if err := repo.CreateProject(&PMVProject{UserID: owner, TrackID: track.ID, Name: "Third"}, 2); !errors.Is(err, ErrPMVProjectLimit) {
			t.Errorf("over the limit: %v", err)
		}
		got, err := repo.GetProject(project.UUID)
		must(err)
		if !reflect.DeepEqual(got.Cuts.V, cuts) || !reflect.DeepEqual(got.Settings, project.Settings) || got.Sources.V[0].Labels[0] != "x" ||
			!reflect.DeepEqual(got.SceneIDs, pq.Int64Array{int64(b), int64(gone)}) || got.CutCount != 3 || got.Version != 1 {
			t.Errorf("round trip = %+v", got)
		}
		if _, err := repo.DeleteTrack(owner, track.UUID); !errors.Is(err, ErrPMVTrackInUse) {
			t.Errorf("track in use: %v", err)
		}
		changed, err := repo.MutateProject(owner, project.UUID, func(p *PMVProject) error { p.Name = "Changed"; return nil })
		must(err)
		if changed.Version != 2 || changed.Name != "Changed" {
			t.Errorf("mutated = %+v", changed)
		}
		stop := errors.New("stop")
		if _, err := repo.MutateProject(owner, project.UUID, func(*PMVProject) error { return stop }); !errors.Is(err, stop) {
			t.Errorf("fn error: %v", err)
		}
		if _, err := repo.MutateProject(friend, project.UUID, func(*PMVProject) error { return nil }); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("another user: %v", err)
		}
		must(db.Exec("UPDATE scenes SET trashed_at = now() WHERE id = ?", gone).Error)
		list, total, err := repo.ListProjects(PMVProjectScope{ViewerID: owner, Limit: 10})
		must(err)
		if total != 2 || len(list) != 2 || list[0].Name != "Changed" || list[0].BrokenScenes != 1 || !reflect.DeepEqual(list[0].Covers, pq.Int64Array{int64(b)}) ||
			list[0].TrackName != "Renamed" || list[1].BrokenScenes != 0 || len(list[1].Covers) != 0 {
			t.Errorf("list = %+v", list)
		}
	})

	t.Run("audience", func(t *testing.T) {
		cases := []struct {
			visibility                 string
			friend, follower, stranger bool
		}{
			{"private", false, false, false}, {"friends", true, false, false}, {"mutuals", true, false, false},
			{"followers", true, true, false}, {"public", true, true, true},
		}
		for _, c := range cases {
			must(repo.SetVisibility(project.ID, c.visibility))
			for viewer, want := range map[uint]bool{friend: c.friend, follower: c.follower, sharer: c.stranger} {
				ok, err := repo.ProjectVisible(viewer, project.ID)
				must(err)
				_, total, err := repo.ListProjects(PMVProjectScope{ViewerID: viewer, Shared: true, Limit: 10})
				must(err)
				if ok != want || (total == 1) != want {
					t.Errorf("%s: viewer %d sees it: %v, listed %d, want %v", c.visibility, viewer, ok, total, want)
				}
			}
		}
	})

	t.Run("sources", func(t *testing.T) {
		end := 90
		own := UserSceneMarker{UserID: owner, SceneID: a, Timestamp: 60, EndTimestamp: &end, Label: "pmv" + suffix}
		shared := UserSceneMarker{UserID: sharer, SceneID: b, Timestamp: 20, Label: "pmv" + suffix}
		private := UserSceneMarker{UserID: friend, SceneID: a, Timestamp: 30, Label: "pmv" + suffix}
		trashed := UserSceneMarker{UserID: owner, SceneID: gone, Timestamp: 30, Label: "pmv" + suffix}
		for _, m := range []*UserSceneMarker{&own, &shared, &private, &trashed} {
			must(db.Create(m).Error)
		}
		t.Cleanup(func() { db.Where("scene_id IN ?", []uint{a, b, gone}).Delete(&UserSceneMarker{}) })

		got, err := repo.FilterMarkers(owner, MarkerListOptions{Labels: []string{"pmv" + suffix}, Seed: 3}, 10)
		must(err)
		if len(got) != 2 {
			t.Errorf("filtered markers = %+v", got)
		}
		again, _ := repo.FilterMarkers(owner, MarkerListOptions{Labels: []string{"pmv" + suffix}, Seed: 3}, 1)
		if len(again) != 1 || again[0].ID != got[0].ID {
			t.Error("the sample should be reproducible")
		}
		byID, err := repo.Markers(owner, []uint{own.ID, shared.ID, private.ID, trashed.ID})
		must(err)
		if len(byID) != 2 || *byID[own.ID].End != 90 || byID[shared.ID].End != nil {
			t.Errorf("markers = %+v", byID)
		}
		onScene, err := repo.SceneMarkers(owner, []uint{a, gone}, 10)
		must(err)
		if len(onScene) != 1 || onScene[0].ID != own.ID {
			t.Errorf("scene markers = %+v", onScene)
		}
		scenes, err := repo.Scenes([]uint{a, b, gone, a})
		must(err)
		if len(scenes) != 2 || scenes[a].Duration != 600 || scenes[a].VideoCodec != "h264" || scenes[a].HasPreview {
			t.Errorf("scenes = %+v", scenes)
		}
		tag := Tag{Name: "pmv" + suffix, Color: "#ffffff"}
		must(db.Create(&tag).Error)
		t.Cleanup(func() { db.Delete(&tag) })
		for _, id := range []uint{a, gone} {
			must(db.Create(&SceneTag{SceneID: id, TagID: tag.ID}).Error)
		}
		if ids, err := repo.SampleSceneIDs(0, tag.ID, 1, 10); err != nil || !reflect.DeepEqual(ids, []uint{a}) {
			t.Errorf("scenes of the tag = %v, %v", ids, err)
		}
		if ids, err := repo.SampleSceneIDs(999999, 0, 1, 10); err != nil || len(ids) != 0 {
			t.Errorf("scenes of an unknown actor = %v, %v", ids, err)
		}
	})

	t.Run("signals", func(t *testing.T) {
		now := time.Now().Truncate(time.Second)
		heat := make(pq.Int32Array, 100)
		heat[5] = 1234
		must(db.Exec(`INSERT INTO user_scene_heatmaps (user_id, scene_id, buckets) VALUES (?, ?, ?)`, owner, a, heat).Error)
		must(db.Exec(`INSERT INTO user_scene_jizzed (user_id, scene_id, count) VALUES (?, ?, 2)`, owner, a).Error)
		must(db.Exec(`INSERT INTO user_scene_watches (user_id, scene_id, watched_at, last_position, updated_at) VALUES (?, ?, ?, 300, ?)`,
			owner, a, now.Add(-20*time.Minute), now).Error)
		// 100 s before the last known position, then one long before any session
		for _, at := range []time.Time{now.Add(-100 * time.Second), now.Add(-time.Hour)} {
			must(db.Exec(`INSERT INTO user_scene_jizz_events (user_id, scene_id, jizzed_at) VALUES (?, ?, ?)`, owner, a, at).Error)
		}
		got, err := repo.Signals(owner, []uint{a, b})
		must(err)
		s := got[a]
		if len(got) != 1 || s.Os != 2 || len(s.Heat) != 100 || s.Heat[5] != 1234 || len(s.Climaxes) != 1 || s.Climaxes[0] < 199 || s.Climaxes[0] > 201 {
			t.Errorf("signals = %+v", got)
		}
		if other, _ := repo.Signals(friend, []uint{a}); len(other) != 0 {
			t.Errorf("signals of another user = %+v", other)
		}
	})

	t.Run("deletion", func(t *testing.T) {
		if ok, _ := repo.DeleteProject(friend, project.UUID); ok {
			t.Error("deleted by another user")
		}
		must(db.Where("user_id = ?", owner).Delete(&PMVProject{}).Error)
		name, err := repo.DeleteTrack(owner, track.UUID)
		if err != nil || name != track.Filename {
			t.Errorf("deleted %q, %v", name, err)
		}
	})
}
