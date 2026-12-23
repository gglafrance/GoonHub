package core

import (
	"context"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
)

// countingTorrentRepo records the states written by each UpsertSyncStates.
type countingTorrentRepo struct {
	*memTorrentRepo
	writes [][]string
}

func (r *countingTorrentRepo) UpsertSyncStates(states []data.TorrentSyncState, at time.Time) (map[string]uint, error) {
	var ids []string
	for _, s := range states {
		ids = append(ids, s.TorrentID)
	}
	r.writes = append(r.writes, ids)
	return r.memTorrentRepo.UpsertSyncStates(states, at)
}

func (r *countingTorrentRepo) take() [][]string {
	w := r.writes
	r.writes = nil
	return w
}

// A torrent is written when its stored state changes, not when its peers or speeds do, nor
// after a restart when nothing changed meanwhile.
func TestTorrentSyncWritesOnlyChangedStates(t *testing.T) {
	fake := qbtfake.New(t)
	ti, mem, client := newBareIntegration(t, fake)
	repo := &countingTorrentRepo{memTorrentRepo: mem}
	ti.torrentRepo = repo
	const a, b = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	for _, h := range []string{a, b} {
		fake.AddTorrent(qbittorrent.TorrentInfo{Hash: h, Name: "T" + h[:1], SavePath: "/downloads", Progress: 1, State: qbittorrent.StateStoppedUP,
			Size: 10, TotalSize: 10, HasMetadata: true, AddedOn: 100, CompletionOn: 200, Ratio: 1.25, Tags: "x, y",
			Tracker: "https://tracker.example.org/announce"}, []qbittorrent.TorrentFile{{Name: "a.mp4", Size: 10, Progress: 1, Priority: 1}}, nil)
	}
	start := func() func() {
		w := newTorrentSyncWorker(ti, client, time.Second)
		w.ctx = context.Background()
		ti.worker = w
		w.loadStored()
		return func() {
			t.Helper()
			if err := w.syncOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			w.persistDirtyFrom(w.prev, time.Now())
		}
	}
	poll := start()
	poll()
	if n := len(repo.take()); n == 0 {
		t.Fatal("the new torrents were not written")
	}
	poll()
	repo.take()

	fake.UpdateTorrent(a, func(i *qbittorrent.TorrentInfo) { i.NumLeechs, i.UpSpeed, i.Eta = 7, 1000, 60 })
	poll()
	if lt := ti.Snapshot().Torrents[a]; lt.Info.NumLeechs != 7 || lt.Info.UpSpeed != 1000 {
		t.Fatalf("live values not updated: %+v", lt.Info)
	}
	if w := repo.take(); len(w) != 0 {
		t.Fatalf("written for its peers: %v", w)
	}
	fake.UpdateTorrent(a, func(i *qbittorrent.TorrentInfo) { i.Uploaded = 4096 })
	poll()
	if w := repo.take(); len(w) != 1 || len(w[0]) != 1 || w[0][0] != a {
		t.Fatalf("uploaded bytes: %v", w)
	}
	if row, _ := mem.GetByTorrentID(a); row.Uploaded != 4096 {
		t.Fatalf("stored %+v", row)
	}

	// restart: a full update of unchanged torrents
	poll = start()
	poll()
	if w := repo.take(); len(w) != 0 {
		t.Fatalf("rewritten after a restart: %v", w)
	}
	fake.UpdateTorrent(b, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateStalledUP })
	poll()
	if w := repo.take(); len(w) != 1 || w[0][0] != b {
		t.Fatalf("state change after a restart: %v", w)
	}

	// a row written by something else gets its live state again, as soon as the torrent moves
	ti.rowWritten(a)
	mem.torrents[1].TrackerHost, mem.torrents[2].TrackerHost = "other.example.org", "other.example.org"
	fake.UpdateTorrent(a, func(i *qbittorrent.TorrentInfo) { i.NumLeechs = 8 })
	poll()
	if w := repo.take(); len(w) != 1 || w[0][0] != a {
		t.Fatalf("row written elsewhere: %v", w)
	}
	if row, _ := mem.GetByTorrentID(a); row.TrackerHost != "tracker.example.org" {
		t.Fatalf("tracker host %q", row.TrackerHost)
	}

	// removed then added again: written, the row is no longer marked removed
	info, _ := fake.Torrent(b)
	files := fake.Files(b)
	fake.RemoveTorrent(b)
	poll()
	if row, _ := mem.GetByTorrentID(b); row.RemovedFromClientAt == nil {
		t.Fatal("not marked removed")
	}
	repo.take()
	fake.AddTorrent(info, files, nil)
	poll()
	if row, _ := mem.GetByTorrentID(b); row.RemovedFromClientAt != nil {
		t.Fatal("still marked removed")
	}
}

