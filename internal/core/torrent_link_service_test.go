package core

import (
	"context"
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

// linkEnv is the integration running against a fake qBittorrent with the link service; the
// storage path 2 (qBittorrent /downloads) is a temporary directory.
type linkEnv struct {
	*torrentTestEnv
	svc      *TorrentLinkService
	links    *memLinkRepo
	root     string
	importer *fakeImporter
	editor   *fakeEditor
	add      *TorrentAddService
}

func newLinkEnv(t *testing.T, seed func(e *linkEnv)) *linkEnv {
	t.Helper()
	le := &linkEnv{root: t.TempDir(), importer: &fakeImporter{}, editor: newFakeEditor()}
	le.torrentTestEnv = newTorrentTestEnv(t, func(env *torrentTestEnv) {
		le.torrentTestEnv = env
		env.paths.paths[0].Path = le.root
		le.links = newMemLinkRepo(env.repo)
		guard := NewMediaFileGuard(env.paths, zap.NewNop())
		le.svc = NewTorrentLinkService(env.ti, env.repo, le.links, le.importer, le.editor, guard, zap.NewNop())
		le.svc.adoptSettle = 1500 * time.Millisecond
		le.add = NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
		if seed != nil {
			seed(le)
		}
	})
	return le
}

// writeLib writes a library file under the root.
func (le *linkEnv) writeLib(t *testing.T, rel string, content []byte) string {
	t.Helper()
	p := filepath.Join(le.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// dbID waits until the torrent is synced with its files and archive, and returns its id.
func (le *linkEnv) dbID(t *testing.T, hash string, files int) uint {
	t.Helper()
	var id uint
	waitFor(t, "torrent synced", func() bool {
		lt, ok := le.ti.Snapshot().Torrent(hash)
		if !ok || lt.DBID == 0 {
			return false
		}
		id = lt.DBID
		rows, _ := le.repo.ListFiles(id)
		raw, _ := le.repo.GetMetainfo(id)
		return len(rows) == files && raw != nil
	})
	return id
}

func (le *linkEnv) link(id uint, index int) (memLink, bool) {
	le.links.mu.Lock()
	defer le.links.mu.Unlock()
	l, ok := le.links.links[globalFileID(id, index)]
	return l, ok
}

func prioCalls(env *torrentTestEnv, hash, priority string) []string {
	var out []string
	for _, c := range env.fake.CallsTo("torrents/filePrio") {
		if c.Form.Get("hash") == hash && c.Form.Get("priority") == priority {
			out = append(out, c.Form.Get("id"))
		}
	}
	return out
}

func TestTorrentLinkPathPiecesVerifyAndDeletionSync(t *testing.T) {
	a, b := randomBytes(11, 40000), randomBytes(12, 60000)
	raw, meta := buildTestTorrent(t, "Pack", torrentmeta.BuildFile{Path: "a.mkv", Data: a}, torrentmeta.BuildFile{Path: "b.mkv", Data: b})
	var aPath, bPath string
	le := newLinkEnv(t, func(le *linkEnv) {
		// a is where the torrent stores it (path), b lives elsewhere under another name (pieces)
		aPath = le.writeLib(t, "Pack/a.mkv", a)
		bPath = le.writeLib(t, "library/b renamed.mkv", b)
		le.links.addLibrary(data.LibraryFile{SceneID: 1, Path: aPath, Size: int64(len(a)), Title: "Scene A"},
			data.LibraryFile{SceneID: 2, Path: bPath, Size: int64(len(b)), Title: "Scene B"})
		seedBuilt(le.torrentTestEnv, raw, meta, 1)
	})
	hash := meta.ID()
	id := le.dbID(t, hash, 2)

	// link on sync: by path
	waitFor(t, "path link", func() bool { l, ok := le.link(id, 0); return ok && l.method == data.TorrentLinkPath && l.sceneID == 1 })
	if _, ok := le.link(id, 1); ok {
		t.Fatal("b has no library file at its location: no path link")
	}

	// deep pass: b by sampled pieces
	if _, err := le.svc.RunLink(id, true, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "pieces link", func() bool { return le.svc.task(id).State == "done" })
	l, ok := le.link(id, 1)
	if !ok || l.method != data.TorrentLinkPieces || l.level == nil || *l.level != data.TorrentLinkLevelSampled || l.path != bPath || l.sceneID != 2 {
		t.Fatalf("b link %+v %v (task %+v)", l, ok, le.svc.task(id))
	}

	// full verification of both files
	if _, err := le.svc.Verify(id, []int{0, 1}, data.TorrentLinkLevelFull); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "verify", func() bool { st := le.svc.task(id).State; return st == "done" || st == "failed" })
	if task := le.svc.task(id); task.State != "done" || task.Linked != 2 {
		t.Fatalf("verify task %+v", task)
	}
	for i, method := range []string{data.TorrentLinkPath, data.TorrentLinkPieces} {
		if l, _ := le.link(id, i); l.method != method || l.level == nil || *l.level != data.TorrentLinkLevelFull {
			t.Fatalf("file %d after verify %+v", i, l)
		}
	}
	lib, err := le.svc.Library(userAccess(1, PermTorrentsView), id)
	if err != nil || lib.Summary.Linked != 2 || lib.Summary.VerifiedFull != 2 || lib.Files[0].SceneTitle != nil || lib.Files[1].LinkedPath != nil || lib.Files[1].Size != nil {
		t.Fatalf("library (redacted) %+v %v", lib, err)
	}
	lib, _ = le.svc.Library(userAccess(1, PermTorrentsView, PermScenesView, PermFilesViewPaths, PermFilesViewSize), id)
	if *lib.Files[0].SceneTitle != "Scene A" || *lib.Files[1].LinkedPath != bPath || *lib.Files[1].Size != int64(len(b)) {
		t.Fatalf("library (full) %+v", lib.Files)
	}

	// scene Source tab
	src, err := le.svc.SceneSource(context.Background(), userAccess(1, PermTorrentsView), 2)
	if err != nil || len(src) != 1 || src[0].ID != id || !src[0].InClient || len(src[0].Files) != 1 || src[0].Files[0].Index != 1 || src[0].Files[0].LocalPath != nil {
		t.Fatalf("source %+v %v", src, err)
	}

	// deletion sync: the copy b is deleted -> b deselected, nothing else
	le.svc.MediaFileRemoved(0, bPath)
	waitFor(t, "b deselected", func() bool { return len(prioCalls(le.torrentTestEnv, hash, "0")) == 1 })
	if got := prioCalls(le.torrentTestEnv, hash, "0"); got[0] != "1" {
		t.Fatalf("deselected %v", got)
	}
	waitFor(t, "queue emptied", func() bool { return len(le.links.queued()) == 0 })
	if len(le.fake.CallsTo("torrents/stop")) != 0 {
		t.Fatal("deselect mode never stops the torrent")
	}

	// deselect and stop: the scene of a is trashed -> a deselected, nothing left -> stopped
	if _, err := le.svc.SaveSettings(1, TorrentLinkSettingsView{AutoLink: true, AutoImport: true, DeletionSync: data.TorrentDeletionSyncDeselectStop, ImportExtensions: []string{".mkv"}}); err != nil {
		t.Fatal(err)
	}
	le.svc.SceneTrashed(1)
	waitFor(t, "torrent stopped", func() bool { return len(le.fake.CallsTo("torrents/stop")) == 1 })
	if len(le.fake.Deleted()) != 0 {
		t.Fatal("deletion sync never deletes anything in qBittorrent")
	}

	// off: nothing queued
	if _, err := le.svc.SaveSettings(1, TorrentLinkSettingsView{DeletionSync: data.TorrentDeletionSyncOff}); err != nil {
		t.Fatal(err)
	}
	le.svc.MediaFileRemoved(1, aPath)
	if len(le.links.queued()) != 0 {
		t.Fatal("deletion sync off queues nothing")
	}

	// unlink
	if n, err := le.svc.Unlink(id, []int{0, 1}); err != nil || n != 2 {
		t.Fatalf("unlink %d %v", n, err)
	}
}

func TestTorrentDeselectRetriesWhenQBittorrentFails(t *testing.T) {
	_, meta := buildTestTorrent(t, "Retry", torrentmeta.BuildFile{Path: "a.mkv", Data: randomBytes(3, 20000)})
	le := newLinkEnv(t, func(le *linkEnv) {
		seedTorrent(le.torrentTestEnv, meta.ID(), "Retry", 1, liveFilesOf(meta, 1)...)
	})
	le.dbIDNoArchive(t, meta.ID())
	le.fake.FailNext("torrents/filePrio", 500)
	if err := le.links.EnqueueDeselects([]data.TorrentDeselectEntry{{TorrentID: meta.ID(), FileIndex: 0, Reason: "deleted"}}); err != nil {
		t.Fatal(err)
	}
	le.svc.processDeselects(context.Background())
	q := le.links.queued()
	if len(q) != 1 || q[0].Attempts != 1 || q[0].LastError == "" || !q[0].NextAttemptAt.After(time.Now()) {
		t.Fatalf("rescheduled %+v", q)
	}
	// due again: succeeds
	le.links.mu.Lock()
	for _, e := range le.links.queue {
		e.NextAttemptAt = time.Now().Add(-time.Second)
	}
	le.links.mu.Unlock()
	le.svc.processDeselects(context.Background())
	if len(le.links.queued()) != 0 || len(prioCalls(le.torrentTestEnv, meta.ID(), "0")) != 2 { // the failed call and the retry
		t.Fatalf("retry: %+v", le.links.queued())
	}
	// a torrent gone from qBittorrent: the entry is dropped
	if err := le.links.EnqueueDeselects([]data.TorrentDeselectEntry{{TorrentID: strings.Repeat("e", 40), FileIndex: 0, Reason: "deleted"}}); err != nil {
		t.Fatal(err)
	}
	le.svc.processDeselects(context.Background())
	if len(le.links.queued()) != 0 {
		t.Fatalf("gone torrent kept %+v", le.links.queued())
	}
}

func (le *linkEnv) dbIDNoArchive(t *testing.T, hash string) uint {
	t.Helper()
	var id uint
	waitFor(t, "torrent synced", func() bool {
		lt, ok := le.ti.Snapshot().Torrent(hash)
		if ok {
			id = lt.DBID
		}
		return ok && lt.DBID != 0 && lt.Files != nil
	})
	return id
}

func TestTorrentInspectAnnotationsAndSeedExistingMode(t *testing.T) {
	a, b := randomBytes(21, 40000), randomBytes(22, 30000)
	raw, meta := buildTestTorrent(t, "Pack", torrentmeta.BuildFile{Path: "a.mkv", Data: a}, torrentmeta.BuildFile{Path: "b.mkv", Data: b})
	var aPath string
	le := newLinkEnv(t, func(le *linkEnv) {
		fakeAddsTorrents(le.torrentTestEnv)
		aPath = le.writeLib(t, "lib/x/a in library.mkv", a)
		le.links.addLibrary(data.LibraryFile{SceneID: 5, Path: aPath, Size: int64(len(a)), Title: "Scene A"})
	})
	user := userAccess(7, PermTorrentsAdd, PermTorrentsLink, PermScenesView, PermFilesViewSize)
	items, err := le.add.Inspect(context.Background(), user, []TorrentUpload{{Filename: "p.torrent", Data: raw}}, nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("inspect %v %v", items, err)
	}
	notes := items[0].Annotations
	fa, fb := notes.Files[0], notes.Files[1]
	if len(fa) != 1 || fa[0].Kind != "in_library" || !fa[0].Deselect || fa[0].SceneID == nil || *fa[0].SceneID != 5 || fa[0].Source != "library" {
		t.Fatalf("file a %+v", fa)
	}
	if len(fb) != 1 || fb[0].Kind != "new" || fb[0].Deselect {
		t.Fatalf("file b %+v", fb)
	}
	if len(notes.Torrent) != 1 || notes.Torrent[0].Kind != "library_summary" || notes.Torrent[0].Data["count"] != 1 {
		t.Fatalf("summary %+v", notes.Torrent)
	}
	// the mode is offered to torrents:link holders
	opts, _ := le.add.Options(context.Background(), user)
	found := false
	for _, m := range opts.Modes {
		found = found || m.ID == TorrentAddModeSeedExisting
	}
	if !found {
		t.Fatalf("modes %+v", opts.Modes)
	}

	// refused while qBittorrent appends .!qB
	le.fake.SetPreference("incomplete_files_ext", true)
	res, _ := le.add.Add(context.Background(), user, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentAddModeSeedExisting}})
	if res[0].OK || !strings.Contains(res[0].Error, ".!qB") || len(le.fake.Added()) != 0 {
		t.Fatalf("incomplete_files_ext: %+v", res)
	}
	le.fake.SetPreference("incomplete_files_ext", false)

	res, err = le.add.Add(context.Background(), user, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentAddModeSeedExisting}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	added := le.fake.Added()
	if len(added) != 1 || added[0].Form.Get("savepath") != "/downloads/lib/x" || added[0].Form.Get("useDownloadPath") != "false" || added[0].Form.Get("stopped") != "true" {
		t.Fatalf("add form %v", added[0].Form)
	}
	renames := le.fake.CallsTo("torrents/renameFile")
	if len(renames) != 1 || renames[0].Form.Get("oldPath") != "Pack/a.mkv" || renames[0].Form.Get("newPath") != "a in library.mkv" {
		t.Fatalf("renames %+v", renames)
	}
	if got := prioCalls(le.torrentTestEnv, meta.ID(), "0"); len(got) != 1 || got[0] != "1" {
		t.Fatalf("b deselected: %v", got)
	}
	if len(le.fake.CallsTo("torrents/recheck")) != 1 || len(le.fake.CallsTo("torrents/start")) != 0 {
		t.Fatal("recheck requested, nothing started yet")
	}
	// the recheck finds a complete
	le.fake.UpdateFiles(meta.ID(), func(files []qbittorrent.TorrentFile) { files[0].Progress = 1 })
	waitFor(t, "started after the check", func() bool { return len(le.fake.CallsTo("torrents/start")) == 1 })
	id := le.dbIDNoArchive(t, meta.ID())
	waitFor(t, "adoption status", func() bool { st := le.svc.adoptionStatus(id); return st != nil && st.State == "seeding" })
	if st := le.svc.adoptionStatus(id); len(st.Failed) != 0 || len(st.Adopted) != 1 {
		t.Fatalf("status %+v", st)
	}
	data, err := os.ReadFile(aPath)
	if err != nil || string(data) != string(a) {
		t.Fatal("the library file is untouched")
	}
}

