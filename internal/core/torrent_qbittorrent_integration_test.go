package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// Integration tests of the integration against a real qBittorrent (scripts/qbittorrent-it.sh,
// docs/TORRENTS.md "Testing"). Skipped unless GOONHUB_TEST_QBITTORRENT_URL and
// GOONHUB_TEST_QBITTORRENT_DATA_DIR are set. The data directory is seen at the same path by
// qBittorrent and by the tests, mapped to a storage path with that same path.

// realTorrentEnv is the integration running against the real qBittorrent, with a unique data
// directory (removed at the end) mapped to storage path 2.
type realTorrentEnv struct {
	*torrentTestEnv
	dir string
}

func newRealTorrentEnv(t *testing.T, configure func(env *torrentTestEnv)) *realTorrentEnv {
	t.Helper()
	base := os.Getenv("GOONHUB_TEST_QBITTORRENT_URL")
	dataDir := os.Getenv("GOONHUB_TEST_QBITTORRENT_DATA_DIR")
	if base == "" || dataDir == "" {
		t.Skip("set GOONHUB_TEST_QBITTORRENT_URL and GOONHUB_TEST_QBITTORRENT_DATA_DIR (scripts/qbittorrent-it.sh)")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	dir := filepath.Join(dataDir, "core-"+hex.EncodeToString(b))
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(dir, 0o777)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	env := &torrentTestEnv{
		repo:  newMemTorrentRepo(),
		paths: &memStoragePathRepo{paths: []data.StoragePath{{ID: 2, Name: "IT", Path: dir}}},
		hooks: NewTorrentHooks(zap.NewNop()),
		bus:   NewEventBus(zap.NewNop()),
	}
	sp := uint(2)
	env.settings = &memQBSettingsRepo{row: data.QBittorrentSettings{
		ID: 1, Enabled: true, BaseURL: base, Username: os.Getenv("GOONHUB_TEST_QBITTORRENT_USERNAME"),
		Password: os.Getenv("GOONHUB_TEST_QBITTORRENT_PASSWORD"), PollIntervalMs: 500, DefaultCategory: "",
		DefaultStoragePathID: &sp, PathMappings: data.QBittorrentPathMappings{{QbitPath: dir, StoragePathID: 2}},
	}}
	env.ti = NewTorrentIntegration(env.settings, env.paths, env.repo, qbittorrent.NewFactory(), env.hooks, env.bus, "", zap.NewNop())
	if configure != nil {
		configure(env)
	}
	env.ti.Start()
	t.Cleanup(env.ti.Stop)
	waitForLong(t, "connected", 20*time.Second, func() bool { return env.ti.Status().Connected })
	return &realTorrentEnv{torrentTestEnv: env, dir: dir}
}

// waitForLong polls cond until true.
func waitForLong(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// writeRandomFile writes size random bytes (directories made world-writable for the
// qBittorrent container user).
func writeRandomFile(t *testing.T, path string, size int) []byte {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Dir(path), 0o777)
	b := make([]byte, size)
	_, _ = rand.Read(b)
	if err := os.WriteFile(path, b, 0o666); err != nil {
		t.Fatal(err)
	}
	return b
}

// The whole add flow on a real qBittorrent: a torrent built from files already on disk is
// inspected and added with a file selection (start mode), completes after the check without
// any peer, is synced (row, archive, files), the guard reports the unselected partial file,
// then it is removed keeping the files.
func TestTorrentIntegrationRealQBittorrentAddFlow(t *testing.T) {
	var completed = make(chan string, 4)
	env := newRealTorrentEnv(t, func(env *torrentTestEnv) {
		env.hooks.OnTorrentCompleted(func(_ context.Context, lt *LiveTorrent) { completed <- lt.ID() })
	})
	content := filepath.Join(env.dir, "Pack")
	writeRandomFile(t, filepath.Join(content, "video.mp4"), 300_000)
	writeRandomFile(t, filepath.Join(content, "thumbs", "1.jpg"), 20_000)
	writeRandomFile(t, filepath.Join(content, "extra.mkv"), 6*16384) // ends on a piece boundary: the selected files can complete without it
	raw, err := torrentmeta.BuildFromPath(content, torrentmeta.BuildOptions{PieceLength: 16 << 10, Private: true,
		Trackers: [][]string{{"http://127.0.0.1:1/passkey/announce"}}})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	// extra.mkv is not selected: move it away so that only the selected files exist
	if err := os.Rename(filepath.Join(content, "extra.mkv"), filepath.Join(env.dir, "extra.mkv.bak")); err != nil {
		t.Fatal(err)
	}

	add := NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	user := userAccess(1, PermTorrentsAdd, PermFilesViewSize)
	ctx := context.Background()
	items, err := add.Inspect(ctx, user, []TorrentUpload{{Filename: "pack.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" || items[0].FileCount != 3 {
		t.Fatalf("inspect %+v %v", items, err)
	}
	var selected []int
	for _, f := range meta.Files {
		if filepath.Ext(f.Path) != ".mkv" {
			selected = append(selected, f.Index)
		}
	}
	res, err := add.Add(ctx, user, []TorrentAddItem{{Token: items[0].Token, Selected: selected}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	id := meta.ID()
	t.Cleanup(func() {
		if c, err := env.ti.Client(); err == nil {
			_ = c.Delete(context.Background(), []string{id}, false)
		}
	})

	select {
	case got := <-completed:
		if got != id {
			t.Fatalf("completed %s, want %s", got, id)
		}
	case <-time.After(60 * time.Second):
		lt, _ := env.ti.Snapshot().Torrent(id)
		t.Fatalf("the torrent never completed: %+v", lt)
	}
	waitForLong(t, "files synced", 20*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(id)
		return ok && lt.Files != nil && lt.Info.Progress >= 1 && lt.DBID != 0
	})
	lt, _ := env.ti.Snapshot().Torrent(id)
	if lt.StoragePathID == nil || *lt.StoragePathID != 2 || lt.Info.AutoTMM {
		t.Fatalf("live torrent %+v", lt.Info)
	}
	for _, f := range lt.Files {
		want := 1
		if filepath.Ext(f.Name) == ".mkv" {
			want = 0
		}
		if f.Priority != want {
			t.Fatalf("file %s priority %d, want %d", f.Name, f.Priority, want)
		}
		local, _, _ := env.ti.Mapper().LocalFilePath(lt.Info.SavePath, f.Name)
		if env.ti.IsIncomplete(local) != (f.Progress < 1) {
			t.Fatalf("guard for %s (progress %.2f)", local, f.Progress)
		}
	}
	if raw, _ := env.repo.GetMetainfo(lt.DBID); raw == nil {
		t.Fatal("not archived")
	}
	waitForLong(t, "file rows", 20*time.Second, func() bool {
		rows, _ := env.repo.ListFiles(lt.DBID)
		return len(rows) == 3
	})

	svc := NewTorrentService(env.ti, env.repo, env.paths, zap.NewNop())
	if err := svc.Delete(ctx, userAccess(1, PermTorrentsDelete), TorrentDeleteRequest{IDs: []uint{lt.DBID}}); err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "removed", 20*time.Second, func() bool { _, ok := env.ti.Snapshot().Torrent(id); return !ok })
	if _, err := os.Stat(filepath.Join(content, "video.mp4")); err != nil {
		t.Fatalf("the files must be kept: %v", err)
	}
	row, _ := env.repo.GetByID(lt.DBID)
	if row.RemovedFromClientAt == nil {
		t.Fatal("row not marked removed")
	}
}
