package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

func TestTorrentOpsConfigDefaultsAndValidation(t *testing.T) {
	cfg := decodeTorrentOpsConfig([]byte(`{"disk_guard_enabled": true, "stall_minutes": 5}`))
	def := DefaultTorrentOpsConfig()
	if !cfg.DiskGuardEnabled || cfg.StallMinutes != 5 || cfg.HealthIntervalMinutes != def.HealthIntervalMinutes || !cfg.NotifyCompleted {
		t.Fatalf("decoded over defaults: %+v", cfg)
	}
	if bad := decodeTorrentOpsConfig([]byte(`{"health_concurrency": 0}`)); bad != def {
		t.Fatalf("invalid stored settings must fall back to the defaults: %+v", bad)
	}
	c := def
	c.DiskGuardResumeAboveGiB = c.DiskGuardStopBelowGiB
	if err := c.Validate(); !apperrors.IsValidation(err) {
		t.Fatalf("hysteresis: %v", err)
	}
	c = def
	c.ThrottleIdleSeconds = 1
	if err := c.Validate(); !apperrors.IsValidation(err) {
		t.Fatalf("idle bound: %v", err)
	}

	repo := newMemOpsRepo(newMemTorrentRepo())
	svc := NewTorrentOpsSettingsService(repo, zap.NewNop())
	var seen []bool
	svc.OnChange(func(old, cur TorrentOpsConfig) { seen = append(seen, old.ThrottleEnabled, cur.ThrottleEnabled) })
	c = svc.Config()
	c.ThrottleEnabled = true
	if _, err := svc.Update(c, 3); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] || !seen[1] || !strings.Contains(string(repo.row.Settings), `"throttle_enabled":true`) || *repo.row.UpdatedBy != 3 {
		t.Fatalf("update: %v %s", seen, repo.row.Settings)
	}
	if again := NewTorrentOpsSettingsService(repo, zap.NewNop()).Config(); !again.ThrottleEnabled {
		t.Fatal("settings not read back")
	}
}

