package handler

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// listedStoragePaths is a storage path repository that only lists.
type listedStoragePaths struct {
	data.StoragePathRepository
	paths []data.StoragePath
}

func (r listedStoragePaths) List() ([]data.StoragePath, error) { return r.paths, nil }

// torrentAPI is the torrent routes over a running integration, a fake qBittorrent and the
// database. The fake holds one torrent under a writable storage path, one under a read-only one
// and one outside the mapped paths.
type torrentAPI struct {
	*apiRouter
	fake   *qbtfake.Server
	hashes map[string]string
	ids    map[string]uint
}

func newTorrentAPI(t *testing.T, f *apiFixture, viewer *core.UserAccess) *torrentAPI {
	t.Helper()
	api := &torrentAPI{fake: qbtfake.New(t), hashes: map[string]string{}, ids: map[string]uint{}}
	writable := data.StoragePath{Name: f.prefix + " data", Path: "/" + f.prefix + "/media/data"}
	readOnly := data.StoragePath{Name: f.prefix + " ro", Path: "/" + f.prefix + "/media/ro", ReadOnly: true}
	f.create(t, &writable)
	f.create(t, &readOnly)
	t.Cleanup(func() { f.db.Delete(&data.StoragePath{}, []uint{writable.ID, readOnly.ID}) })
	var hashes []string
	for name, dir := range map[string]string{"writable": "/downloads", "readonly": "/ro", "outside": "/elsewhere"} {
		hash := strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")[:40]
		api.hashes[name] = hash
		hashes = append(hashes, hash)
		api.fake.AddTorrent(qbittorrent.TorrentInfo{
			Hash: hash, InfohashV1: hash, Name: name, SavePath: dir, ContentPath: dir + "/" + name, Progress: 1,
			State: qbittorrent.StateStoppedUP, Size: 10, TotalSize: 10, HasMetadata: true, AddedOn: time.Now().Unix(),
			Tracker: "https://tracker.example.org/passkey0123/announce",
		}, []qbittorrent.TorrentFile{{Index: 0, Name: name + "/a.mp4", Size: 10, Progress: 1, Priority: 1}},
			[]qbittorrent.Tracker{{URL: "https://tracker.example.org/passkey0123/announce", Status: 2}})
	}
	t.Cleanup(func() { f.db.Where("torrent_id IN ?", hashes).Delete(&data.Torrent{}) })

	settings := &stubQBSettings{row: data.QBittorrentSettings{
		ID: 1, Enabled: true, BaseURL: api.fake.URL(), Username: qbtfake.DefaultUsername, Password: qbtfake.DefaultPassword,
		PollIntervalMs: 500, DefaultCategory: "goonhub",
		PathMappings: data.QBittorrentPathMappings{{QbitPath: "/downloads", StoragePathID: writable.ID}, {QbitPath: "/ro", StoragePathID: readOnly.ID}},
	}}
	paths := listedStoragePaths{paths: []data.StoragePath{writable, readOnly}}
	repo := data.NewTorrentRepository(f.db)
	ti := core.NewTorrentIntegration(settings, paths, repo, func(cfg qbittorrent.Config) qbittorrent.Client {
		return qbittorrent.NewHTTPClient(cfg)
	}, core.NewTorrentHooks(zap.NewNop()), core.NewEventBus(zap.NewNop()), "", zap.NewNop())
	ti.Start()
	t.Cleanup(ti.Stop)
	h := NewTorrentHandler(core.NewTorrentService(ti, repo, paths, zap.NewNop()), nil,
		core.NewTorrentSettingsService(settings, paths, ti, zap.NewNop()), nil, ti, nil)
	api.apiRouter = newAPIRouter(h.RegisterTorrentRoutes)

	// The first synchronization gives the torrents their ids
	for deadline := time.Now().Add(10 * time.Second); len(api.ids) < len(hashes); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the torrents were not synchronized: %v", api.ids)
		}
		list, _ := api.call(viewer, http.MethodGet, "/torrents", nil).get("torrents").([]any)
		for _, item := range list {
			row, _ := item.(map[string]any)
			if id, _ := row["id"].(float64); id > 0 {
				api.ids[row["name"].(string)] = uint(id)
			}
		}
	}
	return api
}

// Files are only deleted with the permission, the confirmation and a writable storage path, and
// one refused torrent refuses the whole request.
func TestTorrentAPI_DeleteKeepsTheFilesUnlessAllowed(t *testing.T) {
	f := newAPIFixture(t)
	viewer := f.viewer(t, "viewer", core.PermTorrentsView)
	remover := f.viewer(t, "remover", core.PermTorrentsView, core.PermTorrentsDelete)
	eraser := f.viewer(t, "eraser", core.PermTorrentsView, core.PermTorrentsDelete, core.PermTorrentsDeleteFiles)
	api := newTorrentAPI(t, f, viewer)
	body := func(confirm bool, names ...string) map[string]any {
		var ids []uint
		for _, n := range names {
			ids = append(ids, api.ids[n])
		}
		return map[string]any{"ids": ids, "delete_files": true, "confirm": confirm}
	}

	const path = "/torrents/delete"
	api.checkRefused(t, []refused{
		{"without torrents:delete", viewer, "POST", path, map[string]any{"ids": []uint{api.ids["writable"]}}, 403, "Insufficient permissions"},
		{"files without torrents:delete_files", remover, "POST", path, body(true, "writable"), 403, "FORBIDDEN"},
		{"files without confirmation", eraser, "POST", path, body(false, "writable"), 400, "CONFIRM_REQUIRED"},
		{"files of a read-only path", eraser, "POST", path, body(true, "readonly"), 409, "TORRENT_UNSAFE"},
		{"files outside the storage paths", eraser, "POST", path, body(true, "outside"), 409, "TORRENT_UNSAFE"},
		{"one unsafe torrent among others", eraser, "POST", path, body(true, "writable", "readonly"), 409, "TORRENT_UNSAFE"},
		{"no torrent", eraser, "POST", path, map[string]any{"ids": []uint{}}, 400, "VALIDATION_ERROR"},
		{"not JSON", eraser, "POST", path, "{", 400, "VALIDATION_ERROR"},
	})
	if got := api.fake.Deleted(); len(got) != 0 {
		t.Fatalf("a refused request reached qBittorrent: %+v", got)
	}

	api.ok(t, remover, http.StatusOK, "POST", path, map[string]any{"ids": []uint{api.ids["readonly"]}})
	api.ok(t, eraser, http.StatusOK, "POST", path, body(true, "writable"))
	got := api.fake.Deleted()
	if len(got) != 2 || got[0].DeleteFiles || !slices.Equal(got[0].Hashes, []string{api.hashes["readonly"]}) ||
		!got[1].DeleteFiles || !slices.Equal(got[1].Hashes, []string{api.hashes["writable"]}) {
		t.Fatalf("deletions = %+v", got)
	}
}