func TestMergeSyncStateMirrorsTheUpsert(t *testing.T) {
	added, id := time.Unix(100, 0), uint(3)
	stored := data.TorrentSyncState{TorrentID: "a", InfoHashV1: "v1", InfoHashV2: "v2", Name: "N", Tags: []string{"x"}, Progress: 1,
		TotalSize: 10, IsPrivate: true, TrackerHost: "t", Comment: "c", AddedAt: &added, StoragePathID: &id}
	same := added.UTC()
	other := uint(3)
	empty := data.TorrentSyncState{TorrentID: "a", Name: "N", Tags: []string{"x"}, Progress: 1.5, StoragePathID: &other}
	if m := mergeSyncState(stored, empty); !sameSyncState(stored, m) {
		t.Fatalf("empty values must keep the stored ones: %+v", m)
	}
	empty.AddedAt = &same
	if !sameSyncState(stored, mergeSyncState(stored, empty)) {
		t.Fatal("the same instant in another zone is not a change")
	}
	for name, change := range map[string]func(*data.TorrentSyncState){
		"name":         func(s *data.TorrentSyncState) { s.Name = "" },
		"tags":         func(s *data.TorrentSyncState) { s.Tags = nil },
		"progress":     func(s *data.TorrentSyncState) { s.Progress = 0.9 },
		"storage path": func(s *data.TorrentSyncState) { s.StoragePathID = nil },
		"comment":      func(s *data.TorrentSyncState) { s.Comment = "d" },
		"completed":    func(s *data.TorrentSyncState) { s.CompletedAt = &added },
		"seeding time": func(s *data.TorrentSyncState) { s.SeedingTime = 1 },
	} {
		next := empty
		change(&next)
		if sameSyncState(stored, mergeSyncState(stored, next)) {
			t.Errorf("%s: change not seen", name)
		}
	}
}

// The status event tells a change of the connection, and the load while qBittorrent is slow.
func TestTorrentStatusEventOnlyOnNews(t *testing.T) {
	ti, _, _ := newBareIntegration(t, qbtfake.New(t))
	id, events := ti.eventBus.Subscribe()
	defer ti.eventBus.Unsubscribe(id)
	now := time.Now()
	count := func() int {
		n := 0
		for {
			select {
			case <-events:
				n++
			case <-time.After(50 * time.Millisecond):
				return n
			}
		}
	}
	ti.setConnection(true, "", "v5.0", "2.11", &now)
	if n := count(); n != 1 {
		t.Fatalf("connected: %d events", n)
	}
	for range 5 {
		ti.setConnection(true, "", "", "", &now)
	}
	if n := count(); n != 0 {
		t.Fatalf("nothing new: %d events", n)
	}
	if st := ti.Status(); st.Version != "v5.0" || !st.Connected {
		t.Fatalf("status %+v", st)
	}
	for range 8 {
		ti.limiter.Observe(3 * time.Second)
	}
	for range 3 {
		ti.setConnection(true, "", "", "", &now)
	}
	if n := count(); n != 3 {
		t.Fatalf("slow: %d events", n)
	}
	for range 40 {
		ti.limiter.Observe(10 * time.Millisecond)
	}
	for range 3 {
		ti.setConnection(true, "", "", "", &now)
	}
	if n := count(); n != 1 {
		t.Fatalf("recovered: %d events", n)
	}
	for range 3 {
		ti.setConnection(false, "down", "", "", nil)
	}
	if n := count(); n != 1 {
		t.Fatalf("lost: %d events", n)
	}
}

// Once no peek is active, the worker reads nothing until one is saved.
func TestPeekWorkerReadsOnlyWhenAPeekMayBeActive(t *testing.T) {
	ti, repo, _ := newBareIntegration(t, qbtfake.New(t))
	prev := &countingPreviewRepo{memPreviewRepo: newMemPreviewRepo(repo)}
	svc := NewTorrentPreviewService(ti, prev, repo, nil, t.TempDir(), nil)
	ctx := context.Background()
	for range 5 {
		svc.peekTick(ctx)
	}
	if prev.lists != 1 {
		t.Fatalf("%d reads without a peek", prev.lists)
	}
	p := &data.TorrentPeek{TorrentID: 1, Status: data.TorrentPeekReady, Raised: true}
	if err := svc.savePeek(p); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		svc.peekTick(ctx)
	}
	if prev.lists != 4 {
		t.Fatalf("%d reads with a peek to restore", prev.lists)
	}
	p.Raised = false
	if err := svc.savePeek(p); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		svc.peekTick(ctx)
	}
	if prev.lists != 5 {
		t.Fatalf("%d reads once restored", prev.lists)
	}
}

type countingPreviewRepo struct {
	*memPreviewRepo
	lists int
}

func (r *countingPreviewRepo) ListActivePeeks() ([]data.TorrentPeek, error) {
	r.lists++
	return r.memPreviewRepo.ListActivePeeks()
}