func TestTorrentAdoptExistingTorrent(t *testing.T) {
	a, b := randomBytes(31, 40000), randomBytes(32, 30000)
	raw, meta := buildTestTorrent(t, "Pack", torrentmeta.BuildFile{Path: "a.mkv", Data: a}, torrentmeta.BuildFile{Path: "b.mkv", Data: b})
	var kept string
	le := newLinkEnv(t, func(le *linkEnv) {
		// the torrent's own a.mkv and b.mkv were deleted; a copy of a lives in kept/
		kept = le.writeLib(t, "kept/a.mkv", a)
		le.links.addLibrary(data.LibraryFile{SceneID: 9, Path: kept, Size: int64(len(a)), Title: "Kept A"})
		seedBuilt(le.torrentTestEnv, raw, meta, 1)
		le.fake.UpdateTorrent(meta.ID(), func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateMissingFiles })
	})
	id := le.dbID(t, meta.ID(), 2)
	user := userAccess(1, PermTorrentsLink, PermFilesViewPaths)
	plan, err := le.svc.Adopt(context.Background(), user, id, TorrentAdoptRequest{DryRun: true})
	if err != nil || !plan.OK || plan.Applied || len(plan.Files) != 1 || plan.Files[0].Index != 0 || !plan.Files[0].Rename || *plan.SavePath != "/downloads" {
		t.Fatalf("dry run %+v %v", plan, err)
	}
	if len(le.fake.CallsTo("torrents/renameFile")) != 0 {
		t.Fatal("a dry run changes nothing")
	}
	plan, err = le.svc.Adopt(context.Background(), user, id, TorrentAdoptRequest{})
	if err != nil || !plan.Applied {
		t.Fatalf("apply %+v %v", plan, err)
	}
	renames := le.fake.CallsTo("torrents/renameFile")
	if len(renames) != 1 || renames[0].Form.Get("oldPath") != "Pack/a.mkv" || renames[0].Form.Get("newPath") != "kept/a.mkv" {
		t.Fatalf("renames %+v", renames)
	}
	// b has no library copy: deselected
	if got := prioCalls(le.torrentTestEnv, meta.ID(), "0"); len(got) != 1 || got[0] != "1" {
		t.Fatalf("missing b deselected: %v", got)
	}
	waitFor(t, "started", func() bool { return len(le.fake.CallsTo("torrents/start")) == 1 })

	// a running torrent is refused
	le.fake.UpdateTorrent(meta.ID(), func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateUploading })
	waitFor(t, "running", func() bool {
		lt, _ := le.ti.Snapshot().Torrent(meta.ID())
		return lt.Info.State == qbittorrent.StateUploading
	})
	plan, err = le.svc.Adopt(context.Background(), user, id, TorrentAdoptRequest{DryRun: true})
	if err != nil || plan.OK || !strings.Contains(plan.Refusals[0], "Stop the torrent") {
		t.Fatalf("running %+v %v", plan, err)
	}
}

