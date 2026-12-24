package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

func liveTorrent(hash, name, state string, progress float64, sp *uint) *LiveTorrent {
	return &LiveTorrent{DBID: uint(len(hash) + int(name[0])), Info: qbittorrent.TorrentInfo{Hash: hash, Name: name, State: state, Progress: progress, SavePath: "/downloads"}, StoragePathID: sp}
}

func snapshotOf(ts ...*LiveTorrent) *TorrentSnapshot {
	s := emptySnapshot()
	for _, t := range ts {
		s.Torrents[t.ID()] = t
	}
	s.SyncedAt = time.Now()
	return s
}

func kindsCount(m map[string][]torrentHealthItem) map[string]int {
	out := map[string]int{}
	for k, v := range m {
		out[k] = len(v)
	}
	return out
}

func TestDetectTorrentStates(t *testing.T) {
	sp := uint(2)
	errored := liveTorrent("e1", "Errored", qbittorrent.StateMissingFiles, 1, &sp)
	stalled := liveTorrent("s1", "Stalled", qbittorrent.StateStalledDL, 0.3, &sp)
	moving := liveTorrent("m1", "Moving", qbittorrent.StateDownloading, 0.3, &sp)
	stopped := liveTorrent("p1", "Stopped", qbittorrent.StateStoppedDL, 0.3, &sp)
	unmapped := liveTorrent("u1", "Unmapped", qbittorrent.StateStoppedUP, 1, nil)
	auto := liveTorrent("a1", "Auto", qbittorrent.StateStoppedUP, 1, &sp)
	auto.Info.AutoTMM = true
	snap := snapshotOf(errored, stalled, moving, stopped, unmapped, auto)

	now := time.Now()
	tracker := newTorrentStallTracker()
	tracker.observe(snap, now.Add(-2*time.Hour))
	// "moving" made progress since
	moved := *moving
	moved.Info.Completed = 10
	tracker.observe(snapshotOf(errored, stalled, &moved, stopped, unmapped, auto), now.Add(-time.Minute))

	got := detectTorrentStates(snap, tracker, time.Hour, now)
	want := map[string]int{TorrentHealthErrored: 1, TorrentHealthStalled: 1, TorrentHealthUnmapped: 1, TorrentHealthAutoTMM: 1}
	for k, n := range want {
		if len(got[k]) != n {
			t.Fatalf("%s: %d items, want %d (%v)", k, len(got[k]), n, kindsCount(got))
		}
	}
	if got[TorrentHealthStalled][0].Hash != "s1" || got[TorrentHealthStalled][0].Since == nil {
		t.Fatalf("stalled %+v", got[TorrentHealthStalled])
	}
	if got[TorrentHealthErrored][0].Detail == "" || got[TorrentHealthUnmapped][0].Hash != "u1" {
		t.Fatalf("items %+v", got)
	}
}

