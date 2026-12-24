package core

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// fakeAddsTorrents makes the fake create the uploaded torrents (stopped, no data) and the
// magnets (metaDL without metadata).
func fakeAddsTorrents(env *torrentTestEnv) {
	env.fake.SetOnAdd(func(call qbtfake.AddCall) error {
		go func() {
			for _, f := range call.Files {
				meta, err := torrentmeta.Parse(f.Data)
				if err != nil {
					continue
				}
				env.fake.AddTorrent(qbittorrent.TorrentInfo{
					Hash: meta.ID(), InfohashV1: meta.InfoHashV1, InfohashV2: meta.InfoHashV2, Name: meta.Name,
					SavePath: call.Form.Get("savepath"), Category: call.Form.Get("category"), Tags: call.Form.Get("tags"),
					State: qbittorrent.StateStoppedDL, Size: meta.TotalSize, TotalSize: meta.TotalSize, HasMetadata: true,
					AddedOn: time.Now().Unix(),
				}, liveFilesOf(meta, 0), nil)
				env.fake.SetMetainfo(meta.ID(), f.Data)
			}
			for _, u := range call.URLs {
				m, err := torrentmeta.ParseMagnet(u)
				if err != nil {
					continue
				}
				env.fake.AddTorrent(qbittorrent.TorrentInfo{
					Hash: m.ID(), Name: m.Name, SavePath: call.Form.Get("savepath"), State: qbittorrent.StateMetaDL,
					AddedOn: time.Now().Unix(),
				}, nil, nil)
			}
		}()
		return nil
	})
}

type testAnnotator struct{}

func (testAnnotator) ID() string { return "test" }

func (testAnnotator) Annotate(_ context.Context, in *InspectContext) error {
	if in.Meta == nil {
		in.AnnotateTorrent(TorrentAnnotation{Kind: "magnet", Label: "Magnet", Tone: AnnotationInfo})
		return nil
	}
	for _, f := range in.Meta.Files {
		if strings.HasSuffix(f.Path, ".jpg") {
			in.AnnotateFile(f.Index, TorrentAnnotation{Kind: "image", Label: "Image", Tone: AnnotationWarning, Deselect: true})
		}
	}
	return errors.New("annotator errors are only logged")
}

func newAddTestEnv(t *testing.T, configure func(env *torrentTestEnv)) (*torrentTestEnv, *TorrentAddService) {
	var svc *TorrentAddService
	env := newTorrentTestEnv(t, func(env *torrentTestEnv) {
		fakeAddsTorrents(env)
		env.hooks.AddInspectAnnotator(testAnnotator{})
		svc = NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
		svc.pollEvery = 20 * time.Millisecond
		if configure != nil {
			configure(env)
		}
	})
	waitFor(t, "connected", func() bool { return env.ti.Status().Connected })
	return env, svc
}

