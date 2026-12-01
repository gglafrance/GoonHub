package core

import (
	"context"
	"path/filepath"
	"testing"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// guardFunc adapts a function to TorrentFileGuard.
type guardFunc func(string) bool

func (g guardFunc) IsIncomplete(p string) bool { return g(p) }

// The library scan skips the files the torrent guard reports as incomplete downloads: they
// never become scenes, and are picked up by a later scan once complete.
func TestScanSkipsIncompleteTorrentFiles(t *testing.T) {
	root := t.TempDir()
	writeScanFile(t, filepath.Join(root, "done/a.mp4"), content(70*1024, 1))
	writeScanFile(t, filepath.Join(root, "partial/b.mp4"), content(80*1024, 2))

	sceneRepo := newFakeScanSceneRepo()
	storage := NewStoragePathService(fakeStoragePathRepo{paths: []data.StoragePath{{ID: 1, Path: root}}}, zap.NewNop())
	svc := NewScanService(storage, sceneRepo, &fakeSceneCopyRepo{copies: map[string]data.SceneCopy{}}, fakeScanHistoryRepo{}, nil, nil, zap.NewNop())
	incomplete := filepath.Join(root, "partial/b.mp4")
	svc.SetTorrentFileGuard(guardFunc(func(p string) bool { return p == incomplete }))

	scan := &data.ScanHistory{Status: "running"}
	svc.runScan(context.Background(), scan)
	if scan.Status != "completed" || scan.VideosAdded != 1 || scan.VideosSkipped != 1 {
		t.Fatalf("scan: status %s added %d skipped %d", scan.Status, scan.VideosAdded, scan.VideosSkipped)
	}
	if sceneRepo.byPath(incomplete) != nil {
		t.Fatal("a scene was created for an incomplete torrent file")
	}

	// once complete, the next scan adds it
	svc.SetTorrentFileGuard(guardFunc(func(string) bool { return false }))
	scan = &data.ScanHistory{Status: "running"}
	svc.runScan(context.Background(), scan)
	if sceneRepo.byPath(incomplete) == nil {
		t.Fatal("the completed file must become a scene")
	}
}
