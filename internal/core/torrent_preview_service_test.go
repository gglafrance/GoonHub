package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// fileIndexOf returns the index of a file of a parsed torrent by its path suffix.
func fileIndexOf(t *testing.T, meta *torrentmeta.Torrent, suffix string) int {
	t.Helper()
	for _, f := range meta.Files {
		if strings.HasSuffix(f.Path, suffix) {
			return f.Index
		}
	}
	t.Fatalf("no file %s", suffix)
	return -1
}

// waitSynced waits until a torrent is synced with its row and files.
func waitSynced(t *testing.T, env *torrentTestEnv, hash string) *LiveTorrent {
	t.Helper()
	var lt *LiveTorrent
	waitFor(t, "torrent synced", func() bool {
		var ok bool
		lt, ok = env.ti.Snapshot().Torrent(hash)
		if !ok || lt.DBID == 0 || lt.Files == nil {
			return false
		}
		rows, _ := env.repo.ListFiles(lt.DBID)
		return len(rows) == len(lt.Files)
	})
	return lt
}

func filePrio(env *torrentTestEnv, hash string, index int) int {
	for _, f := range env.fake.Files(hash) {
		if f.Index == index {
			return f.Priority
		}
	}
	return -1
}

func setFile(env *torrentTestEnv, hash string, index int, fn func(f *qbittorrent.TorrentFile)) {
	env.fake.UpdateFiles(hash, func(files []qbittorrent.TorrentFile) {
		for i := range files {
			if files[i].Index == index {
				fn(&files[i])
			}
		}
	})
}

func stopped(env *torrentTestEnv, hash string) bool {
	info, _ := env.fake.Torrent(hash)
	return IsStoppedState(info.State)
}

func packTorrent(t *testing.T) ([]byte, *torrentmeta.Torrent) {
	return buildTestTorrent(t, "Pack",
		torrentmeta.BuildFile{Path: "Scene One.mp4", Data: make([]byte, 64<<10)},
		torrentmeta.BuildFile{Path: "Scene Two.mp4", Data: make([]byte, 64<<10)},
		torrentmeta.BuildFile{Path: "thumbs/Scene One.jpg", Data: make([]byte, 16<<10)},
		torrentmeta.BuildFile{Path: "screens/contact.jpg", Data: make([]byte, 16<<10)},
	)
}