func TestTorrentInspectAndAddWithSelection(t *testing.T) {
	var mu sync.Mutex
	var userAdds []*TorrentUserAdd
	env, svc := newAddTestEnv(t, func(env *torrentTestEnv) {
		env.hooks.OnUserAdd(func(_ context.Context, a *TorrentUserAdd) {
			mu.Lock()
			userAdds = append(userAdds, a)
			mu.Unlock()
		})
	})
	raw, meta := buildTestTorrent(t, "Pack", torrentmeta.BuildFile{Path: "video.mp4", Data: make([]byte, 50000)},
		torrentmeta.BuildFile{Path: "thumbs/1.jpg", Data: make([]byte, 3000)}, torrentmeta.BuildFile{Path: "thumbs/2.jpg", Data: make([]byte, 3000)})
	alice := userAccess(7, PermTorrentsAdd, PermFilesViewSize)

	items, err := svc.Inspect(context.Background(), alice, []TorrentUpload{{Filename: "pack.torrent", Data: raw}, {Filename: "bad.torrent", Data: []byte("nope")}}, []string{"magnet:?xt=urn:btih:" + strings.Repeat("ab", 20) + "&dn=Mag"})
	if err != nil || len(items) != 3 {
		t.Fatalf("inspect: %+v, %v", items, err)
	}
	it := items[0]
	if it.Token == "" || it.TorrentID != meta.ID() || it.FileCount != 3 || it.TotalSize == nil || *it.TotalSize != meta.TotalSize ||
		!it.Private || it.TrackerHost != "tracker.example.org" || it.Files[1].Path != "Pack/thumbs/1.jpg" || it.AlreadyInClient {
		t.Fatalf("inspect item %+v", it)
	}
	if notes := it.Annotations.Files[1]; len(notes) != 1 || notes[0].Source != "test" || !notes[0].Deselect {
		t.Fatalf("annotations %+v", it.Annotations)
	}
	if items[1].Error == "" || items[1].Token != "" {
		t.Fatalf("invalid upload: %+v", items[1])
	}
	if items[2].Source != "magnet" || items[2].Name != "Mag" || len(items[2].Annotations.Torrent) != 1 {
		t.Fatalf("magnet item %+v", items[2])
	}
	// without files:view_size no size is given
	bob := userAccess(8, PermTorrentsAdd)
	other, _ := svc.Inspect(context.Background(), bob, []TorrentUpload{{Filename: "p.torrent", Data: raw}}, nil)
	if other[0].TotalSize != nil || other[0].Files[0].Size != nil {
		t.Fatal("sizes must be hidden without files:view_size")
	}
	// another user cannot use alice's token
	res, err := svc.Add(context.Background(), bob, []TorrentAddItem{{Token: it.Token}})
	if err != nil || res[0].OK {
		t.Fatalf("foreign token accepted: %+v %v", res, err)
	}

	res, err = svc.Add(context.Background(), alice, []TorrentAddItem{{Token: it.Token, Selected: []int{0}, Tags: []string{"new"}}})
	if err != nil || len(res) != 1 || !res[0].OK || res[0].ID == 0 || res[0].TorrentID != meta.ID() {
		t.Fatalf("add: %+v, %v", res, err)
	}
	added := env.fake.Added()
	if len(added) != 1 {
		t.Fatalf("add calls: %d", len(added))
	}
	f := added[0].Form
	if f.Get("savepath") != "/downloads" || f.Get("autoTMM") != "false" || f.Get("stopped") != "true" || f.Get("paused") != "true" ||
		f.Get("category") != "goonhub" || f.Get("tags") != "new" || f.Get("contentLayout") != "Original" {
		t.Fatalf("add form %v", f)
	}
	if len(env.fake.CallsTo("torrents/createCategory")) != 1 {
		t.Fatal("the missing default category must be created before the add")
	}
	files := env.fake.Files(meta.ID())
	if files[0].Priority != 1 || files[1].Priority != 0 || files[2].Priority != 0 {
		t.Fatalf("priorities %+v", files)
	}
	if ti, _ := env.fake.Torrent(meta.ID()); ti.State == qbittorrent.StateStoppedDL {
		t.Fatal("the torrent must be started (mode start)")
	}
	row, err := env.repo.GetByID(res[0].ID)
	if err != nil || row.AddedByUserID == nil || *row.AddedByUserID != 7 {
		t.Fatalf("row %+v, %v", row, err)
	}
	if rawStored, _ := env.repo.GetMetainfo(row.ID); string(rawStored) != string(raw) {
		t.Fatal("the .torrent must be archived")
	}
	mu.Lock()
	if len(userAdds) != 1 || userAdds[0].UserID != 7 || len(userAdds[0].Selected) != 1 || userAdds[0].StoragePathID != 2 {
		t.Fatalf("user add hook %+v", userAdds)
	}
	mu.Unlock()

	// the token is consumed; adding again is refused (already in qBittorrent)
	res, _ = svc.Add(context.Background(), alice, []TorrentAddItem{{Token: it.Token}})
	if res[0].OK {
		t.Fatal("a consumed token must be refused")
	}
	waitFor(t, "snapshot", func() bool { _, ok := env.ti.Snapshot().Torrent(meta.ID()); return ok })
	again, _ := svc.Inspect(context.Background(), alice, []TorrentUpload{{Filename: "p.torrent", Data: raw}}, nil)
	if !again[0].AlreadyInClient {
		t.Fatal("expected already_in_client")
	}
	res, _ = svc.Add(context.Background(), alice, []TorrentAddItem{{Token: again[0].Token}})
	if res[0].OK || !strings.Contains(res[0].Error, "already") {
		t.Fatalf("duplicate add: %+v", res[0])
	}
}

func TestTorrentAddStoppedModeAndValidation(t *testing.T) {
	env, svc := newAddTestEnv(t, nil)
	alice := userAccess(1, PermTorrentsAdd)
	raw, meta := buildTestTorrent(t, "Stopped", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 20000)})
	items, _ := svc.Inspect(context.Background(), alice, []TorrentUpload{{Data: raw}}, nil)

	ro := uint(3)
	bad := []TorrentAddItem{
		{Token: items[0].Token, StoragePathID: &ro},         // read-only storage path
		{Token: items[0].Token, Selected: []int{5}},         // unknown index
		{Token: items[0].Token, Selected: []int{}},          // nothing selected
		{Token: items[0].Token, Mode: "images_first"},       // unknown mode
		{Token: items[0].Token, Tags: []string{"a,b"}},      // invalid tag
		{Magnet: "magnet:?xt=urn:btih:zz", Mode: "stopped"}, // invalid magnet
		{Magnet: "magnet:?xt=urn:btih:" + strings.Repeat("cd", 20), Mode: "custom"},
	}
	for i, item := range bad {
		res, err := svc.Add(context.Background(), alice, []TorrentAddItem{item})
		if err != nil || res[0].OK || res[0].Error == "" {
			t.Errorf("case %d: expected a refusal, got %+v %v", i, res, err)
		}
	}
	if len(env.fake.Added()) != 0 {
		t.Fatal("nothing may reach qBittorrent for refused items")
	}
	// the token survived the refusals (kept for a retry)
	res, err := svc.Add(context.Background(), alice, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentModeStopped}})
	if err != nil || !res[0].OK {
		t.Fatalf("add stopped: %+v %v", res, err)
	}
	if ti, _ := env.fake.Torrent(meta.ID()); ti.State != qbittorrent.StateStoppedDL {
		t.Fatalf("state %s, want stopped", ti.State)
	}
	if len(env.fake.CallsTo("torrents/filePrio")) != 0 {
		t.Fatal("no priority call when every file is selected")
	}
}

