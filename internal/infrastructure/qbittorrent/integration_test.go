package qbittorrent_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"
)

// Integration tests against a real qBittorrent (scripts/qbittorrent-it.sh). Skipped unless
// GOONHUB_TEST_QBITTORRENT_URL is set; GOONHUB_TEST_QBITTORRENT_DATA_DIR is the data directory
// as both this process and qBittorrent see it.

func itClient(t *testing.T) *qbittorrent.HTTPClient {
	t.Helper()
	base := os.Getenv("GOONHUB_TEST_QBITTORRENT_URL")
	if base == "" {
		t.Skip("set GOONHUB_TEST_QBITTORRENT_URL (scripts/qbittorrent-it.sh) to run the qBittorrent integration tests")
	}
	return qbittorrent.NewHTTPClient(qbittorrent.Config{
		BaseURL:  base,
		Username: os.Getenv("GOONHUB_TEST_QBITTORRENT_USERNAME"),
		Password: os.Getenv("GOONHUB_TEST_QBITTORRENT_PASSWORD"),
	})
}

func itDataDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("GOONHUB_TEST_QBITTORRENT_DATA_DIR")
	if dir == "" {
		t.Skip("set GOONHUB_TEST_QBITTORRENT_DATA_DIR")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	unique := filepath.Join(dir, "it-"+hex.EncodeToString(b))
	if err := os.MkdirAll(unique, 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(unique, 0o777)
	t.Cleanup(func() { _ = os.RemoveAll(unique) })
	return unique
}

func writeRandom(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Dir(path), 0o777)
	data := make([]byte, size)
	_, _ = rand.Read(data)
	if err := os.WriteFile(path, data, 0o666); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		ok, err := cond()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func torrentInfo(ctx context.Context, c *qbittorrent.HTTPClient, hash string) (*qbittorrent.TorrentInfo, error) {
	list, err := c.Torrents(ctx, qbittorrent.TorrentFilter{Hashes: []string{hash}})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func TestIntegrationAppAndPreferences(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	v, err := c.Version(ctx)
	if err != nil || !strings.HasPrefix(v, "v5.") {
		t.Fatalf("version %q %v", v, err)
	}
	api, err := c.WebAPIVersion(ctx)
	if err != nil || qbittorrent.CompareVersions(api, "2.11.0") < 0 {
		t.Fatalf("webapi %q %v", api, err)
	}
	t.Logf("qBittorrent %s, WebAPI %s", v, api)

	prefs, err := c.Preferences(ctx)
	if err != nil || len(prefs) < 50 {
		t.Fatalf("prefs %d %v", len(prefs), err)
	}
	var before bool
	if err := json.Unmarshal(prefs["announce_to_all_tiers"], &before); err != nil {
		t.Fatalf("announce_to_all_tiers: %v", err)
	}
	if err := c.SetPreferences(ctx, map[string]any{"announce_to_all_tiers": !before}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.SetPreferences(context.Background(), map[string]any{"announce_to_all_tiers": before}) })
	prefs, _ = c.Preferences(ctx)
	var after bool
	_ = json.Unmarshal(prefs["announce_to_all_tiers"], &after)
	if after == before {
		t.Fatal("preference not changed")
	}
	if p, err := c.DefaultSavePath(ctx); err != nil || p == "" {
		t.Fatalf("default save path %q %v", p, err)
	}
	if _, err := c.TransferInfo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SpeedLimitsMode(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GlobalDownloadLimit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Log(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RSSItems(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RSSRules(ctx); err != nil {
		t.Fatal(err)
	}

	bad := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: os.Getenv("GOONHUB_TEST_QBITTORRENT_URL"), Username: "admin", Password: "wrong-password"})
	if _, err := bad.Version(ctx); !errors.Is(err, qbittorrent.ErrUnauthorized) {
		t.Fatalf("bad credentials: %v", err)
	}
}

func TestIntegrationCategoriesAndTags(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	name := "it-cat-" + hex.EncodeToString(b)
	if err := c.CreateCategory(ctx, name, "/qbt-data/x"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveCategories(context.Background(), []string{name}) })
	if err := c.CreateCategory(ctx, name, "/qbt-data/x"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("duplicate category: %v", err)
	}
	if err := c.EditCategory(ctx, name, "/qbt-data/y"); err != nil {
		t.Fatal(err)
	}
	cats, err := c.Categories(ctx)
	if err != nil || cats[name].SavePath != "/qbt-data/y" {
		t.Fatalf("categories %+v %v", cats[name], err)
	}
	if err := c.RemoveCategories(ctx, []string{name}); err != nil {
		t.Fatal(err)
	}
	if cats, _ := c.Categories(ctx); cats[name].Name != "" {
		t.Fatal("category not removed")
	}

	tag := "it-tag-" + hex.EncodeToString(b)
	if err := c.CreateTags(ctx, []string{tag}); err != nil {
		t.Fatal(err)
	}
	tags, _ := c.Tags(ctx)
	if !containsStr(tags, tag) {
		t.Fatalf("tags %v", tags)
	}
	if err := c.DeleteTags(ctx, []string{tag}); err != nil {
		t.Fatal(err)
	}
	tags, _ = c.Tags(ctx)
	if containsStr(tags, tag) {
		t.Fatal("tag not deleted")
	}
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// addAndCheck adds a torrent stopped over existing data, rechecks it and waits until every
// wanted file is complete.
func addAndCheck(t *testing.T, c *qbittorrent.HTTPClient, saveDir string, raw []byte, unwanted []int) *torrentmeta.Torrent {
	t.Helper()
	ctx := context.Background()
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	hash := qbtID(meta)
	checkMetaID(t, meta)
	res, err := c.AddTorrents(ctx, qbittorrent.AddRequest{
		Files:         []qbittorrent.AddTorrentFile{{Filename: meta.Name + ".torrent", Data: raw}},
		SavePath:      saveDir,
		Stopped:       true,
		ContentLayout: "Original",
		Tags:          []string{"goonhub-it"},
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if res.Answered && (len(res.AddedTorrentIDs) != 1 || res.AddedTorrentIDs[0] != hash) {
		t.Fatalf("add answer %+v, want id %s", res, hash)
	}
	t.Cleanup(func() { _ = c.Delete(context.Background(), []string{hash}, false) })
	waitFor(t, "torrent listed", 20*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		return ti != nil && ti.HasMetadata, err
	})
	// adding the same torrent again is refused
	if err := c.Add(ctx, qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: "dup.torrent", Data: raw}}, SavePath: saveDir, Stopped: true}); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("duplicate add: %v", err)
	}

	files, err := c.Files(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(meta.Files) {
		t.Fatalf("qBittorrent lists %d files, torrentmeta %d", len(files), len(meta.Files))
	}
	for i, f := range files {
		m := meta.Files[i]
		if f.Index != m.Index || f.Name != m.Path || f.Size != m.Size {
			t.Fatalf("file %d: qBittorrent %+v, torrentmeta %+v", i, f, m)
		}
		if len(f.PieceRange) == 2 && (f.PieceRange[0] != m.FirstPiece || f.PieceRange[1] != m.LastPiece) {
			t.Fatalf("file %d pieces: qBittorrent %v, torrentmeta %d-%d", i, f.PieceRange, m.FirstPiece, m.LastPiece)
		}
	}
	if len(unwanted) > 0 {
		if err := c.SetFilePriority(ctx, hash, unwanted, qbittorrent.PriorityDoNotDownload); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Recheck(ctx, []string{hash}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "check complete", 60*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		if err != nil || ti == nil {
			return false, err
		}
		if strings.HasPrefix(ti.State, "checking") || ti.State == qbittorrent.StateMoving {
			return false, nil
		}
		files, err := c.Files(ctx, hash)
		if err != nil {
			return false, err
		}
		for _, f := range files {
			if f.Priority != 0 && f.Progress < 1 {
				return false, nil
			}
		}
		return true, nil
	})
	files, _ = c.Files(ctx, hash)
	for _, idx := range unwanted {
		if files[idx].Priority != 0 {
			t.Fatalf("file %d priority %d", idx, files[idx].Priority)
		}
	}
	return meta
}

