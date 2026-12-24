package core

// Load on qBittorrent (docs/TORRENTS.md, "Load on qBittorrent"): adaptive polling, backfill
// budget, restart seeding from the database, request timeouts and fallbacks.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

func TestAdaptiveInterval(t *testing.T) {
	cases := []struct {
		interval, latency, want time.Duration
	}{
		{2 * time.Second, 50 * time.Millisecond, 2 * time.Second},
		{2 * time.Second, time.Second, 5 * time.Second},
		{2 * time.Second, 7 * time.Second, 35 * time.Second},
		{2 * time.Second, 35 * time.Second, torrentMaxPollInterval},
		{90 * time.Second, 35 * time.Second, 90 * time.Second},
	}
	for _, c := range cases {
		if got := adaptiveInterval(c.interval, c.latency); got != c.want {
			t.Errorf("adaptiveInterval(%v, %v) = %v, want %v", c.interval, c.latency, got, c.want)
		}
	}
}

// filesCallsFor counts the torrents/files requests the fake received for a torrent.
func filesCallsFor(fake *qbtfake.Server, hash string) int {
	n := 0
	for _, c := range fake.CallsTo("torrents/files") {
		if c.Form.Get("hash") == hash {
			n++
		}
	}
	return n
}

// newBareIntegration is an integration that is not started, with a limited client to the
// fake (tests drive a worker or the request paths by hand).
func newBareIntegration(t *testing.T, fake *qbtfake.Server) (*TorrentIntegration, *memTorrentRepo, *qbittorrent.LimitedClient) {
	t.Helper()
	repo := newMemTorrentRepo()
	paths := &memStoragePathRepo{paths: []data.StoragePath{{ID: 2, Name: "Data", Path: "/media/data"}}}
	settings := &memQBSettingsRepo{row: data.QBittorrentSettings{ID: 1, PollIntervalMs: 1000,
		PathMappings: data.QBittorrentPathMappings{{QbitPath: "/downloads", StoragePathID: 2}}}}
	ti := NewTorrentIntegration(settings, paths, repo, nil, NewTorrentHooks(zap.NewNop()), NewEventBus(zap.NewNop()), "", zap.NewNop())
	ti.mapper = NewTorrentPathMapper(settings.row.PathMappings, paths.paths)
	lim := qbittorrent.NewLimiter(qbittorrent.DefaultMaxInFlight, qbittorrent.DefaultBusyLatency)
	client := qbittorrent.NewLimitedClient(qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(),
		Username: qbtfake.DefaultUsername, Password: qbtfake.DefaultPassword}), lim)
	ti.client, ti.limiter = client, lim
	return ti, repo, client
}

func TestTorrentSyncBackfillBudget(t *testing.T) {
	fake := qbtfake.New(t)
	ti, _, client := newBareIntegration(t, fake)
	hashes := []string{
		"1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222",
		"3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444",
	}
	for i, h := range hashes {
		name := "T" + string(rune('1'+i))
		fake.AddTorrent(qbittorrent.TorrentInfo{Hash: h, Name: name, SavePath: "/downloads", Progress: 1, State: qbittorrent.StateStoppedUP,
			Size: 10, TotalSize: 10, HasMetadata: true, AddedOn: int64(100 - i)}, []qbittorrent.TorrentFile{{Name: name + "/a.mp4", Size: 10, Progress: 1, Priority: 1}}, nil)
	}
	const dl = "5555555555555555555555555555555555555555"
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: dl, Name: "Downloading", SavePath: "/downloads", Progress: 0.3, State: qbittorrent.StateDownloading,
		Size: 10, TotalSize: 10, HasMetadata: true, AddedOn: 1}, []qbittorrent.TorrentFile{{Name: "Downloading/a.mp4", Size: 10, Progress: 0.3, Priority: 1}}, nil)

	w := newTorrentSyncWorker(ti, client, time.Second)
	w.ctx = context.Background()
	load := qbittorrent.Load{Busy: true, LatencyMS: 3000}
	w.load = func() qbittorrent.Load { return load }
	w.loadStored()
	// the second newest torrent is known to be large: it is read alone
	w.storedFileCount[hashes[1]] = 4500
	ctx := context.Background()
	poll := func() {
		t.Helper()
		if err := w.syncOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}

	// busy: the active download is read (refresh), the backfill waits
	poll()
	if filesCallsFor(fake, dl) != 1 || len(fake.CallsTo("torrents/files")) != 1 {
		t.Fatalf("busy poll read %d files lists", len(fake.CallsTo("torrents/files")))
	}
	if ti.filesPending.Load() != 4 {
		t.Fatalf("pending %d", ti.filesPending.Load())
	}
	// not busy but over the backfill latency: still waiting
	load = qbittorrent.Load{LatencyMS: 800}
	poll()
	if len(fake.CallsTo("torrents/files")) != 1 {
		t.Fatal("backfill ran while qBittorrent answers slowly")
	}
	// responsive: newest first; the large one waits for a poll of its own
	load = qbittorrent.Load{LatencyMS: 20}
	poll()
	if filesCallsFor(fake, hashes[0]) != 1 || filesCallsFor(fake, hashes[1]) != 0 {
		t.Fatalf("first backfill poll: %d %d", filesCallsFor(fake, hashes[0]), filesCallsFor(fake, hashes[1]))
	}
	poll()
	if filesCallsFor(fake, hashes[1]) != 1 || filesCallsFor(fake, hashes[2]) != 1 || filesCallsFor(fake, hashes[3]) != 0 {
		t.Fatal("second backfill poll: two torrents expected")
	}
	poll()
	if filesCallsFor(fake, hashes[3]) != 1 || ti.filesPending.Load() != 0 {
		t.Fatalf("backfill did not converge: pending %d", ti.filesPending.Load())
	}
	// a user request (queued interactive) pauses the backfill too
	if backfillAllowed(qbittorrent.Load{LatencyMS: 10, QueuedInteractive: 1}) {
		t.Fatal("backfill must yield to waiting user requests")
	}
}

