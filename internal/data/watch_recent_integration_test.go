package data

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"
)

// The recent watches are read from the newest one: same scenes, order and totals as grouping the
// whole history, with scenes watched many times, watches made at the same time and trashed scenes.
func TestRecentWatchesMatchTheWholeHistory(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(60)
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ANY(?)`, uintsToInt64Array(ids[:5])).Error)
	rng := rand.New(rand.NewPCG(1, 2))
	start := time.Now().Add(-1000 * time.Hour).Truncate(time.Second)
	watches := make([]UserSceneWatch, 900)
	for i := range watches {
		// Mostly a few scenes, and few distinct dates so that some are equal
		scene := ids[rng.IntN(4)+2]
		if rng.IntN(4) == 0 {
			scene = ids[rng.IntN(len(ids))]
		}
		watches[i] = UserSceneWatch{UserID: f.userID, SceneID: scene, WatchedAt: start.Add(time.Duration(rng.IntN(300)) * time.Hour)}
	}
	f.must(f.db.CreateInBatches(&watches, 300).Error)

	var byDate, live []uint
	f.must(f.db.Raw(`SELECT scene_id FROM (SELECT DISTINCT ON (scene_id) scene_id, watched_at, id FROM user_scene_watches
		WHERE user_id = ? ORDER BY scene_id, watched_at DESC, id DESC) w ORDER BY watched_at DESC, id DESC`, f.userID).Scan(&byDate).Error)
	f.must(f.db.Raw(`SELECT x.id FROM (SELECT scene_id, MAX(watched_at) AS at FROM user_scene_watches WHERE user_id = ? GROUP BY scene_id) p
		JOIN scenes x ON x.id = p.scene_id WHERE x.trashed_at IS NULL ORDER BY p.at DESC, x.id DESC`, f.userID).Scan(&live).Error)
	if len(byDate) < 40 || len(live) >= len(byDate) {
		t.Fatalf("history of %d scenes, %d live: the test needs more", len(byDate), len(live))
	}

	history := NewWatchHistoryRepository(f.db)
	for _, n := range []int{1, 7, 30, len(byDate), 200, recentWatchesMaxScenes + 1} {
		want := byDate[:min(n, len(byDate))]
		got, err := history.GetWatchedSceneIDs(f.userID, n)
		f.must(err)
		// (past the bound the order of the scenes watched at the same time is not defined)
		if n <= recentWatchesMaxScenes && !reflect.DeepEqual(got, want) || len(got) != len(want) {
			t.Fatalf("watched scenes, limit %d:\n got %v\nwant %v", n, got, want)
		}
		want = live[:min(n, len(live))]
		pool, total, err := f.repo.PoolItems(PoolQuery{UserID: f.userID, ItemType: RankedScene, Pool: ItemPool{Source: PoolWatched}, Limit: n})
		f.must(err)
		if !reflect.DeepEqual(pool, want) || total != int64(len(live)) {
			t.Fatalf("watched pool, limit %d: total %d, want %d\n got %v\nwant %v", n, total, len(live), pool, want)
		}
	}
	var pages []uint
	for page := 1; len(pages) < len(byDate); page++ {
		rows, total, err := history.ListUserHistory(f.userID, page, 9)
		f.must(err)
		if total != int64(len(byDate)) || len(rows) == 0 {
			t.Fatalf("page %d: %d rows of %d, want %d", page, len(rows), total, len(byDate))
		}
		pages = append(pages, sceneIDsOfWatches(rows)...)
	}
	if !reflect.DeepEqual(pages, byDate) {
		t.Fatalf("pages of the history:\n got %v\nwant %v", pages, byDate)
	}
}

// The popular scenes come from the index of the viewed ones, completed with the others.
func TestListPopular(t *testing.T) {
	f := newDuelFixture(t)
	ids := f.scenes(4)
	const most = 1 << 30
	for i, id := range ids {
		f.must(f.db.Exec(`UPDATE scenes SET view_count = ? WHERE id = ?`, most-i, id).Error)
	}
	f.must(f.db.Exec(`UPDATE scenes SET trashed_at = NOW() WHERE id = ?`, ids[1]).Error)
	repo := NewSceneRepository(f.db)
	got, err := repo.ListPopular(3)
	f.must(err)
	if len(got) != 3 || got[0].ID != ids[0] || got[1].ID != ids[2] || got[2].ID != ids[3] {
		t.Fatalf("popular = %+v", got)
	}
	var live int64
	f.must(f.db.Model(&Scene{}).Where("trashed_at IS NULL").Count(&live).Error)
	if got, err = repo.ListPopular(int(live) + 10); err != nil || len(got) != int(live) || got[0].ID != ids[0] {
		t.Fatalf("all scenes = %d, want %d (%v)", len(got), live, err)
	}
}
