package core

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// torrentPreviewCache is the cache of the previews, in GoonHub's data directory (never a
// media directory): the resized images (img/, bounded, least recently used first out) and
// the frames of the peeks (peek/<torrent>/<file>/, removed with their peek). Only files of
// this directory are ever deleted.
type torrentPreviewCache struct {
	dir      string
	maxBytes atomic.Int64
	// gen bounds the concurrent generations (ffmpeg processes)
	gen chan struct{}

	mu       sync.Mutex
	total    int64 // bytes under img/ (approximate between two scans)
	scanned  bool
	inflight map[string]*previewCacheCall
	evicting bool
}

type previewCacheCall struct {
	done chan struct{}
	path string
	err  error
}

// newTorrentPreviewCache creates the cache (the directory is created when first written).
func newTorrentPreviewCache(dir string, maxBytes int64, concurrency int) *torrentPreviewCache {
	c := &torrentPreviewCache{dir: dir, gen: make(chan struct{}, max(concurrency, 1)), inflight: map[string]*previewCacheCall{}}
	c.maxBytes.Store(maxBytes)
	return c
}

// SetMaxBytes changes the bound (settings).
func (c *torrentPreviewCache) SetMaxBytes(n int64) { c.maxBytes.Store(n) }

// imageKey identifies a resized image: the torrent, the file, its size and modification
// time (a file rewritten gets a new entry) and the variant.
func imageKey(torrentID string, index int, fileSize int64, modTime time.Time, variant string) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d|%d|%s", torrentID, index, fileSize, modTime.UnixNano(), variant)))
	return hex.EncodeToString(h[:])
}

func (c *torrentPreviewCache) imagePath(key string) string {
	return filepath.Join(c.dir, "img", key[:2], key+".webp")
}

// PeekDir is the directory of the frames of a peek.
func (c *torrentPreviewCache) PeekDir(torrentDBID uint, index int) string {
	return filepath.Join(c.dir, "peek", strconv.FormatUint(uint64(torrentDBID), 10), strconv.Itoa(index))
}

// PeekFrame is the path of frame n of a peek.
func (c *torrentPreviewCache) PeekFrame(torrentDBID uint, index, n int) string {
	return filepath.Join(c.PeekDir(torrentDBID, index), fmt.Sprintf("%02d.webp", n))
}

// RemovePeek deletes the frames of a peek (cache files only).
func (c *torrentPreviewCache) RemovePeek(torrentDBID uint, index int) error {
	return os.RemoveAll(c.PeekDir(torrentDBID, index))
}

// Image returns the cached image of a key, generating it with gen (writing the given
// temporary path) when missing. Concurrent requests of the same key share one generation;
// generations are bounded. A hit refreshes the entry's time (LRU).
func (c *torrentPreviewCache) Image(ctx context.Context, key string, gen func(ctx context.Context, out string) error) (string, error) {
	p := c.imagePath(key)
	if _, err := os.Stat(p); err == nil {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
		return p, nil
	}
	c.mu.Lock()
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.path, call.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	call := &previewCacheCall{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	call.path, call.err = c.generate(ctx, p, gen)
	c.mu.Lock()
	delete(c.inflight, key)
	c.mu.Unlock()
	close(call.done)
	return call.path, call.err
}

func (c *torrentPreviewCache) generate(ctx context.Context, p string, gen func(ctx context.Context, out string) error) (string, error) {
	select {
	case c.gen <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-c.gen }()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("failed to create the preview cache: %w", err)
	}
	tmp := p + ".tmp" + strconv.FormatInt(time.Now().UnixNano(), 36) + ".webp"
	if err := gen(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	st, err := os.Stat(tmp)
	if err != nil {
		return "", fmt.Errorf("the preview was not written: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("failed to store the preview: %w", err)
	}
	c.added(st.Size())
	return p, nil
}

// added accounts for a new entry and starts an eviction when over the bound.
func (c *torrentPreviewCache) added(n int64) {
	c.mu.Lock()
	c.total += n
	over := !c.scanned || c.total > c.maxBytes.Load()
	start := over && !c.evicting
	if start {
		c.evicting = true
	}
	c.mu.Unlock()
	if start {
		go func() {
			_, _ = c.Evict()
			c.mu.Lock()
			c.evicting = false
			c.mu.Unlock()
		}()
	}
}

// Evict scans the resized images and removes the least recently used ones until the cache
// is below 90% of its bound. It returns how many files were removed. Only img/ entries of the
// cache directory are touched.
func (c *torrentPreviewCache) Evict() (int, error) {
	type entry struct {
		path string
		size int64
		at   time.Time
	}
	var entries []entry
	var total int64
	root := filepath.Join(c.dir, "img")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 || filepath.Ext(p) != ".webp" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		entries = append(entries, entry{path: p, size: info.Size(), at: info.ModTime()})
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("failed to scan the preview cache: %w", err)
	}
	limit := c.maxBytes.Load()
	removed := 0
	if total > limit {
		target := limit / 10 * 9
		sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
		for _, e := range entries {
			if total <= target {
				break
			}
			if err := os.Remove(e.path); err == nil || errors.Is(err, fs.ErrNotExist) {
				total -= e.size
				removed++
			}
		}
	}
	c.mu.Lock()
	c.total, c.scanned = total, true
	c.mu.Unlock()
	return removed, nil
}

// Size returns the bytes of the resized images (as of the last scan plus the new entries).
func (c *torrentPreviewCache) Size() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}
