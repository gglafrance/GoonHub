package core

import (
	"context"
	"sync/atomic"
	"testing"

	"goonhub/internal/data"
)

// firstCallBlocks holds the first scan that lists the storage paths, the others see none.
type firstCallBlocks struct {
	blockingStoragePaths
	calls   *atomic.Int32
	entered chan struct{}
}

func (r firstCallBlocks) List() ([]data.StoragePath, error) {
	if r.calls.Add(1) > 1 {
		return nil, nil
	}
	close(r.entered)
	return r.blockingStoragePaths.List()
}

// A scan can start as soon as the previous one is marked as ended, before the goroutine of the
// previous one is done: its end must not take away the cancellation of the new scan.
func TestScanEnd_KeepsTheCancellationOfTheNextScan(t *testing.T) {
	storage := firstCallBlocks{
		blockingStoragePaths: blockingStoragePaths{
			paths:   []data.StoragePath{{ID: 1, Path: t.TempDir()}},
			release: make(chan struct{}),
		},
		calls:   &atomic.Int32{},
		entered: make(chan struct{}),
	}
	svc := newStateScanService(storage)
	if _, err := svc.StartScan(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-storage.entered

	// the previous scan ends now
	svc.runScan(context.Background(), &data.ScanHistory{ID: 41, Status: "running"})

	if err := svc.CancelScan(); err != nil {
		t.Fatal(err)
	}
	_, events := svc.eventBus.Subscribe()
	close(storage.release)
	if ev := waitScanEnd(t, events); ev.Type != "scan:cancelled" {
		t.Fatalf("the cancelled scan ended with %s", ev.Type)
	}
}
