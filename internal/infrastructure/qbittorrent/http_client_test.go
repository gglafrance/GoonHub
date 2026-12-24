package qbittorrent_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
)

const secret = "s3cr3t-Pa55word"

func newClient(t *testing.T, opts ...qbtfake.Option) (*qbittorrent.HTTPClient, *qbtfake.Server) {
	t.Helper()
	fake := qbtfake.New(t, append([]qbtfake.Option{qbtfake.WithCredentials("admin", secret)}, opts...)...)
	c := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL() + "/", Username: "admin", Password: secret})
	return c, fake
}

func seed(fake *qbtfake.Server, hash string, progress float64) {
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: hash, Name: "T " + hash, Progress: progress, State: qbittorrent.StateStoppedDL, SavePath: "/downloads"},
		[]qbittorrent.TorrentFile{{Name: "T/a.mkv", Size: 10}, {Name: "T/b.jpg", Size: 2}},
		[]qbittorrent.Tracker{{URL: "https://tracker.example/announce/PASSKEY", Status: 2}})
}

func TestLoginLazyAndCookie(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	v, err := c.Version(ctx)
	if err != nil || v != qbtfake.DefaultVersion {
		t.Fatalf("version %q err %v", v, err)
	}
	if _, err := c.Version(ctx); err != nil {
		t.Fatal(err)
	}
	if fake.Logins() != 1 {
		t.Fatalf("logins = %d, want 1 (session cookie reused)", fake.Logins())
	}
	calls := fake.CallsTo("auth/login")
	if len(calls) != 1 || calls[0].Form.Get("password") != "REDACTED" || calls[0].Form.Get("username") != "admin" {
		t.Fatalf("login calls: %+v", calls)
	}
}

func TestReloginAfterExpiryAndRestart(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	if _, err := c.WebAPIVersion(ctx); err != nil {
		t.Fatal(err)
	}
	fake.ExpireSessions()
	if _, err := c.Version(ctx); err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	fake.Restart()
	if _, err := c.Torrents(ctx, qbittorrent.TorrentFilter{}); err != nil {
		t.Fatalf("after restart: %v", err)
	}
	if fake.Logins() != 3 {
		t.Fatalf("logins = %d, want 3", fake.Logins())
	}
}

func TestBadCredentials(t *testing.T) {
	fake := qbtfake.New(t)
	c := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(), Username: "admin", Password: secret})
	_, err := c.Version(context.Background())
	if !errors.Is(err, qbittorrent.ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("password in error")
	}
	fake.FailNext("auth/login", http.StatusForbidden)
	if err := c.Login(context.Background()); !errors.Is(err, qbittorrent.ErrBanned) {
		t.Fatalf("err = %v, want ErrBanned", err)
	}
}

func TestUnreachable(t *testing.T) {
	fake := qbtfake.New(t)
	url := fake.URL()
	fake.Close()
	c := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: url, Username: "admin", Password: secret})
	_, err := c.Version(context.Background())
	if !errors.Is(err, qbittorrent.ErrUnreachable) {
		t.Fatalf("err = %v, want ErrUnreachable", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), url) {
		t.Fatalf("error leaks the URL or password: %v", err)
	}
	empty := qbittorrent.NewHTTPClient(qbittorrent.Config{})
	if _, err := empty.Version(context.Background()); !errors.Is(err, qbittorrent.ErrUnreachable) {
		t.Fatalf("no base URL: %v", err)
	}
}