func TestSplitFileCandidates(t *testing.T) {
	snap := emptySnapshot()
	add := func(hash string, progress float64, state string, files bool, added int64) {
		lt := &LiveTorrent{Info: qbittorrent.TorrentInfo{Hash: hash, Progress: progress, State: state, AddedOn: added}}
		if files {
			lt.Files = []qbittorrent.TorrentFile{}
		}
		snap.Torrents[hash] = lt
	}
	add("known", 1, qbittorrent.StateUploading, true, 1)
	add("active", 0.5, qbittorrent.StateDownloading, false, 2)
	add("stoppedPartial", 0.5, qbittorrent.StateStoppedDL, false, 3)
	add("complete", 1, qbittorrent.StateStoppedUP, false, 4)
	add("asked", 1, qbittorrent.StateStoppedUP, false, 5)
	refresh, backfill := splitFileCandidates(snap, []string{"known", "active", "stoppedPartial", "complete", "asked"}, map[string]bool{"asked": true})
	if len(refresh) != 3 || refresh[0] != "active" || len(backfill) != 2 || backfill[0] != "stoppedPartial" || backfill[1] != "complete" {
		t.Fatalf("refresh %v backfill %v", refresh, backfill)
	}
}

func TestTorrentSyncRestartSeedsFilesFromTheDatabase(t *testing.T) {
	rawC, metaC := buildTestTorrent(t, "Cee", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 40000)}, torrentmeta.BuildFile{Path: "b.mp4", Data: make([]byte, 20000)})
	rawD, metaD := buildTestTorrent(t, "Dee", torrentmeta.BuildFile{Path: "d.mp4", Data: make([]byte, 30000)})
	var rec *hookRecorder
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		rec = registerRecorder(env.hooks)
		// complete, with an unwanted file partially written (boundary piece)
		files := liveFilesOf(metaC, 1)
		files[1].Priority, files[1].Progress = 0, 0.2
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: metaC.ID(), Name: "Cee", SavePath: "/downloads", ContentPath: "/downloads/Cee",
			Progress: 1, State: qbittorrent.StateStoppedUP, Size: files[0].Size, TotalSize: metaC.TotalSize, HasMetadata: true}, files, nil)
		env.fake.SetMetainfo(metaC.ID(), rawC)
		seedBuilt(env, rawD, metaD, 0.5)
	})
	stored := func(hash string) bool {
		row, err := env.repo.GetByTorrentID(hash)
		if err != nil {
			return false
		}
		raw, _ := env.repo.GetMetainfo(row.ID)
		fs, _ := env.repo.ListFiles(row.ID)
		return raw != nil && len(fs) > 0
	}
	waitFor(t, "structures stored", func() bool { return stored(metaC.ID()) && stored(metaD.ID()) })
	env.ti.Stop()

	// while GoonHub is stopped, Dee completes
	env.fake.UpdateTorrent(metaD.ID(), func(i *qbittorrent.TorrentInfo) { i.Progress, i.State = 1, qbittorrent.StateStoppedUP })
	env.fake.UpdateFiles(metaD.ID(), func(fs []qbittorrent.TorrentFile) {
		for i := range fs {
			fs[i].Progress = 1
		}
	})
	callsC, callsD := filesCallsFor(env.fake, metaC.ID()), filesCallsFor(env.fake, metaD.ID())
	exports := len(env.fake.CallsTo("torrents/export"))
	env.ti.Start()

	waitFor(t, "seeded snapshot", func() bool {
		c, okC := env.ti.Snapshot().Torrent(metaC.ID())
		return okC && c.Files != nil && filesCallsFor(env.fake, metaD.ID()) > callsD
	})
	c, _ := env.ti.Snapshot().Torrent(metaC.ID())
	if c.FilesLive || len(c.Files) != 2 || c.Files[1].Priority != 0 || c.Files[1].Progress != 0.2 {
		t.Fatalf("seeded files %+v live %v", c.Files, c.FilesLive)
	}
	// the scanner guard works from the stored rows
	if !env.ti.IsIncomplete("/media/data/Cee/b.mp4") || env.ti.IsIncomplete("/media/data/Cee/a.mp4") {
		t.Fatal("guard wrong on seeded files")
	}
	// a few polls later: the unchanged complete torrent was not read again, nor exported
	time.Sleep(1500 * time.Millisecond)
	if n := filesCallsFor(env.fake, metaC.ID()); n != callsC {
		t.Fatalf("unchanged torrent read again after the restart (%d -> %d)", callsC, n)
	}
	if n := len(env.fake.CallsTo("torrents/export")); n != exports {
		t.Fatalf("archived torrents exported again (%d -> %d)", exports, n)
	}
	// Dee changed: read again; its file that completed while GoonHub was stopped fires the
	// file hook (its import is still due), the torrent-level hook does not fire
	d, _ := env.ti.Snapshot().Torrent(metaD.ID())
	if !d.FilesLive || d.Files[0].Progress != 1 {
		t.Fatalf("changed torrent not read again: %+v", d)
	}
	waitFor(t, "catch-up file hook", func() bool { return rec.count("file:") == 1 })
	if rec.count("completed:") != 0 {
		t.Fatalf("spurious torrent hook after a restart: %v", rec.events)
	}
	row, _ := env.repo.GetByTorrentID(metaD.ID())
	if fs, _ := env.repo.ListFiles(row.ID); fs[0].Progress != 1 {
		t.Fatalf("stored progress not updated: %+v", fs)
	}
	// an explicit refresh reads it again
	env.ti.RefreshFiles(metaC.ID())
	waitFor(t, "explicit refresh", func() bool {
		c, _ := env.ti.Snapshot().Torrent(metaC.ID())
		return c.FilesLive && filesCallsFor(env.fake, metaC.ID()) == callsC+1
	})
}

