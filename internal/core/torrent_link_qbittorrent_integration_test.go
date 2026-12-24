package core

import (
	"context"
	"crypto/sha256"
	"io/fs"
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

// Adoption against a real qBittorrent (scripts/qbittorrent-it.sh): qBittorrent must seed the
// library files where they are, after a recheck, without downloading anything and without
// any change to the files (mtime, size, content).

type adoptedFileState struct {
	size  int64
	mtime time.Time
	sum   [32]byte
}

func stateOf(t *testing.T, path string) adoptedFileState {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return adoptedFileState{size: info.Size(), mtime: info.ModTime(), sum: sha256.Sum256(b)}
}

// realLinkEnv is the real integration with the link service.
func newRealLinkEnv(t *testing.T) (*realTorrentEnv, *TorrentLinkService, *memLinkRepo, *TorrentAddService) {
	t.Helper()
	var svc *TorrentLinkService
	var links *memLinkRepo
	var add *TorrentAddService
	env := newRealTorrentEnv(t, func(env *torrentTestEnv) {
		links = newMemLinkRepo(env.repo)
		svc = NewTorrentLinkService(env.ti, env.repo, links, &fakeImporter{}, newFakeEditor(), NewMediaFileGuard(env.paths, zap.NewNop()), zap.NewNop())
		svc.adoptSettle = 5 * time.Second
		add = NewTorrentAddService(env.ti, env.repo, env.paths, zap.NewNop())
	})
	return env, svc, links, add
}

// buildStaged builds a torrent from files written in a staging directory that qBittorrent
// cannot see (the library copies are the only data it can find).
func buildStaged(t *testing.T, name string, files map[string][]byte) (*torrentmeta.Torrent, []byte) {
	t.Helper()
	stage := filepath.Join(t.TempDir(), name)
	for rel, b := range files {
		p := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := torrentmeta.BuildFromPath(stage, torrentmeta.BuildOptions{PieceLength: 16 << 10, Private: true,
		Trackers: [][]string{{"http://127.0.0.1:1/passkey/announce"}}})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return meta, raw
}

// filesNamed lists the files under dir with one of the base names.
func filesNamed(t *testing.T, dir string, names ...string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			for _, n := range names {
				if d.Name() == n {
					out = append(out, p)
				}
			}
		}
		return nil
	})
	return out
}