func TestIntegrationAddCheckExportDeleteKeepsFiles(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	dir := itDataDir(t)
	root := filepath.Join(dir, "Multi Torrent")
	writeRandom(t, filepath.Join(root, "video.mkv"), 300*1024+123)
	writeRandom(t, filepath.Join(root, "thumbs", "01.jpg"), 20*1024+7)
	writeRandom(t, filepath.Join(root, "thumbs", "02.jpg"), 5*1024)
	raw, err := torrentmeta.BuildFromPath(root, torrentmeta.BuildOptions{PieceLength: 32 * 1024, Private: true, Comment: "goonhub it"})
	if err != nil {
		t.Fatal(err)
	}
	meta := addAndCheck(t, c, dir, raw, []int{2})
	hash := qbtID(meta)
	checkMetaID(t, meta)

	ti, err := torrentInfo(ctx, c, hash)
	if err != nil || ti == nil {
		t.Fatalf("info %v", err)
	}
	if ti.AutoTMM {
		t.Fatal("automatic torrent management enabled")
	}
	if ti.State != qbittorrent.StateStoppedUP && ti.State != qbittorrent.StateStoppedDL {
		t.Fatalf("state after check: %s", ti.State)
	}
	if strings.TrimRight(ti.SavePath, "/") != dir || !ti.Private || ti.InfohashV1 != meta.InfoHashV1 {
		t.Fatalf("info %+v", ti)
	}
	props, err := c.Properties(ctx, hash)
	if err != nil || props.PieceSize != 32*1024 || props.Comment != "goonhub it" {
		t.Fatalf("props %+v %v", props, err)
	}
	states, err := c.PieceStates(ctx, hash)
	if err != nil || len(states) != meta.NumPieces {
		t.Fatalf("piece states %d (want %d) %v", len(states), meta.NumPieces, err)
	}
	hashes, err := c.PieceHashes(ctx, hash)
	if err != nil || len(hashes) != meta.NumPieces {
		t.Fatalf("piece hashes %d %v", len(hashes), err)
	}
	if h, _ := meta.PieceHashV1(0); hex.EncodeToString(h) != hashes[0] {
		t.Fatalf("piece 0 hash %s vs %s", hex.EncodeToString(h), hashes[0])
	}

	exported, err := c.ExportTorrent(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	back, err := torrentmeta.Parse(exported)
	if err != nil || qbtID(back) != hash || back.InfoHashV1 != meta.InfoHashV1 {
		t.Fatalf("export: %v", err)
	}

	md, err := c.MainData(ctx, 0)
	if err != nil || !md.FullUpdate {
		t.Fatalf("maindata %v", err)
	}
	if _, ok := md.Torrents[hash]; !ok {
		t.Fatal("torrent missing from maindata")
	}
	full, err := qbittorrent.DecodeTorrent(hash, md.Torrents[hash])
	if err != nil || full.Name != meta.Name {
		t.Fatalf("decoded %+v %v", full, err)
	}

	if err := c.Start(ctx, []string{hash}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "started", 20*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		return ti != nil && !strings.HasPrefix(ti.State, "stopped"), err
	})
	md2, err := c.MainData(ctx, md.Rid)
	if err != nil || md2.FullUpdate {
		t.Fatalf("incremental maindata %+v %v", md2, err)
	}
	if err := c.Stop(ctx, []string{hash}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped", 20*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		return ti != nil && strings.HasPrefix(ti.State, "stopped"), err
	})
	if err := c.SetShareLimits(ctx, []string{hash}, 2, 60, -2); err != nil {
		t.Fatal(err)
	}
	if err := c.AddTags(ctx, []string{hash}, []string{"goonhub-it-2"}); err != nil {
		t.Fatal(err)
	}
	ti, _ = torrentInfo(ctx, c, hash)
	if ti.RatioLimit != 2 || ti.SeedingTimeLimit != 60 || !containsStr(ti.TagList(), "goonhub-it-2") {
		t.Fatalf("limits/tags %+v", ti)
	}
	_ = c.DeleteTags(ctx, []string{"goonhub-it", "goonhub-it-2"})

	if err := c.Delete(ctx, []string{hash}, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "removed", 20*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		return ti == nil, err
	})
	for _, f := range meta.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Path))); err != nil {
			t.Fatalf("file %s gone after delete without files: %v", f.Path, err)
		}
	}
}