// A torrent complete in qBittorrent and stored as complete, whose file rows were written
// while it was still downloading (qBittorrent too slow to answer the last reads): the stale
// rows are not trusted after a restart, the files are read again and the files that are
// complete now fire the file hook (their import is due).
func TestTorrentSyncRestartReadsStaleIncompleteRowsAgain(t *testing.T) {
	rawE, metaE := buildTestTorrent(t, "Eee", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 40000)}, torrentmeta.BuildFile{Path: "b.mp4", Data: make([]byte, 20000)})
	var rec *hookRecorder
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		rec = registerRecorder(env.hooks)
		files := liveFilesOf(metaE, 1)
		files[1].Progress = 0.4
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: metaE.ID(), Name: "Eee", SavePath: "/downloads", ContentPath: "/downloads/Eee",
			Progress: 0.8, State: qbittorrent.StateDownloading, Size: metaE.TotalSize, TotalSize: metaE.TotalSize, HasMetadata: true}, files, nil)
		env.fake.SetMetainfo(metaE.ID(), rawE)
	})
	waitFor(t, "rows stored while downloading", func() bool {
		row, err := env.repo.GetByTorrentID(metaE.ID())
		if err != nil {
			return false
		}
		fs, _ := env.repo.ListFiles(row.ID)
		return len(fs) == 2 && fs[1].Progress == 0.4
	})
	env.ti.Stop()
	// it completed while the file rows were not updated; the torrent row says complete
	env.fake.UpdateTorrent(metaE.ID(), func(i *qbittorrent.TorrentInfo) { i.Progress, i.State = 1, qbittorrent.StateStoppedUP })
	env.fake.UpdateFiles(metaE.ID(), func(fs []qbittorrent.TorrentFile) {
		for i := range fs {
			fs[i].Progress = 1
		}
	})
	env.repo.mu.Lock()
	stored := env.repo.byTorrentID(metaE.ID())
	stored.Progress, stored.State = 1, qbittorrent.StateStoppedUP
	rowID := stored.ID
	env.repo.mu.Unlock()
	calls := filesCallsFor(env.fake, metaE.ID())
	env.ti.Start()

	waitFor(t, "stale rows read again", func() bool { return filesCallsFor(env.fake, metaE.ID()) > calls })
	waitFor(t, "file hook for the file completed unseen", func() bool { return rec.count("file:") == 1 })
	if env.ti.IsIncomplete("/media/data/Eee/b.mp4") {
		t.Fatal("guard still uses the stale row")
	}
	waitFor(t, "stored progress fixed", func() bool {
		fs, _ := env.repo.ListFiles(rowID)
		return len(fs) == 2 && fs[1].Progress == 1
	})
}

