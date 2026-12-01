package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// Integration tests of the previews against a real qBittorrent (scripts/qbittorrent-it.sh,
// docs/TORRENTS.md "Testing"). The peek test also needs a second qBittorrent seeding the
// data (GOONHUB_TEST_QBITTORRENT_SEED_URL and GOONHUB_TEST_QBITTORRENT_SEED_DATA_DIR, the
// seeder's /qbt-data as mounted in the test container).

// newRealPreviewEnv is the preview service on the real qBittorrent (fake media tool).
func newRealPreviewEnv(t *testing.T) (*realTorrentEnv, *TorrentPreviewService, *memPreviewRepo, *fakePreviewTool) {
	t.Helper()
	var svc *TorrentPreviewService
	var repo *memPreviewRepo
	tool := &fakePreviewTool{duration: 60}
	env := newRealTorrentEnv(t, func(env *torrentTestEnv) {
		repo = newMemPreviewRepo(env.repo)
		svc = NewTorrentPreviewService(env.ti, repo, env.repo, env.paths, t.TempDir(), zap.NewNop())
		svc.tick = 200 * time.Millisecond
		svc.SetMediaTool(tool)
	})
	return env, svc, repo, tool
}

func liveFile(env *realTorrentEnv, hash string, index int) (qbittorrent.TorrentFile, bool) {
	c, err := env.ti.Client()
	if err != nil {
		return qbittorrent.TorrentFile{}, false
	}
	files, err := c.Files(context.Background(), hash)
	if err != nil {
		return qbittorrent.TorrentFile{}, false
	}
	for _, f := range files {
		if f.Index == index {
			return f, true
		}
	}
	return qbittorrent.TorrentFile{}, false
}