func TestTorrentBulkService(t *testing.T) {
	env, torrents := newServiceTestEnv(t)
	bulk := NewTorrentBulkService(torrents, zap.NewNop())
	ctx := context.Background()
	a, b, r := dbID(env, hashA), dbID(env, hashB), dbID(env, hashR)
	manager := userAccess(1, PermTorrentsManage)

	old := torrentBulkChunk
	torrentBulkChunk = 1
	t.Cleanup(func() { torrentBulkChunk = old })

	// per-item results: an unknown torrent fails alone; one call per chunk
	res, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkStop, IDs: []uint{a, 424242, b, a}})
	if err != nil || res.Succeeded != 2 || res.Failed != 1 || len(res.Results) != 3 {
		t.Fatalf("stop %+v %v", res, err)
	}
	if res.Results[1].ID != 424242 || res.Results[1].OK || res.Results[1].Error == "" {
		t.Fatalf("unknown id result %+v", res.Results[1])
	}
	if calls := env.fake.CallsTo("torrents/stop"); len(calls) != 2 {
		t.Fatalf("chunked stop calls: %d", len(calls))
	}

	// permissions
	if _, err := bulk.Run(ctx, userAccess(2, PermTorrentsView), TorrentBulkRequest{Action: TorrentBulkStart, IDs: []uint{a}}); !apperrors.IsForbidden(err) {
		t.Fatalf("start without manage: %v", err)
	}
	if _, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{a}}); !apperrors.IsForbidden(err) {
		t.Fatalf("remove without delete: %v", err)
	}
	if _, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: "explode", IDs: []uint{a}}); !apperrors.IsValidation(err) {
		t.Fatalf("unknown action: %v", err)
	}

	// category: a torrent in automatic management mode is refused alone
	env.fake.UpdateTorrent(hashB, func(i *qbittorrent.TorrentInfo) { i.AutoTMM = true })
	waitFor(t, "auto tmm", func() bool { lt, _ := env.ti.Snapshot().Torrent(hashB); return lt.Info.AutoTMM })
	cat := "movies"
	res, err = bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkCategory, IDs: []uint{a, b}, Category: &cat})
	if err != nil || res.Succeeded != 1 || res.Failed != 1 || res.Results[1].ID != b || res.Results[1].OK {
		t.Fatalf("category %+v %v", res, err)
	}
	if info, _ := env.fake.Torrent(hashA); info.Category != "movies" {
		t.Fatalf("category not set: %q", info.Category)
	}
	if info, _ := env.fake.Torrent(hashB); info.Category == "movies" {
		t.Fatal("category set on an automatic torrent")
	}
	unknown := "nope"
	if _, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkCategory, IDs: []uint{a}, Category: &unknown}); !apperrors.IsValidation(err) {
		t.Fatalf("unknown category: %v", err)
	}

	// tags and share limits
	if _, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkAddTags, IDs: []uint{a}, Tags: []string{" "}}); !apperrors.IsValidation(err) {
		t.Fatalf("empty tags: %v", err)
	}
	if res, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkAddTags, IDs: []uint{a, b}, Tags: []string{"x"}}); err != nil || res.Succeeded != 2 {
		t.Fatalf("tags %+v %v", res, err)
	}
	if info, _ := env.fake.Torrent(hashA); !strings.Contains(info.Tags, "x") {
		t.Fatalf("tag not added: %q", info.Tags)
	}
	if _, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkShareLimits, IDs: []uint{a}, ShareLimits: &TorrentShareLimits{RatioLimit: -5}}); !apperrors.IsValidation(err) {
		t.Fatalf("bad share limits: %v", err)
	}
	if res, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkShareLimits, IDs: []uint{a}, ShareLimits: &TorrentShareLimits{RatioLimit: 2, SeedingTimeLimit: -1, InactiveSeedingTimeLimit: -2}}); err != nil || res.Succeeded != 1 {
		t.Fatalf("share limits %+v %v", res, err)
	}

	// remove with files: permission, confirmation naming the count, writable mapped path
	deleter := userAccess(3, PermTorrentsDelete)
	full := userAccess(4, PermTorrentsDelete, PermTorrentsDeleteFiles)
	if _, err := bulk.Run(ctx, deleter, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{a}, DeleteFiles: true, Confirm: true, ExpectedCount: 1}); !apperrors.IsForbidden(err) {
		t.Fatalf("delete files without permission: %v", err)
	}
	if _, err := bulk.Run(ctx, full, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{a}, DeleteFiles: true, ExpectedCount: 1}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentConfirmRequired) {
		t.Fatalf("delete files without confirm: %v", err)
	}
	if _, err := bulk.Run(ctx, full, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{a, r}, DeleteFiles: true, Confirm: true, ExpectedCount: 1}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentConfirmRequired) {
		t.Fatalf("delete files with a wrong count: %v", err)
	}
	if len(env.fake.Deleted()) != 0 {
		t.Fatal("refused deletions reached qBittorrent")
	}
	res, err = bulk.Run(ctx, full, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{a, r}, DeleteFiles: true, Confirm: true, ExpectedCount: 2})
	if err != nil || res.Succeeded != 1 || res.Failed != 1 || res.Results[1].ID != r {
		t.Fatalf("delete files %+v %v", res, err)
	}
	del := env.fake.Deleted()
	if len(del) != 1 || !del[0].DeleteFiles || len(del[0].Hashes) != 1 || del[0].Hashes[0] != hashA {
		t.Fatalf("deletions %+v", del)
	}
	res, err = bulk.Run(ctx, deleter, TorrentBulkRequest{Action: TorrentBulkRemove, IDs: []uint{b}})
	if err != nil || res.Succeeded != 1 {
		t.Fatalf("remove keep files %+v %v", res, err)
	}
	if del := env.fake.Deleted(); len(del) != 2 || del[1].DeleteFiles {
		t.Fatalf("keep files deletion %+v", del)
	}
}