func TestTorrentAutoImportAndInheritance(t *testing.T) {
	a := randomBytes(41, 20000)
	raw, meta := buildTestTorrent(t, "Great Scene 2024", torrentmeta.BuildFile{Path: "great.scene.mkv", Data: a}, torrentmeta.BuildFile{Path: "cover.jpg", Data: randomBytes(42, 5000)})
	le := newLinkEnv(t, func(le *linkEnv) {
		le.links.settings.Inheritance = data.TorrentInheritanceRules{CategoryAsTag: true, CommentAsSourceURL: true, TorrentName: data.TorrentNameTitle,
			TrackerRules: []data.TorrentTrackerRule{{Host: "tracker.example.org", Tags: []string{"private"}, Studio: "Studio X"}}}
		seedBuilt(le.torrentTestEnv, raw, meta, 1)
		le.fake.UpdateTorrent(meta.ID(), func(i *qbittorrent.TorrentInfo) {
			i.Category, i.Comment = "goonhub", "https://site.example/scene/1"
		})
	})
	id := le.dbID(t, meta.ID(), 2)
	lt, _ := le.ti.Snapshot().Torrent(meta.ID())
	le.svc.onFileCompleted(context.Background(), lt, lt.Files[1]) // cover.jpg: not an import extension
	le.svc.onFileCompleted(context.Background(), lt, lt.Files[0])
	waitFor(t, "import", func() bool { return le.importer.callCount() == 1 })
	le.importer.mu.Lock()
	paths := le.importer.calls[0]
	le.importer.mu.Unlock()
	if len(paths) != 1 || paths[0] != filepath.ToSlash(le.root)+"/Great Scene 2024/great.scene.mkv" && paths[0] != le.root+"/Great Scene 2024/great.scene.mkv" {
		t.Fatalf("imported %v", paths)
	}
	waitFor(t, "linked", func() bool { l, ok := le.link(id, 0); return ok && l.method == data.TorrentLinkPath })
	sceneID := uint(1001)
	waitFor(t, "inherited", func() bool { le.editor.mu.Lock(); defer le.editor.mu.Unlock(); return le.editor.title[sceneID] != "" })
	le.editor.mu.Lock()
	defer le.editor.mu.Unlock()
	if le.editor.title[sceneID] != "Great Scene 2024" || le.editor.studio[sceneID] != "Studio X" || le.editor.source[sceneID] != "https://site.example/scene/1" ||
		strings.Join(le.editor.tags[sceneID], ",") != "goonhub,private" {
		t.Fatalf("inherited title %q studio %q source %q tags %v", le.editor.title[sceneID], le.editor.studio[sceneID], le.editor.source[sceneID], le.editor.tags[sceneID])
	}
}

