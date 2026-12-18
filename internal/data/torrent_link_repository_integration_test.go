package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Integration test of the link feature storage (migration 126) against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN): settings, library lookups (scenes and copies, trashed
// flagged), links (skipping deleted scenes), levels, unlink, checked marks, lookups by scene
// and by path (after the scene is gone), other torrents by size, backfill targets and the
// deselection queue.
func TestTorrentLinkRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	repo := NewTorrentLinkRepository(db)
	torrents := NewTorrentRepository(db)
	suffix := uuid.NewString()[:8]
	root := "/link-test/" + suffix
	t.Cleanup(func() {
		db.Exec(`DELETE FROM torrents WHERE torrent_id LIKE ?`, "%"+suffix)
		db.Exec(`DELETE FROM torrent_deselect_queue WHERE torrent_id LIKE ?`, "%"+suffix)
		db.Unscoped().Where("stored_path LIKE ?", root+"%").Delete(&Scene{})
		_ = repo.SaveSettings(&TorrentLinkSettings{AutoLink: true, AutoImport: true, ImportExtensions: DefaultTorrentImportExtensions,
			DeletionSync: TorrentDeletionSyncDeselect, Inheritance: TorrentInheritanceRules{CommentAsSourceURL: true, TorrentName: TorrentNameTitle}})
	})

	// settings
	st, err := repo.GetSettings()
	if err != nil || !st.AutoLink || st.DeletionSync != TorrentDeletionSyncDeselect || len(st.ImportExtensions) != 7 || st.Inheritance.TorrentName != TorrentNameTitle {
		t.Fatalf("settings %+v %v", st, err)
	}
	st.DeletionSync, st.Inheritance.TrackerRules = TorrentDeletionSyncDeselectStop, []TorrentTrackerRule{{Host: "t.example", Tags: []string{"x"}, Studio: "S"}}
	if err := repo.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if st, _ = repo.GetSettings(); st.DeletionSync != TorrentDeletionSyncDeselectStop || st.Inheritance.TrackerRules[0].Studio != "S" {
		t.Fatalf("saved %+v", st)
	}

	// library: scene A (main + copy), scene B trashed, scene C
	mk := func(name string, size int64, hash string) *Scene {
		s := &Scene{Title: name, StoredPath: root + "/" + name + ".mkv", Size: size, FileHash: hash, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b, c := mk("a", 1000, "aaaa"), mk("b", 2000, "bbbb"), mk("c", 3000, "cccc")
	now := time.Now()
	db.Model(&Scene{}).Where("id = ?", b.ID).Update("trashed_at", now)
	copyPath := root + "/copies/a.mkv"
	if err := db.Create(&SceneCopy{SceneID: a.ID, StoredPath: copyPath, Size: 1000, Oshash: "aaaa"}).Error; err != nil {
		t.Fatal(err)
	}
	found, err := repo.FindLibraryByPaths([]string{a.StoredPath, copyPath, b.StoredPath, root + "/none.mkv"})
	if err != nil || len(found) != 3 || found[copyPath].SceneID != a.ID || !found[copyPath].IsCopy || !found[b.StoredPath].Trashed || found[a.StoredPath].Title != "a" {
		t.Fatalf("by paths %+v %v", found, err)
	}
	bySize, err := repo.FindLibraryBySizes([]int64{1000, 2000})
	if err != nil || len(bySize) != 2 { // a and its copy; b is trashed
		t.Fatalf("by size %+v %v", bySize, err)
	}
	byHash, err := repo.FindLibraryByOshash("aaaa", 1000)
	if err != nil || len(byHash) != 2 {
		t.Fatalf("by oshash %+v %v", byHash, err)
	}
	if ok, _ := repo.SceneExists(c.ID); !ok {
		t.Fatal("scene exists")
	}
	if titles, _ := repo.SceneTitles([]uint{a.ID, c.ID}); titles[c.ID] != "c" {
		t.Fatalf("titles %v", titles)
	}

	// a torrent with three files
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + suffix
	ids, err := torrents.UpsertSyncStates([]TorrentSyncState{{TorrentID: hash, Name: "T" + suffix, SavePath: "/downloads", State: "stoppedUP", Progress: 1}}, now)
	if err != nil {
		t.Fatal(err)
	}
	tid := ids[hash]
	if err := torrents.UpsertFiles(tid, []TorrentFile{{FileIndex: 0, Path: "T/a.mkv", Size: 1000}, {FileIndex: 1, Path: "T/c.mkv", Size: 3000}, {FileIndex: 2, Path: "T/x.mkv", Size: 2000}}); err != nil {
		t.Fatal(err)
	}
	files, err := repo.ListLinkFiles(tid)
	if err != nil || len(files) != 3 || files[0].SceneID != nil {
		t.Fatalf("files %+v %v", files, err)
	}
	if targets, _ := repo.BackfillTargets(); !hasTarget(targets, tid, 3) {
		t.Fatalf("backfill targets %+v", targets)
	}
	level := TorrentLinkLevelSampled
	deleted := mk("deleted", 5, "")
	db.Delete(deleted) // soft delete: a link to it is skipped
	err = repo.SetLinks([]TorrentFileLink{
		{FileID: files[0].ID, SceneID: a.ID, Method: TorrentLinkPieces, Level: &level, LinkedPath: copyPath},
		{FileID: files[1].ID, SceneID: c.ID, Method: TorrentLinkPath, LinkedPath: c.StoredPath},
		{FileID: files[2].ID, SceneID: deleted.ID, Method: TorrentLinkManual},
	})
	if err != nil {
		t.Fatal(err)
	}
	files, _ = repo.ListLinkFiles(tid)
	if files[0].SceneID == nil || *files[0].SceneID != a.ID || !files[0].IsCopy || *files[0].LinkLevel != level || *files[0].SceneTitle != "a" ||
		files[1].IsCopy || files[1].LinkLevel != nil || files[2].SceneID != nil {
		t.Fatalf("linked %+v", files)
	}
	// the sync rewriting the structure keeps the links
	if err := torrents.UpsertFiles(tid, []TorrentFile{{FileIndex: 0, Path: "T/a.mkv", Size: 1000, Progress: 1}}); err != nil {
		t.Fatal(err)
	}
	if files, _ = repo.ListLinkFiles(tid); files[0].SceneID == nil || files[0].LinkedPath == nil {
		t.Fatalf("links lost by the sync %+v", files[0])
	}
	full := TorrentLinkLevelFull
	if err := repo.SetLinkLevel(files[1].ID, TorrentLinkPath, &full); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkChecked([]uint{files[2].ID, files[0].ID}, now); err != nil {
		t.Fatal(err)
	}
	files, _ = repo.ListLinkFiles(tid)
	if *files[1].LinkLevel != full || files[2].LinkCheckedAt == nil || files[0].LinkCheckedAt != nil {
		t.Fatalf("level / checked %+v", files)
	}

	// lookups by scene and by path
	refs, err := repo.FilesOfScene(a.ID)
	if err != nil || len(refs) != 1 || refs[0].TorrentID != hash || refs[0].FileIndex != 0 {
		t.Fatalf("of scene %+v %v", refs, err)
	}
	if refs, _ = repo.FilesByLinkedPaths([]string{c.StoredPath, copyPath}); len(refs) != 2 {
		t.Fatalf("by path %+v", refs)
	}
	// another torrent with a same-size file
	other := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + suffix
	oids, _ := torrents.UpsertSyncStates([]TorrentSyncState{{TorrentID: other, Name: "O"}}, now)
	_ = torrents.UpsertFiles(oids[other], []TorrentFile{{FileIndex: 0, Path: "O/a.mkv", Size: 1000}})
	if m, _ := repo.TorrentFilesBySizes([]int64{1000}, hash); len(m) != 1 || m[0].TorrentID != other {
		t.Fatalf("other torrents %+v", m)
	}

	// hard deleting the scene keeps the path for the deletion sync
	db.Unscoped().Delete(&Scene{}, c.ID)
	if refs, _ = repo.FilesByLinkedPaths([]string{c.StoredPath}); len(refs) != 1 || refs[0].SceneID != nil {
		t.Fatalf("after delete %+v", refs)
	}
	if n, err := repo.ClearLinks(tid, []int{0, 1}); err != nil || n != 1 {
		t.Fatalf("unlink %d %v", n, err)
	}

	// deselection queue
	if err := repo.EnqueueDeselects([]TorrentDeselectEntry{{TorrentID: hash, FileIndex: 0, Reason: "trashed"}, {TorrentID: hash, FileIndex: 1, Reason: "deleted", StopWhenEmpty: true}}); err != nil {
		t.Fatal(err)
	}
	if err := repo.EnqueueDeselects([]TorrentDeselectEntry{{TorrentID: hash, FileIndex: 0, Reason: "deleted", StopWhenEmpty: true}}); err != nil {
		t.Fatal(err)
	}
	due, err := repo.DueDeselects(time.Now().Add(time.Second), 10)
	if err != nil || len(due) != 2 || due[0].Reason != "deleted" || !due[0].StopWhenEmpty {
		t.Fatalf("due %+v %v", due, err)
	}
	if err := repo.RescheduleDeselect(due[0].ID, 1, time.Now().Add(time.Hour), "unreachable"); err != nil {
		t.Fatal(err)
	}
	if due, _ = repo.DueDeselects(time.Now().Add(time.Second), 10); len(due) != 1 || due[0].FileIndex != 1 {
		t.Fatalf("due after reschedule %+v", due)
	}
	if err := repo.DeleteDeselects([]uint{due[0].ID}); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.CountDeselects(); n < 1 {
		t.Fatalf("count %d", n)
	}
}

func hasTarget(targets []TorrentBackfillTarget, id uint, unlinked int) bool {
	for _, t := range targets {
		if t.ID == id && t.Unlinked == unlinked {
			return true
		}
	}
	return false
}
