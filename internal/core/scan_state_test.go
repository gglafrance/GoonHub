package core

import (
	"context"
	"testing"
	"time"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// blockingStoragePaths holds the scans at their first step until release is closed.
type blockingStoragePaths struct {
	data.StoragePathRepository
	paths   []data.StoragePath
	release chan struct{}
}

func (r blockingStoragePaths) List() ([]data.StoragePath, error) {
	<-r.release
	return r.paths, nil
}

type createScanHistoryRepo struct{ fakeScanHistoryRepo }

func (createScanHistoryRepo) Create(scan *data.ScanHistory) error {
	scan.ID = 42
	return nil
}

func newStateScanService(repo data.StoragePathRepository) *ScanService {
	copies := &fakeSceneCopyRepo{copies: map[string]data.SceneCopy{}}
	return NewScanService(NewStoragePathService(repo, zap.NewNop()), newFakeScanSceneRepo(), copies,
		createScanHistoryRepo{}, nil, NewEventBus(zap.NewNop()), zap.NewNop())
}

// waitScanEnd returns the event that ended the scan.
func waitScanEnd(t *testing.T, events <-chan SceneEvent) SceneEvent {
	t.Helper()
	for {
		ev := waitAnyScanEvent(t, events)
		switch ev.Type {
		case "scan:completed", "scan:failed", "scan:cancelled":
			return ev
		}
	}
}

func waitAnyScanEvent(t *testing.T, events <-chan SceneEvent) SceneEvent {
	t.Helper()
	select {
	case ev := <-events:
		return ev
	case <-time.After(20 * time.Second):
		t.Fatal("no event from the scan")
		return SceneEvent{}
	}
}

func TestScanStates(t *testing.T) {
	storage := blockingStoragePaths{paths: []data.StoragePath{{ID: 1, Path: t.TempDir()}}, release: make(chan struct{})}
	svc := newStateScanService(storage)
	_, events := svc.eventBus.Subscribe()

	if err := svc.CancelScan(); err == nil || err.Error() != "no scan is currently running" {
		t.Fatalf("cancel without a scan: %v", err)
	}
	if st := svc.GetStatus(); st.Running || st.CurrentScan != nil {
		t.Fatalf("status without a scan = %+v", st)
	}

	scan, err := svc.StartScan(context.Background())
	if err != nil || scan.ID != 42 || scan.Status != "running" {
		t.Fatalf("start = %+v, %v", scan, err)
	}
	if _, err := svc.StartScan(context.Background()); err == nil || err.Error() != "a scan is already running" {
		t.Fatalf("second start: %v", err)
	}
	if st := svc.GetStatus(); !st.Running || st.CurrentScan == nil || st.CurrentScan.ID != 42 {
		t.Fatalf("status = %+v", st)
	}

	if err := svc.CancelScan(); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	close(storage.release)
	ev := waitScanEnd(t, events)
	if ended, ok := ev.Data.(*data.ScanHistory); !ok || ev.Type != "scan:cancelled" || ended.Status != "cancelled" || ended.CompletedAt == nil {
		t.Fatalf("end = %+v", ev)
	}
	if st := svc.GetStatus(); st.Running || st.CurrentScan != nil {
		t.Fatalf("status after the end = %+v", st)
	}

	// an ended scan leaves room for the next one
	if _, err := svc.StartScan(context.Background()); err != nil {
		t.Fatalf("next start: %v", err)
	}
	if ev := waitScanEnd(t, events); ev.Type != "scan:completed" {
		t.Fatalf("end of the next scan = %+v", ev)
	}
}