func TestDecideDiskGuard(t *testing.T) {
	sp2, sp3 := uint(2), uint(3)
	down := liveTorrent("d1", "Down", qbittorrent.StateDownloading, 0.5, &sp2)
	seed := liveTorrent("d2", "Seed", qbittorrent.StateUploading, 1, &sp2)
	userStopped := liveTorrent("d3", "UserStopped", qbittorrent.StateStoppedDL, 0.5, &sp2)
	guardStopped := liveTorrent("d4", "GuardStopped", qbittorrent.StateStoppedDL, 0.5, &sp2)
	guardStopped.Info.Tags = "x, " + TorrentDiskGuardTag
	restarted := liveTorrent("d5", "Restarted", qbittorrent.StateDownloading, 0.5, &sp2)
	restarted.Info.Tags = TorrentDiskGuardTag
	other := liveTorrent("d6", "Other", qbittorrent.StateDownloading, 0.5, &sp3)
	unmapped := liveTorrent("d7", "Unmapped", qbittorrent.StateDownloading, 0.5, nil)
	snap := snapshotOf(down, seed, userStopped, guardStopped, restarted, other, unmapped)
	stop, resume := 20*gib, 40*gib

	plan := decideDiskGuard(snap, map[uint]int64{2: 10 * gib}, stop, resume)
	if len(plan.Stop[2]) != 1 || plan.Stop[2][0] != down || len(plan.Stop[3]) != 0 || len(plan.Resume) != 0 || len(plan.Untag) != 0 {
		t.Fatalf("low space plan %+v", plan)
	}
	// hysteresis: between the thresholds nothing changes
	if plan := decideDiskGuard(snap, map[uint]int64{2: 30 * gib}, stop, resume); len(plan.Stop)+len(plan.Resume)+len(plan.Untag) != 0 {
		t.Fatalf("hysteresis plan %+v", plan)
	}
	plan = decideDiskGuard(snap, map[uint]int64{2: 50 * gib}, stop, resume)
	if len(plan.Resume[2]) != 1 || plan.Resume[2][0] != guardStopped || len(plan.Untag[2]) != 1 || plan.Untag[2][0] != restarted || len(plan.Stop) != 0 {
		t.Fatalf("space back plan %+v", plan)
	}
}

