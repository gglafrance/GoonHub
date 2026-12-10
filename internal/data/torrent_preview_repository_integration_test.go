package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Integration test of the torrent previews storage (migration 127) against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN): settings, preview states (JSONB maps and nullable
// lists), peeks (upsert by file, active list, delete) and the image counts.
func TestTorrentPreviewRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	repo := NewTorrentPreviewRepository(db)
	torrents := NewTorrentRepository(db)
	suffix := uuid.NewString()[:8]
	t.Cleanup(func() {
		db.Exec(`DELETE FROM torrents WHERE torrent_id LIKE ?`, "%"+suffix)
		d := DefaultTorrentPreviewSettings()
		_ = repo.SaveSettings(&d)
	})

	s, err := repo.GetSettings()
	if err != nil || s.PeekHeadMiB != 32 || s.MaxConcurrentPeeks != 2 || len(s.ImageExtensions) == 0 {
		t.Fatalf("settings %+v %v", s, err)
	}
	s.PeekHeadMiB, s.ImageExtensions = 64, []string{"jpg", "png"}
	if err := repo.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if s2, _ := repo.GetSettings(); s2.PeekHeadMiB != 64 || len(s2.ImageExtensions) != 2 {
		t.Fatalf("saved settings %+v", s2)
	}
	bad := *s
	bad.PeekFrames = 0
	if err := repo.SaveSettings(&bad); err == nil {
		t.Fatal("the frames check refuses 0")
	}

	ids, err := torrents.UpsertSyncStates([]TorrentSyncState{{TorrentID: "pv000000000000000000000000000000" + suffix, Name: "P", State: "stoppedDL"}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var tid uint
	for _, id := range ids {
		tid = id
	}
	if err := torrents.UpsertFiles(tid, []TorrentFile{
		{FileIndex: 0, Path: "P/a.mp4", Size: 10},
		{FileIndex: 1, Path: "P/thumbs/1.JPG", Size: 1, Progress: 1},
		{FileIndex: 2, Path: "P/thumbs/2.png", Size: 1},
		{FileIndex: 3, Path: "P/readme.txt", Size: 1},
	}); err != nil {
		t.Fatal(err)
	}

	if st, err := repo.GetState(tid); err != nil || st != nil {
		t.Fatalf("no state yet: %+v %v", st, err)
	}
	state := &TorrentPreviewState{TorrentID: tid, ImagesActive: true, ImagesMode: TorrentPreviewModeAdd,
		SavedPriorities: TorrentFilePriorities{1: 1, 2: 0}, WantedIndexes: TorrentFileIndexes{0, 1}, WasStopped: true}
	if err := repo.SaveState(state); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetState(tid)
	if err != nil || got == nil || !got.ImagesActive || got.SavedPriorities[1] != 1 || len(got.SavedPriorities) != 2 ||
		len(got.WantedIndexes) != 2 || !got.WasStopped {
		t.Fatalf("state %+v %v", got, err)
	}
	before := false
	got.WantedIndexes, got.ImagesMode, got.SequentialBefore = nil, TorrentPreviewModeFetch, &before
	if err := repo.SaveState(got); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetState(tid)
	if got.WantedIndexes != nil || got.ImagesMode != TorrentPreviewModeFetch || got.SequentialBefore == nil || *got.SequentialBefore || got.FirstLastBefore != nil {
		t.Fatalf("updated state %+v", got)
	}
	if list, _ := repo.ListStates(); len(list) == 0 {
		t.Fatal("list states")
	}

	p := &TorrentPeek{TorrentID: tid, FileIndex: 0, Status: TorrentPeekQueued, HeadBytes: 1 << 20}
	if err := repo.SavePeek(p); err != nil || p.ID == 0 {
		t.Fatalf("peek %+v %v", p, err)
	}
	p.Status, p.Raised, p.OriginalPriority = TorrentPeekDownloading, true, 0
	if err := repo.SavePeek(p); err != nil {
		t.Fatal(err)
	}
	active, err := repo.ListActivePeeks()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range active {
		found = found || a.ID == p.ID
	}
	if !found {
		t.Fatal("downloading peek is active")
	}
	// finished but still raised: still listed (priority to set back)
	p.Status = TorrentPeekFailed
	_ = repo.SavePeek(p)
	active, _ = repo.ListActivePeeks()
	found = false
	for _, a := range active {
		found = found || a.ID == p.ID
	}
	if !found {
		t.Fatal("a raised peek is listed")
	}
	// a new request of the same file replaces the row
	again := &TorrentPeek{TorrentID: tid, FileIndex: 0, Status: TorrentPeekQueued}
	if err := repo.SavePeek(again); err != nil || again.ID != p.ID {
		t.Fatalf("replace %+v %v", again, err)
	}
	cur, _ := repo.GetPeek(tid, 0)
	if cur.Status != TorrentPeekQueued || cur.Raised {
		t.Fatalf("replaced %+v", cur)
	}
	if list, _ := repo.ListPeeks(tid); len(list) != 1 {
		t.Fatalf("peeks %+v", list)
	}
	if err := repo.DeletePeek(p.ID); err != nil {
		t.Fatal(err)
	}
	if cur, _ := repo.GetPeek(tid, 0); cur != nil {
		t.Fatal("deleted")
	}

	counts, err := repo.ImageCounts([]string{"jpg", "png", "bad/ext"})
	if err != nil {
		t.Fatal(err)
	}
	if c := counts[tid]; c.Images != 2 || c.Complete != 1 {
		t.Fatalf("counts %+v", counts[tid])
	}
	if counts, _ := repo.ImageCounts([]string{"!!"}); len(counts) != 0 {
		t.Fatal("no valid extension: no count")
	}

	if err := repo.DeleteState(tid); err != nil {
		t.Fatal(err)
	}
	if st, _ := repo.GetState(tid); st != nil {
		t.Fatal("state deleted")
	}
}