func TestStartStopVersions(t *testing.T) {
	for _, tc := range []struct {
		api, start, stop, stopped string
	}{
		{"2.11.4", "torrents/start", "torrents/stop", qbittorrent.StateStoppedDL},
		{"2.9.3", "torrents/resume", "torrents/pause", qbittorrent.StatePausedDL},
	} {
		t.Run(tc.api, func(t *testing.T) {
			c, fake := newClient(t, qbtfake.WithWebAPIVersion(tc.api))
			ctx := context.Background()
			seed(fake, "aa", 0.5)
			if err := c.Start(ctx, []string{"aa"}); err != nil {
				t.Fatal(err)
			}
			if got, _ := fake.Torrent("aa"); got.State != qbittorrent.StateStalledDL {
				t.Fatalf("state after start: %s", got.State)
			}
			if err := c.Stop(ctx, []string{"aa"}); err != nil {
				t.Fatal(err)
			}
			if got, _ := fake.Torrent("aa"); got.State != tc.stopped {
				t.Fatalf("state after stop: %s", got.State)
			}
			if len(fake.CallsTo(tc.start)) != 1 || len(fake.CallsTo(tc.stop)) != 1 {
				t.Fatalf("calls: %+v", fake.Calls())
			}
			// empty hash lists never become "all"
			if err := c.Stop(ctx, nil); err != nil {
				t.Fatal(err)
			}
			if len(fake.CallsTo(tc.stop)) != 1 {
				t.Fatal("empty stop sent a request")
			}
		})
	}
}

func TestAddMultipart(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	var hooked []qbtfake.AddCall
	fake.SetOnAdd(func(a qbtfake.AddCall) error {
		hooked = append(hooked, a)
		return nil
	})
	ratio := 2.5
	err := c.Add(ctx, qbittorrent.AddRequest{
		Files:         []qbittorrent.AddTorrentFile{{Filename: `a"b.torrent`, Data: []byte("d8:announce0:e")}, {Filename: "c.torrent", Data: []byte{0, 1, 2}}},
		URLs:          []string{"magnet:?xt=urn:btih:abc", "magnet:?xt=urn:btih:def"},
		SavePath:      "/downloads2",
		Category:      "goonhub",
		Tags:          []string{"x", "y"},
		Stopped:       true,
		StopCondition: "MetadataReceived",
		ContentLayout: "Original",
		RatioLimit:    &ratio,
	})
	if err != nil {
		t.Fatal(err)
	}
	added := fake.Added()
	if len(added) != 1 || len(hooked) != 1 {
		t.Fatalf("added %d hooked %d", len(added), len(hooked))
	}
	a := added[0]
	if len(a.Files) != 2 || a.Files[0].Filename != `a"b.torrent` || string(a.Files[0].Data) != "d8:announce0:e" || len(a.Files[1].Data) != 3 {
		t.Fatalf("files: %+v", a.Files)
	}
	if len(a.URLs) != 2 || a.URLs[1] != "magnet:?xt=urn:btih:def" {
		t.Fatalf("urls: %v", a.URLs)
	}
	want := map[string]string{
		"autoTMM": "false", "savepath": "/downloads2", "category": "goonhub", "tags": "x,y",
		"stopped": "true", "paused": "true", "stopCondition": "MetadataReceived",
		"contentLayout": "Original", "ratioLimit": "2.5", "skip_checking": "false",
	}
	for k, v := range want {
		if got := a.Form.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if a.Form.Has("seedingTimeLimit") || a.Form.Has("upLimit") {
		t.Errorf("unset fields sent: %v", a.Form)
	}

	// a minimal add still disables automatic torrent management
	if err := c.Add(ctx, qbittorrent.AddRequest{URLs: []string{"magnet:?xt=urn:btih:ghi"}}); err != nil {
		t.Fatal(err)
	}
	if got := fake.Added()[1].Form.Get("autoTMM"); got != "false" {
		t.Fatalf("autoTMM = %q", got)
	}
	if got := fake.Added()[1].Form.Get("stopped"); got != "false" {
		t.Fatalf("stopped = %q", got)
	}

	fake.SetOnAdd(func(qbtfake.AddCall) error { return errors.New("dup") })
	if err := c.Add(ctx, qbittorrent.AddRequest{URLs: []string{"magnet:?xt=urn:btih:abc"}}); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("Fails. answer: %v", err)
	}
	if err := c.Add(ctx, qbittorrent.AddRequest{}); err == nil {
		t.Fatal("empty add accepted")
	}
}

