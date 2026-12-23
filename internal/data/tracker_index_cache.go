package data

import (
	"sync"
	"time"
)

const (
	// trackerSearchWindow is how many ids of a ranked or sorted search are kept: the following
	// pages of the same search only read their rows
	trackerSearchWindow = 500
	// trackerCachedSearches bounds the kept searches
	trackerCachedSearches = 32
	// trackerCacheMaxAge bounds what a change made outside of the repository can hide
	trackerCacheMaxAge = time.Minute
)

// trackerIndexCache keeps results computed from tracker_torrents until the next write to it. Every
// write goes through the repository, which calls changed() once it is committed: a kept value is
// always what the query would answer now.
type trackerIndexCache struct {
	mu       sync.Mutex
	version  uint64
	stats    map[uint]trackerCached[TrackerIndexStats]
	searches map[string]trackerCached[trackerSearchIDs]
}

type trackerCached[T any] struct {
	version uint64
	at      time.Time
	value   T
}

// trackerSearchIDs are the first ids of a search, in order.
type trackerSearchIDs struct {
	ids []uint
	// total is the count of the search, up to TrackerSearchCountCap+1 (-1: not counted yet)
	total int
}

func (e trackerCached[T]) fresh(version uint64) bool {
	return e.version == version && time.Since(e.at) < trackerCacheMaxAge
}

// changed forgets everything: tracker_torrents was written.
func (c *trackerIndexCache) changed() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version++
	c.stats, c.searches = nil, nil
}

// current is the version to give back with a value read from now on.
func (c *trackerIndexCache) current() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version
}

func (c *trackerIndexCache) getStats(accountID uint) (TrackerIndexStats, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.stats[accountID]
	return e.value, ok && e.fresh(c.version)
}

func (c *trackerIndexCache) putStats(version uint64, accountID uint, s TrackerIndexStats) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		return
	}
	if c.stats == nil {
		c.stats = map[uint]trackerCached[TrackerIndexStats]{}
	}
	c.stats[accountID] = trackerCached[TrackerIndexStats]{version: version, at: time.Now(), value: s}
}

func (c *trackerIndexCache) getSearch(key string) (trackerSearchIDs, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.searches[key]
	return e.value, ok && e.fresh(c.version)
}

func (c *trackerIndexCache) putSearch(version uint64, key string, s trackerSearchIDs) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		return
	}
	if c.searches == nil {
		c.searches = map[string]trackerCached[trackerSearchIDs]{}
	}
	if _, ok := c.searches[key]; !ok && len(c.searches) >= trackerCachedSearches {
		oldest, at := "", time.Time{}
		for k, e := range c.searches {
			if oldest == "" || e.at.Before(at) {
				oldest, at = k, e.at
			}
		}
		delete(c.searches, oldest)
	}
	c.searches[key] = trackerCached[trackerSearchIDs]{version: version, at: time.Now(), value: s}
}