func TestTorrentAdoptionRealQBittorrentAddMode(t *testing.T) {
	env, svc, links, add := newRealLinkEnv(t)
	ctx := context.Background()
	// sizes on piece boundaries: the adopted files share no piece with the file left out
	one, two := randomBytes(51, 18*16384), randomBytes(52, 12*16384)
	meta, raw := buildStaged(t, "Pack", map[string][]byte{"one.mkv": one, "two.mkv": two, "zz-readme.txt": randomBytes(53, 3000)})
	onePath := filepath.Join(env.dir, "library", "Studio", "scene one.mkv")
	twoPath := filepath.Join(env.dir, "library", "Other", "scene two.mkv")
	writeExact(t, onePath, one)
	writeExact(t, twoPath, two)
	links.addLibrary(data.LibraryFile{SceneID: 1, Path: onePath, Size: int64(len(one)), Title: "One"},
		data.LibraryFile{SceneID: 2, Path: twoPath, Size: int64(len(two)), Title: "Two"})
	before := map[string]adoptedFileState{onePath: stateOf(t, onePath), twoPath: stateOf(t, twoPath)}
	time.Sleep(1100 * time.Millisecond) // an mtime change would be visible

	user := userAccess(1, PermTorrentsAdd, PermTorrentsLink, PermScenesView)
	items, err := add.Inspect(ctx, user, []TorrentUpload{{Filename: "pack.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" {
		t.Fatalf("inspect %+v %v", items, err)
	}
	inLib := 0
	for _, notes := range items[0].Annotations.Files {
		for _, n := range notes {
			if n.Kind == "in_library" && n.Deselect {
				inLib++
			}
		}
	}
	if inLib != 2 {
		t.Fatalf("annotations %+v", items[0].Annotations)
	}
	res, err := add.Add(ctx, user, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentAddModeSeedExisting}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	client, _ := env.ti.Client()
	t.Cleanup(func() { _ = client.Delete(context.Background(), []string{meta.ID()}, false) })

	waitForLong(t, "adopted torrent seeding", 60*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(meta.ID())
		return ok && lt.Info.Progress >= 1 && !lt.Stopped() && !isCheckingState(lt.Info.State)
	})
	lt, _ := env.ti.Snapshot().Torrent(meta.ID())
	if lt.Info.Downloaded != 0 || lt.Info.AmountLeft != 0 {
		t.Fatalf("downloaded %d, left %d: nothing may be downloaded", lt.Info.Downloaded, lt.Info.AmountLeft)
	}
	if lt.Info.AutoTMM || lt.Info.SavePath != filepath.Join(env.dir, "library") {
		t.Fatalf("save path %q auto %v", lt.Info.SavePath, lt.Info.AutoTMM)
	}
	files, err := client.Files(ctx, meta.ID())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		switch {
		case strings.HasSuffix(f.Name, "scene one.mkv"), strings.HasSuffix(f.Name, "scene two.mkv"):
			if f.Progress < 1 || f.Priority == qbittorrent.PriorityDoNotDownload {
				t.Fatalf("adopted file %+v", f)
			}
		default:
			if f.Priority != qbittorrent.PriorityDoNotDownload {
				t.Fatalf("file left out must be deselected: %+v", f)
			}
		}
	}
	for p, st := range before {
		if got := stateOf(t, p); got != st {
			t.Fatalf("%s changed: %+v -> %+v", p, st, got)
		}
	}
	if extra := filesNamed(t, env.dir, "one.mkv", "two.mkv", "zz-readme.txt"); len(extra) != 0 {
		t.Fatalf("qBittorrent created files: %v", extra)
	}
	waitForLong(t, "adoption status", 10*time.Second, func() bool {
		st := svc.adoptionStatus(lt.DBID)
		return st != nil && st.State == "seeding"
	})
}

func TestTorrentAdoptionRealQBittorrentExistingTorrent(t *testing.T) {
	env, svc, links, _ := newRealLinkEnv(t)
	ctx := context.Background()
	a := randomBytes(61, 10*16384)
	meta, raw := buildStaged(t, "Gone", map[string][]byte{"a.mkv": a})
	// the torrent is in qBittorrent, its data missing (deleted by GoonHub as a duplicate); the
	// kept copy is elsewhere under the same save path
	kept := filepath.Join(env.dir, "kept", "a kept.mkv")
	writeExact(t, kept, a)
	links.addLibrary(data.LibraryFile{SceneID: 3, Path: kept, Size: int64(len(a)), Title: "A"})
	before := stateOf(t, kept)
	client, _ := env.ti.Client()
	no := false
	if err := client.Add(ctx, qbittorrent.AddRequest{Files: []qbittorrent.AddTorrentFile{{Filename: "gone.torrent", Data: raw}},
		SavePath: env.dir, UseDownloadPath: &no, Stopped: true, ContentLayout: "Original"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Delete(context.Background(), []string{meta.ID()}, false) })
	var dbID uint
	waitForLong(t, "synced with archive", 30*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(meta.ID())
		if !ok || lt.DBID == 0 || lt.Files == nil {
			return false
		}
		dbID = lt.DBID
		raw, _ := env.repo.GetMetainfo(dbID)
		return raw != nil
	})
	time.Sleep(1100 * time.Millisecond)

	user := userAccess(1, PermTorrentsLink, PermFilesViewPaths)
	plan, err := svc.Adopt(ctx, user, dbID, TorrentAdoptRequest{})
	if err != nil || !plan.OK || !plan.Applied || len(plan.Files) != 1 || !plan.Files[0].Rename {
		t.Fatalf("adopt %+v %v", plan, err)
	}
	waitForLong(t, "seeding", 60*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(meta.ID())
		return ok && lt.Info.Progress >= 1 && !lt.Stopped() && !isCheckingState(lt.Info.State)
	})
	lt, _ := env.ti.Snapshot().Torrent(meta.ID())
	if lt.Info.Downloaded != 0 || lt.Info.SavePath != env.dir {
		t.Fatalf("downloaded %d save path %q", lt.Info.Downloaded, lt.Info.SavePath)
	}
	if got := stateOf(t, kept); got != before {
		t.Fatalf("the kept file changed: %+v -> %+v", before, got)
	}
	if extra := filesNamed(t, env.dir, "a.mkv"); len(extra) != 0 {
		t.Fatalf("qBittorrent created files: %v", extra)
	}
}