func TestIntegrationHybridTorrent(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	dir := itDataDir(t)
	root := filepath.Join(dir, "Hybrid")
	writeRandom(t, filepath.Join(root, "a.mp4"), 70*1024+1)
	writeRandom(t, filepath.Join(root, "b", "c.jpg"), 3*1024)
	writeRandom(t, filepath.Join(root, "z.txt"), 40*1024)
	raw, err := torrentmeta.BuildFromPath(root, torrentmeta.BuildOptions{PieceLength: 16 * 1024, Version: torrentmeta.Hybrid})
	if err != nil {
		t.Fatal(err)
	}
	meta := addAndCheck(t, c, dir, raw, nil)
	ti, err := torrentInfo(ctx, c, qbtID(meta))
	if err != nil || ti == nil {
		t.Fatalf("info %v", err)
	}
	if ti.InfohashV2 != meta.InfoHashV2 || ti.InfohashV1 != meta.InfoHashV1 || ti.Hash != qbtID(meta) {
		t.Fatalf("hashes: qBittorrent %s/%s/%s, torrentmeta %s/%s", ti.Hash, ti.InfohashV1, ti.InfohashV2, meta.InfoHashV1, meta.InfoHashV2)
	}
	if ti.Progress != 1 {
		t.Fatalf("progress %v", ti.Progress)
	}
	if err := c.Delete(ctx, []string{qbtID(meta)}, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range meta.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Path))); err != nil {
			t.Fatalf("file %s gone: %v", f.Path, err)
		}
	}
}