// Images first on a real qBittorrent: a torrent of images and a video whose data is on disk
// for the images only is added in images first mode; the images complete after the check, the
// video stays at priority 0 and untouched; the gallery serves the images; Done applies the
// Add dialog selection.
func TestTorrentPreviewRealQBittorrentImagesFirst(t *testing.T) {
	env, svc, repo, tool := newRealPreviewEnv(t)
	content := filepath.Join(env.dir, "Gallery")
	// sizes multiple of the piece length: no piece shared between an image and the video
	writeRandomFile(t, filepath.Join(content, "thumbs", "1.jpg"), 32<<10)
	writeRandomFile(t, filepath.Join(content, "thumbs", "2.jpg"), 16<<10)
	writeRandomFile(t, filepath.Join(content, "video.mp4"), 20*16<<10)
	raw, err := torrentmeta.BuildFromPath(content, torrentmeta.BuildOptions{PieceLength: 16 << 10})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(content, "video.mp4"), filepath.Join(env.dir, "video.mp4.bak")); err != nil {
		t.Fatal(err)
	}
	video := fileIndexOf(t, meta, "video.mp4")
	img1, img2 := fileIndexOf(t, meta, "1.jpg"), fileIndexOf(t, meta, "2.jpg")

	add := NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	user := userAccess(1, PermTorrentsAdd, PermTorrentsPreview, PermFilesViewSize)
	ctx := context.Background()
	items, err := add.Inspect(ctx, user, []TorrentUpload{{Filename: "g.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" {
		t.Fatalf("inspect %+v %v", items, err)
	}
	res, err := add.Add(ctx, user, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentImagesFirstMode}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	hash := meta.ID()
	t.Cleanup(func() {
		if c, err := env.ti.Client(); err == nil {
			_ = c.Delete(context.Background(), []string{hash}, false)
		}
	})
	waitForLong(t, "images complete", 60*time.Second, func() bool {
		a, ok1 := liveFile(env, hash, img1)
		b, ok2 := liveFile(env, hash, img2)
		return ok1 && ok2 && a.Progress >= 1 && b.Progress >= 1
	})
	v, _ := liveFile(env, hash, video)
	if v.Priority != 0 || v.Progress != 0 {
		t.Fatalf("the video is untouched: %+v", v)
	}
	if a, _ := liveFile(env, hash, img1); a.Priority != 7 {
		t.Fatalf("image priority %+v", a)
	}
	if _, err := os.Stat(filepath.Join(content, "video.mp4")); !os.IsNotExist(err) {
		t.Fatalf("no video data is written: %v", err)
	}
	st, ok := repo.state(res[0].ID)
	if !ok || st.ImagesMode != data.TorrentPreviewModeAdd || len(st.WantedIndexes) != 3 {
		t.Fatalf("state %+v", st)
	}

	waitForLong(t, "synced", 20*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(hash)
		return ok && lt.DBID != 0
	})
	view, err := svc.View(ctx, user, res[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Images.Total != 2 || view.Images.Complete != 2 || len(view.Videos) != 1 || !view.Session.Active {
		t.Fatalf("view %+v", view)
	}
	p, err := svc.ImageFile(ctx, res[0].ID, img1, PreviewImageThumb)
	if err != nil || p == "" {
		t.Fatalf("image %s %v", p, err)
	}
	if tool.inputs[0] != filepath.Join(content, "thumbs", "1.jpg") {
		t.Fatalf("resized %v", tool.inputs)
	}

	if _, err := svc.Done(ctx, user, res[0].ID, TorrentPreviewDoneRequest{}); err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "selection applied", 10*time.Second, func() bool {
		v, _ := liveFile(env, hash, video)
		a, _ := liveFile(env, hash, img1)
		return v.Priority == 1 && a.Priority == 1
	})
}

// qbtSession is a minimal WebAPI session for what the client does not do (addPeers).
type qbtSession struct {
	base string
	http *http.Client
}

func newQbtSession(t *testing.T, base, user, pass string) *qbtSession {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	s := &qbtSession{base: strings.TrimRight(base, "/"), http: &http.Client{Jar: jar, Timeout: 15 * time.Second}}
	s.post(t, "auth/login", url.Values{"username": {user}, "password": {pass}})
	return s
}

func (s *qbtSession) post(t *testing.T, endpoint string, form url.Values) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, s.base+"/api/v2/"+endpoint, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", s.base)
	req.Header.Set("Origin", s.base)
	resp, err := s.http.Do(req)
	if err != nil {
		t.Fatalf("%s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		t.Fatalf("%s: %d %s", endpoint, resp.StatusCode, body)
	}
}

// The peek flow on a real qBittorrent with a local seed: a second qBittorrent seeds a video
// (upload limited); the leecher has the torrent stopped with the video unselected; the peek
// starts it, raises the video with first/last piece priority (the end of an MP4 first,
// sequential off), then the beginning (sequential on), read from torrents/pieceStates, sets
// the video back to priority 0 with most of it not downloaded, restores the toggles and stops
// the torrent again.
func TestTorrentPreviewRealQBittorrentPeekWithSeed(t *testing.T) {
	seedURL, seedDir := os.Getenv("GOONHUB_TEST_QBITTORRENT_SEED_URL"), os.Getenv("GOONHUB_TEST_QBITTORRENT_SEED_DATA_DIR")
	if seedURL == "" || seedDir == "" {
		t.Skip("set GOONHUB_TEST_QBITTORRENT_SEED_URL and GOONHUB_TEST_QBITTORRENT_SEED_DATA_DIR (a second qBittorrent seeding)")
	}
	env, svc, repo, tool := newRealPreviewEnv(t)
	if _, err := svc.UpdateSettings(1, TorrentPreviewSettingsUpdate{PeekHeadMiB: 1, PeekTailMiB: 1, PeekFrames: 2,
		MaxConcurrentPeeks: 1, PeekTimeoutMinutes: 3, CacheMaxMiB: 64, ImageExtensions: []string{"jpg"}}); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	sub := "seed-" + hex.EncodeToString(b)
	seedContent := filepath.Join(seedDir, sub, "Peek")
	writeRandomFile(t, filepath.Join(seedContent, "thumbs", "1.jpg"), 64<<10)
	writeRandomFile(t, filepath.Join(seedContent, "video.mp4"), 24<<20)
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(seedDir, sub)) })
	raw, err := torrentmeta.BuildFromPath(seedContent, torrentmeta.BuildOptions{PieceLength: 64 << 10})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	hash := meta.ID()
	video, image := fileIndexOf(t, meta, "video.mp4"), fileIndexOf(t, meta, "1.jpg")
	ctx := context.Background()

	seeder := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: seedURL, Username: os.Getenv("GOONHUB_TEST_QBITTORRENT_USERNAME"),
		Password: os.Getenv("GOONHUB_TEST_QBITTORRENT_PASSWORD")})
	if err := seeder.Add(ctx, qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: "p.torrent", Data: raw}},
		SavePath: "/qbt-data/" + sub, ContentLayout: "Original"}); err != nil {
		t.Fatalf("seeder add: %v", err)
	}
	t.Cleanup(func() { _ = seeder.Delete(context.Background(), []string{hash}, false) })
	waitForLong(t, "seeding", 60*time.Second, func() bool {
		infos, err := seeder.Torrents(ctx, qbittorrent.TorrentFilter{Hashes: []string{hash}})
		return err == nil && len(infos) == 1 && infos[0].Progress >= 1
	})

	// the leecher: the image is on disk, the video is not; added with the image only (checked
	// and complete), then stopped
	writeRandomFile(t, filepath.Join(env.dir, "Peek", "thumbs", "1.jpg"), 0)
	if err := copyFile(filepath.Join(seedContent, "thumbs", "1.jpg"), filepath.Join(env.dir, "Peek", "thumbs", "1.jpg")); err != nil {
		t.Fatal(err)
	}
	// qBittorrent (another user in its container) writes the video next to the image
	_ = os.Chmod(filepath.Join(env.dir, "Peek"), 0o777)
	add := NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	user := userAccess(1, PermTorrentsAdd, PermTorrentsPreview)
	items, err := add.Inspect(ctx, user, []TorrentUpload{{Filename: "p.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" {
		t.Fatalf("inspect %+v %v", items, err)
	}
	res, err := add.Add(ctx, user, []TorrentAddItem{{Token: items[0].Token, Selected: []int{image}, Mode: TorrentModeStart}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	client, _ := env.ti.Client()
	t.Cleanup(func() { _ = client.Delete(context.Background(), []string{hash}, false) })
	waitForLong(t, "image checked", 30*time.Second, func() bool {
		f, ok := liveFile(env, hash, image)
		return ok && f.Progress >= 1
	})
	if err := client.Stop(ctx, []string{hash}); err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "stopped", 10*time.Second, func() bool {
		info, err := freshInfo(ctx, client, hash)
		return err == nil && IsStoppedState(info.State)
	})
	// slow enough that the video cannot complete before the peek sets it back to 0
	if err := seeder.SetUploadLimit(ctx, []string{hash}, 512<<10); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimSuffix(strings.TrimPrefix(seedURL, "http://"), ":8080")
	ips, err := net.LookupHost(host)
	if err != nil || len(ips) == 0 {
		t.Fatalf("seeder address: %v", err)
	}
	waitForLong(t, "synced", 20*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(hash)
		return ok && lt.DBID != 0 && lt.Files != nil
	})
	id := res[0].ID
	if _, err := svc.RequestPeek(ctx, user, id, video); err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "peek downloading", 20*time.Second, func() bool {
		p, _ := repo.GetPeek(id, video)
		return p != nil && p.Status == data.TorrentPeekDownloading
	})
	leecher := newQbtSession(t, os.Getenv("GOONHUB_TEST_QBITTORRENT_URL"), os.Getenv("GOONHUB_TEST_QBITTORRENT_USERNAME"),
		os.Getenv("GOONHUB_TEST_QBITTORRENT_PASSWORD"))
	leecher.post(t, "torrents/addPeers", url.Values{"hashes": {hash}, "peers": {fmt.Sprintf("%s:6881", ips[0])}})
	waitForLong(t, "peek setup", 10*time.Second, func() bool {
		info, err := freshInfo(ctx, client, hash)
		return err == nil && info.FLPiecePrio && !IsStoppedState(info.State)
	})

	waitForLong(t, "peek ready", 120*time.Second, func() bool {
		p, _ := repo.GetPeek(id, video)
		if p != nil && p.Status == data.TorrentPeekFailed {
			t.Fatalf("peek failed: %s", p.Error)
		}
		return p != nil && p.Status == data.TorrentPeekReady
	})
	f, _ := liveFile(env, hash, video)
	if f.Priority != 0 {
		t.Fatalf("the video priority is set back: %+v", f)
	}
	if f.Progress >= 0.5 {
		t.Fatalf("only the beginning and the end must be downloaded: %+v", f)
	}
	states, err := client.PieceStates(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	var mf torrentmeta.File
	for _, x := range meta.Files {
		if x.Index == video {
			mf = x
		}
	}
	spans := peekPieceSpans(mf.Offset, mf.Size, meta.PieceLength, 1<<20, 1<<20)
	if !spansComplete(states, spans) {
		t.Fatalf("head and tail pieces: %v", spans)
	}
	waitForLong(t, "torrent restored", 20*time.Second, func() bool {
		info, err := freshInfo(ctx, client, hash)
		return err == nil && !info.SeqDl && !info.FLPiecePrio && IsStoppedState(info.State)
	})
	if _, frames := tool.counts(); frames < 2 {
		t.Fatalf("frames %d", frames)
	}
	t.Logf("video progress after the peek: %.3f (head+tail %d pieces of %d)", f.Progress, len(spans), mf.LastPiece-mf.FirstPiece+1)
}

func copyFile(src, dst string) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o777); err != nil {
		return err
	}
	return os.WriteFile(dst, in, 0o666)
}
