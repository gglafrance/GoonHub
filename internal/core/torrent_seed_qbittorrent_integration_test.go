package core

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Integration tests of the seeding rotation and the RSS rules against a real qBittorrent
// (scripts/qbittorrent-it.sh, docs/TORRENTS.md "Testing"). Skipped unless
// GOONHUB_TEST_QBITTORRENT_URL and GOONHUB_TEST_QBITTORRENT_DATA_DIR are set. The RSS feed
// part also needs GOONHUB_TEST_QBITTORRENT_FEED_HOST: the host name under which qBittorrent
// reaches the test process (its container name on the gh-it network).

// addCompleteTorrent writes files under the data directory and adds their torrent stopped,
// skipping the check (complete at once). Returns the qBittorrent id.
func addCompleteTorrent(t *testing.T, env *realTorrentEnv, name string) string {
	t.Helper()
	content := filepath.Join(env.dir, name)
	writeRandomFile(t, filepath.Join(content, "video.mp4"), 50_000)
	raw, err := torrentmeta.BuildFromPath(content, torrentmeta.BuildOptions{PieceLength: 16 << 10, Private: true,
		Trackers: [][]string{{"http://127.0.0.1:1/0123456789abcdef0123456789abcdef/announce"}}})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	client, err := env.ti.Client()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Add(context.Background(), qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: name + ".torrent", Data: raw}},
		SavePath: env.dir, Stopped: true, SkipChecking: true, ContentLayout: "Original"}); err != nil {
		t.Fatal(err)
	}
	id := meta.ID()
	t.Cleanup(func() {
		if c, err := env.ti.Client(); err == nil {
			_ = c.Delete(context.Background(), []string{id}, false)
		}
	})
	return id
}

func liveState(t *testing.T, env *realTorrentEnv, id string) qbittorrent.TorrentInfo {
	t.Helper()
	client, _ := env.ti.Client()
	list, err := client.Torrents(context.Background(), qbittorrent.TorrentFilter{Hashes: []string{id}})
	if err != nil || len(list) != 1 {
		t.Fatalf("torrent %s: %v %v", id, list, err)
	}
	return list[0]
}

