package data

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeAppSettingsRepo is an in-memory appSettingsStore counting the reads.
type fakeAppSettingsRepo struct {
	mu     sync.Mutex
	row    *AppSettingsRecord
	reads  int
	getErr error
	onRead func() // called during a read, after the row was read
}

func (f *fakeAppSettingsRepo) getStored() (*AppSettingsRecord, bool, error) {
	f.mu.Lock()
	f.reads++
	if f.getErr != nil {
		f.mu.Unlock()
		return nil, false, f.getErr
	}
	stored := f.row != nil
	record := AppSettingsRecord{ID: 1, TrashRetentionDays: 7, ServeOGMetadata: true, TranscodingEnabled: true, UpdatedAt: time.Now()}
	if stored {
		record = *f.row
	}
	onRead := f.onRead
	f.mu.Unlock()
	if onRead != nil {
		onRead()
	}
	return &record, stored, nil
}

func (f *fakeAppSettingsRepo) Upsert(record *AppSettingsRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored := *record
	stored.ID = 1
	f.row = &stored
	return nil
}

func TestCachedAppSettingsReadsOnce(t *testing.T) {
	fake := &fakeAppSettingsRepo{row: &AppSettingsRecord{ID: 1, TrashRetentionDays: 30, TranscodingEnabled: true}}
	repo := newCachedAppSettings(fake)

	for i := 0; i < 5; i++ {
		got, err := repo.Get()
		if err != nil {
			t.Fatal(err)
		}
		if got.TrashRetentionDays != 30 {
			t.Fatalf("retention = %d, want 30", got.TrashRetentionDays)
		}
		// Callers may modify what they get without changing the cache
		got.TrashRetentionDays = 999
	}
	if fake.reads != 1 {
		t.Fatalf("database reads = %d, want 1", fake.reads)
	}
}

func TestCachedAppSettingsUpsertIsSeenAtOnce(t *testing.T) {
	fake := &fakeAppSettingsRepo{row: &AppSettingsRecord{ID: 1, TrashRetentionDays: 30, TranscodingEnabled: true}}
	repo := newCachedAppSettings(fake)
	if _, err := repo.Get(); err != nil {
		t.Fatal(err)
	}

	if err := repo.Upsert(&AppSettingsRecord{TrashRetentionDays: 10, TranscodingEnabled: false}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get()
	if err != nil {
		t.Fatal(err)
	}
	if got.TrashRetentionDays != 10 || got.TranscodingEnabled {
		t.Fatalf("after Upsert got %+v, want the written settings", got)
	}
}

// A read that started before a write doesn't put the previous row back in the cache.
func TestCachedAppSettingsStaleReadNotCached(t *testing.T) {
	fake := &fakeAppSettingsRepo{row: &AppSettingsRecord{ID: 1, TrashRetentionDays: 30}}
	repo := newCachedAppSettings(fake)

	fake.onRead = func() {
		// The row was read (30); a write completes before the read stores it
		fake.onRead = nil
		if err := repo.Upsert(&AppSettingsRecord{TrashRetentionDays: 10}); err != nil {
			t.Error(err)
		}
	}
	got, err := repo.Get()
	if err != nil {
		t.Fatal(err)
	}
	if got.TrashRetentionDays != 30 {
		t.Fatalf("in-flight read = %d, want the row it read (30)", got.TrashRetentionDays)
	}
	got, err = repo.Get()
	if err != nil {
		t.Fatal(err)
	}
	if got.TrashRetentionDays != 10 {
		t.Fatalf("read after the write = %d, want 10", got.TrashRetentionDays)
	}
}

func TestCachedAppSettingsErrorsAndDefaultsNotCached(t *testing.T) {
	fake := &fakeAppSettingsRepo{getErr: errors.New("db down")}
	repo := newCachedAppSettings(fake)
	if _, err := repo.Get(); err == nil {
		t.Fatal("expected the error")
	}
	fake.getErr = nil
	// No row: defaults, read again each time
	for i := 0; i < 2; i++ {
		if _, err := repo.Get(); err != nil {
			t.Fatal(err)
		}
	}
	if fake.reads != 3 {
		t.Fatalf("database reads = %d, want 3 (error and defaults not cached)", fake.reads)
	}
}

func TestCachedAppSettingsConcurrent(t *testing.T) {
	fake := &fakeAppSettingsRepo{row: &AppSettingsRecord{ID: 1, TrashRetentionDays: 1}}
	repo := newCachedAppSettings(fake)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if j%50 == 0 {
					if err := repo.Upsert(&AppSettingsRecord{TrashRetentionDays: i*1000 + j}); err != nil {
						t.Error(err)
					}
				}
				if _, err := repo.Get(); err != nil {
					t.Error(err)
				}
			}
		}(i)
	}
	wg.Wait()
	// After everything settled, the cache returns the last written row
	fake.mu.Lock()
	want := fake.row.TrashRetentionDays
	fake.mu.Unlock()
	got, err := repo.Get()
	if err != nil {
		t.Fatal(err)
	}
	if got.TrashRetentionDays != want {
		t.Fatalf("settled read = %d, want the stored row %d", got.TrashRetentionDays, want)
	}
}