func TestTorrentAddRegisteredModeAndMagnet(t *testing.T) {
	var afterAdd bool
	env, svc := newAddTestEnv(t, func(env *torrentTestEnv) {
		env.hooks.RegisterAddMode(TorrentAddMode{
			ID: "images_first", Label: "Images first", Permission: PermTorrentsPreview,
			Apply: func(_ context.Context, plan *TorrentAddPlan) error {
				for _, f := range plan.Meta.Files {
					if strings.HasSuffix(f.Path, ".jpg") {
						plan.Priorities[f.Index] = qbittorrent.PriorityMaximal
					}
				}
				return nil
			},
			AfterAdd: func(_ context.Context, _ qbittorrent.Client, plan *TorrentAddPlan) error {
				afterAdd = plan.TorrentID != ""
				return nil
			},
		})
	})
	raw, meta := buildTestTorrent(t, "Mode", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 20000)}, torrentmeta.BuildFile{Path: "b.jpg", Data: make([]byte, 2000)})

	plain := userAccess(1, PermTorrentsAdd)
	opts, err := svc.Options(context.Background(), plain)
	if err != nil || len(opts.Modes) != 2 || len(opts.StoragePaths) != 2 || opts.StoragePaths[0].Path != nil {
		t.Fatalf("options without the mode permission: %+v %v", opts, err)
	}
	withPreview := userAccess(2, PermTorrentsAdd, PermTorrentsPreview, PermFilesViewPaths)
	opts, _ = svc.Options(context.Background(), withPreview)
	if len(opts.Modes) != 3 || opts.StoragePaths[0].QbitPath == nil || *opts.StoragePaths[0].QbitPath != "/downloads" {
		t.Fatalf("options: %+v", opts)
	}

	items, _ := svc.Inspect(context.Background(), plain, []TorrentUpload{{Data: raw}}, nil)
	res, _ := svc.Add(context.Background(), plain, []TorrentAddItem{{Token: items[0].Token, Mode: "images_first"}})
	if res[0].OK {
		t.Fatal("a mode needing a permission must be refused without it")
	}
	items, _ = svc.Inspect(context.Background(), withPreview, []TorrentUpload{{Data: raw}}, nil)
	res, _ = svc.Add(context.Background(), withPreview, []TorrentAddItem{{Token: items[0].Token, Mode: "images_first"}})
	if !res[0].OK || !afterAdd {
		t.Fatalf("mode add: %+v after %v", res, afterAdd)
	}
	if files := env.fake.Files(meta.ID()); files[1].Priority != qbittorrent.PriorityMaximal || files[0].Priority != 1 {
		t.Fatalf("priorities %+v", files)
	}

	// magnet: added with the stop condition, started once the metadata arrived
	hash := strings.Repeat("ef", 20)
	res, _ = svc.Add(context.Background(), plain, []TorrentAddItem{{Magnet: "magnet:?xt=urn:btih:" + hash + "&dn=Mag"}})
	if !res[0].OK {
		t.Fatalf("magnet add: %+v", res)
	}
	var magnetCall *qbtfake.AddCall
	for _, c := range env.fake.Added() {
		if len(c.URLs) == 1 {
			c := c
			magnetCall = &c
		}
	}
	if magnetCall == nil || magnetCall.Form.Get("stopCondition") != "MetadataReceived" || magnetCall.Form.Get("autoTMM") != "false" || magnetCall.Form.Get("stopped") == "true" {
		t.Fatalf("magnet add call %+v", magnetCall)
	}
	starts := len(env.fake.CallsTo("torrents/start"))
	env.fake.UpdateTorrent(hash, func(i *qbittorrent.TorrentInfo) {
		i.HasMetadata, i.State = true, qbittorrent.StateStoppedDL
	})
	waitFor(t, "start after metadata", func() bool { return len(env.fake.CallsTo("torrents/start")) > starts })
}

func TestTorrentAddDisabled(t *testing.T) {
	env, svc := newAddTestEnv(t, nil)
	row, _ := env.settings.Get()
	row.Enabled = false
	_ = env.settings.Save(row)
	_ = env.ti.Reload()
	if _, err := svc.Inspect(context.Background(), userAccess(1, PermTorrentsAdd), nil, []string{"magnet:?xt=urn:btih:" + strings.Repeat("ab", 20)}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentsDisabled) {
		t.Fatalf("expected disabled, got %v", err)
	}
}