func TestDetectFilesAndOrphans(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) string {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return filepath.ToSlash(p)
	}
	present := write("T/present.mp4")
	linked := write("T/linked.mp4")
	write("T/cover.jpg")
	orphan := write("stray/orphan.mkv")
	write("T/partial.mp4" + qbPartSuffix)
	tor := &LiveTorrent{DBID: 7, Info: qbittorrent.TorrentInfo{Hash: "h7", Name: "T"}}
	files := []healthFile{
		{torrent: tor, index: 0, name: "T/present.mp4", priority: 1, progress: 1, localPath: present},
		{torrent: tor, index: 1, name: "T/linked.mp4", priority: 1, progress: 1, localPath: linked, linked: true},
		{torrent: tor, index: 2, name: "T/cover.jpg", priority: 1, progress: 1, localPath: filepath.ToSlash(filepath.Join(dir, "T/cover.jpg"))},
		{torrent: tor, index: 3, name: "T/gone.mp4", priority: 1, progress: 1, size: 42, localPath: filepath.ToSlash(filepath.Join(dir, "T/gone.mp4"))},
		{torrent: tor, index: 4, name: "T/skipped.mp4", priority: 0, progress: 1, localPath: filepath.ToSlash(filepath.Join(dir, "T/skipped.mp4"))},
		{torrent: tor, index: 5, name: "T/partial.mp4", priority: 1, progress: 0.5, localPath: filepath.ToSlash(filepath.Join(dir, "T/partial.mp4"))},
		{torrent: tor, index: 6, name: "Gone/dir.mp4", priority: 1, progress: 1, localPath: filepath.ToSlash(filepath.Join(dir, "Gone/dir.mp4"))},
	}
	missing, candidates, err := detectFiles(context.Background(), slices.Values(files), osDirLister, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 2 || missing[0].File != "T/gone.mp4" || missing[0].Key != "7:3" || missing[0].Size != 42 || missing[1].File != "Gone/dir.mp4" {
		t.Fatalf("missing %+v", missing)
	}
	if len(candidates) != 1 || candidates[0].LocalPath != present {
		t.Fatalf("not imported candidates %+v", candidates)
	}

	// an unreadable directory is not reported as missing
	failing := func(d string) (map[string]bool, error) {
		if strings.HasSuffix(d, "/T") {
			return nil, os.ErrPermission
		}
		return osDirLister(d)
	}
	missing, _, err = detectFiles(context.Background(), slices.Values(files), failing, 1)
	if err == nil || len(missing) != 1 {
		t.Fatalf("unreadable dir: %+v %v", missing, err)
	}

	known := newPathSet()
	for _, f := range files {
		known.add(f.localPath)
	}
	scan := scanOrphans(context.Background(), []string{filepath.ToSlash(dir)}, known, nil, 1000)
	if scan.Truncated || len(scan.Files) != 1 || scan.Files[0].Path != orphan || scan.Files[0].Size != 1 {
		t.Fatalf("orphans %+v", scan)
	}
	// the content of a torrent whose files are not known yet is not orphan
	if skipped := scanOrphans(context.Background(), []string{filepath.ToSlash(dir)}, known, []string{filepath.ToSlash(filepath.Join(dir, "stray"))}, 1000); len(skipped.Files) != 0 {
		t.Fatalf("skipped content listed: %+v", skipped.Files)
	}
	if small := scanOrphans(context.Background(), []string{filepath.ToSlash(dir)}, known, nil, 3); !small.Truncated {
		t.Fatalf("bounded scan not truncated: %+v", small)
	}

	m := NewTorrentPathMapper([]data.QBittorrentPathMapping{{QbitPath: "/a", StoragePathID: 1}, {QbitPath: "/a/sub", StoragePathID: 2}, {QbitPath: "/b", StoragePathID: 3}},
		[]data.StoragePath{{ID: 1, Path: "/data"}, {ID: 2, Path: "/data/sub"}, {ID: 3, Path: "/other"}})
	if roots := orphanRoots([]data.QBittorrentPathMapping{{QbitPath: "/a"}, {QbitPath: "/a/sub"}, {QbitPath: "/b"}}, m); len(roots) != 2 || roots[0] != "/data" || roots[1] != "/other" {
		t.Fatalf("roots %v", roots)
	}
}

