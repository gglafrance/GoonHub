package data

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the torrent ops storage (migration 128) against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database): settings object, throttling
// state, the files of the torrents still in qBittorrent, the scene path lookup (scenes not
// deleted and their copies).
func TestTorrentOpsRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	repo := NewTorrentOpsRepository(db)
	torrents := NewTorrentRepository(db)
	suffix := uuid.NewString()[:8]
	t.Cleanup(func() {
		db.Exec(`DELETE FROM torrents WHERE torrent_id LIKE ?`, "%"+suffix)
		db.Exec(`UPDATE torrent_ops_settings SET settings = '{}'::jsonb, throttle_engaged = FALSE, throttle_engaged_at = NULL WHERE id = 1`)
	})

	row, err := repo.GetSettings()
	if err != nil || row == nil || string(row.Settings) != "{}" || row.ThrottleEngaged {
		t.Fatalf("settings row %+v %v", row, err)
	}
	u := User{Username: "ops-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&u) })
	if err := repo.SaveSettings(TorrentOpsSettingsJSON(`{"disk_guard_enabled": true}`), &u.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := repo.SetThrottleEngaged(true, now); err != nil {
		t.Fatal(err)
	}
	row, _ = repo.GetSettings()
	if string(row.Settings) != `{"disk_guard_enabled": true}` || !row.ThrottleEngaged || row.ThrottleEngagedAt == nil || row.UpdatedBy == nil || *row.UpdatedBy != u.ID {
		t.Fatalf("saved %+v (%s)", row, row.Settings)
	}
	if err := repo.SetThrottleEngaged(false, now); err != nil {
		t.Fatal(err)
	}
	if row, _ = repo.GetSettings(); row.ThrottleEngaged || row.ThrottleEngagedAt != nil || string(row.Settings) != `{"disk_guard_enabled": true}` {
		t.Fatalf("throttle reset touched the settings: %+v", row)
	}
	if err := repo.SaveSettings(TorrentOpsSettingsJSON(`[]`), nil); err == nil {
		t.Fatal("expected the object check to refuse an array")
	}

	// files of the torrents still in qBittorrent
	live, gone := strings.Repeat("1", 32)+suffix, strings.Repeat("2", 32)+suffix
	ids, err := torrents.UpsertSyncStates([]TorrentSyncState{{TorrentID: live, Name: "Live"}, {TorrentID: gone, Name: "Gone"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := torrents.UpsertFiles(ids[live], []TorrentFile{{FileIndex: 0, Path: "Live/a.mp4", Size: 10, Priority: 1, Progress: 1}, {FileIndex: 1, Path: "Live/b.mp4", Size: 5, Priority: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := torrents.UpsertFiles(ids[gone], []TorrentFile{{FileIndex: 0, Path: "Gone/a.mp4", Size: 1, Priority: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := torrents.MarkRemoved([]string{gone}, now); err != nil {
		t.Fatal(err)
	}
	files, err := repo.ListHealthFiles([]uint{ids[live], ids[gone]})
	if err != nil {
		t.Fatal(err)
	}
	var mine []TorrentHealthFile
	for _, f := range files {
		if f.TorrentDBID == ids[live] || f.TorrentDBID == ids[gone] {
			mine = append(mine, f)
		}
	}
	if len(mine) != 2 || mine[0].TorrentDBID != ids[live] || mine[0].Path != "Live/a.mp4" || mine[0].Progress != 1 || mine[1].Priority != 0 || mine[0].SceneID != nil {
		t.Fatalf("health files %+v", mine)
	}
	if none, err := repo.ListHealthFiles(nil); err != nil || len(none) != 0 {
		t.Fatalf("health files of no torrent: %+v %v", none, err)
	}

	// scene paths: a scene, a copy of a scene, a deleted scene
	base := "/ops-test/" + suffix
	scene := Scene{Title: "ops", StoredPath: base + "/scene.mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	deleted := Scene{Title: "ops deleted", StoredPath: base + "/deleted.mp4", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	for _, s := range []*Scene{&scene, &deleted} {
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { db.Unscoped().Where("stored_path LIKE ?", base+"/%").Delete(&Scene{}) })
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SceneCopy{SceneID: scene.ID, StoredPath: base + "/copy.mp4", Size: 1, Oshash: "eeeeeeeeeeeeeeee"}).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("stored_path LIKE ?", base+"/%").Delete(&SceneCopy{}) })
	found, err := repo.ExistingScenePaths([]string{base + "/scene.mp4", base + "/copy.mp4", base + "/deleted.mp4", base + "/none.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[base+"/scene.mp4"] != scene.ID || found[base+"/copy.mp4"] != scene.ID {
		t.Fatalf("scene paths %v", found)
	}
}