// The passkey of the trackers and the paths are only sent with their permission.
func TestTorrentAPI_ReadsHideTheSecrets(t *testing.T) {
	f := newAPIFixture(t)
	viewer := f.viewer(t, "viewer", core.PermTorrentsView)
	trusted := f.viewer(t, "trusted", core.PermTorrentsView, core.PermTorrentsTrackers, core.PermFilesViewPaths)
	api := newTorrentAPI(t, f, viewer)
	one := fmt.Sprintf("/torrents/%d", api.ids["writable"])

	for _, path := range []string{"/torrents", one, one + "/files", one + "/trackers"} {
		a := api.ok(t, viewer, http.StatusOK, "GET", path, nil)
		if strings.Contains(a.raw, "passkey0123") || strings.Contains(a.raw, "/downloads") || strings.Contains(a.raw, "/media/") {
			t.Fatalf("%s shows a secret or a path: %s", path, a.raw)
		}
	}
	if a := api.ok(t, trusted, http.StatusOK, "GET", one+"/trackers", nil); !strings.Contains(a.raw, "passkey0123") {
		t.Fatalf("trackers with torrents:trackers: %s", a.raw)
	}
	if a := api.ok(t, trusted, http.StatusOK, "GET", one, nil); !strings.Contains(a.raw, "/downloads") {
		t.Fatalf("details with files:view_paths: %s", a.raw)
	}

	api.checkRefused(t, []refused{
		{"metainfo without torrents:trackers", viewer, "GET", one + "/metainfo", nil, 403, "Insufficient permissions"},
		{"unknown torrent", viewer, "GET", "/torrents/999999999", nil, 404, "NOT_FOUND"},
	})
}

// The bulk actions reach qBittorrent with the hashes of the torrents, and need torrents:manage.
func TestTorrentAPI_Actions(t *testing.T) {
	f := newAPIFixture(t)
	viewer := f.viewer(t, "viewer", core.PermTorrentsView)
	manager := f.viewer(t, "manager", core.PermTorrentsView, core.PermTorrentsManage)
	api := newTorrentAPI(t, f, viewer)
	id, hash := api.ids["writable"], api.hashes["writable"]
	ids := []uint{id}
	prio := fmt.Sprintf("/torrents/%d/files/priority", id)

	for _, tc := range []struct {
		method, path string
		body         map[string]any
		endpoint     string
		form         map[string]string
	}{
		{"POST", "/torrents/start", map[string]any{"ids": ids}, "torrents/start", map[string]string{"hashes": hash}},
		{"POST", "/torrents/stop", map[string]any{"ids": ids}, "torrents/stop", map[string]string{"hashes": hash}},
		{"POST", "/torrents/recheck", map[string]any{"ids": ids}, "torrents/recheck", map[string]string{"hashes": hash}},
		{"POST", "/torrents/tags", map[string]any{"ids": ids, "add": []string{"x"}}, "torrents/addTags", map[string]string{"hashes": hash, "tags": "x"}},
		{"PUT", prio, map[string]any{"indexes": []int{0}, "priority": 0}, "torrents/filePrio", map[string]string{"hash": hash, "id": "0", "priority": "0"}},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			before := len(api.fake.CallsTo(tc.endpoint))
			if a := api.call(viewer, tc.method, tc.path, tc.body); a.code != http.StatusForbidden {
				t.Fatalf("without torrents:manage: %d %s", a.code, a.raw)
			}
			if n := len(api.fake.CallsTo(tc.endpoint)); n != before {
				t.Fatal("a refused action reached qBittorrent")
			}
			api.ok(t, manager, http.StatusOK, tc.method, tc.path, tc.body)
			calls := api.fake.CallsTo(tc.endpoint)
			if len(calls) != before+1 {
				t.Fatalf("%d calls, want %d", len(calls), before+1)
			}
			for k, want := range tc.form {
				if got := calls[before].Form.Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
		})
	}

	api.checkRefused(t, []refused{
		{"priority missing", manager, "PUT", prio, map[string]any{"indexes": []int{0}}, 400, "VALIDATION_ERROR"},
		{"priority unknown", manager, "PUT", prio, map[string]any{"indexes": []int{0}, "priority": 3}, 400, "VALIDATION_ERROR"},
		{"no file", manager, "PUT", prio, map[string]any{"priority": 1}, 400, "VALIDATION_ERROR"},
		{"unknown torrent", manager, "POST", "/torrents/stop", map[string]any{"ids": []uint{999999999}}, 404, "NOT_FOUND"},
	})
}
