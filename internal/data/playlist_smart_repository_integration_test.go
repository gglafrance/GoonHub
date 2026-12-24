package data

import "testing"

// Integration test of the smart playlist columns (migration 115): the rules round-trip through
// GORM (JSONB, NULL for the other kinds), the constraints, and Duplicate copies the rules
// without items (GOONHUB_TEST_IMPORT_POSTGRES_DSN).
func TestSmartPlaylistStorage(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewPlaylistRepository(db)
	t.Cleanup(func() { db.Where("user_id = ?", f.user.ID).Delete(&Playlist{}) })

	unwatched := false
	limit := 25
	rules := Filters{Query: "kiss", SelectedTags: []string{f.tags[0].Name}, Watched: &unwatched, Sort: "random"}
	smart := &Playlist{UserID: f.user.ID, Name: "smart", Visibility: PlaylistVisibilityFollowers, Kind: PlaylistKindSmart,
		SmartFilters: &rules, SmartLimit: &limit, SmartSeed: 1234}
	if err := repo.Create(smart); err != nil {
		t.Fatalf("create smart playlist: %v", err)
	}
	plain := &Playlist{UserID: f.user.ID, Name: "plain", Visibility: PlaylistVisibilityPrivate}
	if err := repo.Create(plain); err != nil {
		t.Fatalf("create playlist: %v", err)
	}

	got, err := repo.GetByID(smart.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Kind != PlaylistKindSmart || got.SmartFilters == nil || got.SmartFilters.Query != "kiss" ||
		got.SmartFilters.Watched == nil || *got.SmartFilters.Watched || len(got.SmartFilters.SelectedTags) != 1 ||
		got.SmartLimit == nil || *got.SmartLimit != 25 || got.SmartSeed != 1234 {
		t.Fatalf("smart playlist = %+v (filters %+v)", got, got.SmartFilters)
	}
	other, err := repo.GetByID(plain.ID)
	if err != nil || other.SmartFilters != nil || other.SmartLimit != nil || other.SmartSeed != 0 {
		t.Fatalf("plain playlist = %+v, %v", other, err)
	}

	// Saving keeps the rules; a smart playlist without rules, or rules on another kind, are refused
	got.Name = "renamed"
	if err := repo.Update(got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if again, err := repo.GetByID(smart.ID); err != nil || again.SmartFilters == nil || again.Name != "renamed" {
		t.Fatalf("after update = %+v, %v", again, err)
	}
	if err := db.Exec("INSERT INTO playlists (user_id, name, kind) VALUES (?, 'bad', 'smart')", f.user.ID).Error; err == nil {
		t.Fatal("a smart playlist needs rules")
	}
	if err := db.Exec(`INSERT INTO playlists (user_id, name, kind, smart_filters) VALUES (?, 'bad', 'scenes', '{}')`, f.user.ID).Error; err == nil {
		t.Fatal("a scene playlist has no rules")
	}
	if err := db.Exec(`INSERT INTO playlists (user_id, name, kind, smart_filters, smart_limit) VALUES (?, 'bad', 'smart', '{}', 0)`, f.user.ID).Error; err == nil {
		t.Fatal("a limit is positive")
	}

	// Lists hold smart playlists (kind filter included)
	rows, total, err := repo.List(PlaylistListParams{UserID: f.user.ID, Owner: PlaylistScopeMine, Kind: PlaylistKindSmart, Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].SmartFilters == nil {
		t.Fatalf("List smart = %+v %d %v", rows, total, err)
	}

	// Duplicate: the copy gets the rules (set by the caller) and the tags, no items
	if err := repo.SetPlaylistTags(smart.ID, []uint{f.tags[1].ID}); err != nil {
		t.Fatalf("SetPlaylistTags: %v", err)
	}
	copyRules := *got.SmartFilters
	cp := &Playlist{UserID: f.user.ID, Name: "smart (copy)", Visibility: PlaylistVisibilityPrivate, Kind: PlaylistKindSmart,
		SmartFilters: &copyRules, SmartSeed: got.SmartSeed}
	if err := repo.Duplicate(smart.ID, cp, nil); err != nil {
		t.Fatalf("Duplicate: %v", err)
	}
	dup, err := repo.GetByID(cp.ID)
	if err != nil || dup.SmartFilters == nil || dup.SmartFilters.Query != "kiss" || dup.SmartSeed != 1234 {
		t.Fatalf("copy = %+v, %v", dup, err)
	}
	tags, err := repo.GetPlaylistTags(cp.ID)
	if err != nil || len(tags) != 1 || tags[0].ID != f.tags[1].ID {
		t.Fatalf("copied tags = %+v, %v", tags, err)
	}
}
