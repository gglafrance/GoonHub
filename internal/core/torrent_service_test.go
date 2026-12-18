package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

const (
	hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	hashR = "cccccccccccccccccccccccccccccccccccccccc"
)

func newServiceTestEnv(t *testing.T) (*torrentTestEnv, *TorrentService) {
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		seedTorrent(env, hashA, "Alpha", 1, qbittorrent.TorrentFile{Name: "Alpha/a.mp4", Size: 100, Progress: 1, Priority: 1})
		seedTorrent(env, hashB, "Beta", 0.5, qbittorrent.TorrentFile{Name: "Beta/b.mp4", Size: 200, Progress: 0.5, Priority: 1})
		env.fake.SetTrackers(hashA, []qbittorrent.Tracker{
			{URL: "https://tracker.example.org/secretpass/announce", Status: 2, Msg: "bad https://tracker.example.org/secretpass/announce"},
			{URL: "** [DHT] **", Status: 0},
		})
		env.fake.AddTorrent(qbittorrent.TorrentInfo{Hash: hashR, Name: "ReadOnly", SavePath: "/ro", ContentPath: "/ro/ReadOnly", Progress: 1, HasMetadata: true}, nil, nil)
		env.fake.SetCategory("goonhub", "/downloads2")
		env.fake.SetCategory("movies", "/downloads")
	})
	svc := NewTorrentService(env.ti, env.repo, env.paths, zap.NewNop())
	waitFor(t, "rows", func() bool {
		snap := env.ti.Snapshot()
		a, ok := snap.Torrent(hashA)
		b, okB := snap.Torrent(hashB)
		return ok && okB && a.DBID != 0 && b.DBID != 0 && len(snap.Torrents) == 3
	})
	return env, svc
}

func dbID(env *torrentTestEnv, hash string) uint {
	lt, _ := env.ti.Snapshot().Torrent(hash)
	return lt.DBID
}

func TestTorrentServiceListRedaction(t *testing.T) {
	env, svc := newServiceTestEnv(t)
	viewer := userAccess(1, PermTorrentsView)
	list, err := svc.List(viewer, false)
	if err != nil || len(list.Torrents) != 3 {
		t.Fatalf("list %+v %v", list, err)
	}
	raw, _ := json.Marshal(list)
	for _, forbidden := range []string{"save_path", `"size"`, "downloaded", "storage_path_id", "secretpass", "dl_session"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("list leaks %s without the file permissions: %s", forbidden, raw)
		}
	}
	if len(list.Trackers) != 1 || list.Trackers[0] != "tracker.example.org" || len(list.Categories) != 2 {
		t.Fatalf("trackers %v categories %v", list.Trackers, list.Categories)
	}
	full := userAccess(2, PermTorrentsView, PermFilesViewSize, PermFilesViewPaths)
	list, _ = svc.List(full, false)
	for _, it := range list.Torrents {
		if it.TorrentID == hashB && (it.Size == nil || *it.Size != 200 || it.SavePath == nil || *it.SavePath != "/downloads" || it.StoragePathID == nil) {
			t.Fatalf("full item %+v", it)
		}
	}

	// a torrent removed from qBittorrent stays listed with include_removed
	env.fake.RemoveTorrent(hashB)
	waitFor(t, "removal", func() bool { _, ok := env.ti.Snapshot().Torrent(hashB); return !ok })
	list, _ = svc.List(viewer, false)
	if len(list.Torrents) != 2 {
		t.Fatalf("present torrents: %d", len(list.Torrents))
	}
	list, _ = svc.List(viewer, true)
	found := false
	for _, it := range list.Torrents {
		if it.TorrentID == hashB {
			found = it.Removed && !it.Live
		}
	}
	if !found {
		t.Fatal("removed torrent not listed with include_removed")
	}
}

