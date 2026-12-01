package core

import (
	"errors"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// stubAppSettings serves the admin cap of the smart playlists.
type stubAppSettings struct {
	cap *int
	err error
}

func (s *stubAppSettings) Get() (*data.AppSettingsRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &data.AppSettingsRecord{ID: 1, SmartPlaylistMaxItems: s.cap}, nil
}

func TestResolveSmartMaxItems(t *testing.T) {
	tests := []struct {
		name       string
		setting    *int
		configured int
		searchMax  int64
		want       int
	}{
		{"default without config nor setting", nil, 0, 0, defaultSmartMaxItems},
		{"config value", nil, 500, 0, 500},
		{"setting overrides the config", intPtr(5000), 500, 100000, 5000},
		{"setting zero is unset", intPtr(0), 700, 0, 700},
		{"config above the bound", nil, 500000, 0, MaxSmartPlaylistMaxItems},
		{"setting above the bound", intPtr(200000), 500, 0, MaxSmartPlaylistMaxItems},
		{"cut to the search max hits", intPtr(5000), 500, 1000, 1000},
		{"config cut to the search max hits", nil, 3000, 2000, 2000},
		{"below the search max hits", intPtr(800), 500, 1000, 800},
		{"unknown search max hits", intPtr(100000), 500, 0, 100000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveSmartMaxItems(tt.setting, tt.configured, tt.searchMax); got != tt.want {
				t.Fatalf("resolveSmartMaxItems = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSmartLimitWithin(t *testing.T) {
	if got := smartLimitWithin(nil, 300); got != 300 {
		t.Fatalf("no limit = %d", got)
	}
	if got := smartLimitWithin(intPtr(20), 300); got != 20 {
		t.Fatalf("own limit = %d", got)
	}
	// A cap lowered after the limit was saved wins
	if got := smartLimitWithin(intPtr(800), 300); got != 300 {
		t.Fatalf("limit above the cap = %d", got)
	}
}

func TestSmartLimits_AdminSettingAppliesLive(t *testing.T) {
	svc, _, _, searcher, _ := newSmartPlaylistServiceWithCap(t, 500)
	searcher.maxHits = 100000
	settings := &stubAppSettings{}
	svc.SetAppSettings(settings)

	got := svc.SmartLimits()
	if got.MaxItems != 500 || got.Default != 500 || got.Setting != nil || got.SearchMaxHits != 100000 ||
		got.Min != MinSmartPlaylistMaxItems || got.Max != MaxSmartPlaylistMaxItems {
		t.Fatalf("limits = %+v", got)
	}

	// Changed by an administrator: the next read uses it, no restart
	settings.cap = intPtr(2500)
	if got := svc.SmartLimits(); got.MaxItems != 2500 || got.Setting == nil || *got.Setting != 2500 {
		t.Fatalf("limits after the change = %+v", got)
	}

	// An unreadable setting falls back to the default
	settings.err = errors.New("db down")
	if got := svc.SmartLimits(); got.MaxItems != 500 || got.Setting != nil {
		t.Fatalf("limits on error = %+v", got)
	}
}

// A cap above one search page of scenes: one search for all the IDs (no paging through the
// search), then the scenes read in batches of smartSceneBatch.
func TestSmartPlaylist_LargeCapReadsScenesInBatches(t *testing.T) {
	svc, repo, _, searcher, batches := newSmartPlaylistServiceWithCap(t, 500)
	searcher.maxHits = 100000
	svc.SetAppSettings(&stubAppSettings{cap: intPtr(2500)})
	searcher.scenes = make([]data.Scene, 3000)
	for i := range searcher.scenes {
		searcher.scenes[i] = data.Scene{ID: uint(i + 1), Duration: 10}
	}
	searcher.total = 3000

	p := smartPlaylist(5, 9, "private", data.Filters{Sort: "created_at_desc"}, nil)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)
	repo.EXPECT().ListUserShares(uint(5)).Return(nil, nil)

	detail, err := svc.GetByUUID(smartViewer(9), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if len(detail.Scenes) != 2500 || detail.SceneCount != 2500 || detail.TotalDuration != 25000 {
		t.Fatalf("scenes = %d, count %d, duration %d", len(detail.Scenes), detail.SceneCount, detail.TotalDuration)
	}
	if detail.Scenes[2499].Scene.ID != 2500 || detail.Scenes[2499].Position != 2499 {
		t.Fatalf("last scene = %+v", detail.Scenes[2499])
	}
	if detail.Smart.MaxItems != 2500 || detail.Smart.TotalMatches != 3000 {
		t.Fatalf("smart = %+v", detail.Smart)
	}
	// Card (4) then the detail: one search each, the detail asking for the whole cap
	if len(searcher.calls) != 2 || searcher.calls[1].Limit != 2500 || searcher.calls[1].Page != 1 {
		t.Fatalf("searches = %d, last %+v", len(searcher.calls), searcher.calls[len(searcher.calls)-1])
	}
	// The card read 4, the detail 1000 + 1000 + 500
	want := []int{4, 1000, 1000, 500}
	if len(batches.sizes) != len(want) {
		t.Fatalf("scene reads = %v, want %v", batches.sizes, want)
	}
	for i := range want {
		if batches.sizes[i] != want[i] {
			t.Fatalf("scene reads = %v, want %v", batches.sizes, want)
		}
	}
}

// A cap above the most hits the search returns (Meilisearch maxTotalHits) is cut to it: the
// playlist lists that many, says so (max_items), and a limit above it is refused.
func TestSmartPlaylist_CapAboveSearchMaxHits(t *testing.T) {
	svc, repo, _, searcher, _ := newSmartPlaylistServiceWithCap(t, 500)
	searcher.maxHits = 1000
	svc.SetAppSettings(&stubAppSettings{cap: intPtr(5000)})
	searcher.scenes = make([]data.Scene, 4000)
	for i := range searcher.scenes {
		searcher.scenes[i] = data.Scene{ID: uint(i + 1)}
	}
	searcher.total = 4000

	if got := svc.SmartLimits(); got.MaxItems != 1000 || *got.Setting != 5000 || got.SearchMaxHits != 1000 {
		t.Fatalf("limits = %+v", got)
	}

	p := smartPlaylist(5, 9, "private", data.Filters{}, nil)
	repo.EXPECT().GetByUUID(p.UUID.String()).Return(p, nil)
	repo.EXPECT().GetPlaylistTagsMultiple([]uint{5}).Return(nil, nil)
	repo.EXPECT().GetLikeInfoMultiple(uint(9), []uint{5}).Return(nil, nil)
	repo.EXPECT().GetProgress(uint(9), uint(5)).Return(nil, nil)
	repo.EXPECT().ListUserShares(uint(5)).Return(nil, nil)
	detail, err := svc.GetByUUID(smartViewer(9), p.UUID.String())
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if len(detail.Scenes) != 1000 || detail.Smart.MaxItems != 1000 {
		t.Fatalf("scenes = %d, max_items %d", len(detail.Scenes), detail.Smart.MaxItems)
	}
	if last := searcher.calls[len(searcher.calls)-1]; last.Limit != 1000 {
		t.Fatalf("search limit = %d, want the search max hits", last.Limit)
	}

	_, err = svc.PreviewSmart(smartViewer(9), SmartRulesInput{Limit: intPtr(1001)}, 0, 0)
	if !apperrors.IsValidation(err) {
		t.Fatalf("limit above the cap: err = %v", err)
	}
	if _, err := svc.PreviewSmart(smartViewer(9), SmartRulesInput{Limit: intPtr(1000)}, 0, 0); err != nil {
		t.Fatalf("limit at the cap: %v", err)
	}
}

// Trashed scenes are left out of the batches (the search index may lag behind).
func TestSmartPlaylist_SkipsTrashedScenes(t *testing.T) {
	svc, _, _, searcher, _ := newSmartPlaylistServiceWithCap(t, 50)
	trashedAt := smartPlaylist(1, 1, "private", data.Filters{}, nil).UpdatedAt
	searcher.scenes = []data.Scene{{ID: 1}, {ID: 2, TrashedAt: &trashedAt}, {ID: 3}}
	searcher.total = 3
	got, err := svc.PreviewSmart(smartViewer(4), SmartRulesInput{}, 0, 10)
	if err != nil || len(got.Scenes) != 2 || got.Scenes[1].ID != 3 {
		t.Fatalf("preview = %+v, %v", got, err)
	}
}