func TestTorrentFilesOfFallsBackWhenQBittorrentIsSlow(t *testing.T) {
	t.Parallel() // spends its time in torrentLiveTimeout
	fake := qbtfake.New(t)
	const h = "6666666666666666666666666666666666666666"
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: h, Name: "Six", SavePath: "/downloads", Progress: 0.5, HasMetadata: true},
		[]qbittorrent.TorrentFile{{Name: "Six/a.mp4", Size: 10, Progress: 0.9, Priority: 1}}, nil)
	ti, _, _ := newBareIntegration(t, fake)
	old := []qbittorrent.TorrentFile{{Name: "Six/a.mp4", Size: 10, Progress: 0.5, Priority: 1}}
	lt := &LiveTorrent{Info: qbittorrent.TorrentInfo{Hash: h, Progress: 0.5}, Files: old, FilesLive: true, FilesSyncedAt: time.Now().Add(-time.Minute)}
	ctx := context.Background()

	// incomplete with old files: live
	files, live, err := ti.FilesOf(ctx, lt)
	if err != nil || !live || files[0].Progress != 0.9 {
		t.Fatalf("live read: %+v %v %v", files, live, err)
	}
	// complete: the snapshot whatever their age
	done := *lt
	done.Info.Progress = 1
	if _, live, _ := ti.FilesOf(ctx, &done); live {
		t.Fatal("files of a complete torrent read again")
	}
	// slow qBittorrent: the old files after the timeout, the request goes on in the background
	fake.SetDelay("torrents/files", 2500*time.Millisecond)
	start := time.Now()
	files, live, err = ti.FilesOf(ctx, lt)
	if err != nil || live || files[0].Progress != 0.5 {
		t.Fatalf("fallback: %+v %v %v", files, live, err)
	}
	if d := time.Since(start); d > torrentLiveTimeout+500*time.Millisecond {
		t.Fatalf("waited %v for a slow qBittorrent", d)
	}
	// busy: the snapshot at once, no new request
	for i := 0; i < 8; i++ {
		ti.limiter.Observe(3 * time.Second)
	}
	calls := len(fake.CallsTo("torrents/files"))
	start = time.Now()
	if files, live, err := ti.FilesOf(ctx, lt); err != nil || live || files[0].Progress != 0.5 || time.Since(start) > 200*time.Millisecond {
		t.Fatalf("busy: %+v %v %v", files, live, err)
	}
	time.Sleep(50 * time.Millisecond)
	if len(fake.CallsTo("torrents/files")) != calls {
		t.Fatal("a busy qBittorrent was asked for the files")
	}
}