func TestTorrentServiceDetailFilesTrackers(t *testing.T) {
	env, svc := newServiceTestEnv(t)
	ctx := context.Background()
	viewer := userAccess(1, PermTorrentsView)
	d, err := svc.Get(ctx, viewer, dbID(env, hashA))
	if err != nil || d.Name != "Alpha" || d.Properties == nil || d.Properties.SavePath != "" || d.LocalContentPath != nil || d.MagnetURI != nil {
		t.Fatalf("detail %+v %v", d, err)
	}
	files, err := svc.Files(ctx, viewer, dbID(env, hashA))
	// a complete torrent: the snapshot's files, no request to qBittorrent
	if err != nil || files.Live || files.Source != "snapshot" || len(files.Files) != 1 || files.Files[0].Size != nil || files.Files[0].LocalPath != nil {
		t.Fatalf("files %+v %v", files, err)
	}
	paths := userAccess(2, PermTorrentsView, PermFilesViewPaths)
	files, _ = svc.Files(ctx, paths, dbID(env, hashA))
	if files.Files[0].LocalPath == nil || *files.Files[0].LocalPath != "/media/data/Alpha/a.mp4" {
		t.Fatalf("local path %+v", files.Files[0])
	}

	trackers, err := svc.Trackers(ctx, viewer, dbID(env, hashA))
	if err != nil || len(trackers) != 2 {
		t.Fatalf("trackers %+v %v", trackers, err)
	}
	if trackers[0].URL != "tracker.example.org" || strings.Contains(trackers[0].Msg, "secretpass") || trackers[1].URL != "** [DHT] **" {
		t.Fatalf("trackers leak the passkey: %+v", trackers)
	}
	trackers, _ = svc.Trackers(ctx, userAccess(3, PermTorrentsView, PermTorrentsTrackers), dbID(env, hashA))
	if !strings.Contains(trackers[0].URL, "secretpass") {
		t.Fatal("torrents:trackers must see the full URL")
	}
	if _, err := svc.Get(ctx, viewer, 9999); !apperrors.IsNotFound(err) {
		t.Fatalf("unknown torrent: %v", err)
	}
}

