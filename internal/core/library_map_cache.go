package core

import (
	"strings"
	"sync"
	"time"
)

// libraryMapCache keeps the results of the map queries for a short time: at most max entries,
// each loaded once when several requests want it together. clear forgets the entries of a key
// prefix, including the ones being loaded: a result read before the change is given to those who
// waited for it, never to a later request.
type libraryMapCache struct {
	ttl time.Duration
	max int
	now func() time.Time

	mu      sync.Mutex
	entries map[string]*libraryMapEntry
}

type libraryMapEntry struct {
	done    chan struct{}
	at      time.Time
	loading bool
	value   any
	err     error
}

func newLibraryMapCache(ttl time.Duration, max int) *libraryMapCache {
	return &libraryMapCache{ttl: ttl, max: max, now: time.Now, entries: make(map[string]*libraryMapEntry)}
}

func (c *libraryMapCache) clear(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.entries {
		if strings.HasPrefix(key, prefix) {
			delete(c.entries, key)
		}
	}
}

func (c *libraryMapCache) get(key string, load func() (any, error)) (any, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && (e.loading || c.now().Sub(e.at) < c.ttl) {
		c.mu.Unlock()
		<-e.done
		return e.value, e.err
	}
	e := &libraryMapEntry{done: make(chan struct{}), at: c.now(), loading: true}
	c.evict()
	c.entries[key] = e
	c.mu.Unlock()

	finished := false
	defer func() {
		c.mu.Lock()
		e.loading = false
		e.at = c.now()
		if (e.err != nil || !finished) && c.entries[key] == e {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		close(e.done)
	}()
	e.err = errLibraryMapLoad
	e.value, e.err = load()
	finished = true
	return e.value, e.err
}

// evict makes room for an entry (lock held): the expired ones, else the oldest.
func (c *libraryMapCache) evict() {
	if len(c.entries) < c.max {
		return
	}
	var oldest string
	var oldestAt time.Time
	for key, e := range c.entries {
		if e.loading {
			continue
		}
		if c.now().Sub(e.at) >= c.ttl {
			delete(c.entries, key)
			continue
		}
		if oldest == "" || e.at.Before(oldestAt) {
			oldest, oldestAt = key, e.at
		}
	}
	if len(c.entries) >= c.max && oldest != "" {
		delete(c.entries, oldest)
	}
}

// libraryMapCached is get with its type.
func libraryMapCached[T any](c *libraryMapCache, key string, load func() (T, error)) (T, error) {
	v, err := c.get(key, func() (any, error) { return load() })
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}
