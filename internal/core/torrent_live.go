package core

import (
	"context"
	"errors"
	"sync"
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
)

// Request paths and qBittorrent (docs/TORRENTS.md, "Load on qBittorrent"): a page never waits
// long for qBittorrent. The sync worker's snapshot answers what it can; a live read gets a
// short timeout and falls back on the snapshot or the stored rows.
const (
	// torrentLiveTimeout bounds the wait of a user request for one live read.
	torrentLiveTimeout = 1500 * time.Millisecond
)

// errLiveTimeout: the live read did not answer within the wait (it goes on in the
// background).
var errLiveTimeout = errors.New("qBittorrent did not answer in time")

// callWithin runs fn with a context detached from ctx's cancellation (the request completes
// in qBittorrent anyway: its WebAPI runs on its main thread, the client's own timeouts bound
// it) and waits at most d. late, when not nil, receives the result if it arrives after the
// wait (to cache it for the next request).
func callWithin[T any](ctx context.Context, d time.Duration, fn func(context.Context) (T, error), late func(T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	var mu sync.Mutex
	abandoned := false
	go func() {
		v, err := fn(context.WithoutCancel(ctx))
		mu.Lock()
		gone := abandoned
		if !gone {
			ch <- result{v, err} // buffered
		}
		mu.Unlock()
		if gone && late != nil {
			late(v, err)
		}
	}()
	timer := time.NewTimer(d)
	defer timer.Stop()
	var zero T
	select {
	case r := <-ch:
		return r.v, r.err
	case <-timer.C:
	case <-ctx.Done():
	}
	mu.Lock()
	abandoned = true
	select {
	case r := <-ch: // arrived meanwhile
		mu.Unlock()
		return r.v, r.err
	default:
	}
	mu.Unlock()
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	return zero, errLiveTimeout
}

// filesRefreshPending reports whether the worker was asked to read the files of a torrent
// again (an action changed them): the snapshot's are outdated.
func (ti *TorrentIntegration) filesRefreshPending(torrentID string) bool {
	ti.mu.RLock()
	w := ti.worker
	ti.mu.RUnlock()
	if w == nil {
		return false
	}
	w.staleMu.Lock()
	defer w.staleMu.Unlock()
	return w.staleFiles[torrentID]
}

// SnapshotFilesUsable reports whether the snapshot's files of a torrent can be served without
// a live read: no refresh is pending, and the torrent is complete (they only change with it
// then: a completion or a new file selection is read again by the worker), or qBittorrent is
// busy (the snapshot follows the downloading torrents anyway). The files of a downloading
// torrent are otherwise read live: the user follows their progress.
func (ti *TorrentIntegration) SnapshotFilesUsable(lt *LiveTorrent) bool {
	if lt == nil || lt.Files == nil || ti.filesRefreshPending(lt.ID()) {
		return false
	}
	return lt.Complete() || ti.Busy()
}

// FilesOf returns the files of a torrent for a user request: the snapshot's when usable
// (SnapshotFilesUsable), else a live read bounded by torrentLiveTimeout, falling back on the
// snapshot's (older) files. live reports a live read. nil files (no error): unknown, use
// the stored rows. A torrent qBittorrent does not know gives qbittorrent.ErrNotFound.
func (ti *TorrentIntegration) FilesOf(ctx context.Context, lt *LiveTorrent) (files []qbittorrent.TorrentFile, live bool, err error) {
	if lt == nil {
		return nil, false, nil
	}
	if ti.SnapshotFilesUsable(lt) {
		return lt.Files, false, nil
	}
	client, err := ti.Client()
	if err != nil {
		return nil, false, err
	}
	fs, err := callWithin(qbittorrent.Interactive(ctx), torrentLiveTimeout, func(ctx context.Context) ([]qbittorrent.TorrentFile, error) {
		return client.Files(ctx, lt.ID())
	}, nil)
	if err == nil {
		return fs, true, nil
	}
	if errors.Is(err, qbittorrent.ErrNotFound) {
		return nil, false, err
	}
	return lt.Files, false, nil
}

// liveCache keeps the last answers of a live read per key (properties of a torrent...), to
// answer while qBittorrent is slow.
type liveCache[T any] struct {
	mu      sync.Mutex
	entries map[string]liveCacheEntry[T]
	max     int
}

type liveCacheEntry[T any] struct {
	v  T
	at time.Time
}

func newLiveCache[T any](max int) *liveCache[T] {
	return &liveCache[T]{entries: map[string]liveCacheEntry[T]{}, max: max}
}

func (c *liveCache[T]) put(key string, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.max {
		// drop the oldest entry
		var oldestKey string
		var oldest time.Time
		for k, e := range c.entries {
			if oldestKey == "" || e.at.Before(oldest) {
				oldestKey, oldest = k, e.at
			}
		}
		delete(c.entries, oldestKey)
	}
	c.entries[key] = liveCacheEntry[T]{v: v, at: time.Now()}
}

// get returns the entry when younger than maxAge.
func (c *liveCache[T]) get(key string, maxAge time.Duration) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) > maxAge {
		var zero T
		return zero, false
	}
	return e.v, true
}
