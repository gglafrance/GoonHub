package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Integration test of the qBittorrent integration storage (migration 125) against
// PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database, see importTestDB):
// settings singleton, sync upserts that never touch the archive nor the links, removal
// marks, archive, files upsert and live states, stats, cascades.
func TestTorrentRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	settingsRepo := NewQBittorrentSettingsRepository(db)
	repo := NewTorrentRepository(db)
	suffix := uuid.NewString()[:8]
	hash := func(c string) string {
		out := ""
		for len(out) < 32 {
			out += c
		}
		return out[:32] + suffix
	}
	t.Cleanup(func() {
		db.Exec(`DELETE FROM torrents WHERE torrent_id LIKE ?`, "%"+suffix)
		_ = settingsRepo.Save(&QBittorrentSettings{PollIntervalMs: 2000, DefaultCategory: "goonhub"})
	})

	// settings: the row of the migration, then a full save
	row, err := settingsRepo.Get()
	if err != nil || row == nil || row.Enabled || row.PollIntervalMs != 2000 || row.DefaultCategory != "goonhub" || len(row.PathMappings) != 0 {
		t.Fatalf("settings row %+v, %v", row, err)
	}
	sp := StoragePath{Name: "torrents-" + suffix, Path: "/media/torrents-" + suffix}
	if err := db.Create(&sp).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&sp) })
	u := User{Username: "torrents-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&u) })
	err = settingsRepo.Save(&QBittorrentSettings{Enabled: true, BaseURL: "http://qbit:8080", Username: "admin", Password: "secret",
		PollIntervalMs: 1500, DefaultCategory: "goonhub", DefaultStoragePathID: &sp.ID, UpdatedBy: &u.ID,
		PathMappings: QBittorrentPathMappings{{QbitPath: "/downloads", StoragePathID: sp.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	row, _ = settingsRepo.Get()
	if !row.Enabled || row.Password != "secret" || len(row.PathMappings) != 1 || row.PathMappings[0].StoragePathID != sp.ID || *row.DefaultStoragePathID != sp.ID {
		t.Fatalf("saved settings %+v", row)
	}
	if err := settingsRepo.Save(&QBittorrentSettings{PollIntervalMs: 100}); err == nil {
		t.Fatal("expected the poll interval check to refuse 100 ms")
	}

	// sync upsert: insert, then update the live columns
	now := time.Now().Truncate(time.Second)
	ids, err := repo.UpsertSyncStates([]TorrentSyncState{
		{TorrentID: hash("a"), InfoHashV1: hash("a"), Name: "A", Category: "goonhub", Tags: []string{"x", "y"}, SavePath: "/downloads", StoragePathID: &sp.ID, State: "stoppedUP", Progress: 1, TotalSize: 100, TrackerHost: "t.example", IsPrivate: true},
		{TorrentID: hash("b"), Name: "B", State: "downloading", Progress: 0.5},
	}, now)
	if err != nil || len(ids) != 2 || ids[hash("a")] == 0 {
		t.Fatalf("upsert %v, %v", ids, err)
	}
	idA := ids[hash("a")]
	if err := repo.SetAddedBy(hash("a"), u.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveMetainfo(idA, TorrentMetaInfo{Metainfo: []byte("d4:infod4:name1:Aee"), CreatedBy: "test", PieceLength: 16384, FileCount: 2, Comment: "c", IsPrivate: true}); err != nil {
		t.Fatal(err)
	}
	ids, err = repo.UpsertSyncStates([]TorrentSyncState{{TorrentID: hash("a"), Name: "A renamed", State: "uploading", Progress: 1, Ratio: 1.5, Tags: nil}}, now.Add(time.Minute))
	if err != nil || ids[hash("a")] != idA {
		t.Fatalf("second upsert %v, %v", ids, err)
	}
	got, err := repo.GetByID(idA)
	if err != nil || got.Name != "A renamed" || got.State != "uploading" || got.Ratio != 1.5 || got.InfoHashV1 != hash("a") ||
		got.TotalSize != 100 || got.TrackerHost != "t.example" || !got.IsPrivate || got.Comment != "c" || len(got.Tags) != 0 ||
		got.AddedByUserID == nil || *got.AddedByUserID != u.ID || got.Metainfo != nil || got.PieceLength != 16384 {
		t.Fatalf("after second upsert: %+v, %v", got, err)
	}
	raw, err := repo.GetMetainfo(idA)
	if err != nil || string(raw) != "d4:infod4:name1:Aee" {
		t.Fatalf("archive %q, %v", raw, err)
	}

	// files: structure + live state; link columns kept on upsert
	root := "ab12"
	if err := repo.UpsertFiles(idA, []TorrentFile{
		{FileIndex: 0, Path: "A/a.mp4", Size: 90, Offset: 0, FirstPiece: 0, LastPiece: 0, Priority: 1, Progress: 1},
		{FileIndex: 1, Path: "A/b.jpg", Size: 10, Offset: 90, FirstPiece: 0, LastPiece: 0, PiecesRoot: &root, Priority: 0, Progress: 0.5},
	}); err != nil {
		t.Fatal(err)
	}
	var sceneID uint
	if err := db.Raw(`INSERT INTO scenes (title, stored_path, size) VALUES ('torrent-test', ?, 90) RETURNING id`, "/media/torrents-"+suffix+"/A/a.mp4").Scan(&sceneID).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM scenes WHERE id = ?`, sceneID) })
	if err := db.Exec(`UPDATE torrent_files SET scene_id = ?, link_method = 'path', linked_at = NOW() WHERE torrent_id = ? AND file_index = 0`, sceneID, idA).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertFiles(idA, []TorrentFile{{FileIndex: 0, Path: "A/a.mp4", Size: 90, Priority: 6, Progress: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateFileStates(idA, []TorrentFileState{{FileIndex: 1, Priority: 1, Progress: 0.75}}); err != nil {
		t.Fatal(err)
	}
	files, err := repo.ListFiles(idA)
	if err != nil || len(files) != 2 || files[0].SceneID == nil || *files[0].SceneID != sceneID || files[0].Priority != 6 ||
		files[1].Progress != 0.75 || files[1].Priority != 1 || files[1].PiecesRoot == nil || files[1].Offset != 90 {
		t.Fatalf("files %+v, %v", files, err)
	}
	if err := db.Exec(`UPDATE torrent_files SET link_method = 'guess' WHERE torrent_id = ?`, idA).Error; err == nil {
		t.Fatal("expected the link_method check to refuse an unknown method")
	}
	stats, err := repo.FileStats()
	if err != nil || stats[idA].FileCount != 2 || stats[idA].LinkedCount != 1 {
		t.Fatalf("stats %+v, %v", stats[idA], err)
	}
	if one, err := repo.FileStatsOf(idA); err != nil || one.TorrentID != idA || one.FileCount != 2 || one.LinkedCount != 1 {
		t.Fatalf("stats of one torrent %+v, %v", one, err)
	}
	// archive flag without reading it; structured files only for archived present torrents
	if has, err := repo.HasMetainfo(idA); err != nil || !has {
		t.Fatalf("HasMetainfo(a) = %v, %v", has, err)
	}
	rowB, err := repo.GetByTorrentID(hash("b"))
	if err != nil {
		t.Fatal(err)
	}
	idB := rowB.ID
	if has, err := repo.HasMetainfo(idB); err != nil || has {
		t.Fatalf("HasMetainfo(b) = %v, %v", has, err)
	}
	if err := repo.UpsertFiles(idB, []TorrentFile{{FileIndex: 0, Path: "B/b.mp4", Size: 5, Priority: 1, Progress: 0.5}}); err != nil {
		t.Fatal(err)
	}
	structured, err := repo.ListStructuredFiles()
	if err != nil || len(structured[idA]) != 2 || structured[idA][1].Path != "A/b.jpg" || structured[idA][1].Progress != 0.75 ||
		structured[idA][0].Priority != 6 {
		t.Fatalf("structured files %+v, %v", structured[idA], err)
	}
	if _, ok := structured[idB]; ok {
		t.Fatal("a torrent without archive must not be seeded")
	}
	// deleting the scene keeps the file row (link cleared)
	db.Exec(`DELETE FROM scenes WHERE id = ?`, sceneID)
	files, _ = repo.ListFiles(idA)
	if files[0].SceneID != nil {
		t.Fatal("scene deletion must clear the link")
	}

	// removal marks; coming back clears it
	if err := repo.MarkRemoved([]string{hash("b")}, now); err != nil {
		t.Fatal(err)
	}
	present, _ := repo.List(false)
	all, _ := repo.List(true)
	countMine := func(list []Torrent) int {
		n := 0
		for _, tr := range list {
			if tr.TorrentID == hash("a") || tr.TorrentID == hash("b") {
				n++
			}
		}
		return n
	}
	if countMine(present) != 1 || countMine(all) != 2 {
		t.Fatalf("present %d all %d", countMine(present), countMine(all))
	}
	if _, err := repo.UpsertSyncStates([]TorrentSyncState{{TorrentID: hash("b"), Name: "B"}}, now); err != nil {
		t.Fatal(err)
	}
	b, _ := repo.GetByTorrentID(hash("b"))
	if b.RemovedFromClientAt != nil {
		t.Fatal("a torrent back in qBittorrent must lose its removal mark")
	}
	byIDs, _ := repo.ListByTorrentIDs([]string{hash("a"), hash("b"), "nope"})
	if len(byIDs) != 2 {
		t.Fatalf("ListByTorrentIDs %d", len(byIDs))
	}
	missing, _ := repo.IDsWithoutMetainfo(10000)
	foundB := false
	for _, m := range missing {
		if m.TorrentID == hash("a") {
			t.Fatal("A is archived")
		}
		foundB = foundB || m.TorrentID == hash("b")
	}
	if !foundB {
		t.Fatal("B has no archive")
	}

	// the storage path and the user can go away; deleting a torrent removes its files
	if err := db.Delete(&u).Error; err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetByID(idA)
	if got.AddedByUserID != nil {
		t.Fatal("added_by_user_id must be cleared")
	}
	if err := db.Exec(`DELETE FROM torrents WHERE id = ?`, idA).Error; err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Table("torrent_files").Where("torrent_id = ?", idA).Count(&n)
	if n != 0 {
		t.Fatalf("files left after the torrent: %d", n)
	}
}