func TestTorrentDiskGuardRounds(t *testing.T) {
	var disk *TorrentDiskService
	var mu sync.Mutex
	free := 100 * gib
	const hashD = "dddddddddddddddddddddddddddddddddddddddd"
	env := newOpsTestEnv(t, func(env *opsTestEnv) {
		seedTorrent(env.torrentTestEnv, hashA, "Down", 0.5, qbittorrent.TorrentFile{Name: "Down/a.mp4", Size: 100, Progress: 0.5, Priority: 1})
		env.fake.UpdateTorrent(hashA, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateDownloading })
		seedTorrent(env.torrentTestEnv, hashB, "Seed", 1, qbittorrent.TorrentFile{Name: "Seed/b.mp4", Size: 100, Progress: 1, Priority: 1})
		env.fake.UpdateTorrent(hashB, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateUploading })
		seedTorrent(env.torrentTestEnv, hashD, "UserStopped", 0.5, qbittorrent.TorrentFile{Name: "U/c.mp4", Size: 100, Progress: 0.5, Priority: 1})
		disk = NewTorrentDiskService(env.ti, env.paths, env.settings, env.bus, zap.NewNop())
		disk.diskSpace = func(string) (int64, int64, error) {
			mu.Lock()
			defer mu.Unlock()
			return free, 1000 * gib, nil
		}
	})
	setFree := func(v int64) {
		mu.Lock()
		free = v
		mu.Unlock()
	}
	waitFor(t, "synced", func() bool {
		lt, ok := env.ti.Snapshot().Torrent(hashA)
		return ok && lt.Info.State == qbittorrent.StateDownloading && len(env.ti.Snapshot().Torrents) == 3
	})
	ctx := context.Background()
	id, events := env.bus.SubscribeBuffered(64)
	defer env.bus.Unsubscribe(id)

	if err := disk.GuardOnce(ctx); err != nil || len(env.fake.CallsTo("torrents/stop")) != 0 {
		t.Fatalf("plenty of space: %v", err)
	}
	setFree(10 * gib)
	if err := disk.GuardOnce(ctx); err != nil {
		t.Fatal(err)
	}
	a, _ := env.fake.Torrent(hashA)
	b, _ := env.fake.Torrent(hashB)
	if !IsStoppedState(a.State) || !strings.Contains(a.Tags, TorrentDiskGuardTag) || IsStoppedState(b.State) || strings.Contains(b.Tags, TorrentDiskGuardTag) {
		t.Fatalf("after low space: %+v / %+v", a, b)
	}
	waitForEvent(t, events, TorrentDiskGuardEvent, func(d map[string]any) bool { return d["action"] == "stopped" && d["count"] == 1 })
	waitFor(t, "tag synced", func() bool { lt, _ := env.ti.Snapshot().Torrent(hashA); return hasTag(lt, TorrentDiskGuardTag) })

	st, err := disk.Status(ctx)
	if err != nil || st.GuardStopped != 1 || len(st.Paths) != 2 || !st.Paths[0].LowSpace || st.Paths[0].GuardStopped != 1 {
		t.Fatalf("status %+v %v", st, err)
	}

	setFree(30 * gib) // between the thresholds
	if err := disk.GuardOnce(ctx); err != nil || len(env.fake.CallsTo("torrents/start")) != 0 {
		t.Fatalf("hysteresis: %v", err)
	}
	setFree(50 * gib)
	if err := disk.GuardOnce(ctx); err != nil {
		t.Fatal(err)
	}
	a, _ = env.fake.Torrent(hashA)
	d, _ := env.fake.Torrent(hashD)
	if IsStoppedState(a.State) || strings.Contains(a.Tags, TorrentDiskGuardTag) || !IsStoppedState(d.State) {
		t.Fatalf("after space back: %+v / %+v", a, d)
	}
	if calls := env.fake.CallsTo("torrents/start"); len(calls) != 1 || strings.Contains(calls[0].Form.Get("hashes"), hashD) {
		t.Fatalf("start calls %+v", calls)
	}
	waitForEvent(t, events, TorrentDiskGuardEvent, func(d map[string]any) bool { return d["action"] == "resumed" })
}

func TestTorrentDiskAddChecksAndPicker(t *testing.T) {
	var disk *TorrentDiskService
	env := newOpsTestEnv(t, func(env *opsTestEnv) {
		disk = NewTorrentDiskService(env.ti, env.paths, env.settings, env.bus, zap.NewNop())
		disk.diskSpace = func(p string) (int64, int64, error) { return 60 * gib, 100 * gib, nil }
	})
	ctx := context.Background()
	_, meta := buildTestTorrent(t, "Big", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 1024)})
	plan := &TorrentAddPlan{Meta: meta, StoragePathID: 2, Priorities: map[int]int{0: 1}}
	if err := disk.checkAdd(ctx, plan); err != nil {
		t.Fatalf("warning only by default: %v", err)
	}
	env.opsConfig(t, func(c *TorrentOpsConfig) { c.DiskRefuseAdd, c.DiskReserveGiB = true, 60 })
	if err := disk.checkAdd(ctx, plan); !apperrors.IsValidation(err) {
		t.Fatalf("refusal: %v", err)
	}
	plan.Priorities[0] = 0
	if err := disk.checkAdd(ctx, plan); err != nil {
		t.Fatalf("nothing selected fits: %v", err)
	}
	if _, ok := disk.pickStoragePath(ctx); ok {
		t.Fatal("picker active while auto-pick is off")
	}
	env.opsConfig(t, func(c *TorrentOpsConfig) { c.DiskAutoPick = true })
	if id, ok := disk.pickStoragePath(ctx); !ok || id != 2 {
		t.Fatalf("picked %d %v (the read-only path must never be picked)", id, ok)
	}
	in := &InspectContext{Meta: meta, Access: userAccess(1, PermTorrentsAdd)}
	if err := disk.Annotate(ctx, in); err != nil {
		t.Fatal(err)
	}
	if len(in.torrentNotes) != 1 || in.torrentNotes[0].Kind != "disk_space" || in.torrentNotes[0].Tone != AnnotationDanger {
		t.Fatalf("annotation %+v", in.torrentNotes)
	}
}