// writeExact writes content (directories world-writable for the qBittorrent user).
func writeExact(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Dir(path), 0o777)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A file sharing a boundary piece with a file that is not available cannot reach 100%: the
// adoption deselects it, never starts the torrent, and the file stays untouched.
func TestTorrentAdoptionRealQBittorrentBoundaryPiece(t *testing.T) {
	env, svc, links, add := newRealLinkEnv(t)
	ctx := context.Background()
	one := randomBytes(71, 18*16384+5000) // its last piece is shared with the readme
	meta, raw := buildStaged(t, "Edge", map[string][]byte{"one.mkv": one, "readme.txt": randomBytes(72, 9000)})
	onePath := filepath.Join(env.dir, "library", "edge one.mkv")
	writeExact(t, onePath, one)
	links.addLibrary(data.LibraryFile{SceneID: 1, Path: onePath, Size: int64(len(one)), Title: "One"})
	before := stateOf(t, onePath)
	time.Sleep(1100 * time.Millisecond)

	user := userAccess(1, PermTorrentsAdd, PermTorrentsLink)
	items, err := add.Inspect(ctx, user, []TorrentUpload{{Filename: "edge.torrent", Data: raw}}, nil)
	if err != nil || items[0].Error != "" {
		t.Fatalf("inspect %+v %v", items, err)
	}
	res, err := add.Add(ctx, user, []TorrentAddItem{{Token: items[0].Token, Mode: TorrentAddModeSeedExisting}})
	if err != nil || !res[0].OK {
		t.Fatalf("add %+v %v", res, err)
	}
	client, _ := env.ti.Client()
	t.Cleanup(func() { _ = client.Delete(context.Background(), []string{meta.ID()}, false) })
	var dbID uint
	waitForLong(t, "adoption finished", 60*time.Second, func() bool {
		lt, ok := env.ti.Snapshot().Torrent(meta.ID())
		if !ok || lt.DBID == 0 {
			return false
		}
		dbID = lt.DBID
		st := svc.adoptionStatus(dbID)
		return st != nil && st.State != "checking"
	})
	st := svc.adoptionStatus(dbID)
	if st.State != "stopped" || len(st.Failed) != 1 {
		t.Fatalf("status %+v", st)
	}
	files, _ := client.Files(ctx, meta.ID())
	for _, f := range files {
		if f.Priority != qbittorrent.PriorityDoNotDownload {
			t.Fatalf("every file deselected: %+v", f)
		}
	}
	time.Sleep(2 * time.Second)
	lt, _ := env.ti.Snapshot().Torrent(meta.ID())
	if !lt.Stopped() || lt.Info.Downloaded != 0 {
		t.Fatalf("state %s downloaded %d", lt.Info.State, lt.Info.Downloaded)
	}
	if got := stateOf(t, onePath); got != before {
		t.Fatalf("the library file changed: %+v -> %+v", before, got)
	}
}
