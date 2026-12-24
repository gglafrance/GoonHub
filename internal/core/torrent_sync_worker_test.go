package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"
)

// buildTestTorrent builds a multi-file v1 torrent (16 KiB pieces).
func buildTestTorrent(t *testing.T, name string, files ...torrentmeta.BuildFile) ([]byte, *torrentmeta.Torrent) {
	t.Helper()
	raw, err := torrentmeta.Build(torrentmeta.BuildOptions{Name: name, Files: files, PieceLength: 16 << 10,
		Private: true, Trackers: [][]string{{"https://tracker.example.org/passkey123/announce"}}, Comment: "test"})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return raw, meta
}

// liveFilesOf are the qBittorrent files of a parsed torrent at a progress.
func liveFilesOf(meta *torrentmeta.Torrent, progress float64) []qbittorrent.TorrentFile {
	out := make([]qbittorrent.TorrentFile, len(meta.Files))
	for i, f := range meta.Files {
		out[i] = qbittorrent.TorrentFile{Index: f.Index, Name: f.Path, Size: f.Size, Progress: progress, Priority: 1, PieceRange: []int{f.FirstPiece, f.LastPiece}}
	}
	return out
}

// seedBuilt adds a built torrent to the fake (save path /downloads) with its metainfo.
func seedBuilt(env *torrentTestEnv, raw []byte, meta *torrentmeta.Torrent, progress float64) {
	state := qbittorrent.StateStoppedDL
	if progress >= 1 {
		state = qbittorrent.StateStoppedUP
	}
	env.fake.AddTorrent(qbittorrent.TorrentInfo{
		Hash: meta.ID(), InfohashV1: meta.InfoHashV1, Name: meta.Name, SavePath: "/downloads",
		ContentPath: "/downloads/" + meta.Name, Progress: progress, State: state, Size: meta.TotalSize,
		TotalSize: meta.TotalSize, HasMetadata: true, Private: true, AddedOn: time.Now().Unix(),
		Tracker: "https://tracker.example.org/passkey123/announce",
	}, liveFilesOf(meta, progress), nil)
	env.fake.SetMetainfo(meta.ID(), raw)
}

// hookRecorder records the hook calls.
type hookRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *hookRecorder) add(s string) {
	r.mu.Lock()
	r.events = append(r.events, s)
	r.mu.Unlock()
}

func (r *hookRecorder) has(s string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e == s {
			return true
		}
	}
	return false
}

func (r *hookRecorder) count(prefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if strings.HasPrefix(e, prefix) {
			n++
		}
	}
	return n
}

func registerRecorder(h *TorrentHooks) *hookRecorder {
	rec := &hookRecorder{}
	h.OnTorrentAdded(func(_ context.Context, t *LiveTorrent) { rec.add("added:" + t.Info.Name) })
	h.OnTorrentRemoved(func(_ context.Context, t *LiveTorrent) { rec.add("removed:" + t.ID()) })
	h.OnTorrentCompleted(func(_ context.Context, t *LiveTorrent) { rec.add("completed:" + t.Info.Name) })
	h.OnFileCompleted(func(_ context.Context, t *LiveTorrent, f qbittorrent.TorrentFile) {
		rec.add("file:" + f.Name)
	})
	h.OnStateChanged(func(_ context.Context, t *LiveTorrent, old string) {
		rec.add("state:" + t.Info.Name + ":" + old + "->" + t.Info.State)
	})
	h.OnSync(func(_ context.Context, s *TorrentSnapshot) { rec.add("sync") })
	return rec
}

