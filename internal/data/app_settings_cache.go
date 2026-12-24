package data

import "sync"

// appSettingsStore is the store behind CachedAppSettingsRepository (AppSettingsRepositoryImpl).
type appSettingsStore interface {
	// getStored returns the settings and whether they are the stored row (false: defaults)
	getStored() (*AppSettingsRecord, bool, error)
	Upsert(record *AppSettingsRecord) error
}

// CachedAppSettingsRepository keeps the app settings row in memory: it is read on hot paths
// (each scene page for the transcoding setting) and only changes through Upsert. Upsert clears
// the cache once the row is written, so the next Get reads it again: the settings read in this
// process are never older than the last write made through it. A read that started before a
// write doesn't fill the cache with the value it got (generation check). Errors and the
// defaults returned when the row doesn't exist are not cached.
type CachedAppSettingsRepository struct {
	store appSettingsStore

	mu     sync.Mutex
	cached *AppSettingsRecord
	gen    uint64
}

func NewCachedAppSettingsRepository(repo *AppSettingsRepositoryImpl) *CachedAppSettingsRepository {
	return newCachedAppSettings(repo)
}

func newCachedAppSettings(store appSettingsStore) *CachedAppSettingsRepository {
	return &CachedAppSettingsRepository{store: store}
}

// Get returns a copy of the settings: callers may modify it.
func (r *CachedAppSettingsRepository) Get() (*AppSettingsRecord, error) {
	r.mu.Lock()
	if r.cached != nil {
		record := *r.cached
		r.mu.Unlock()
		return &record, nil
	}
	gen := r.gen
	r.mu.Unlock()

	record, stored, err := r.store.getStored()
	if err != nil {
		return nil, err
	}
	if stored {
		kept := *record
		r.mu.Lock()
		if r.gen == gen {
			r.cached = &kept
		}
		r.mu.Unlock()
	}
	return record, nil
}

// Upsert writes the settings and clears the cache once the write is done (also on error: the
// row may have been written). A Get that read the row before this point can't cache it anymore.
func (r *CachedAppSettingsRepository) Upsert(record *AppSettingsRecord) error {
	err := r.store.Upsert(record)

	r.mu.Lock()
	r.gen++
	r.cached = nil
	r.mu.Unlock()
	return err
}
