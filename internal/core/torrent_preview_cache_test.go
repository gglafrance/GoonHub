package core

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writeCacheEntry(t *testing.T, c *torrentPreviewCache, key string, size int, at time.Time) string {
	t.Helper()
	p := c.imagePath(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return p
}

// Eviction removes the least recently used images until the cache is under 90% of its bound,
// and only image entries: the peek frames and anything outside img/ stay.
func TestPreviewCacheEviction(t *testing.T) {
	dir := t.TempDir()
	c := newTorrentPreviewCache(dir, 1000, 2)
	base := time.Now().Add(-time.Hour)
	oldest := writeCacheEntry(t, c, imageKey("t", 1, 1, base, "thumb"), 400, base)
	middle := writeCacheEntry(t, c, imageKey("t", 2, 1, base, "thumb"), 400, base.Add(time.Minute))
	newest := writeCacheEntry(t, c, imageKey("t", 3, 1, base, "thumb"), 400, base.Add(2*time.Minute))
	frame := c.PeekFrame(7, 1, 0)
	if err := os.MkdirAll(filepath.Dir(frame), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(frame, make([]byte, 5000), 0o644); err != nil {
		t.Fatal(err)
	}

	removed, err := c.Evict()
	if err != nil {
		t.Fatal(err)
	}
	// 1200 bytes > 1000: remove the oldest until <= 900 -> only the oldest goes
	if removed != 1 {
		t.Fatalf("removed %d", removed)
	}
	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("%s should be evicted", oldest)
	}
	for _, p := range []string{middle, newest, frame} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should stay: %v", p, err)
		}
	}
	if c.Size() != 800 {
		t.Fatalf("size %d", c.Size())
	}
	// under the bound: nothing removed
	if removed, _ := c.Evict(); removed != 0 {
		t.Fatalf("removed %d under the bound", removed)
	}
	// a hit refreshes the entry (LRU)
	k := imageKey("t", 4, 1, base, "thumb")
	hit := writeCacheEntry(t, c, k, 10, base.Add(-time.Hour))
	if _, err := c.Image(context.Background(), k, func(context.Context, string) error { t.Fatal("cached: no generation"); return nil }); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(hit); time.Since(st.ModTime()) > time.Minute {
		t.Fatal("a hit must refresh the entry time")
	}
	if err := c.RemovePeek(7, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(frame); !os.IsNotExist(err) {
		t.Fatal("the frames of a removed peek are deleted")
	}
}

// Concurrent requests of one key share a single generation.
func TestPreviewCacheSingleGeneration(t *testing.T) {
	c := newTorrentPreviewCache(t.TempDir(), 1<<20, 2)
	var calls atomic.Int32
	release := make(chan struct{})
	gen := func(_ context.Context, out string) error {
		calls.Add(1)
		<-release
		return os.WriteFile(out, []byte("webp"), 0o644)
	}
	var wg sync.WaitGroup
	paths := make([]string, 5)
	for i := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := c.Image(context.Background(), "abcdef", gen)
			if err != nil {
				t.Error(err)
			}
			paths[i] = p
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("generations %d", calls.Load())
	}
	for _, p := range paths {
		if p != c.imagePath("abcdef") {
			t.Fatalf("path %q", p)
		}
	}
	// a failed generation leaves nothing behind
	_, err := c.Image(context.Background(), "ffeedd", func(_ context.Context, out string) error {
		_ = os.WriteFile(out, []byte("partial"), 0o644)
		return context.DeadlineExceeded
	})
	if err == nil {
		t.Fatal("expected the error")
	}
	if _, err := os.Stat(c.imagePath("ffeedd")); !os.IsNotExist(err) {
		t.Fatal("no entry after a failure")
	}
}