func TestTorrentSyncFirstSyncPersistsArchivesAndFiresHooks(t *testing.T) {
	rawA, metaA := buildTestTorrent(t, "Alpha", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 40000)}, torrentmeta.BuildFile{Path: "sub/b.jpg", Data: make([]byte, 5000)})
	rawB, metaB := buildTestTorrent(t, "Beta", torrentmeta.BuildFile{Path: "c.mkv", Data: make([]byte, 30000)})
	var rec *hookRecorder
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		rec = registerRecorder(env.hooks)
		seedBuilt(env, rawA, metaA, 1)
		seedBuilt(env, rawB, metaB, 0.5)
		// Beta was already known before this start: no "added" hook for it
		_, _ = env.repo.UpsertSyncStates([]data.TorrentSyncState{{TorrentID: metaB.ID(), Name: "Beta"}}, time.Now())
	})

	waitFor(t, "both torrents with their files", func() bool {
		snap := env.ti.Snapshot()
		a, okA := snap.Torrent(metaA.ID())
		b, okB := snap.Torrent(metaB.ID())
		return okA && okB && a.Files != nil && b.Files != nil && a.DBID != 0
	})
	waitFor(t, "added hook", func() bool { return rec.has("added:Alpha") })
	if rec.has("added:Beta") {
		t.Fatal("a torrent known before the start must not fire OnTorrentAdded")
	}
	if rec.count("completed:") != 0 {
		t.Fatal("first sync must not fire completion hooks")
	}

	snap := env.ti.Snapshot()
	a, _ := snap.Torrent(metaA.ID())
	if a.StoragePathID == nil || *a.StoragePathID != 2 || a.LocalSavePath != "/media/data" {
		t.Fatalf("mapping not applied: %+v %q", a.StoragePathID, a.LocalSavePath)
	}
	row, err := env.repo.GetByTorrentID(metaA.ID())
	if err != nil || row.Name != "Alpha" || row.State != qbittorrent.StateStoppedUP || row.TrackerHost != "tracker.example.org" {
		t.Fatalf("row %+v, %v", row, err)
	}
	waitFor(t, "archive and files rows", func() bool {
		raw, _ := env.repo.GetMetainfo(row.ID)
		files, _ := env.repo.ListFiles(row.ID)
		return raw != nil && len(files) == 2
	})
	files, _ := env.repo.ListFiles(row.ID)
	if files[1].Path != "Alpha/sub/b.jpg" || files[1].Offset != 40000 || files[1].Size != 5000 || files[0].Progress != 1 {
		t.Fatalf("files rows %+v", files)
	}
	full, _ := env.repo.GetByID(row.ID)
	if full.PieceLength != 16<<10 || full.FileCount != 2 || !full.IsPrivate || full.Comment != "test" {
		t.Fatalf("archive info not saved: %+v", full)
	}

	// Beta progresses: file completion, torrent completion, state change, live event
	id, events := env.bus.Subscribe()
	defer env.bus.Unsubscribe(id)
	env.fake.UpdateTorrent(metaB.ID(), func(i *qbittorrent.TorrentInfo) {
		i.Progress, i.State = 1, qbittorrent.StateUploading
	})
	env.fake.UpdateFiles(metaB.ID(), func(fs []qbittorrent.TorrentFile) {
		for i := range fs {
			fs[i].Progress = 1
		}
	})
	waitFor(t, "completion hooks", func() bool {
		return rec.has("completed:Beta") && rec.has("file:Beta/c.mkv") && rec.has("state:Beta:stoppedDL->uploading")
	})
	gotUpdate, gotCompleted := false, false
	timeout := time.After(3 * time.Second)
	for !(gotUpdate && gotCompleted) {
		select {
		case ev := <-events:
			switch ev.Type {
			case TorrentUpdatedEvent:
				gotUpdate = true
				d := ev.Data.(map[string]any)
				if _, ok := d["sizes"]; !ok {
					t.Fatal("torrent:updated without sizes")
				}
			case TorrentCompletedEvent:
				gotCompleted = true
			}
		case <-timeout:
			t.Fatalf("live events: updated %v completed %v", gotUpdate, gotCompleted)
		}
	}

	// Removal: hook, row kept and marked
	env.fake.RemoveTorrent(metaA.ID())
	waitFor(t, "removed hook", func() bool { return rec.has("removed:" + metaA.ID()) })
	kept, err := env.repo.GetByTorrentID(metaA.ID())
	if err != nil || kept.RemovedFromClientAt == nil {
		t.Fatalf("row of a removed torrent: %+v, %v", kept, err)
	}
	if raw, _ := env.repo.GetMetainfo(kept.ID); raw == nil {
		t.Fatal("the archive must be kept")
	}
	if rec.count("sync") == 0 {
		t.Fatal("OnSync never called")
	}
}

func TestTorrentSyncSurvivesQBittorrentRestart(t *testing.T) {
	var rec *hookRecorder
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		rec = registerRecorder(env.hooks)
		seedTorrent(env, "1111111111111111111111111111111111111111", "One", 1, qbittorrent.TorrentFile{Name: "One/a.mp4", Size: 10, Progress: 1, Priority: 1})
	})
	waitFor(t, "first sync", func() bool { return len(env.ti.Snapshot().Torrents) == 1 })
	waitFor(t, "added", func() bool { return rec.has("added:One") })
	env.fake.Restart()
	seedTorrent(env, "2222222222222222222222222222222222222222", "Two", 0, qbittorrent.TorrentFile{Name: "Two/b.mp4", Size: 10, Priority: 1})
	waitFor(t, "full resync", func() bool { return len(env.ti.Snapshot().Torrents) == 2 })
	waitFor(t, "added after restart", func() bool { return rec.has("added:Two") })
	if rec.count("added:One") != 1 || rec.count("removed:") != 0 {
		t.Fatalf("restart produced spurious hooks: %v", rec.events)
	}
	if st := env.ti.Status(); !st.Connected || st.Version == "" {
		t.Fatalf("status %+v", st)
	}
}