// The rotation on a real qBittorrent: it starts the torrents within the cap and tags them,
// stops the lowest priority one when the cap goes down, and never restarts a torrent the user
// stopped by hand.
func TestTorrentSeedRealQBittorrentRotation(t *testing.T) {
	set := baseSettings(2)
	set.MinActiveMinutes = 0
	repo := newMemSeedRepo(set, basePolicy())
	var svc *TorrentSeedService
	clock := &seedEnv{now: time.Now()}
	env := newRealTorrentEnv(t, func(env *torrentTestEnv) {
		svc = NewTorrentSeedService(env.ti, env.repo, repo, zap.NewNop())
		svc.nowFn = clock.clock
	})
	ids := []string{addCompleteTorrent(t, env, "Seed A"), addCompleteTorrent(t, env, "Seed B"), addCompleteTorrent(t, env, "Seed C")}
	waitForLong(t, "synced", 30*time.Second, func() bool {
		s := env.ti.Snapshot()
		for _, id := range ids {
			lt, ok := s.Torrent(id)
			if !ok || lt.DBID == 0 || lt.Info.Progress < 1 || !lt.Stopped() {
				return false
			}
		}
		return true
	})
	ctx := context.Background()
	res, err := svc.Run(ctx, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Plan.Start) != 2 {
		t.Fatalf("starts %+v", res.Plan.Start)
	}
	started := map[string]bool{}
	for _, it := range res.Plan.Start {
		started[it.Hash] = true
		waitForLong(t, it.Name+" started and tagged", 20*time.Second, func() bool {
			info := liveState(t, env, it.Hash)
			return !IsStoppedState(info.State) && strings.Contains(info.Tags, "goonhub:seeding")
		})
	}
	waitForLong(t, "started synced", 20*time.Second, func() bool {
		n := 0
		for _, lt := range env.ti.Snapshot().Torrents {
			if seedRunning(lt.Info.State) {
				n++
			}
		}
		return n == 2
	})

	// cap 1: one managed torrent is stopped (files untouched)
	set.MaxActive = 1
	_ = repo.SaveSettings(&set)
	res, err = svc.Run(ctx, nil, false)
	if err != nil || len(res.Plan.Stop) != 1 || len(res.Plan.Start) != 0 {
		t.Fatalf("cap 1: %+v, %v", res, err)
	}
	stopped := res.Plan.Stop[0].Hash
	waitForLong(t, "stopped", 20*time.Second, func() bool { return IsStoppedState(liveState(t, env, stopped).State) })
	waitForLong(t, "stop synced", 20*time.Second, func() bool {
		lt, _ := env.ti.Snapshot().Torrent(stopped)
		return lt.Stopped()
	})
	var kept string
	for h := range started {
		if h != stopped {
			kept = h
		}
	}

	// the user stops the kept one by hand: an override, never restarted
	client, _ := env.ti.Client()
	if err := client.Stop(ctx, []string{kept}); err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "manual stop synced", 20*time.Second, func() bool {
		lt, _ := env.ti.Snapshot().Torrent(kept)
		return lt.Stopped()
	})
	clock.advance(5 * time.Minute)
	res, err = svc.Run(ctx, nil, false)
	if err != nil || res.Summary.Overrides != 1 {
		t.Fatalf("override run %+v, %v", res, err)
	}
	for _, it := range res.Plan.Start {
		if it.Hash == kept {
			t.Fatal("the torrent stopped by hand was restarted")
		}
	}
	if !IsStoppedState(liveState(t, env, kept).State) {
		t.Fatal("the torrent stopped by hand is running")
	}
	for _, name := range []string{"Seed A", "Seed B", "Seed C"} {
		if _, err := os.Stat(filepath.Join(env.dir, name, "video.mp4")); err != nil {
			t.Fatalf("data of %s touched: %v", name, err)
		}
	}
}