// "Fetch previews" raises the images only (the other files keep their priority) and starts
// the torrent; "Done previewing" restores the images, keeps the torrent running while a wanted
// file is incomplete and stops it again otherwise; a selection needs torrents:manage.
func TestPreviewFetchAndDone(t *testing.T) {
	pe := newPreviewEnv(t, nil)
	raw, meta := packTorrent(t)
	seedBuilt(pe.torrentTestEnv, raw, meta, 0)
	hash := meta.ID()
	one, two := fileIndexOf(t, meta, "Scene One.mp4"), fileIndexOf(t, meta, "Scene Two.mp4")
	thumb, sheet := fileIndexOf(t, meta, "thumbs/Scene One.jpg"), fileIndexOf(t, meta, "contact.jpg")
	setFile(pe.torrentTestEnv, hash, two, func(f *qbittorrent.TorrentFile) { f.Priority = 0 })
	setFile(pe.torrentTestEnv, hash, thumb, func(f *qbittorrent.TorrentFile) { f.Priority = 0 })
	setFile(pe.torrentTestEnv, hash, sheet, func(f *qbittorrent.TorrentFile) { f.Priority = 0 })
	lt := waitSynced(t, pe.torrentTestEnv, hash)
	ctx := context.Background()
	viewer := userAccess(1, PermTorrentsPreview, PermFilesViewSize)

	view, err := pe.svc.StartImages(ctx, viewer, lt.DBID)
	if err != nil {
		t.Fatal(err)
	}
	if filePrio(pe.torrentTestEnv, hash, thumb) != 7 || filePrio(pe.torrentTestEnv, hash, sheet) != 7 ||
		filePrio(pe.torrentTestEnv, hash, one) != 1 || filePrio(pe.torrentTestEnv, hash, two) != 0 {
		t.Fatalf("priorities after fetch: %+v", pe.fake.Files(hash))
	}
	if stopped(pe.torrentTestEnv, hash) {
		t.Fatal("the torrent must be started")
	}
	st, ok := pe.prev.state(lt.DBID)
	if !ok || !st.ImagesActive || st.ImagesMode != data.TorrentPreviewModeFetch || !st.WasStopped ||
		st.SavedPriorities[thumb] != 0 || st.SavedPriorities[sheet] != 0 || len(st.SavedPriorities) != 2 {
		t.Fatalf("state %+v", st)
	}
	if !view.Session.Active || view.Images.Total != 2 || len(view.Videos) != 2 || view.Session.CanApplySelection {
		t.Fatalf("view %+v", view)
	}
	if len(view.Folders) != 2 || view.Folders[0].Kind != PreviewFolderSheets || view.Folders[1].Kind != PreviewFolderThumbs {
		t.Fatalf("folders (sheets first) %+v", view.Folders)
	}
	if v := view.Folders[1].Images[0].VideoIndex; v == nil || *v != one {
		t.Fatalf("thumbs/Scene One.jpg is about Scene One.mp4: %v", v)
	}
	if len(view.Selection) != 1 || view.Selection[0] != one {
		t.Fatalf("selection for the user %v", view.Selection)
	}
	if view.Images.Size == nil || *view.Images.Size != 32<<10 {
		t.Fatalf("image sizes with files:view_size: %+v", view.Images)
	}
	// a selection needs torrents:manage in fetch mode
	sel := []int{two}
	if _, err := pe.svc.Done(ctx, viewer, lt.DBID, TorrentPreviewDoneRequest{Selected: &sel}); !apperrors.IsForbidden(err) {
		t.Fatalf("selection without manage: %v", err)
	}

	// Done without selection: the images get 0 back, Scene One is wanted and incomplete: the
	// torrent keeps running
	if _, err := pe.svc.Done(ctx, viewer, lt.DBID, TorrentPreviewDoneRequest{}); err != nil {
		t.Fatal(err)
	}
	if filePrio(pe.torrentTestEnv, hash, thumb) != 0 || filePrio(pe.torrentTestEnv, hash, sheet) != 0 || filePrio(pe.torrentTestEnv, hash, one) != 1 {
		t.Fatalf("priorities after done: %+v", pe.fake.Files(hash))
	}
	if stopped(pe.torrentTestEnv, hash) {
		t.Fatal("a wanted file is incomplete: the torrent keeps running")
	}
	if _, ok := pe.prev.state(lt.DBID); ok {
		t.Fatal("the state is removed once the preview ended")
	}
	if _, err := pe.svc.Done(ctx, viewer, lt.DBID, TorrentPreviewDoneRequest{}); !apperrors.IsConflict(err) {
		t.Fatalf("no session: %v", err)
	}

	// nothing else wanted: the torrent the preview started is stopped again
	setFile(pe.torrentTestEnv, hash, one, func(f *qbittorrent.TorrentFile) { f.Priority = 0 })
	pe.fake.UpdateTorrent(hash, func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateStoppedDL })
	if _, err := pe.svc.StartImages(ctx, viewer, lt.DBID); err != nil {
		t.Fatal(err)
	}
	setFile(pe.torrentTestEnv, hash, thumb, func(f *qbittorrent.TorrentFile) { f.Progress = 1 })
	setFile(pe.torrentTestEnv, hash, sheet, func(f *qbittorrent.TorrentFile) { f.Progress = 1 })
	if _, err := pe.svc.Done(ctx, viewer, lt.DBID, TorrentPreviewDoneRequest{}); err != nil {
		t.Fatal(err)
	}
	if !stopped(pe.torrentTestEnv, hash) {
		t.Fatal("the preview started the torrent and nothing is wanted: stopped again")
	}

	// a manager applies a selection from the gallery
	manager := userAccess(2, PermTorrentsPreview, PermTorrentsManage)
	if _, err := pe.svc.StartImages(ctx, manager, lt.DBID); err != nil {
		t.Fatal(err)
	}
	if _, err := pe.svc.Done(ctx, manager, lt.DBID, TorrentPreviewDoneRequest{Selected: &sel}); err != nil {
		t.Fatal(err)
	}
	if filePrio(pe.torrentTestEnv, hash, two) != 1 || filePrio(pe.torrentTestEnv, hash, one) != 0 || filePrio(pe.torrentTestEnv, hash, thumb) != 0 {
		t.Fatalf("priorities after a selection: %+v", pe.fake.Files(hash))
	}
	if stopped(pe.torrentTestEnv, hash) {
		t.Fatal("Scene Two is wanted: the torrent runs")
	}
	bad := []int{99}
	if _, err := pe.svc.StartImages(ctx, manager, lt.DBID); err != nil {
		t.Fatal(err)
	}
	if _, err := pe.svc.Done(ctx, manager, lt.DBID, TorrentPreviewDoneRequest{Selected: &bad}); !apperrors.IsValidation(err) {
		t.Fatalf("unknown index: %v", err)
	}
}

