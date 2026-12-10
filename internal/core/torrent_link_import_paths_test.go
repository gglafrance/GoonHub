package core

import (
	"context"
	"errors"
	"testing"
)

func TestTorrentLinkImportPaths(t *testing.T) {
	le := newLinkEnv(t, nil)
	ctx := context.Background()

	if err := le.svc.ImportPaths(ctx, nil); err != nil {
		t.Fatalf("empty: %v", err)
	}
	if le.importer.callCount() != 0 {
		t.Fatal("an empty list must not call the importer")
	}

	paths := []string{le.root + "/a.mp4", le.root + "/b.mp4"}
	if err := le.svc.ImportPaths(ctx, paths); err != nil {
		t.Fatalf("import: %v", err)
	}
	if le.importer.callCount() != 1 || len(le.importer.calls[0]) != 2 {
		t.Fatalf("calls: %v", le.importer.calls)
	}

	le.importer.err = ErrScanRunning
	if err := le.svc.ImportPaths(ctx, paths); !errors.Is(err, ErrScanRunning) {
		t.Fatalf("want ErrScanRunning, got %v", err)
	}
}