func TestTorrentServiceDoesNotWaitForSlowQBittorrent(t *testing.T) {
	t.Parallel() // spends its time in torrentLiveTimeout
	env, svc := newServiceTestEnv(t)
	ctx := qbittorrent.Interactive(context.Background())
	viewer := userAccess(1, PermTorrentsView)
	env.fake.SetDelay("torrents/properties", 2500*time.Millisecond)
	start := time.Now()
	d, err := svc.Get(ctx, viewer, dbID(env, hashA))
	if err != nil || d.Name != "Alpha" || d.Properties != nil {
		t.Fatalf("detail %+v %v", d, err)
	}
	if el := time.Since(start); el > torrentLiveTimeout+500*time.Millisecond {
		t.Fatalf("detail waited %v", el)
	}
	// the late answer is kept for the next request
	waitFor(t, "late properties cached", func() bool {
		_, ok := svc.props.get(hashA, time.Minute)
		return ok
	})
	d, err = svc.Get(ctx, viewer, dbID(env, hashA))
	if err != nil || d.Properties == nil {
		t.Fatalf("cached properties not served: %+v %v", d, err)
	}

	// files of a torrent gone from qBittorrent's snapshot: the stored rows
	rows, _ := env.repo.ListFiles(dbID(env, hashB))
	if len(rows) == 0 {
		t.Fatal("no stored rows")
	}
	env.fake.SetDelay("torrents/files", 2500*time.Millisecond)
	env.ti.RefreshFiles(hashB) // the snapshot is outdated: a live read is needed
	start = time.Now()
	files, err := svc.Files(ctx, viewer, dbID(env, hashB))
	if err != nil || files.Live || files.Source == "live" || len(files.Files) != 1 {
		t.Fatalf("files fallback %+v %v", files, err)
	}
	if el := time.Since(start); el > torrentLiveTimeout+500*time.Millisecond {
		t.Fatalf("files waited %v", el)
	}
}

func TestTorrentRSSListWithoutArticles(t *testing.T) {
	articles := []map[string]any{{"id": "1", "title": "One", "isRead": false}, {"id": "2", "title": "Two", "isRead": true}}
	env, svc, _, _ := newRSSEnv(t, articles)
	ctx := context.Background()
	access := userAccess(1, PermTorrentsRSS)
	withData := func() (yes, no int) {
		for _, c := range env.fake.CallsTo("rss/items") {
			if c.Form.Get("withData") == "true" {
				yes++
			} else {
				no++
			}
		}
		return yes, no
	}
	ov, err := svc.Overview(ctx, access)
	if err != nil || len(ov.Feeds) != 1 || ov.Feeds[0].ArticleCount != 2 || ov.Feeds[0].UnreadCount != 1 || ov.Feeds[0].Title != "Main feed" {
		t.Fatalf("overview %+v %v", ov, err)
	}
	if y, n := withData(); y != 1 || n != 1 {
		t.Fatalf("first overview: %d with articles, %d without", y, n)
	}
	// the list again and the articles of the feed: from the cache, no article read
	if _, err := svc.Overview(ctx, access); err != nil {
		t.Fatal(err)
	}
	feeds, err := svc.Articles(ctx, `Trackers\Main`, 0)
	if err != nil || len(feeds) != 1 || len(feeds[0].Articles) != 2 {
		t.Fatalf("articles %+v %v", feeds, err)
	}
	if y, n := withData(); y != 1 || n != 2 {
		t.Fatalf("articles read again: %d with, %d without", y, n)
	}
	// a feed change invalidates the cache
	svc.articles.invalidate()
	if _, err := svc.Articles(ctx, `Trackers\Main`, 0); err != nil {
		t.Fatal(err)
	}
	if y, _ := withData(); y != 2 {
		t.Fatalf("invalidated cache not read again: %d", y)
	}
}