// The images first start mode of the Add dialog: only the images are downloaded, the torrent
// started; Done applies the Add dialog selection, and the user who added it may change it.
func TestPreviewImagesFirstAddMode(t *testing.T) {
	pe := newPreviewEnv(t, nil)
	fakeAddsTorrents(pe.torrentTestEnv)
	raw, meta := packTorrent(t)
	one, two := fileIndexOf(t, meta, "Scene One.mp4"), fileIndexOf(t, meta, "Scene Two.mp4")
	thumb, sheet := fileIndexOf(t, meta, "thumbs/Scene One.jpg"), fileIndexOf(t, meta, "contact.jpg")
	add := NewTorrentAddService(pe.ti, pe.repo, pe.paths, zap.NewNop())
	ctx := context.Background()

	opts, err := add.Options(ctx, userAccess(1, PermTorrentsAdd, PermTorrentsPreview))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range opts.Modes {
		found = found || m.ID == TorrentImagesFirstMode
	}
	if !found {
		t.Fatalf("the images first mode is offered: %+v", opts.Modes)
	}

	plain := userAccess(7, PermTorrentsAdd) // the same user without torrents:preview
	items, err := add.Inspect(ctx, plain, []TorrentUpload{{Filename: "pack.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" {
		t.Fatalf("inspect %+v %v", items, err)
	}
	res, err := add.Add(ctx, plain, []TorrentAddItem{{Token: items[0].Token, Selected: []int{one, thumb}, Mode: TorrentImagesFirstMode}})
	if err != nil || res[0].OK {
		t.Fatalf("the mode needs torrents:preview: %+v %v", res, err)
	}

	alice := userAccess(7, PermTorrentsAdd, PermTorrentsPreview)
	res, err = add.Add(ctx, alice, []TorrentAddItem{{Token: items[0].Token, Selected: []int{one, thumb}, Mode: TorrentImagesFirstMode}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	hash := meta.ID()
	if filePrio(pe.torrentTestEnv, hash, thumb) != 7 || filePrio(pe.torrentTestEnv, hash, sheet) != 7 ||
		filePrio(pe.torrentTestEnv, hash, one) != 0 || filePrio(pe.torrentTestEnv, hash, two) != 0 {
		t.Fatalf("images first priorities %+v", pe.fake.Files(hash))
	}
	if stopped(pe.torrentTestEnv, hash) {
		t.Fatal("started")
	}
	st, ok := pe.prev.state(res[0].ID)
	if !ok || st.ImagesMode != data.TorrentPreviewModeAdd || st.ImagesUserID == nil || *st.ImagesUserID != 7 ||
		len(st.WantedIndexes) != 2 || st.SavedPriorities[thumb] != 1 || st.SavedPriorities[sheet] != 0 {
		t.Fatalf("state %+v", st)
	}
	waitSynced(t, pe.torrentTestEnv, hash)
	view, err := pe.svc.View(ctx, alice, res[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Session.CanApplySelection || len(view.Selection) != 2 || !view.Active {
		t.Fatalf("view %+v", view)
	}
	// another user without torrents:manage cannot apply a selection
	bob := userAccess(8, PermTorrentsPreview)
	sel := []int{two}
	if _, err := pe.svc.Done(ctx, bob, res[0].ID, TorrentPreviewDoneRequest{Selected: &sel}); !apperrors.IsForbidden(err) {
		t.Fatalf("bob: %v", err)
	}
	// Done without selection applies the Add dialog selection
	if _, err := pe.svc.Done(ctx, alice, res[0].ID, TorrentPreviewDoneRequest{}); err != nil {
		t.Fatal(err)
	}
	if filePrio(pe.torrentTestEnv, hash, one) != 1 || filePrio(pe.torrentTestEnv, hash, thumb) != 1 ||
		filePrio(pe.torrentTestEnv, hash, sheet) != 0 || filePrio(pe.torrentTestEnv, hash, two) != 0 {
		t.Fatalf("priorities after done %+v", pe.fake.Files(hash))
	}
	if stopped(pe.torrentTestEnv, hash) {
		t.Fatal("the selection is incomplete: running")
	}

	// a torrent without image is refused by the mode
	rawNo, _ := buildTestTorrent(t, "NoImages", torrentmeta.BuildFile{Path: "a.mp4", Data: make([]byte, 20<<10)})
	items, _ = add.Inspect(ctx, alice, []TorrentUpload{{Filename: "n.torrent", Data: rawNo}}, nil)
	res, err = add.Add(ctx, alice, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentImagesFirstMode}})
	if err != nil || res[0].OK || !strings.Contains(res[0].Error, "no image") {
		t.Fatalf("no images: %+v %v", res, err)
	}
}

// The image endpoint serves only a file of the torrent, by index, an image, complete, inside
// its storage path; resized once then cached.
func TestPreviewImageServingGuards(t *testing.T) {
	pe := newPreviewEnv(t, nil)
	files := []qbittorrent.TorrentFile{
		{Index: 0, Name: "Pack/a.jpg", Size: 10, Progress: 1, Priority: 1},
		{Index: 1, Name: "Pack/b.jpg", Size: 10, Progress: 0.5, Priority: 1},
		{Index: 2, Name: "Pack/v.mp4", Size: 10, Progress: 1, Priority: 1},
		{Index: 3, Name: "Pack/../../escape.jpg", Size: 10, Progress: 1, Priority: 1},
		{Index: 4, Name: "Pack/link.jpg", Size: 10, Progress: 1, Priority: 1},
		{Index: 5, Name: "Pack/missing.jpg", Size: 10, Progress: 1, Priority: 1},
	}
	hash := strings.Repeat("c", 40)
	seedTorrent(pe.torrentTestEnv, hash, "Pack", 0.5, files...)
	pe.writeMedia(t, "Pack/a.jpg", 10)
	pe.writeMedia(t, "Pack/b.jpg", 5)
	pe.writeMedia(t, "Pack/v.mp4", 10)
	outside := filepath.Join(t.TempDir(), "secret.jpg")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(pe.media, "Pack", "link.jpg")); err != nil {
		t.Fatal(err)
	}
	var id uint
	waitFor(t, "synced", func() bool {
		lt, ok := pe.ti.Snapshot().Torrent(hash)
		if ok {
			id = lt.DBID
		}
		return ok && id != 0
	})
	ctx := context.Background()

	cases := []struct {
		name  string
		index int
		check func(error) bool
	}{
		{"out of range", 99, apperrors.IsNotFound},
		{"negative", -1, apperrors.IsNotFound},
		{"incomplete", 1, apperrors.IsConflict},
		{"not an image", 2, apperrors.IsValidation},
		{"path escape", 3, apperrors.IsForbidden},
		{"symlink out of the storage path", 4, apperrors.IsForbidden},
		{"not on disk", 5, apperrors.IsNotFound},
	}
	for _, c := range cases {
		if _, err := pe.svc.ImageFile(ctx, id, c.index, ""); !c.check(err) {
			t.Errorf("%s: unexpected %v", c.name, err)
		}
	}
	if _, err := pe.svc.ImageFile(ctx, id, 0, "huge"); !apperrors.IsValidation(err) {
		t.Fatalf("bad size: %v", err)
	}
	if _, err := pe.svc.ImageFile(ctx, 9999, 0, ""); !apperrors.IsNotFound(err) {
		t.Fatalf("unknown torrent: %v", err)
	}
	p, err := pe.svc.ImageFile(ctx, id, 0, PreviewImageThumb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, pe.cache) || filepath.Ext(p) != ".webp" {
		t.Fatalf("cached path %s", p)
	}
	if _, err := pe.svc.ImageFile(ctx, id, 0, PreviewImageThumb); err != nil {
		t.Fatal(err)
	}
	if _, err := pe.svc.ImageFile(ctx, id, 0, PreviewImageLarge); err != nil {
		t.Fatal(err)
	}
	if resizes, _ := pe.tool.counts(); resizes != 2 {
		t.Fatalf("one resize per variant, then cached: %d", resizes)
	}
	for _, in := range pe.tool.inputs {
		if in != filepath.Join(pe.media, "Pack", "a.jpg") {
			t.Fatalf("resized %s", in)
		}
	}
	if !safeTorrentFileName("Pack/x.jpg") || safeTorrentFileName("/etc/x.jpg") || safeTorrentFileName("a/../../b.jpg") ||
		safeTorrentFileName("C:/x.jpg") || safeTorrentFileName("") {
		t.Fatal("safeTorrentFileName")
	}

	// image counts for the list
	waitFor(t, "file rows", func() bool { rows, _ := pe.repo.ListFiles(id); return len(rows) == len(files) })
	counts, err := pe.svc.ImageCounts()
	if err != nil {
		t.Fatal(err)
	}
	if c := counts.Torrents[id]; c.Images != 5 || c.Complete != 4 {
		t.Fatalf("counts %+v", counts.Torrents)
	}
}

func TestPreviewSettingsValidation(t *testing.T) {
	pe := newPreviewEnv(t, nil)
	good := TorrentPreviewSettingsUpdate{PeekHeadMiB: 16, PeekTailMiB: 4, PeekFrames: 8, MaxConcurrentPeeks: 3,
		PeekTimeoutMinutes: 10, CacheMaxMiB: 512, ImageExtensions: []string{".JPG", "png", "png"}}
	out, err := pe.svc.UpdateSettings(1, good)
	if err != nil {
		t.Fatal(err)
	}
	if out.PeekHeadMiB != 16 || len(out.ImageExtensions) != 2 || out.ImageExtensions[0] != "jpg" {
		t.Fatalf("saved %+v", out)
	}
	if pe.svc.cache.maxBytes.Load() != 512<<20 {
		t.Fatal("the cache bound follows the settings")
	}
	for name, mut := range map[string]func(u *TorrentPreviewSettingsUpdate){
		"head":       func(u *TorrentPreviewSettingsUpdate) { u.PeekHeadMiB = 0 },
		"frames":     func(u *TorrentPreviewSettingsUpdate) { u.PeekFrames = 100 },
		"cache":      func(u *TorrentPreviewSettingsUpdate) { u.CacheMaxMiB = 1 },
		"video ext":  func(u *TorrentPreviewSettingsUpdate) { u.ImageExtensions = []string{"jpg", "mp4"} },
		"bad ext":    func(u *TorrentPreviewSettingsUpdate) { u.ImageExtensions = []string{"j/pg"} },
		"no ext":     func(u *TorrentPreviewSettingsUpdate) { u.ImageExtensions = nil },
		"concurrent": func(u *TorrentPreviewSettingsUpdate) { u.MaxConcurrentPeeks = 0 },
	} {
		u := good
		mut(&u)
		if _, err := pe.svc.UpdateSettings(1, u); !apperrors.IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