func TestTorrentHealthServiceCheckAndRepairs(t *testing.T) {
	var svc *TorrentHealthService
	var imported []string
	env := newOpsTestEnv(t, func(env *opsTestEnv) {
		seedTorrent(env.torrentTestEnv, hashA, "Alpha", 1,
			qbittorrent.TorrentFile{Index: 0, Name: "Alpha/a.mp4", Size: 10, Progress: 1, Priority: 1},
			qbittorrent.TorrentFile{Index: 1, Name: "Alpha/b.mp4", Size: 20, Progress: 1, Priority: 1},
			qbittorrent.TorrentFile{Index: 2, Name: "Alpha/c.jpg", Size: 1, Progress: 1, Priority: 1},
			qbittorrent.TorrentFile{Index: 3, Name: "Alpha/d.mp4", Size: 5, Progress: 0.1, Priority: 0},
			qbittorrent.TorrentFile{Index: 4, Name: "Alpha/e.mp4", Size: 5, Progress: 1, Priority: 1},
		)
		seedTorrent(env.torrentTestEnv, hashB, "Beta", 1, qbittorrent.TorrentFile{Index: 0, Name: "Beta/x.mp4", Size: 1, Progress: 1, Priority: 1})
		env.fake.UpdateTorrent(hashB, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateMissingFiles; i.AutoTMM = true })
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: hashR, Name: "Elsewhere", SavePath: "/elsewhere", Progress: 1, State: qbittorrent.StateStoppedUP, HasMetadata: true}, nil, nil)
		env.writeFile(t, "Alpha/a.mp4")
		env.writeFile(t, "Alpha/c.jpg")
		env.writeFile(t, "Alpha/d.mp4"+qbPartSuffix)
		env.ops.scenes[env.writeFile(t, "Alpha/e.mp4")] = 9
		env.ops.scenes[env.writeFile(t, "Beta/x.mp4")] = 10
		env.writeFile(t, "loose/orphan.mkv")
		svc = NewTorrentHealthService(env.ti, env.settings, env.ops, nil, nil, env.bus, zap.NewNop())
		svc.SetImporter(func(_ context.Context, paths []string) error { imported = paths; return nil })
	})
	env.liveFilesReady(t, hashA, hashB)
	waitFor(t, "unmapped torrent row", func() bool { lt, ok := env.ti.Snapshot().Torrent(hashR); return ok && lt.DBID != 0 })
	ctx := context.Background()
	if err := svc.Check(ctx, false); err != nil {
		t.Fatal(err)
	}
	admin := userAccess(1, PermTorrentsHealth, PermFilesViewPaths, PermFilesViewSize)
	sum, err := svc.Summary(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{TorrentHealthErrored: 1, TorrentHealthMissing: 1, TorrentHealthNotImported: 1, TorrentHealthUnmapped: 1,
		TorrentHealthAutoTMM: 1, TorrentHealthOrphans: 1, TorrentHealthStalled: 0}
	for k, n := range want {
		if sum.Counts[k] != n {
			t.Fatalf("%s: %d, want %d (%+v, errors %v)", k, sum.Counts[k], n, sum.Counts, sum.Errors)
		}
	}
	if sum.MissingTorrents != 1 || sum.Orphans == nil || sum.Orphans.Size == nil || *sum.Orphans.Size != 1 || sum.CheckedAt == nil {
		t.Fatalf("summary %+v", sum)
	}

	// redaction: sizes and paths need the files permissions; orphans need the paths
	viewer := userAccess(2, PermTorrentsHealth)
	page, err := svc.Items(viewer, TorrentHealthMissing, "", 0, 10)
	if err != nil || page.Total != 1 || page.Items[0].Size != nil || page.Items[0].LocalPath != nil || page.Items[0].File != "Alpha/b.mp4" {
		t.Fatalf("viewer page %+v %v", page, err)
	}
	if _, err := svc.Items(viewer, TorrentHealthOrphans, "", 0, 10); !apperrors.IsForbidden(err) {
		t.Fatalf("orphans without paths: %v", err)
	}
	page, _ = svc.Items(admin, TorrentHealthOrphans, "orphan", 0, 10)
	if page.Total != 1 || page.Items[0].LocalPath == nil || !strings.HasSuffix(*page.Items[0].LocalPath, "loose/orphan.mkv") {
		t.Fatalf("orphans %+v", page)
	}
	if _, err := svc.Items(admin, "nope", "", 0, 10); !apperrors.IsValidation(err) {
		t.Fatalf("unknown kind: %v", err)
	}

	// repairs: nothing is ever deleted
	if _, err := svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairStop, Kind: TorrentHealthOrphans, All: true}); !apperrors.IsValidation(err) {
		t.Fatalf("orphan repair: %v", err)
	}
	if _, err := svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairDeselect, Kind: TorrentHealthMissing, Keys: []string{"999:1"}}); !apperrors.IsConflict(err) {
		t.Fatalf("stale key: %v", err)
	}
	if _, err := svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairDeselect, Kind: TorrentHealthErrored, All: true}); !apperrors.IsValidation(err) {
		t.Fatalf("deselect on errored: %v", err)
	}
	res, err := svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairDeselect, Kind: TorrentHealthMissing, All: true})
	if err != nil || res.Succeeded != 1 || res.Failed != 0 {
		t.Fatalf("deselect %+v %v", res, err)
	}
	if env.fake.Files(hashA)[1].Priority != 0 || env.fake.Files(hashA)[0].Priority != 1 {
		t.Fatalf("priorities %+v", env.fake.Files(hashA))
	}
	if sum, _ := svc.Summary(ctx, admin); sum.Counts[TorrentHealthMissing] != 0 {
		t.Fatal("deselected files still listed")
	}
	key := torrentItemKey(dbID(env.torrentTestEnv, hashB))
	res, err = svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairStop, Kind: TorrentHealthErrored, Keys: []string{key}})
	if err != nil || res.Succeeded != 1 || len(env.fake.CallsTo("torrents/stop")) != 1 {
		t.Fatalf("stop %+v %v", res, err)
	}
	res, err = svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairRecheck, Kind: TorrentHealthAutoTMM, All: true})
	if err != nil || res.Succeeded != 1 || len(env.fake.CallsTo("torrents/recheck")) != 1 {
		t.Fatalf("recheck %+v %v", res, err)
	}
	res, err = svc.Repair(ctx, 1, TorrentHealthRepairRequest{Action: TorrentRepairImport, Kind: TorrentHealthNotImported, All: true})
	if err != nil || res.Succeeded != 1 || len(imported) != 1 || !strings.HasSuffix(imported[0], "Alpha/a.mp4") {
		t.Fatalf("import %+v %v %v", res, err, imported)
	}
	if len(env.fake.Deleted()) != 0 {
		t.Fatal("a repair deleted something")
	}
}

// An unmounted (empty) save root must not report every file as missing.
func TestTorrentHealthUnavailableRoot(t *testing.T) {
	var svc *TorrentHealthService
	env := newOpsTestEnv(t, func(env *opsTestEnv) {
		seedTorrent(env.torrentTestEnv, hashA, "Alpha", 1, qbittorrent.TorrentFile{Index: 0, Name: "Alpha/a.mp4", Size: 10, Progress: 1, Priority: 1})
		svc = NewTorrentHealthService(env.ti, env.settings, env.ops, nil, nil, env.bus, zap.NewNop())
	})
	env.liveFilesReady(t, hashA)
	if err := svc.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	sum, _ := svc.Summary(context.Background(), userAccess(1, PermTorrentsHealth))
	if sum.Counts[TorrentHealthMissing] != 0 || len(sum.Errors) == 0 {
		t.Fatalf("empty root: %+v", sum)
	}
}