// RSS rules on a real qBittorrent: a rule is saved with an explicit save path in manual mode,
// read back, then removed. With a feed served by the test, a follow rule built from an actor's
// names matches the expected articles in qBittorrent itself (PCRE).
func TestTorrentRSSRealQBittorrent(t *testing.T) {
	env := newRealTorrentEnv(t, nil)
	ctx := context.Background()
	add := NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	actors := &memActors{actors: map[uint]*data.Actor{7: {ID: 7, UUID: uuid.New(), Name: "Jane Doe", Aliases: []string{"Zoë (Star)"}}}}
	svc := &TorrentRSSService{integration: env.ti, add: add, follows: newMemFollowRepo(), actors: actors, storage: env.paths,
		httpClient: http.DefaultClient, logger: zap.NewNop()}
	access := userAccess(1, PermTorrentsRSS, PermFilesViewPaths)
	client, _ := env.ti.Client()

	sp := uint(2)
	cat := ""
	name := "GoonHub IT " + uuid.NewString()[:8]
	view, err := svc.SetRule(ctx, access, TorrentRSSRuleInput{Name: name, Enabled: false, MustContain: "jane*doe | john", MustNotContain: "720p",
		StoragePathID: &sp, Category: &cat, AddStopped: true})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := client.RSSRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := rules[name]
	if !ok {
		t.Fatalf("rule %q not in %v", name, rules)
	}
	cat2, savePath, stopped := rssRuleParams(r)
	if r.MustContain != "jane*doe | john" || r.MustNotContain != "720p" || r.Enabled || savePath != env.dir || stopped == nil || !*stopped || cat2 != "" {
		t.Fatalf("rule read back %+v (save path %q)", r, savePath)
	}
	if v, ok := r.TorrentParams["use_auto_tmm"].(bool); !ok || v {
		t.Fatalf("automatic management not off: %+v", r.TorrentParams)
	}
	if view.StoragePathID == nil || *view.StoragePathID != 2 || view.SavePath == nil || *view.SavePath != env.dir {
		t.Fatalf("view %+v", view)
	}
	listed, _ := svc.Rules(ctx, access)
	found := false
	for _, l := range listed {
		found = found || (l.Name == name && l.StoragePathID != nil && *l.StoragePathID == 2)
	}
	if !found {
		t.Fatalf("rules %+v", listed)
	}
	if err := svc.RemoveRule(ctx, 1, name); err != nil {
		t.Fatal(err)
	}
	if rules, _ := client.RSSRules(ctx); rules[name].MustContain != "" {
		t.Fatal("rule not removed")
	}

	feedHost := os.Getenv("GOONHUB_TEST_QBITTORRENT_FEED_HOST")
	if feedHost == "" {
		t.Skip("set GOONHUB_TEST_QBITTORRENT_FEED_HOST to test the matching of a served feed")
	}
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	titles := []string{"Brand.24.01.01.Jane.Doe.XXX.1080p", "Janet Doe Something", "JaneDoe.Other.Scene", "Jane Doe 720p", "Zoë (Star) solo", "Zoe Star"}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>IT</title><link>http://example.org/</link><description>it</description>`)
		for i, title := range titles {
			fmt.Fprintf(&b, `<item><title>%s</title><guid>it-%d</guid><link>http://example.org/t/%d</link><enclosure url="http://127.0.0.1:1/dl/%d.torrent" type="application/x-bittorrent" length="1"/><pubDate>Mon, 01 Jan 2024 00:00:0%d +0000</pubDate></item>`, title, i, i, i, i)
		}
		b.WriteString(`</channel></rss>`)
		_, _ = w.Write([]byte(b.String()))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	feedURL := fmt.Sprintf("http://%s:%d/feed.xml?passkey=0123456789abcdef0123456789abcdef", feedHost, port)
	feedPath := "IT feed " + uuid.NewString()[:8]
	if err := client.SetPreferences(ctx, map[string]any{"rss_processing_enabled": true, "rss_auto_downloading_enabled": false}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddFeed(ctx, 1, feedURL, feedPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.RSSRemoveItem(context.Background(), feedPath) })
	_ = svc.RefreshFeed(ctx, feedPath)
	waitForLong(t, "feed articles", 30*time.Second, func() bool {
		feeds, err := svc.Articles(ctx, feedPath, 0)
		return err == nil && len(feeds) == 1 && len(feeds[0].Articles) == len(titles)
	})
	f, err := svc.Follow(ctx, access, TorrentRSSFollowInput{ActorID: 7, Feeds: []string{feedURL}, MustNotContain: "720p", StoragePathID: &sp, Category: &cat, AddStopped: true, Enabled: new(bool)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.RSSRemoveRule(context.Background(), f.RuleName) })
	matches, err := svc.MatchingArticles(ctx, f.RuleName)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, list := range matches {
		for _, title := range list {
			got[title] = true
		}
	}
	want := map[string]bool{"Brand.24.01.01.Jane.Doe.XXX.1080p": true, "JaneDoe.Other.Scene": true, "Zoë (Star) solo": true}
	if len(got) != len(want) {
		t.Fatalf("qBittorrent matched %v, want %v (expression %q)", got, want, BuildFollowExpression(f.CurrentNames))
	}
	for title := range want {
		if !got[title] {
			t.Fatalf("qBittorrent matched %v, want %v", got, want)
		}
	}
	// the preview agrees with qBittorrent
	prev, err := svc.PreviewRule(ctx, TorrentRSSRuleInput{MustContain: BuildFollowExpression(f.CurrentNames), MustNotContain: "720p", UseRegex: true, Feeds: []string{feedURL}})
	if err != nil || prev.Total != len(want) {
		t.Fatalf("preview %+v, %v", prev, err)
	}
}