func TestDecideThrottle(t *testing.T) {
	on := throttleState{Engaged: true}
	cases := []struct {
		name   string
		st     throttleState
		in     throttleInput
		action throttleAction
		next   throttleState
	}{
		{"idle", throttleState{}, throttleInput{Enabled: true}, throttleNone, throttleState{}},
		{"stream starts", throttleState{}, throttleInput{Enabled: true, Streaming: true}, throttleTurnOn, on},
		{"still streaming", on, throttleInput{Enabled: true, Streaming: true, AltOn: true}, throttleNone, on},
		{"streams stop", on, throttleInput{Enabled: true, AltOn: true}, throttleTurnOff, throttleState{}},
		{"user turned it off", on, throttleInput{Enabled: true, Streaming: true}, throttleNone, throttleState{Suppressed: true}},
		{"suppressed until idle", throttleState{Suppressed: true}, throttleInput{Enabled: true, Streaming: true}, throttleNone, throttleState{Suppressed: true}},
		{"suppression ends", throttleState{Suppressed: true}, throttleInput{Enabled: true}, throttleNone, throttleState{}},
		{"user turned it on", throttleState{}, throttleInput{Enabled: true, Streaming: true, AltOn: true}, throttleNone, throttleState{}},
		{"not ours to undo", throttleState{}, throttleInput{Enabled: true, AltOn: true}, throttleNone, throttleState{}},
		{"scheduler owns it", on, throttleInput{Enabled: true, Scheduler: true, AltOn: true}, throttleNone, throttleState{}},
		{"scheduler, streaming", throttleState{}, throttleInput{Enabled: true, Scheduler: true, Streaming: true}, throttleNone, throttleState{}},
		{"disabled while engaged", on, throttleInput{AltOn: true, Streaming: true}, throttleTurnOff, throttleState{}},
		{"disabled", throttleState{}, throttleInput{Streaming: true}, throttleNone, throttleState{}},
	}
	for _, c := range cases {
		action, next := decideThrottle(c.st, c.in)
		if action != c.action || next != c.next {
			t.Errorf("%s: got %v %+v, want %v %+v", c.name, action, next, c.action, c.next)
		}
	}
}

// fakeStreams is a settable StreamActivitySource.
type fakeStreams struct {
	mu     sync.Mutex
	active int
	last   time.Time
}

func (f *fakeStreams) StreamActivity() (int, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active, f.last
}

func (f *fakeStreams) set(active int, last time.Time) {
	f.mu.Lock()
	f.active, f.last = active, last
	f.mu.Unlock()
}