// A completed torrent whose file list lags (a wanted file still below 100% in the snapshot or
// in the stored files after a restart) is imported all the same: on completion, and once by the
// catch-up of the complete torrents.
func TestTorrentAutoImportWithLaggingFileProgress(t *testing.T) {
	a := randomBytes(43, 20000)
	raw, meta := buildTestTorrent(t, "Lagging Scene", torrentmeta.BuildFile{Path: "lagging.scene.mp4", Data: a})
	le := newLinkEnv(t, func(le *linkEnv) { seedBuilt(le.torrentTestEnv, raw, meta, 1) })
	le.dbID(t, meta.ID(), 1)
	lt, _ := le.ti.Snapshot().Torrent(meta.ID())
	stale := *lt
	stale.Info.Progress = 1
	stale.Files = append([]qbittorrent.TorrentFile(nil), lt.Files...)
	stale.Files[0].Progress = 0.9884
	if !fileDone(&stale, stale.Files[0]) {
		t.Fatal("a wanted file of a complete torrent is not done")
	}
	le.svc.onTorrentCompleted(context.Background(), &stale)
	waitFor(t, "import on completion", func() bool { return le.importer.callCount() == 1 })

	// the sync already looked at the real torrent (complete, files at 100%): another key stands
	// for a torrent whose stored files lag after a restart
	snap := &TorrentSnapshot{Torrents: map[string]*LiveTorrent{"restarted-" + meta.ID(): &stale}}
	le.svc.catchUpCompleted(snap)
	waitFor(t, "import by the catch-up", func() bool { return le.importer.callCount() == 2 })
	le.svc.catchUpCompleted(snap) // once per torrent
	time.Sleep(200 * time.Millisecond)
	if n := le.importer.callCount(); n != 2 {
		t.Fatalf("catch-up imported again: %d calls", n)
	}
	skipped := stale
	skipped.Files = append([]qbittorrent.TorrentFile(nil), stale.Files...)
	skipped.Files[0].Priority = qbittorrent.PriorityDoNotDownload
	if fileDone(&skipped, skipped.Files[0]) {
		t.Fatal("an unwanted file counts as done")
	}
}

func TestTorrentLinkSettingsAPI(t *testing.T) {
	le := newLinkEnv(t, nil)
	view, err := le.svc.GetSettings()
	if err != nil || !view.AutoImport || view.DeletionSync != data.TorrentDeletionSyncDeselect || len(view.DefaultExtensions) == 0 {
		t.Fatalf("settings %+v %v", view, err)
	}
	if _, err := le.svc.SaveSettings(1, TorrentLinkSettingsView{DeletionSync: "nope"}); err == nil {
		t.Fatal("invalid deletion sync accepted")
	}
	view, err = le.svc.SaveSettings(1, TorrentLinkSettingsView{DeletionSync: data.TorrentDeletionSyncOff, ImportExtensions: []string{"MKV"}})
	if err != nil || view.DeletionSync != data.TorrentDeletionSyncOff || view.ImportExtensions[0] != ".mkv" || le.svc.currentSettings().AutoImport {
		t.Fatalf("saved %+v %v", view, err)
	}
}