func TestFilesPriorityAndNotFound(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	seed(fake, "aa", 0)
	files, err := c.Files(ctx, "aa")
	if err != nil || len(files) != 2 || files[1].Index != 1 || files[1].Name != "T/b.jpg" {
		t.Fatalf("files %+v err %v", files, err)
	}
	if err := c.SetFilePriority(ctx, "aa", []int{1}, qbittorrent.PriorityDoNotDownload); err != nil {
		t.Fatal(err)
	}
	if fake.Files("aa")[1].Priority != 0 {
		t.Fatal("priority not applied")
	}
	if call := fake.CallsTo("torrents/filePrio")[0]; call.Form.Get("id") != "1" || call.Form.Get("priority") != "0" {
		t.Fatalf("filePrio form %v", call.Form)
	}
	if err := c.SetFilePriority(ctx, "aa", []int{0, 5}, 1); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("invalid index: %v", err)
	}
	if _, err := c.Files(ctx, "zz"); !errors.Is(err, qbittorrent.ErrNotFound) {
		t.Fatalf("unknown hash: %v", err)
	}
	var apiErr *qbittorrent.APIError
	if _, err := c.Properties(ctx, "zz"); !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Endpoint != "torrents/properties" {
		t.Fatalf("properties: %v", err)
	}
	props, err := c.Properties(ctx, "aa")
	if err != nil || props.Hash != "aa" {
		t.Fatalf("props %+v %v", props, err)
	}
	trackers, err := c.Trackers(ctx, "aa")
	if err != nil || len(trackers) != 1 {
		t.Fatalf("trackers %v %v", trackers, err)
	}
	fake.SetPieces("aa", []int{2, 0}, []string{"h1", "h2"})
	states, _ := c.PieceStates(ctx, "aa")
	hashes, _ := c.PieceHashes(ctx, "aa")
	if len(states) != 2 || states[0] != 2 || len(hashes) != 2 {
		t.Fatalf("pieces %v %v", states, hashes)
	}
	if _, err := c.ExportTorrent(ctx, "aa"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("export without metainfo: %v", err)
	}
	fake.SetMetainfo("aa", []byte("d4:infod0:ee"))
	if data, err := c.ExportTorrent(ctx, "aa"); err != nil || string(data) != "d4:infod0:ee" {
		t.Fatalf("export %q %v", data, err)
	}
}

func TestExportUnsupportedOnOldAPI(t *testing.T) {
	c, fake := newClient(t, qbtfake.WithWebAPIVersion("2.8.3"))
	seed(fake, "aa", 0)
	if _, err := c.ExportTorrent(context.Background(), "aa"); !errors.Is(err, qbittorrent.ErrUnsupported) {
		t.Fatalf("err %v", err)
	}
}

func TestDeleteKeepsOrDeletesFiles(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	seed(fake, "aa", 1)
	seed(fake, "bb", 1)
	if err := c.Delete(ctx, []string{"aa"}, false); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, []string{"bb"}, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, nil, true); err != nil {
		t.Fatal(err)
	}
	d := fake.Deleted()
	if len(d) != 2 || d[0].DeleteFiles || d[0].Hashes[0] != "aa" || !d[1].DeleteFiles {
		t.Fatalf("deleted %+v", d)
	}
	if len(fake.Hashes()) != 0 {
		t.Fatal("torrents left")
	}
}

