package data

import "testing"

// Integration test of app_settings.smart_playlist_max_items through the cached repository: the
// cap is written, read back after the write (the cache is cleared), reset to NULL, and the
// other settings are kept. Runs on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestAppSettingsSmartPlaylistMaxItems(t *testing.T) {
	db := importTestDB(t)
	repo := NewCachedAppSettingsRepository(NewAppSettingsRepository(db))

	before, err := repo.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	original := *before
	t.Cleanup(func() {
		restored := original
		if err := repo.Upsert(&restored); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})

	set := *before
	capItems := 4000
	set.SmartPlaylistMaxItems = &capItems
	if err := repo.Upsert(&set); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	got, err := repo.Get()
	if err != nil || got.SmartPlaylistMaxItems == nil || *got.SmartPlaylistMaxItems != 4000 {
		t.Fatalf("after set = %+v, %v", got, err)
	}
	if got.TrashRetentionDays != before.TrashRetentionDays || got.TranscodingEnabled != before.TranscodingEnabled {
		t.Fatalf("other settings changed: %+v", got)
	}

	reset := *got
	reset.SmartPlaylistMaxItems = nil
	if err := repo.Upsert(&reset); err != nil {
		t.Fatalf("Upsert reset: %v", err)
	}
	if got, err := repo.Get(); err != nil || got.SmartPlaylistMaxItems != nil {
		t.Fatalf("after reset = %+v, %v", got, err)
	}

	// The database bounds the cap
	tooBig := *got
	big := 100001
	tooBig.SmartPlaylistMaxItems = &big
	if err := repo.Upsert(&tooBig); err == nil {
		t.Fatal("expected the check constraint to refuse a cap above 100000")
	}
}
