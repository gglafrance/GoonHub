package core

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// The ops feature against a real qBittorrent (scripts/qbittorrent-it.sh): bulk stop, start
// and category with per-torrent results, then the stream-aware throttling writes the
// alternative limits and toggles the alternative speed mode on and off.
func TestTorrentOpsIntegrationRealQBittorrent(t *testing.T) {
	env := newRealTorrentEnv(t, nil)
	ctx := context.Background()
	client, err := env.ti.Client()
	if err != nil {
		t.Fatal(err)
	}

	var hashes []string
	for _, name := range []string{"OpsOne", "OpsTwo"} {
		content := filepath.Join(env.dir, name)
		writeRandomFile(t, filepath.Join(content, "video.mp4"), 100_000)
		raw, err := torrentmeta.BuildFromPath(content, torrentmeta.BuildOptions{PieceLength: 16 << 10, Private: true,
			Trackers: [][]string{{"http://127.0.0.1:1/passkey/announce"}}})
		if err != nil {
			t.Fatal(err)
		}
		meta, err := torrentmeta.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := client.Add(ctx, qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: name + ".torrent", Data: raw}},
			SavePath: env.dir, Stopped: true, ContentLayout: "Original"}); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, meta.ID())
	}
	t.Cleanup(func() { _ = client.Delete(context.Background(), hashes, false) })
	waitForLong(t, "torrents synced", 30*time.Second, func() bool {
		snap := env.ti.Snapshot()
		for _, h := range hashes {
			if lt, ok := snap.Torrent(h); !ok || lt.DBID == 0 {
				return false
			}
		}
		return true
	})
	ids := []uint{}
	for _, h := range hashes {
		lt, _ := env.ti.Snapshot().Torrent(h)
		ids = append(ids, lt.DBID)
	}

	bulk := NewTorrentBulkService(NewTorrentService(env.ti, env.repo, env.paths, zap.NewNop()), zap.NewNop())
	manager := userAccess(1, PermTorrentsManage)
	res, err := bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkStart, IDs: append(ids, 999999)})
	if err != nil || res.Succeeded != 2 || res.Failed != 1 {
		t.Fatalf("start %+v %v", res, err)
	}
	waitForLong(t, "started", 30*time.Second, func() bool {
		for _, h := range hashes {
			if lt, ok := env.ti.Snapshot().Torrent(h); !ok || lt.Stopped() {
				return false
			}
		}
		return true
	})
	if res, err = bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkStop, IDs: ids}); err != nil || res.Succeeded != 2 {
		t.Fatalf("stop %+v %v", res, err)
	}
	waitForLong(t, "stopped", 30*time.Second, func() bool {
		for _, h := range hashes {
			if lt, ok := env.ti.Snapshot().Torrent(h); !ok || !lt.Stopped() {
				return false
			}
		}
		return true
	})
	const category = "goonhub-ops-it"
	if err := client.CreateCategory(ctx, category, ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.RemoveCategories(context.Background(), []string{category}) })
	waitForLong(t, "category synced", 20*time.Second, func() bool { _, ok := env.ti.Snapshot().Categories[category]; return ok })
	cat := category
	if res, err = bulk.Run(ctx, manager, TorrentBulkRequest{Action: TorrentBulkCategory, IDs: ids, Category: &cat}); err != nil || res.Succeeded != 2 {
		t.Fatalf("category %+v %v", res, err)
	}
	infos, err := client.Torrents(ctx, qbittorrent.TorrentFilter{Hashes: hashes})
	if err != nil || len(infos) != 2 {
		t.Fatalf("torrents %+v %v", infos, err)
	}
	for _, i := range infos {
		if i.Category != category || i.AutoTMM {
			t.Fatalf("category of %s: %q (auto %v)", i.Name, i.Category, i.AutoTMM)
		}
	}

	// throttling: alternative limits written, mode toggled on with a stream and off after
	ops := newMemOpsRepo(env.repo)
	settings := NewTorrentOpsSettingsService(ops, zap.NewNop())
	cfg := settings.Config()
	cfg.ThrottleEnabled, cfg.ThrottleAltDlKiB, cfg.ThrottleAltUpKiB = true, 300, 70
	if _, err := settings.Update(cfg, 1); err != nil {
		t.Fatal(err)
	}
	streams := &fakeStreams{}
	throttle := NewTorrentThrottleService(env.ti, settings, ops, streams, nil, zap.NewNop())
	if on, _ := client.SpeedLimitsMode(ctx); on {
		if err := client.ToggleSpeedLimitsMode(ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if on, _ := client.SpeedLimitsMode(context.Background()); on {
			_ = client.ToggleSpeedLimitsMode(context.Background())
		}
	})
	if err := throttle.ApplyAltLimits(ctx, settings.Config()); err != nil {
		t.Fatal(err)
	}
	prefs, err := client.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var dl, up int64
	_ = json.Unmarshal(prefs["alt_dl_limit"], &dl)
	_ = json.Unmarshal(prefs["alt_up_limit"], &up)
	if dl != 300*1024 || up != 70*1024 {
		t.Fatalf("alternative limits %d / %d", dl, up)
	}
	streams.set(1, time.Now())
	if err := throttle.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if on, err := client.SpeedLimitsMode(ctx); err != nil || !on {
		t.Fatalf("alternative mode not on with a stream: %v %v", on, err)
	}
	if !ops.row.ThrottleEngaged {
		t.Fatal("engaged state not stored")
	}
	streams.set(0, time.Now().Add(-time.Hour))
	if err := throttle.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if on, err := client.SpeedLimitsMode(ctx); err != nil || on {
		t.Fatalf("alternative mode still on without streams: %v %v", on, err)
	}
}