func TestTorrentIntegrationDisableAndUnreachable(t *testing.T) {
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		seedTorrent(env, "3333333333333333333333333333333333333333", "Three", 1)
	})
	waitFor(t, "connected", func() bool { return env.ti.Status().Connected })

	row, _ := env.settings.Get()
	row.Enabled = false
	_ = env.settings.Save(row)
	if err := env.ti.Reload(); err != nil {
		t.Fatal(err)
	}
	if env.ti.Enabled() {
		t.Fatal("still enabled")
	}
	if _, err := env.ti.Client(); !apperrors.IsTorrentError(err, apperrors.CodeTorrentsDisabled) {
		t.Fatalf("Client() = %v", err)
	}
	if len(env.ti.Snapshot().Torrents) != 0 || env.ti.IsIncomplete("/media/data/x") {
		t.Fatal("disabled integration must have an empty snapshot and a no-op guard")
	}

	row.Enabled = true
	_ = env.settings.Save(row)
	if err := env.ti.Reload(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "reconnected", func() bool { return env.ti.Status().Connected && len(env.ti.Snapshot().Torrents) == 1 })

	env.fake.Close()
	waitFor(t, "disconnected", func() bool {
		st := env.ti.Status()
		return !st.Connected && st.Error != ""
	})
}

func TestTorrentFileGuard(t *testing.T) {
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		seedTorrent(env, "4444444444444444444444444444444444444444", "Partial", 0.5,
			qbittorrent.TorrentFile{Name: "Partial/done.mp4", Size: 10, Progress: 1, Priority: 1},
			qbittorrent.TorrentFile{Name: "Partial/half.mp4", Size: 10, Progress: 0.5, Priority: 1})
		seedTorrent(env, "5555555555555555555555555555555555555555", "Done", 1,
			qbittorrent.TorrentFile{Name: "Done/ok.mp4", Size: 10, Progress: 1, Priority: 1},
			// unwanted file partially written by a boundary piece
			qbittorrent.TorrentFile{Name: "Done/skipped.mp4", Size: 10, Progress: 0.2, Priority: 0})
	})
	waitFor(t, "files", func() bool {
		snap := env.ti.Snapshot()
		a, okA := snap.Torrent("4444444444444444444444444444444444444444")
		b, okB := snap.Torrent("5555555555555555555555555555555555555555")
		return okA && okB && a.Files != nil && b.Files != nil
	})
	cases := map[string]bool{
		"/media/data/Partial/half.mp4": true,
		"/media/data/Partial/done.mp4": false,
		"/media/data/Done/ok.mp4":      false,
		"/media/data/Done/skipped.mp4": true,
		"/media/data/Other/file.mp4":   false,
		"/elsewhere/Partial/half.mp4":  false,
	}
	for p, want := range cases {
		if got := env.ti.IsIncomplete(p); got != want {
			t.Errorf("IsIncomplete(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestTorrentGuardPrefixesBeforeFilesAreKnown(t *testing.T) {
	g := &torrentGuardIndex{}
	mapper := NewTorrentPathMapper([]data.QBittorrentPathMapping{{QbitPath: "/downloads", StoragePathID: 2}}, []data.StoragePath{{ID: 2, Path: "/media/data"}})
	snap := emptySnapshot()
	snap.Torrents["x"] = &LiveTorrent{Info: qbittorrent.TorrentInfo{Hash: "x", Name: "Pack", SavePath: "/downloads", ContentPath: "/downloads/Pack", Progress: 0.1}}
	snap.Torrents["y"] = &LiveTorrent{Info: qbittorrent.TorrentInfo{Hash: "y", Name: "Full", SavePath: "/downloads", ContentPath: "/downloads/Full", Progress: 1}}
	if !g.isIncomplete(snap, mapper, "/media/data/Pack/any.mp4") {
		t.Fatal("content of an incomplete torrent without known files must be guarded")
	}
	if g.isIncomplete(snap, mapper, "/media/data/Full/any.mp4") {
		t.Fatal("a complete torrent is not guarded before its files are known")
	}
}

func TestBackoffDelay(t *testing.T) {
	if d := backoffDelay(2*time.Second, 1); d != 2*time.Second {
		t.Fatalf("first failure: %v", d)
	}
	if d := backoffDelay(2*time.Second, 3); d != 8*time.Second {
		t.Fatalf("third failure: %v", d)
	}
	if d := backoffDelay(2*time.Second, 50); d != torrentMaxBackoff {
		t.Fatalf("capped: %v", d)
	}
}