// qbtID is the id qBittorrent built with libtorrent 2 gives a torrent: the v2 info hash
// truncated to 40 hex digits as soon as the torrent has a v2 part (pure v2 AND hybrid), else
// the v1 info hash (libtorrent info_hash_t::get_best).
func qbtID(m *torrentmeta.Torrent) string {
	if len(m.InfoHashV2) >= 40 {
		return m.InfoHashV2[:40]
	}
	return m.InfoHashV1
}

// torrentmeta.ID must give the id qBittorrent uses.
func checkMetaID(t *testing.T, m *torrentmeta.Torrent) {
	t.Helper()
	if m.ID() != qbtID(m) {
		t.Errorf("torrentmeta ID() = %s but qBittorrent (libtorrent 2) uses %s for a %s torrent", m.ID(), qbtID(m), m.Version)
	}
}

func TestIntegrationPureV2Torrent(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	dir := itDataDir(t)
	root := filepath.Join(dir, "V2 Only")
	writeRandom(t, filepath.Join(root, "clip.mkv"), 50*1024+9)
	writeRandom(t, filepath.Join(root, "pics", "1.png"), 17*1024)
	raw, err := torrentmeta.BuildFromPath(root, torrentmeta.BuildOptions{PieceLength: 16 * 1024, Version: torrentmeta.V2})
	if err != nil {
		t.Fatal(err)
	}
	meta := addAndCheck(t, c, dir, raw, []int{1})
	ti, err := torrentInfo(ctx, c, qbtID(meta))
	if err != nil || ti == nil || ti.InfohashV2 != meta.InfoHashV2 || ti.InfohashV1 != "" {
		t.Fatalf("info %+v %v", ti, err)
	}
	if err := c.Delete(ctx, []string{qbtID(meta)}, false); err != nil {
		t.Fatal(err)
	}
}

// A magnet without peers stays without metadata; with the stop condition MetadataReceived it
// is listed (has_metadata false) and can be removed.
func TestIntegrationMagnetWithoutMetadata(t *testing.T) {
	c := itClient(t)
	ctx := context.Background()
	dir := itDataDir(t)
	raw, err := torrentmeta.Build(torrentmeta.BuildOptions{Name: "magnet-it", Files: []torrentmeta.BuildFile{{Path: "a.bin", Data: []byte("magnet test data")}}})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	hash := qbtID(meta)
	res, err := c.AddTorrents(ctx, qbittorrent.AddRequest{
		URLs:          []string{"magnet:?xt=urn:btih:" + meta.InfoHashV1 + "&dn=magnet-it"},
		SavePath:      dir,
		StopCondition: "MetadataReceived",
	})
	if err != nil {
		t.Fatalf("add magnet: %v", err)
	}
	t.Logf("magnet add answer %+v", res)
	t.Cleanup(func() { _ = c.Delete(context.Background(), []string{hash}, false) })
	waitFor(t, "magnet listed", 20*time.Second, func() (bool, error) {
		ti, err := torrentInfo(ctx, c, hash)
		return ti != nil, err
	})
	ti, _ := torrentInfo(ctx, c, hash)
	if ti.HasMetadata || ti.AutoTMM {
		t.Fatalf("magnet %+v", ti)
	}
	t.Logf("magnet state %s", ti.State)
	if files, err := c.Files(ctx, hash); err != nil || len(files) != 0 {
		t.Logf("files of a magnet without metadata: %v %v", files, err)
	}
	if err := c.Delete(ctx, []string{hash}, false); err != nil {
		t.Fatal(err)
	}
}
