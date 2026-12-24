package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// stubSmartLimiter answers the cap of the smart playlists.
type stubSmartLimiter struct{ limits core.SmartPlaylistLimits }

func (s stubSmartLimiter) SmartLimits() core.SmartPlaylistLimits { return s.limits }

func appSettingsRouter(h *AdminHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/app-settings", h.GetAppSettings)
	r.PUT("/app-settings", h.UpdateAppSettings)
	return r
}

func putAppSettings(r *gin.Engine, body map[string]any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/app-settings", bytes.NewReader(raw)))
	return w
}

func TestGetAppSettings_SmartPlaylistLimits(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockAppSettingsRepository(ctrl)
	setting := 3000
	repo.EXPECT().Get().Return(&data.AppSettingsRecord{ID: 1, TrashRetentionDays: 7, SmartPlaylistMaxItems: &setting}, nil)
	h := &AdminHandler{AppSettingsRepo: repo, SmartPlaylists: stubSmartLimiter{core.SmartPlaylistLimits{
		MaxItems: 3000, Setting: &setting, Default: 1000, SearchMaxHits: 100000, Min: 1, Max: 100000,
	}}}

	w := httptest.NewRecorder()
	appSettingsRouter(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/app-settings", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var got struct {
		TrashRetentionDays    int  `json:"trash_retention_days"`
		SmartPlaylistMaxItems *int `json:"smart_playlist_max_items"`
		Limits                *struct {
			MaxItems      int   `json:"max_items"`
			Default       int   `json:"default"`
			SearchMaxHits int64 `json:"search_max_hits"`
			Max           int   `json:"max"`
		} `json:"smart_playlist_limits"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.TrashRetentionDays != 7 || got.SmartPlaylistMaxItems == nil || *got.SmartPlaylistMaxItems != 3000 {
		t.Fatalf("settings = %s", w.Body.String())
	}
	if got.Limits == nil || got.Limits.MaxItems != 3000 || got.Limits.Default != 1000 || got.Limits.SearchMaxHits != 100000 || got.Limits.Max != 100000 {
		t.Fatalf("limits = %s", w.Body.String())
	}
}

func TestUpdateAppSettings_SmartPlaylistMaxItems(t *testing.T) {
	current := func() *data.AppSettingsRecord {
		v := 2000
		return &data.AppSettingsRecord{ID: 1, TrashRetentionDays: 7, ServeOGMetadata: true, TranscodingEnabled: true, SmartPlaylistMaxItems: &v}
	}
	tests := []struct {
		name string
		body map[string]any
		want *int // the saved cap
	}{
		{"set", map[string]any{"smart_playlist_max_items": 50000}, ptrInt(50000)},
		{"lower bound", map[string]any{"smart_playlist_max_items": 1}, ptrInt(1)},
		{"upper bound", map[string]any{"smart_playlist_max_items": 100000}, ptrInt(100000)},
		{"null goes back to the default", map[string]any{"smart_playlist_max_items": nil}, nil},
		{"left out keeps it", map[string]any{"serve_og_metadata": false}, ptrInt(2000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockAppSettingsRepository(ctrl)
			repo.EXPECT().Get().Return(current(), nil)
			var saved data.AppSettingsRecord
			repo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(r *data.AppSettingsRecord) error {
				saved = *r
				return nil
			})
			repo.EXPECT().Get().DoAndReturn(func() (*data.AppSettingsRecord, error) {
				out := saved
				return &out, nil
			})
			h := &AdminHandler{AppSettingsRepo: repo}
			w := putAppSettings(appSettingsRouter(h), tt.body)
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
			}
			switch {
			case tt.want == nil && saved.SmartPlaylistMaxItems != nil:
				t.Fatalf("saved cap = %d, want null", *saved.SmartPlaylistMaxItems)
			case tt.want != nil && (saved.SmartPlaylistMaxItems == nil || *saved.SmartPlaylistMaxItems != *tt.want):
				t.Fatalf("saved cap = %v, want %d", saved.SmartPlaylistMaxItems, *tt.want)
			}
			if saved.TrashRetentionDays != 7 || !saved.TranscodingEnabled {
				t.Fatalf("other settings changed: %+v", saved)
			}
		})
	}
}

func TestUpdateAppSettings_RejectsSmartPlaylistMaxItemsOutOfRange(t *testing.T) {
	for _, v := range []int{0, -5, 100001} {
		ctrl := gomock.NewController(t)
		repo := mocks.NewMockAppSettingsRepository(ctrl)
		repo.EXPECT().Get().Return(&data.AppSettingsRecord{ID: 1, TrashRetentionDays: 7}, nil)
		// No Upsert expected
		h := &AdminHandler{AppSettingsRepo: repo}
		w := putAppSettings(appSettingsRouter(h), map[string]any{"smart_playlist_max_items": v})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("cap %d: expected 400, got %d", v, w.Code)
		}
		ctrl.Finish()
	}
}

// stubWatched answers the watched scenes and records the lookups.
type stubWatched struct {
	watched map[uint]bool
	calls   [][]uint
	err     error
}

func (s *stubWatched) GetWatchedBySceneIDs(_ uint, ids []uint) (map[uint]bool, error) {
	s.calls = append(s.calls, ids)
	if s.err != nil {
		return nil, s.err
	}
	out := map[uint]bool{}
	for _, id := range ids {
		if s.watched[id] {
			out[id] = true
		}
	}
	return out, nil
}

func TestWatchedSceneIDs(t *testing.T) {
	detail := &core.PlaylistDetail{Markers: []core.PlaylistMarkerEntry{
		{Scene: core.PlaylistMarkerScene{ID: 7}}, {Scene: core.PlaylistMarkerScene{ID: 3}}, {Scene: core.PlaylistMarkerScene{ID: 7}},
	}}
	lookup := &stubWatched{watched: map[uint]bool{7: true, 3: true, 9: true}}
	got := watchedSceneIDs(lookup, 2, detail)
	if len(got) != 2 || got[0] != 3 || got[1] != 7 {
		t.Fatalf("watched = %v", got)
	}
	// The scenes of the markers once each
	if len(lookup.calls) != 1 || len(lookup.calls[0]) != 2 {
		t.Fatalf("lookups = %v", lookup.calls)
	}

	// Large playlists: bounded lookups
	big := &core.PlaylistDetail{Scenes: make([]core.PlaylistSceneEntry, watchedLookupBatch+10)}
	for i := range big.Scenes {
		big.Scenes[i].Scene.ID = uint(i + 1)
	}
	lookup = &stubWatched{watched: map[uint]bool{1: true, uint(watchedLookupBatch + 5): true}}
	if got := watchedSceneIDs(lookup, 2, big); len(got) != 2 || len(lookup.calls) != 2 || len(lookup.calls[0]) != watchedLookupBatch {
		t.Fatalf("watched = %v, lookups %d", got, len(lookup.calls))
	}

	// Best effort: an error, no lookup or no user give no marks (never null)
	if got := watchedSceneIDs(&stubWatched{err: errors.New("down")}, 2, detail); got == nil || len(got) != 0 {
		t.Fatalf("on error = %v", got)
	}
	if got := watchedSceneIDs(nil, 2, detail); got == nil || len(got) != 0 {
		t.Fatalf("without lookup = %v", got)
	}
	if got := watchedSceneIDs(lookup, 0, detail); len(got) != 0 {
		t.Fatalf("without user = %v", got)
	}
}

func ptrInt(v int) *int { return &v }

func TestUpdateAppSettings_MosaicMaxPerUser(t *testing.T) {
	for _, tt := range []struct {
		value  any
		status int
	}{
		{1000, http.StatusOK}, {0, http.StatusOK}, {nil, http.StatusOK},
		{-1, http.StatusBadRequest}, {core.MaxMosaicsPerUser + 1, http.StatusBadRequest},
	} {
		repo := mocks.NewMockAppSettingsRepository(gomock.NewController(t))
		repo.EXPECT().Get().Return(&data.AppSettingsRecord{ID: 1, TrashRetentionDays: 7}, nil).AnyTimes()
		if tt.status == http.StatusOK {
			repo.EXPECT().Upsert(gomock.Any()).DoAndReturn(func(r *data.AppSettingsRecord) error {
				if want, ok := tt.value.(int); ok != (r.MosaicMaxPerUser != nil) || (ok && *r.MosaicMaxPerUser != want) {
					t.Errorf("saved limit = %v, want %v", r.MosaicMaxPerUser, tt.value)
				}
				return nil
			})
		}
		w := putAppSettings(appSettingsRouter(&AdminHandler{AppSettingsRepo: repo}), map[string]any{"mosaic_max_per_user": tt.value})
		if w.Code != tt.status {
			t.Errorf("%v: status = %d, want %d", tt.value, w.Code, tt.status)
		}
	}
}
