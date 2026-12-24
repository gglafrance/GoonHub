package core

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// sceneRepoLookup answers ScanImportLookup from the fake scene and copy repositories.
type sceneRepoLookup struct {
	scenes *fakeScanSceneRepo
	copies *fakeSceneCopyRepo
}

func (l sceneRepoLookup) FindLibraryByPaths(paths []string) (map[string]data.LibraryFile, error) {
	out := map[string]data.LibraryFile{}
	for _, p := range paths {
		if sc := l.scenes.byPath(p); sc != nil {
			out[p] = data.LibraryFile{SceneID: sc.ID, Path: p, Size: sc.Size}
		}
		if c, ok := l.copies.copies[p]; ok {
			out[p] = data.LibraryFile{SceneID: c.SceneID, Path: p, Size: c.Size, IsCopy: true}
		}
	}
	return out, nil
}

func (l sceneRepoLookup) FindLibraryBySizes(sizes []int64) ([]data.LibraryFile, error) {
	var out []data.LibraryFile
	for _, sc := range l.scenes.scenes {
		for _, s := range sizes {
			if sc.Size == s && l.scenes.live(sc) {
				out = append(out, data.LibraryFile{SceneID: sc.ID, Path: sc.StoredPath, Size: sc.Size})
			}
		}
	}
	return out, nil
}

// The targeted import creates scenes exactly like the scan: a known path is left alone, a
// file with the content of a live scene becomes its copy, others become new scenes; files of
// incomplete downloads and files outside the storage paths are skipped; refused while a scan
// runs.
func TestScanImportFiles(t *testing.T) {
	root := t.TempDir()
	same := content(90*1024, 7)
	existing := filepath.Join(root, "lib/existing.mp4")
	writeScanFile(t, existing, same)
	copyPath := filepath.Join(root, "dl/copy.mp4")
	writeScanFile(t, copyPath, same)
	newPath := filepath.Join(root, "dl/new.mkv")
	writeScanFile(t, newPath, content(70*1024, 8))
	partial := filepath.Join(root, "dl/partial.mkv")
	writeScanFile(t, partial, content(60*1024, 9))
	outside := filepath.Join(t.TempDir(), "outside.mkv")
	writeScanFile(t, outside, content(50*1024, 10))

	scenes := newFakeScanSceneRepo()
	scenes.add(existing, int64(len(same)), 1)
	copies := &fakeSceneCopyRepo{copies: map[string]data.SceneCopy{}}
	storage := NewStoragePathService(fakeStoragePathRepo{paths: []data.StoragePath{{ID: 1, Path: root}}}, zap.NewNop())
	svc := NewScanService(storage, scenes, copies, fakeScanHistoryRepo{}, nil, nil, zap.NewNop())
	svc.SetTorrentFileGuard(guardFunc(func(p string) bool { return p == partial }))
	lookup := sceneRepoLookup{scenes: scenes, copies: copies}

	res, err := svc.ImportFiles(context.Background(), []string{existing, copyPath, newPath, partial, outside}, lookup)
	if err != nil || len(res) != 5 {
		t.Fatalf("import %+v %v", res, err)
	}
	if !res[0].Existing || res[0].SceneID != 1 {
		t.Fatalf("existing %+v", res[0])
	}
	if !res[1].Copy || res[1].SceneID != 1 || copies.copies[copyPath].SceneID != 1 {
		t.Fatalf("copy %+v", res[1])
	}
	if !res[2].Created || res[2].SceneID == 0 || scenes.byPath(newPath) == nil || scenes.byPath(newPath).Title != "new" {
		t.Fatalf("new %+v", res[2])
	}
	if res[3].SceneID != 0 || res[3].Skipped != "the download is not complete" || scenes.byPath(partial) != nil {
		t.Fatalf("partial %+v", res[3])
	}
	if res[4].SceneID != 0 || res[4].Skipped == "" {
		t.Fatalf("outside %+v", res[4])
	}

	// a second import of the same files changes nothing
	again, _ := svc.ImportFiles(context.Background(), []string{newPath, copyPath}, lookup)
	if !again[0].Existing || !again[1].Existing || !again[1].Copy {
		t.Fatalf("again %+v", again)
	}

	svc.mu.Lock()
	svc.currentScan = &data.ScanHistory{Status: "running"}
	svc.mu.Unlock()
	if _, err := svc.ImportFiles(context.Background(), []string{newPath}, lookup); !errors.Is(err, ErrScanRunning) {
		t.Fatalf("during a scan: %v", err)
	}
}