func TestTorrentServiceActionsAndSafety(t *testing.T) {
	env, svc := newServiceTestEnv(t)
	ctx := context.Background()
	a, b, r := dbID(env, hashA), dbID(env, hashB), dbID(env, hashR)

	if err := svc.Act(ctx, 1, TorrentActionStart, []uint{a, b}); err != nil {
		t.Fatal(err)
	}
	calls := env.fake.CallsTo("torrents/start")
	if len(calls) != 1 || !strings.Contains(calls[0].Form.Get("hashes"), hashA) {
		t.Fatalf("start calls %+v", calls)
	}
	if err := svc.Act(ctx, 1, TorrentActionStop, nil); !apperrors.IsValidation(err) {
		t.Fatalf("empty ids: %v", err)
	}
	if err := svc.Act(ctx, 1, TorrentActionStop, []uint{424242}); !apperrors.IsNotFound(err) {
		t.Fatalf("unknown id: %v", err)
	}

	// category: refused for torrents in automatic management mode
	if err := svc.SetCategory(ctx, []uint{a}, "movies"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCategory(ctx, []uint{a}, "nope"); !apperrors.IsValidation(err) {
		t.Fatalf("unknown category: %v", err)
	}
	env.fake.UpdateTorrent(hashB, func(i *qbittorrent.TorrentInfo) { i.AutoTMM = true })
	waitFor(t, "auto tmm", func() bool { lt, _ := env.ti.Snapshot().Torrent(hashB); return lt.Info.AutoTMM })
	if err := svc.SetCategory(ctx, []uint{a, b}, "movies"); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("auto TMM category change: %v", err)
	}

	if err := svc.SetFilePriority(ctx, a, []int{0}, 3); !apperrors.IsValidation(err) {
		t.Fatalf("bad priority: %v", err)
	}
	if err := svc.SetFilePriority(ctx, a, []int{0}, 0); err != nil {
		t.Fatal(err)
	}
	if env.fake.Files(hashA)[0].Priority != 0 {
		t.Fatal("priority not applied")
	}
	if err := svc.ChangeTags(ctx, []uint{a}, []string{"x", " x "}, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetShareLimits(ctx, []uint{a}, TorrentShareLimits{RatioLimit: -3}); !apperrors.IsValidation(err) {
		t.Fatalf("bad ratio: %v", err)
	}

	// delete: keep files by default; with files needs the permission, the confirmation and a
	// writable mapped storage path
	deleter := userAccess(5, PermTorrentsDelete)
	if err := svc.Delete(ctx, deleter, TorrentDeleteRequest{IDs: []uint{a}, DeleteFiles: true, Confirm: true}); !apperrors.IsForbidden(err) {
		t.Fatalf("delete files without permission: %v", err)
	}
	full := userAccess(6, PermTorrentsDelete, PermTorrentsDeleteFiles)
	if err := svc.Delete(ctx, full, TorrentDeleteRequest{IDs: []uint{a}, DeleteFiles: true}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentConfirmRequired) {
		t.Fatalf("delete files without confirm: %v", err)
	}
	if err := svc.Delete(ctx, full, TorrentDeleteRequest{IDs: []uint{r}, DeleteFiles: true, Confirm: true}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("delete files on a read-only path: %v", err)
	}
	if len(env.fake.Deleted()) != 0 {
		t.Fatal("refused deletions reached qBittorrent")
	}
	if err := svc.Delete(ctx, deleter, TorrentDeleteRequest{IDs: []uint{a}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, full, TorrentDeleteRequest{IDs: []uint{b}, DeleteFiles: true, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	del := env.fake.Deleted()
	if len(del) != 2 || del[0].DeleteFiles || !del[1].DeleteFiles {
		t.Fatalf("deletions %+v", del)
	}
}

func TestTorrentClientSettingsSafety(t *testing.T) {
	env, _ := newServiceTestEnv(t)
	svc := NewTorrentClientSettingsService(env.ti, zap.NewNop())
	ctx := context.Background()
	env.fake.SetPreference("proxy_password", "hunter2")
	env.fake.SetPreference("web_ui_port", 8080)
	env.fake.SetPreference("dl_limit", 0)
	env.fake.SetPreference("save_path", "/downloads")
	env.fake.SetPreference("save_path_changed_tmm_enabled", true)
	env.fake.SetPreference("torrent_changed_tmm_enabled", false)
	env.fake.SetPreference("max_ratio_act", 0)

	prefs, err := svc.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := prefs.Preferences["proxy_password"]; ok {
		t.Fatal("a secret preference was returned")
	}
	if len(prefs.SecretKeys) == 0 || prefs.SecretKeys[0] != "proxy_password" {
		t.Fatalf("secret keys %v", prefs.SecretKeys)
	}
	set := func(k string, v any) error {
		raw, _ := json.Marshal(v)
		return svc.SetPreferences(ctx, 1, map[string]json.RawMessage{k: raw})
	}
	if err := set("dl_limit", 1000); err != nil {
		t.Fatal(err)
	}
	if env.fake.Preferences()["dl_limit"] == nil {
		t.Fatal("preference not written")
	}
	if err := set("web_ui_port", 9000); !apperrors.IsValidation(err) {
		t.Fatalf("locked key: %v", err)
	}
	if err := set("no_such_key", 1); !apperrors.IsValidation(err) {
		t.Fatalf("unknown key: %v", err)
	}
	if err := set("max_ratio_act", 3); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("remove with files on share limit: %v", err)
	}
	if err := set("max_ratio_act", 0); err != nil {
		t.Fatalf("stop on share limit: %v", err)
	}
	if err := set("torrent_changed_tmm_enabled", true); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("relocation option: %v", err)
	}
	// changing the default path while a relocation option is on and an automatic torrent
	// exists is refused; without automatic torrents it is fine
	if err := set("save_path", "/elsewhere"); err != nil {
		t.Fatalf("no automatic torrent: %v", err)
	}
	env.fake.UpdateTorrent(hashA, func(i *qbittorrent.TorrentInfo) { i.AutoTMM = true })
	waitFor(t, "auto tmm", func() bool { lt, _ := env.ti.Snapshot().Torrent(hashA); return lt.Info.AutoTMM })
	if err := set("save_path", "/other"); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("relocating path change: %v", err)
	}

	// categories used by automatic torrents cannot be edited nor removed
	env.fake.UpdateTorrent(hashA, func(i *qbittorrent.TorrentInfo) { i.Category = "movies" })
	waitFor(t, "category", func() bool { lt, _ := env.ti.Snapshot().Torrent(hashA); return lt.Info.Category == "movies" })
	if err := svc.EditCategory(ctx, "movies", "/x"); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("edit category: %v", err)
	}
	if err := svc.RemoveCategories(ctx, []string{"movies"}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("remove category: %v", err)
	}
	if err := svc.CreateCategory(ctx, "new", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateCategory(ctx, "/bad", ""); !apperrors.IsValidation(err) {
		t.Fatalf("bad category: %v", err)
	}
	if err := svc.CreateTags(ctx, []string{"t1", "t2"}); err != nil {
		t.Fatal(err)
	}
	tags, err := svc.Tags(ctx)
	if err != nil || len(tags) < 2 {
		t.Fatalf("tags %v %v", tags, err)
	}
}

func TestTorrentSettingsService(t *testing.T) {
	env, _ := newServiceTestEnv(t)
	svc := NewTorrentSettingsService(env.settings, env.paths, env.ti, zap.NewNop())
	view, err := svc.Get()
	if err != nil || !view.HasPassword || view.PasswordFromEnv || len(view.PathMappings) != 2 {
		t.Fatalf("view %+v %v", view, err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "adminadmin") {
		t.Fatal("the password must never be returned")
	}

	base := TorrentSettingsUpdate{Enabled: true, BaseURL: env.fake.URL() + "/", Username: "admin", PollIntervalMs: 1000,
		DefaultCategory: "goonhub", PathMappings: []data.QBittorrentPathMapping{{QbitPath: "/downloads/", StoragePathID: 2}}}
	if _, err := svc.Update(1, base); err != nil {
		t.Fatal(err)
	}
	stored, _ := env.settings.Get()
	if stored.Password != "adminadmin" || stored.BaseURL != env.fake.URL() || stored.PathMappings[0].QbitPath != "/downloads" || stored.UpdatedBy == nil {
		t.Fatalf("stored %+v", stored)
	}
	waitFor(t, "reconnected", func() bool { return env.ti.Status().Connected })

	bad := []func(u *TorrentSettingsUpdate){
		func(u *TorrentSettingsUpdate) { u.BaseURL = "" },
		func(u *TorrentSettingsUpdate) { u.PollIntervalMs = 100 },
		func(u *TorrentSettingsUpdate) { u.DefaultCategory = "a\\b" },
		func(u *TorrentSettingsUpdate) {
			sp := uint(9)
			u.DefaultStoragePathID = &sp
		},
		func(u *TorrentSettingsUpdate) {
			u.PathMappings = []data.QBittorrentPathMapping{{QbitPath: "x", StoragePathID: 2}}
		},
	}
	for i, mutate := range bad {
		u := base
		mutate(&u)
		if _, err := svc.Update(1, u); !apperrors.IsValidation(err) {
			t.Errorf("case %d: expected a validation error, got %v", i, err)
		}
	}

	pw := "newpass"
	u := base
	u.Password = &pw
	_, _ = svc.Update(1, u)
	if s, _ := env.settings.Get(); s.Password != "newpass" {
		t.Fatal("password not changed")
	}
	u = base
	u.ClearPassword = true
	view, _ = svc.Update(1, u)
	if s, _ := env.settings.Get(); s.Password != "" || view.HasPassword {
		t.Fatal("password not cleared")
	}

	res, err := svc.Test(context.Background(), TorrentConnectionRequest{BaseURL: env.fake.URL(), Username: "admin", Password: "adminadmin"})
	if err != nil || !res.OK || res.Version == "" || len(res.Categories) != 2 {
		t.Fatalf("test %+v %v", res, err)
	}
	res, _ = svc.Test(context.Background(), TorrentConnectionRequest{BaseURL: env.fake.URL(), Username: "admin", Password: "wrong"})
	if res.OK || !strings.Contains(res.Error, "refused") {
		t.Fatalf("bad credentials: %+v", res)
	}
}