func TestTorrentThrottleRounds(t *testing.T) {
	streams := &fakeStreams{}
	env := newOpsTestEnv(t, nil)
	// created after the start: its background task does not run, the test drives Tick
	svc := NewTorrentThrottleService(env.ti, env.settings, env.ops, streams, env.bus, zap.NewNop())
	ctx := context.Background()
	client, err := env.ti.Client()
	if err != nil {
		t.Fatal(err)
	}
	altOn := func() bool {
		on, err := client.SpeedLimitsMode(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	setAlt := func(on bool) { env.fake.SetServerState(func(s *qbittorrent.ServerState) { s.UseAltSpeedLimits = on }) }
	toggles := func() int { return len(env.fake.CallsTo("transfer/toggleSpeedLimitsMode")) }

	// disabled: streams change nothing
	streams.set(1, time.Now())
	if err := svc.Tick(ctx); err != nil || toggles() != 0 {
		t.Fatalf("disabled: %v", err)
	}
	env.opsConfig(t, func(c *TorrentOpsConfig) { c.ThrottleEnabled, c.ThrottleAltDlKiB, c.ThrottleAltUpKiB = true, 100, 50 })
	if err := svc.ApplyAltLimits(ctx, env.settings.Config()); err != nil {
		t.Fatal(err)
	}
	if p := env.fake.Preferences(); p["alt_dl_limit"] != float64(102400) || p["alt_up_limit"] != float64(51200) {
		t.Fatalf("alt limits %v %v", p["alt_dl_limit"], p["alt_up_limit"])
	}

	// a stream: on, and remembered
	if err := svc.Tick(ctx); err != nil || !altOn() || toggles() != 1 || !env.ops.row.ThrottleEngaged {
		t.Fatalf("stream start: %v alt %v toggles %d", err, altOn(), toggles())
	}
	// the user turns it off while streaming: not turned on again
	setAlt(false)
	for range 2 {
		if err := svc.Tick(ctx); err != nil || altOn() || toggles() != 1 {
			t.Fatalf("manual off respected: %v alt %v toggles %d", err, altOn(), toggles())
		}
	}
	// streams stop: back to idle, then a new stream turns it on again
	streams.set(0, time.Now().Add(-time.Hour))
	if err := svc.Tick(ctx); err != nil || toggles() != 1 {
		t.Fatalf("idle: %v", err)
	}
	streams.set(1, time.Now())
	if err := svc.Tick(ctx); err != nil || !altOn() || toggles() != 2 {
		t.Fatalf("second stream: %v alt %v", err, altOn())
	}
	streams.set(0, time.Now().Add(-time.Hour))
	if err := svc.Tick(ctx); err != nil || altOn() || toggles() != 3 || env.ops.row.ThrottleEngaged {
		t.Fatalf("streams stop: %v alt %v toggles %d", err, altOn(), toggles())
	}
	// turned on by the user before a stream: never turned off by GoonHub
	setAlt(true)
	streams.set(1, time.Now())
	_ = svc.Tick(ctx)
	streams.set(0, time.Now().Add(-time.Hour))
	_ = svc.Tick(ctx)
	if !altOn() || toggles() != 3 {
		t.Fatalf("manual on touched: alt %v toggles %d", altOn(), toggles())
	}
	setAlt(false)

	// qBittorrent's scheduler owns the mode
	env.fake.SetPreference("scheduler_enabled", true)
	svc.mu.Lock()
	svc.schedReadAt = time.Time{}
	svc.mu.Unlock()
	streams.set(1, time.Now())
	if err := svc.Tick(ctx); err != nil || altOn() || toggles() != 3 {
		t.Fatalf("scheduler: %v alt %v", err, altOn())
	}
	if st := svc.Status(ctx); !st.SchedulerEnabled || st.Engaged {
		t.Fatalf("status %+v", st)
	}

	// engaged before a restart: the new service turns it off once the streams are gone
	env.fake.SetPreference("scheduler_enabled", false)
	env.ops.row.ThrottleEngaged = true
	setAlt(true)
	streams.set(0, time.Time{})
	restarted := NewTorrentThrottleService(env.ti, env.settings, env.ops, streams, nil, zap.NewNop())
	if err := restarted.Tick(ctx); err != nil || altOn() {
		t.Fatalf("restart undo: %v alt %v", err, altOn())
	}
}

func TestTorrentNotifyEvents(t *testing.T) {
	var notify *TorrentNotifyService
	env := newOpsTestEnv(t, func(env *opsTestEnv) {
		seedTorrent(env.torrentTestEnv, hashA, "Alpha", 1, qbittorrent.TorrentFile{Index: 0, Name: "Alpha/a.mp4", Size: 10, Progress: 1, Priority: 1},
			qbittorrent.TorrentFile{Index: 1, Name: "Alpha/b.mp4", Size: 10, Progress: 1, Priority: 1})
		notify = NewTorrentNotifyService(env.ti, env.settings, env.bus, zap.NewNop())
	})
	env.liveFilesReady(t, hashA)
	id, events := env.bus.SubscribeBuffered(256)
	defer env.bus.Unsubscribe(id)

	env.fake.UpdateTorrent(hashA, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateMissingFiles })
	waitForEvent(t, events, TorrentErrorEvent, func(d map[string]any) bool { return d["torrent_id"] == hashA && d["state"] == "missingFiles" })

	// two scenes from the same torrent: one event
	env.bus.Publish(SceneEvent{Type: "scan:scene_added", Data: map[string]any{"scene_id": uint(5), "scene_path": env.dir + "/Alpha/a.mp4", "title": "A"}})
	env.bus.Publish(SceneEvent{Type: "scan:scene_added", Data: map[string]any{"scene_id": uint(6), "scene_path": env.dir + "/Alpha/b.mp4", "title": "B"}})
	env.bus.Publish(SceneEvent{Type: "scan:scene_added", Data: map[string]any{"scene_id": uint(7), "scene_path": "/elsewhere/c.mp4", "title": "C"}})
	waitForEvent(t, events, TorrentImportedEvent, func(d map[string]any) bool {
		return d["torrent_id"] == hashA && d["count"] == 2 && d["scene_id"] == uint(5)
	})
	if s := notify.Settings(); !s.Completed || !s.DiskGuard {
		t.Fatalf("toast defaults %+v", s)
	}
}

func TestTorrentWebhookMapping(t *testing.T) {
	evs := webhookEventsFromBus(SceneEvent{Type: TorrentCompletedEvent, Data: map[string]any{"id": uint(4), "torrent_id": hashA, "name": "Pack *1*"}}, false)
	if len(evs) != 1 || evs[0].Type != WebhookEventTorrentCompleted || evs[0].Items[0].Path != "/torrents/4" || evs[0].Items[0].Title != "Pack *1*" {
		t.Fatalf("completed %+v", evs)
	}
	evs = webhookEventsFromBus(SceneEvent{Type: TorrentErrorEvent, Data: map[string]any{"id": uint(4), "name": "Pack", "state": "missingFiles"}}, false)
	if len(evs) != 1 || evs[0].Type != WebhookEventTorrentError || !strings.Contains(evs[0].Items[0].Title, "missing files") {
		t.Fatalf("error %+v", evs)
	}
	evs = webhookEventsFromBus(SceneEvent{Type: TorrentDiskGuardEvent, Data: map[string]any{"action": "stopped", "storage_name": "Data2", "free": 5 * gib, "count": 3, "names": []string{"A", "B"}}}, false)
	if len(evs) != 1 || evs[0].Type != WebhookEventTorrentDiskGuard || !strings.Contains(evs[0].Title, "stopped 3 downloads on Data2") || evs[0].Fields[0].Value != "5.0 GB" || evs[0].Description != "A\nB" {
		t.Fatalf("disk guard %+v", evs)
	}
	evs = webhookEventsFromBus(SceneEvent{Type: TorrentDiskGuardEvent, Data: map[string]any{"action": "resumed", "storage_name": "Data2", "count": 1}}, false)
	if evs[0].Severity != WebhookSeveritySuccess || !strings.Contains(evs[0].Title, "started 1 download again") {
		t.Fatalf("disk guard resumed %+v", evs)
	}
	for _, key := range []string{WebhookEventTorrentCompleted, WebhookEventTorrentError, WebhookEventTorrentDiskGuard} {
		if typ, ok := LookupWebhookEvent(key); !ok || typ.Category != "torrents" {
			t.Fatalf("%s not in the catalog", key)
		}
	}
}

// waitForEvent waits for a live event of a type whose data matches.
func waitForEvent(t *testing.T, ch <-chan SceneEvent, typ string, match func(d map[string]any) bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type != typ {
				continue
			}
			if d, ok := ev.Data.(map[string]any); ok && match(d) {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s", typ)
		}
	}
}