func TestTorrentActions(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	seed(fake, "aa", 0)
	seed(fake, "bb", 0)
	both := []string{"aa", "bb"}
	if err := c.SetCategory(ctx, both, "nope"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("unknown category: %v", err)
	}
	if err := c.CreateCategory(ctx, "goonhub", "/downloads2"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetCategory(ctx, both, "goonhub"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddTags(ctx, both, []string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTags(ctx, []string{"aa"}, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	a, _ := fake.Torrent("aa")
	b, _ := fake.Torrent("bb")
	if a.Category != "goonhub" || strings.Join(a.TagList(), ",") != "y" || strings.Join(b.TagList(), ",") != "x,y" {
		t.Fatalf("a %+v b %+v", a, b)
	}
	if call := fake.CallsTo("torrents/addTags")[0]; call.Form.Get("hashes") != "aa|bb" || call.Form.Get("tags") != "x,y" {
		t.Fatalf("addTags form %v", call.Form)
	}
	if err := c.SetShareLimits(ctx, both, 2, 1440, -1); err != nil {
		t.Fatal(err)
	}
	if err := c.SetDownloadLimit(ctx, both, 1000); err != nil {
		t.Fatal(err)
	}
	if err := c.SetUploadLimit(ctx, both, 2000); err != nil {
		t.Fatal(err)
	}
	if err := c.ToggleSequentialDownload(ctx, []string{"aa"}); err != nil {
		t.Fatal(err)
	}
	if err := c.ToggleFirstLastPiecePrio(ctx, []string{"aa"}); err != nil {
		t.Fatal(err)
	}
	a, _ = fake.Torrent("aa")
	if a.RatioLimit != 2 || a.SeedingTimeLimit != 1440 || a.InactiveSeedingTimeLimit != -1 || a.DlLimit != 1000 || a.UpLimit != 2000 || !a.SeqDl || !a.FLPiecePrio {
		t.Fatalf("limits %+v", a)
	}
	if err := c.Recheck(ctx, both); err != nil {
		t.Fatal(err)
	}
	if err := c.Reannounce(ctx, both); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameFile(ctx, "aa", "T/a.mkv", "T/c.mkv"); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameFolder(ctx, "aa", "T", "U"); err != nil {
		t.Fatal(err)
	}
	if got := fake.Files("aa")[0].Name; got != "U/c.mkv" {
		t.Fatalf("renamed %q", got)
	}
	if err := c.RenameFile(ctx, "aa", "missing", "x"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("rename missing: %v", err)
	}

	cat := "goonhub"
	list, err := c.Torrents(ctx, qbittorrent.TorrentFilter{Category: &cat, Hashes: []string{"aa"}, Limit: 5})
	if err != nil || len(list) != 1 || list[0].Hash != "aa" {
		t.Fatalf("list %+v %v", list, err)
	}
	empty := ""
	if list, _ := c.Torrents(ctx, qbittorrent.TorrentFilter{Category: &empty}); len(list) != 0 {
		t.Fatalf("without category: %d", len(list))
	}
	info := fake.CallsTo("torrents/info")
	if !info[1].Form.Has("category") || info[1].Form.Has("tag") || info[1].Form.Has("limit") {
		t.Fatalf("info form %v", info[1].Form)
	}
}

func TestCategoriesAndTags(t *testing.T) {
	c, _ := newClient(t)
	ctx := context.Background()
	if err := c.CreateCategory(ctx, "goonhub", "/downloads2"); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateCategory(ctx, "goonhub", "/x"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("duplicate category: %v", err)
	}
	if err := c.EditCategory(ctx, "goonhub", "/downloads"); err != nil {
		t.Fatal(err)
	}
	cats, err := c.Categories(ctx)
	if err != nil || cats["goonhub"].SavePath != "/downloads" {
		t.Fatalf("cats %+v %v", cats, err)
	}
	if err := c.RemoveCategories(ctx, []string{"goonhub"}); err != nil {
		t.Fatal(err)
	}
	if cats, _ := c.Categories(ctx); len(cats) != 0 {
		t.Fatalf("cats left %v", cats)
	}
	if err := c.CreateTags(ctx, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteTags(ctx, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	tags, err := c.Tags(ctx)
	if err != nil || len(tags) != 1 || tags[0] != "b" {
		t.Fatalf("tags %v %v", tags, err)
	}
}

func TestPreferencesRoundTrip(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	prefs, err := c.Preferences(ctx)
	if err != nil || string(prefs["save_path"]) != `"/downloads"` {
		t.Fatalf("prefs %v %v", prefs, err)
	}
	if err := c.SetPreferences(ctx, map[string]any{"max_active_downloads": 7, "dht": true}); err != nil {
		t.Fatal(err)
	}
	got := fake.Preferences()
	if got["max_active_downloads"] != float64(7) || got["dht"] != true || got["save_path"] != "/downloads" {
		t.Fatalf("prefs after set %v", got)
	}
	if p, _ := c.DefaultSavePath(ctx); p != "/downloads" {
		t.Fatalf("default save path %q", p)
	}
	if err := c.SetPreferences(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(fake.CallsTo("app/setPreferences")); n != 1 {
		t.Fatalf("setPreferences calls %d", n)
	}
}

func TestMainDataFullThenIncremental(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	seed(fake, "aa", 0.1)
	seed(fake, "bb", 0.2)
	fake.SetCategory("goonhub", "/downloads2")

	md, err := c.MainData(ctx, 0)
	if err != nil || !md.FullUpdate || len(md.Torrents) != 2 || md.Categories["goonhub"].SavePath != "/downloads2" {
		t.Fatalf("full %+v %v", md, err)
	}
	full, err := qbittorrent.DecodeTorrent("aa", md.Torrents["aa"])
	if err != nil || full.Name != "T aa" || full.Progress != 0.1 || full.Hash != "aa" {
		t.Fatalf("decoded %+v %v", full, err)
	}
	if len(md.Trackers["https://tracker.example/announce/PASSKEY"]) != 2 {
		t.Fatalf("trackers %v", md.Trackers)
	}

	// nothing changed: empty increment
	md2, err := c.MainData(ctx, md.Rid)
	if err != nil || md2.FullUpdate || len(md2.Torrents) != 0 || md2.Rid <= md.Rid {
		t.Fatalf("empty increment %+v %v", md2, err)
	}

	fake.UpdateTorrent("aa", func(ti *qbittorrent.TorrentInfo) { ti.Progress = 0.5; ti.DlSpeed = 100 })
	fake.RemoveTorrent("bb")
	fake.SetServerState(func(s *qbittorrent.ServerState) { s.DlInfoSpeed = 42 })
	md3, err := c.MainData(ctx, md2.Rid)
	if err != nil || md3.FullUpdate {
		t.Fatalf("increment %+v %v", md3, err)
	}
	if len(md3.Torrents) != 1 || len(md3.Torrents["aa"]) != 2 {
		t.Fatalf("changed fields %v", md3.Torrents)
	}
	if string(md3.Torrents["aa"]["progress"]) != "0.5" || string(md3.Torrents["aa"]["dlspeed"]) != "100" {
		t.Fatalf("changed fields %v", md3.Torrents["aa"])
	}
	if len(md3.TorrentsRemoved) != 1 || md3.TorrentsRemoved[0] != "bb" {
		t.Fatalf("removed %v", md3.TorrentsRemoved)
	}
	if len(md3.ServerState) != 1 || string(md3.ServerState["dl_info_speed"]) != "42" {
		t.Fatalf("server state %v", md3.ServerState)
	}
	if len(md3.Trackers["https://tracker.example/announce/PASSKEY"]) != 1 {
		t.Fatalf("tracker change %v", md3.Trackers)
	}

	// restart: the old rid is unknown, full update
	fake.Restart()
	md4, err := c.MainData(ctx, md3.Rid)
	if err != nil || !md4.FullUpdate || len(md4.Torrents) != 1 {
		t.Fatalf("after restart %+v %v", md4, err)
	}
	state, err := qbittorrent.DecodeServerState(md4.ServerState)
	if err != nil || state.DlInfoSpeed != 42 || state.ConnectionStatus != "connected" {
		t.Fatalf("server state %+v %v", state, err)
	}
}

func TestTransferAndLimits(t *testing.T) {
	c, _ := newClient(t)
	ctx := context.Background()
	if on, err := c.SpeedLimitsMode(ctx); err != nil || on {
		t.Fatalf("mode %v %v", on, err)
	}
	if err := c.ToggleSpeedLimitsMode(ctx); err != nil {
		t.Fatal(err)
	}
	if on, _ := c.SpeedLimitsMode(ctx); !on {
		t.Fatal("alt mode not on")
	}
	if err := c.SetGlobalDownloadLimit(ctx, 5000); err != nil {
		t.Fatal(err)
	}
	if err := c.SetGlobalUploadLimit(ctx, 6000); err != nil {
		t.Fatal(err)
	}
	dl, err1 := c.GlobalDownloadLimit(ctx)
	ul, err2 := c.GlobalUploadLimit(ctx)
	if err1 != nil || err2 != nil || dl != 5000 || ul != 6000 {
		t.Fatalf("limits %d %d", dl, ul)
	}
	info, err := c.TransferInfo(ctx)
	if err != nil || info.DlRateLimit != 5000 || info.ConnectionStatus != "connected" {
		t.Fatalf("info %+v %v", info, err)
	}
}

func TestRSSAndLog(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	if err := c.RSSAddFeed(ctx, "https://tracker.example/rss?passkey=SECRET", "Tracker"); err != nil {
		t.Fatal(err)
	}
	if err := c.RSSAddFeed(ctx, "https://x", "Tracker"); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("dup feed: %v", err)
	}
	items, err := c.RSSItems(ctx, true)
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v %v", items, err)
	}
	if err := c.RSSRefreshItem(ctx, "Tracker"); err != nil {
		t.Fatal(err)
	}
	if call := fake.CallsTo("rss/refreshItem")[0]; call.Form.Get("itemPath") != "Tracker" {
		t.Fatalf("refresh form %v", call.Form)
	}
	if err := c.RSSRemoveItem(ctx, "Tracker"); err != nil {
		t.Fatal(err)
	}
	paused := true
	rule := qbittorrent.RSSRule{Enabled: true, MustContain: "foo", AffectedFeeds: []string{"https://x"}, AddPaused: &paused,
		Extra: map[string]any{"futureKey": "kept"}}
	if err := c.RSSSetRule(ctx, "r1", rule); err != nil {
		t.Fatal(err)
	}
	rules, err := c.RSSRules(ctx)
	if err != nil || rules["r1"].MustContain != "foo" || rules["r1"].Extra["futureKey"] != "kept" || *rules["r1"].AddPaused != true {
		t.Fatalf("rules %+v %v", rules, err)
	}
	fake.SetMatchingArticles("r1", map[string][]string{"Tracker": {"a", "b"}})
	m, err := c.RSSMatchingArticles(ctx, "r1")
	if err != nil || len(m["Tracker"]) != 2 {
		t.Fatalf("matches %v %v", m, err)
	}
	if err := c.RSSRemoveRule(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	if len(fake.RSSRules()) != 0 {
		t.Fatal("rule left")
	}

	fake.AddLog(qbittorrent.LogEntry{Message: "one", Type: 1})
	fake.AddLog(qbittorrent.LogEntry{Message: "two", Type: 4})
	all, err := c.Log(ctx, -1)
	if err != nil || len(all) != 2 {
		t.Fatalf("log %v %v", all, err)
	}
	newer, _ := c.Log(ctx, all[0].ID)
	if len(newer) != 1 || newer[0].Message != "two" {
		t.Fatalf("newer %v", newer)
	}
}

func TestRSSRuleUnknownKeysRoundTrip(t *testing.T) {
	in := `{"enabled":true,"mustContain":"x","priority":3,"torrentParams":{"category":"c"},"nested":{"a":[1,2]}}`
	var r qbittorrent.RSSRule
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Enabled || r.MustContain != "x" || r.Extra["priority"] != float64(3) || r.TorrentParams["category"] != "c" {
		t.Fatalf("decoded %+v", r)
	}
	if _, ok := r.Extra["enabled"]; ok {
		t.Fatal("known key in Extra")
	}
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back["priority"] != float64(3) || back["mustContain"] != "x" || back["nested"] == nil {
		t.Fatalf("round trip %s", out)
	}
	// Extra never overrides a known field
	r.Extra["mustContain"] = "evil"
	out, _ = json.Marshal(r)
	_ = json.Unmarshal(out, &back)
	if back["mustContain"] != "x" {
		t.Fatalf("Extra overrode a known key: %s", out)
	}
}

func TestConcurrentReloginOnce(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	if _, err := c.Version(ctx); err != nil {
		t.Fatal(err)
	}
	fake.ExpireSessions()
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Torrents(ctx, qbittorrent.TorrentFilter{}); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if fake.Logins() != 2 {
		t.Fatalf("logins = %d, want 2 (one re-login for all)", fake.Logins())
	}
}

func TestAuthBypass(t *testing.T) {
	fake := qbtfake.New(t, qbtfake.WithAuthBypass())
	c := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(), Username: "admin", Password: qbtfake.DefaultPassword})
	if _, err := c.Version(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestServerErrorsAreTyped(t *testing.T) {
	c, fake := newClient(t)
	ctx := context.Background()
	fake.FailNext("app/version", http.StatusInternalServerError)
	_, err := c.Version(ctx)
	var apiErr *qbittorrent.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 500 || errors.Is(err, qbittorrent.ErrNotFound) {
		t.Fatalf("err %v", err)
	}
	// a 403 that persists after the re-login is returned as is
	fake.FailNext("app/version", http.StatusForbidden)
	fake.ExpireSessions()
	if _, err := c.Version(ctx); err != nil {
		t.Fatalf("one 403 then success: %v", err)
	}
	for _, e := range []error{err} {
		if strings.Contains(e.Error(), secret) {
			t.Fatal("password in error")
		}
	}
}

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2.11.4", "2.11.0", 1}, {"2.9.3", "2.11.0", -1}, {"2.11", "2.11.0", 0}, {"v5.1.2", "v5.1.10", -1}, {"2.8.14", "2.8.14", 0},
	} {
		if got := qbittorrent.CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSplitTags(t *testing.T) {
	if got := qbittorrent.SplitTags(" a, b,,c "); strings.Join(got, "|") != "a|b|c" {
		t.Fatalf("got %v", got)
	}
	if got := qbittorrent.SplitTags(""); got == nil || len(got) != 0 {
		t.Fatalf("empty: %v", got)
	}
}

// qBittorrent 5.2: login answers 204 with the cookie QBT_SID_<port>, 401 on bad credentials.
func TestLogin52Style(t *testing.T) {
	c, fake := newClient(t, qbtfake.WithQBittorrent52())
	ctx := context.Background()
	if _, err := c.Version(ctx); err != nil {
		t.Fatalf("login 204: %v", err)
	}
	fake.ExpireSessions()
	if _, err := c.Tags(ctx); err != nil {
		t.Fatalf("re-login: %v", err)
	}
	if fake.Logins() != 2 {
		t.Fatalf("logins %d", fake.Logins())
	}
	bad := qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(), Username: "admin", Password: "nope"})
	if _, err := bad.Version(ctx); !errors.Is(err, qbittorrent.ErrUnauthorized) {
		t.Fatalf("401: %v", err)
	}
	res, err := c.AddTorrents(ctx, qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: "a.torrent", Data: []byte("x")}}, URLs: []string{"magnet:?xt=urn:btih:abc"}})
	if err != nil || !res.Answered || res.SuccessCount != 2 || res.PendingCount != 0 {
		t.Fatalf("add result %+v %v", res, err)
	}
	fake.SetOnAdd(func(qbtfake.AddCall) error { return errors.New("dup") })
	if err := c.Add(ctx, qbittorrent.AddRequest{URLs: []string{"magnet:?xt=urn:btih:abc"}}); !errors.Is(err, qbittorrent.ErrConflict) {
		t.Fatalf("409 add: %v", err)
	}
}

func TestShareLimitsSendsDefaultAction(t *testing.T) {
	c, fake := newClient(t)
	seed(fake, "aa", 1)
	if err := c.SetShareLimits(context.Background(), []string{"aa"}, -2, -2, -2); err != nil {
		t.Fatal(err)
	}
	form := fake.CallsTo("torrents/setShareLimits")[0].Form
	if form.Get("shareLimitAction") != "Default" || form.Get("ratioLimit") != "-2" {
		t.Fatalf("form %v", form)
	}
}