func TestTorrentStatusReportsLoad(t *testing.T) {
	fake := qbtfake.New(t)
	ti, _, _ := newBareIntegration(t, fake)
	id, events := ti.eventBus.Subscribe()
	defer ti.eventBus.Unsubscribe(id)
	for i := 0; i < 8; i++ {
		ti.limiter.Observe(3 * time.Second)
	}
	ti.noteLoad()
	st := ti.Status()
	if !st.Busy || st.ClientLatencyMS < 2500 || !ti.Busy() {
		t.Fatalf("status %+v", st)
	}
	select {
	case ev := <-events:
		d := ev.Data.(map[string]any)
		if ev.Type != TorrentStatusEvent || d["busy"] != true {
			t.Fatalf("event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no status event when qBittorrent became busy")
	}
	if ti.WaitResponsive(context.Background(), 50*time.Millisecond) {
		t.Fatal("WaitResponsive while busy")
	}
	for i := 0; i < 40; i++ {
		ti.limiter.Observe(10 * time.Millisecond)
	}
	if st := ti.Status(); st.Busy {
		t.Fatalf("recovered status %+v", st)
	}
	if !ti.WaitResponsive(context.Background(), 50*time.Millisecond) {
		t.Fatal("WaitResponsive when responsive")
	}
}

// A v2 or hybrid torrent is never exported from qBittorrent: rebuilding its merkle trees
// freezes qBittorrent's main thread for minutes (measured in production).
func TestTorrentSyncNeverExportsV2Torrents(t *testing.T) {
	rawV1, metaV1 := buildTestTorrent(t, "One", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 30000)})
	const v2ID = "abababababababababababababababababababab"
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: metaV1.ID(), Name: "One", SavePath: "/downloads", ContentPath: "/downloads/One",
			Progress: 1, State: qbittorrent.StateStoppedUP, Size: metaV1.TotalSize, TotalSize: metaV1.TotalSize, HasMetadata: true}, liveFilesOf(metaV1, 1), nil)
		env.fake.SetMetainfo(metaV1.ID(), rawV1)
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: v2ID, InfohashV2: v2ID + "abababababababababababab", Name: "Two", SavePath: "/downloads",
			ContentPath: "/downloads/Two.mp4", Progress: 1, State: qbittorrent.StateStoppedUP, Size: 10, TotalSize: 10, HasMetadata: true},
			[]qbittorrent.TorrentFile{{Name: "Two.mp4", Size: 10, Progress: 1, Priority: 1}}, nil)
	})
	waitFor(t, "both structures stored", func() bool {
		for _, id := range []string{metaV1.ID(), v2ID} {
			row, err := env.repo.GetByTorrentID(id)
			if err != nil {
				return false
			}
			if fs, _ := env.repo.ListFiles(row.ID); len(fs) == 0 {
				return false
			}
		}
		return true
	})
	for _, c := range env.fake.CallsTo("torrents/export") {
		if c.Form.Get("hash") == v2ID {
			t.Fatal("a v2 torrent was exported")
		}
	}
	row, _ := env.repo.GetByTorrentID(metaV1.ID())
	if raw, _ := env.repo.GetMetainfo(row.ID); raw == nil {
		t.Fatal("the v1 torrent was not archived")
	}
	if !exportIsExpensive(qbittorrent.TorrentInfo{InfohashV2: "x"}) || exportIsExpensive(qbittorrent.TorrentInfo{}) {
		t.Fatal("exportIsExpensive")
	}
}

// More stale seeded torrents than one poll's refresh budget: none is forgotten (an unchanged
// torrent does not come back by itself, the request is kept until read).
func TestTorrentSyncRestartRereadsEveryStaleTorrent(t *testing.T) {
	const n = torrentFilesPerPoll + 8
	metas := make([]*torrentmeta.Torrent, n)
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		for i := range metas {
			raw, meta := buildTestTorrent(t, fmt.Sprintf("Stale%02d", i), torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 20000+i)})
			metas[i] = meta
			files := liveFilesOf(meta, 1)
			files[0].Progress = 0.4
			env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: meta.ID(), Name: meta.Name, SavePath: "/downloads", ContentPath: "/downloads/" + meta.Name,
				Progress: 0.4, State: qbittorrent.StateDownloading, Size: meta.TotalSize, TotalSize: meta.TotalSize, HasMetadata: true}, files, nil)
			env.fake.SetMetainfo(meta.ID(), raw)
		}
	})
	waitFor(t, "rows stored while downloading", func() bool {
		for _, m := range metas {
			row, err := env.repo.GetByTorrentID(m.ID())
			if err != nil {
				return false
			}
			fs, _ := env.repo.ListFiles(row.ID)
			if raw, _ := env.repo.GetMetainfo(row.ID); raw == nil || len(fs) != 1 || fs[0].Progress != 0.4 {
				return false
			}
		}
		return true
	})
	env.ti.Stop()
	calls := map[string]int{}
	for _, m := range metas {
		env.fake.UpdateTorrent(m.ID(), func(i *qbittorrent.TorrentInfo) { i.Progress, i.State = 1, qbittorrent.StateStoppedUP })
		env.fake.UpdateFiles(m.ID(), func(fs []qbittorrent.TorrentFile) { fs[0].Progress = 1 })
		env.repo.mu.Lock()
		r := env.repo.byTorrentID(m.ID())
		r.Progress, r.State = 1, qbittorrent.StateStoppedUP
		env.repo.mu.Unlock()
		calls[m.ID()] = filesCallsFor(env.fake, m.ID())
	}
	env.ti.Start()
	waitFor(t, "every stale torrent read again", func() bool {
		for _, m := range metas {
			if filesCallsFor(env.fake, m.ID()) <= calls[m.ID()] {
				return false
			}
		}
		return true
	})
}
