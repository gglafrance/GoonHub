package core

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

// fakeMosaicStore backs the mocked repository's Mutate with an in-memory mosaic, like the
// real one: fn on the locked row, version + 1 unless fn stops.
type fakeMosaicStore struct {
	m *data.UserMosaic
}

func (f *fakeMosaicStore) mutate(userID uint, id uuid.UUID, fn func(m *data.UserMosaic) error) (*data.UserMosaic, error) {
	if f.m == nil || f.m.UserID != userID || f.m.UUID != id {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *f.m
	cp.Tiles = append(data.MosaicTiles{}, f.m.Tiles...)
	if err := fn(&cp); err != nil {
		if errors.Is(err, data.ErrMosaicStop) {
			out := *f.m
			return &out, nil
		}
		return nil, err
	}
	cp.Version++
	f.m = &cp
	out := cp
	return &out, nil
}

type mosaicTestDeps struct {
	repo   *mocks.MockMosaicRepository
	bus    *EventBus
	events <-chan SceneEvent
	store  *fakeMosaicStore
}

func newMosaicTestService(t *testing.T, maxPerUser int) (*MosaicService, mosaicTestDeps) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockMosaicRepository(ctrl)
	bus := NewEventBus(zap.NewNop())
	_, events := bus.SubscribeUser(7)
	store := &fakeMosaicStore{}
	repo.EXPECT().Mutate(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(store.mutate).AnyTimes()
	repo.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(userID uint, id uuid.UUID) (*data.UserMosaic, error) {
		if store.m == nil || store.m.UserID != userID || store.m.UUID != id {
			return nil, gorm.ErrRecordNotFound
		}
		out := *store.m
		return &out, nil
	}).AnyTimes()
	return NewMosaicService(repo, bus, maxPerUser, zap.NewNop()), mosaicTestDeps{repo: repo, bus: bus, events: events, store: store}
}

func (d mosaicTestDeps) seed(tiles ...data.MosaicTile) *data.UserMosaic {
	d.store.m = &data.UserMosaic{
		ID: 1, UUID: uuid.New(), UserID: 7, Name: "Mine", Tiles: tiles,
		MasterVolume: 100, FocusIndex: -1, Version: 3, LastUsedAt: time.Now(),
	}
	return d.store.m
}

// everything is playable: scenes of 600 s, markers on scene 50
func (d mosaicTestDeps) allPlayable() {
	d.repo.EXPECT().LiveSceneDurations(gomock.Any()).DoAndReturn(func(ids []uint) (map[uint]int, error) {
		out := map[uint]int{}
		for _, id := range ids {
			out[id] = 600
		}
		return out, nil
	}).AnyTimes()
	d.repo.EXPECT().VisibleMarkerScenes(gomock.Any(), gomock.Any()).DoAndReturn(func(_ uint, ids []uint) (map[uint]uint, error) {
		out := map[uint]uint{}
		for _, id := range ids {
			out[id] = 50
		}
		return out, nil
	}).AnyTimes()
}

func nextMosaicEvent(t *testing.T, events <-chan SceneEvent) SceneEvent {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(time.Second):
		t.Fatal("no mosaic event")
	}
	return SceneEvent{}
}

func noMosaicEvent(t *testing.T, events <-chan SceneEvent) {
	t.Helper()
	select {
	case e := <-events:
		t.Fatalf("unexpected event %+v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

func intp(v int) *int { return &v }

func TestMosaicTileKey(t *testing.T) {
	cases := []struct {
		tile data.MosaicTile
		want string
	}{
		{data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 12}, "s12"},
		{data.MosaicTile{Kind: data.MosaicTileMarker, MarkerID: 56}, "m56"},
		{data.MosaicTile{Kind: data.MosaicTileRange, SceneID: 34, Start: 30, End: 60}, "r34@30-60"},
		{data.MosaicTile{Kind: data.MosaicTileRange, SceneID: 34, Start: 1.25, End: 2.5}, "r34@1.3-2.5"},
	}
	for _, c := range cases {
		if got := MosaicTileKey(c.tile); got != c.want {
			t.Fatalf("key of %+v = %q, want %q", c.tile, got, c.want)
		}
	}
}

func TestMosaicNormalizeTile_Validation(t *testing.T) {
	cases := []struct {
		name string
		in   MosaicTileInput
		ok   bool
	}{
		{"scene", MosaicTileInput{Kind: "scene", SceneID: 1}, true},
		{"scene without id", MosaicTileInput{Kind: "scene"}, false},
		{"marker", MosaicTileInput{Kind: "marker", MarkerID: 1}, true},
		{"marker without id", MosaicTileInput{Kind: "marker", SceneID: 1}, false},
		{"range", MosaicTileInput{Kind: "range", SceneID: 1, Start: 1, End: 2}, true},
		{"range reversed", MosaicTileInput{Kind: "range", SceneID: 1, Start: 2, End: 1}, false},
		{"range empty after rounding", MosaicTileInput{Kind: "range", SceneID: 1, Start: 1.01, End: 1.04}, false},
		{"range negative", MosaicTileInput{Kind: "range", SceneID: 1, Start: -1, End: 2}, false},
		{"unknown kind", MosaicTileInput{Kind: "playlist", SceneID: 1}, false},
		{"volume 0", MosaicTileInput{Kind: "scene", SceneID: 1, Volume: intp(0)}, true},
		{"volume 100", MosaicTileInput{Kind: "scene", SceneID: 1, Volume: intp(100)}, true},
		{"volume 101", MosaicTileInput{Kind: "scene", SceneID: 1, Volume: intp(101)}, false},
		{"volume -1", MosaicTileInput{Kind: "scene", SceneID: 1, Volume: intp(-1)}, false},
	}
	for _, c := range cases {
		_, err := normalizeTile(c.in, 0)
		if (err == nil) != c.ok {
			t.Fatalf("%s: err = %v", c.name, err)
		}
		if err != nil && !apperrors.IsValidation(err) {
			t.Fatalf("%s: not a validation error: %v", c.name, err)
		}
	}
	// Default sound: only the first tile is heard
	first, _ := normalizeTile(MosaicTileInput{Kind: "scene", SceneID: 1}, 0)
	second, _ := normalizeTile(MosaicTileInput{Kind: "scene", SceneID: 2}, 1)
	if first.Muted || !second.Muted || first.Volume != 100 {
		t.Fatalf("default sound = %+v %+v", first, second)
	}
}

func TestMosaicCreate_DefaultsDedupAndEvent(t *testing.T) {
	svc, deps := newMosaicTestService(t, 20)
	deps.allPlayable()
	deps.repo.EXPECT().List(uint(7)).Return([]data.UserMosaic{{Name: "Mosaic 1"}}, nil)
	deps.repo.EXPECT().Create(gomock.Any(), 20).DoAndReturn(func(m *data.UserMosaic, _ int) error {
		m.UUID = uuid.New()
		m.Version = 1
		return nil
	})
	view, err := svc.Create(7, MosaicCreateInput{Tiles: []MosaicTileInput{
		{Kind: "scene", SceneID: 1},
		{Kind: "scene", SceneID: 1},
		{Kind: "marker", MarkerID: 9},
	}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if view.Name != "Mosaic 2" || len(view.Tiles) != 2 || view.FocusIndex != -1 || view.MasterVolume != 100 {
		t.Fatalf("created = %+v", view.UserMosaic)
	}
	if view.Tiles[0].Muted || !view.Tiles[1].Muted {
		t.Fatalf("sound = %+v", view.Tiles)
	}
	if view.PreviewSceneIDs[0] != 1 || view.PreviewSceneIDs[1] != 50 {
		t.Fatalf("previews = %v", view.PreviewSceneIDs)
	}
	e := nextMosaicEvent(t, deps.events)
	if e.Type != MosaicChangedEvent || e.Data.(map[string]any)["what"] != MosaicChangeCreated {
		t.Fatalf("event = %+v", e)
	}
}

func TestMosaicCreate_LimitAndFull(t *testing.T) {
	svc, deps := newMosaicTestService(t, 2)
	deps.allPlayable()
	deps.repo.EXPECT().Create(gomock.Any(), 2).Return(data.ErrMosaicLimit)
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x"}); !errors.Is(err, apperrors.ErrMosaicLimit) {
		t.Fatalf("over the limit = %v", err)
	}
	var tiles []MosaicTileInput
	for i := 1; i <= MosaicMaxTiles+1; i++ {
		tiles = append(tiles, MosaicTileInput{Kind: "scene", SceneID: uint(i)})
	}
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Tiles: tiles}); !errors.Is(err, apperrors.ErrMosaicFull) {
		t.Fatalf("10 tiles = %v", err)
	}
	if _, err := svc.Create(7, MosaicCreateInput{Name: strings.Repeat("a", 101)}); !apperrors.IsValidation(err) {
		t.Fatalf("long name = %v", err)
	}
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", FocusIndex: intp(0)}); !apperrors.IsValidation(err) {
		t.Fatalf("focus without tiles = %v", err)
	}
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", MasterVolume: intp(120)}); !apperrors.IsValidation(err) {
		t.Fatalf("master 120 = %v", err)
	}
}

func TestMosaicCreate_Visibility(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.repo.EXPECT().LiveSceneDurations([]uint{3}).Return(map[uint]int{}, nil)
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Tiles: []MosaicTileInput{{Kind: "scene", SceneID: 3}}}); !errors.Is(err, apperrors.ErrMosaicSceneNotFound) {
		t.Fatalf("trashed scene = %v", err)
	}
	deps.repo.EXPECT().VisibleMarkerScenes(uint(7), []uint{4}).Return(map[uint]uint{}, nil)
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Tiles: []MosaicTileInput{{Kind: "marker", MarkerID: 4}}}); !errors.Is(err, apperrors.ErrMosaicMarkerNotFound) {
		t.Fatalf("private marker = %v", err)
	}
	// A range past the end of its scene
	deps.repo.EXPECT().LiveSceneDurations([]uint{5}).Return(map[uint]int{5: 100}, nil).AnyTimes()
	for _, r := range [][2]float64{{100, 110}, {50, 102}} {
		_, err := svc.Create(7, MosaicCreateInput{Name: "x", Tiles: []MosaicTileInput{{Kind: "range", SceneID: 5, Start: r[0], End: r[1]}}})
		if !apperrors.IsValidation(err) {
			t.Fatalf("range %v = %v", r, err)
		}
	}
	// Up to one second past the stored duration is accepted (rounded durations)
	deps.repo.EXPECT().Create(gomock.Any(), 0).Return(nil)
	deps.repo.EXPECT().VisibleMarkerScenes(uint(7), gomock.Any()).Return(map[uint]uint{}, nil)
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Tiles: []MosaicTileInput{{Kind: "range", SceneID: 5, Start: 90, End: 100.8}}}); err != nil {
		t.Fatalf("range at the end = %v", err)
	}
}

func TestMosaicUpdate_VersionConflict(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	m := deps.seed(data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 1, Volume: 100})
	name := "Renamed"
	if _, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 2, Name: &name}); !errors.Is(err, apperrors.ErrMosaicVersionConflict) {
		t.Fatalf("old version = %v", err)
	}
	if _, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{Name: &name}); !apperrors.IsValidation(err) {
		t.Fatalf("no version = %v", err)
	}
	noMosaicEvent(t, deps.events)
	if deps.store.m.Name != "Mine" {
		t.Fatal("a refused update changed the mosaic")
	}
}

func TestMosaicUpdate_TilesAndKeptTiles(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	// Scene 1 was trashed since it was added: the mosaic can still be saved with it
	m := deps.seed(
		data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 1, Volume: 100},
		data.MosaicTile{Kind: data.MosaicTileMarker, MarkerID: 2, Volume: 100, Muted: true},
	)
	// Only the new tile (scene 3) is checked; the previews then read every tile
	deps.repo.EXPECT().LiveSceneDurations([]uint{3}).Return(map[uint]int{3: 50}, nil)
	deps.repo.EXPECT().LiveSceneDurations(gomock.Any()).Return(map[uint]int{3: 50}, nil)
	deps.repo.EXPECT().VisibleMarkerScenes(uint(7), gomock.Any()).Return(map[uint]uint{2: 8}, nil)
	tiles := []MosaicTileInput{
		{Kind: "marker", MarkerID: 2, Volume: intp(40), Muted: new(bool)},
		{Kind: "scene", SceneID: 1},
		{Kind: "scene", SceneID: 3},
	}
	view, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 3, Tiles: &tiles, FocusIndex: intp(2), MasterVolume: intp(70)})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if view.Version != 4 || len(view.Tiles) != 3 || view.Tiles[0].Volume != 40 || view.Tiles[0].Muted || view.FocusIndex != 2 || view.MasterVolume != 70 {
		t.Fatalf("updated = %+v", view.UserMosaic)
	}
	if view.PreviewSceneIDs[0] != 8 || view.PreviewSceneIDs[1] != 0 || view.PreviewSceneIDs[2] != 3 {
		t.Fatalf("previews = %v", view.PreviewSceneIDs)
	}
	if e := nextMosaicEvent(t, deps.events); e.Data.(map[string]any)["version"] != int64(4) {
		t.Fatalf("event = %+v", e)
	}
}

func TestMosaicUpdate_NoChangeKeepsVersion(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	m := deps.seed()
	name := " Mine "
	view, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 3, Name: &name})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if view.Version != 3 {
		t.Fatalf("version = %d", view.Version)
	}
	noMosaicEvent(t, deps.events)
	empty := "  "
	if _, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 3, Name: &empty}); !apperrors.IsValidation(err) {
		t.Fatalf("empty name = %v", err)
	}
	if _, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 3, FocusIndex: intp(0)}); !apperrors.IsValidation(err) {
		t.Fatalf("focus out of the tiles = %v", err)
	}
}

func TestMosaicAddTiles(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	m := deps.seed(data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 1, Volume: 100})
	res, err := svc.AddTiles(7, m.UUID.String(), []MosaicTileInput{
		{Kind: "scene", SceneID: 1},
		{Kind: "range", SceneID: 1, Start: 10, End: 20},
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if res.Added != 1 || res.Skipped != 1 || len(res.Mosaic.Tiles) != 2 || !res.Mosaic.Tiles[1].Muted || res.Mosaic.Version != 4 {
		t.Fatalf("add = %+v %+v", res, res.Mosaic.UserMosaic)
	}
	nextMosaicEvent(t, deps.events)

	// Nothing new: no version, no event, last use updated
	deps.repo.EXPECT().Touch(uint(7), m.UUID, gomock.Any()).Return(nil)
	res, err = svc.AddTiles(7, m.UUID.String(), []MosaicTileInput{{Kind: "scene", SceneID: 1}})
	if err != nil || res.Added != 0 || res.Mosaic.Version != 4 {
		t.Fatalf("add again = %+v %v", res, err)
	}
	noMosaicEvent(t, deps.events)
}

func TestMosaicAddTiles_Full(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	var tiles []data.MosaicTile
	for i := 1; i <= MosaicMaxTiles; i++ {
		tiles = append(tiles, data.MosaicTile{Kind: data.MosaicTileScene, SceneID: uint(i), Volume: 100})
	}
	m := deps.seed(tiles...)
	if _, err := svc.AddTiles(7, m.UUID.String(), []MosaicTileInput{{Kind: "scene", SceneID: 99}}); !errors.Is(err, apperrors.ErrMosaicFull) {
		t.Fatalf("add to a full mosaic = %v", err)
	}
	if len(deps.store.m.Tiles) != MosaicMaxTiles || deps.store.m.Version != 3 {
		t.Fatal("a refused add changed the mosaic")
	}
	if _, err := svc.AddTiles(7, m.UUID.String(), nil); !errors.Is(err, apperrors.ErrMosaicEmptyRequest) {
		t.Fatalf("empty add = %v", err)
	}
}

func TestMosaicAddTiles_OtherUser(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	m := deps.seed()
	if _, err := svc.AddTiles(8, m.UUID.String(), []MosaicTileInput{{Kind: "scene", SceneID: 1}}); !errors.Is(err, apperrors.ErrMosaicNotFound) {
		t.Fatalf("another user's mosaic = %v", err)
	}
	if _, err := svc.Get(7, "not-a-uuid"); !errors.Is(err, apperrors.ErrMosaicNotFound) {
		t.Fatalf("bad uuid = %v", err)
	}
}

func TestMosaicRemoveTiles_KeepsFocus(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	m := deps.seed(
		data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 1, Volume: 100},
		data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 2, Volume: 100},
		data.MosaicTile{Kind: data.MosaicTileMarker, MarkerID: 3, Volume: 100},
	)
	deps.store.m.FocusIndex = 2
	view, err := svc.RemoveTiles(7, m.UUID.String(), []string{"s1", "s99"})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(view.Tiles) != 2 || view.FocusIndex != 1 {
		t.Fatalf("removed = %+v", view.UserMosaic)
	}
	nextMosaicEvent(t, deps.events)
	view, err = svc.RemoveTiles(7, m.UUID.String(), []string{"m3"})
	if err != nil || view.FocusIndex != -1 {
		t.Fatalf("remove the focused tile = %+v %v", view, err)
	}
}

func TestMosaicDuplicateAndDelete(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	m := deps.seed(data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 1, Volume: 100})
	deps.repo.EXPECT().Create(gomock.Any(), 0).DoAndReturn(func(c *data.UserMosaic, _ int) error {
		if c.Name != "Mine (copy)" || len(c.Tiles) != 1 || c.UserID != 7 {
			t.Fatalf("copy = %+v", c)
		}
		c.UUID = uuid.New()
		c.Version = 1
		return nil
	})
	if _, err := svc.Duplicate(7, m.UUID.String(), ""); err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	nextMosaicEvent(t, deps.events)

	deps.repo.EXPECT().Delete(uint(7), m.UUID).Return(true, nil)
	if err := svc.Delete(7, m.UUID.String()); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if e := nextMosaicEvent(t, deps.events); e.Data.(map[string]any)["what"] != MosaicChangeDeleted {
		t.Fatalf("event = %+v", e)
	}
	deps.repo.EXPECT().Delete(uint(7), m.UUID).Return(false, nil)
	if err := svc.Delete(7, m.UUID.String()); !errors.Is(err, apperrors.ErrMosaicNotFound) {
		t.Fatalf("delete again = %v", err)
	}
}

func TestMosaicCopyName(t *testing.T) {
	got := copyName(strings.Repeat("a", mosaicNameMax))
	if len([]rune(got)) != mosaicNameMax || !strings.HasSuffix(got, " (copy)") {
		t.Fatalf("copy name = %q (%d)", got, len([]rune(got)))
	}
	if got := copyName("Mine"); got != "Mine (copy)" {
		t.Fatalf("copy name = %q", got)
	}
}

func TestMosaicLayout(t *testing.T) {
	svc, deps := newMosaicTestService(t, 0)
	deps.allPlayable()
	deps.repo.EXPECT().Create(gomock.Any(), 0).DoAndReturn(func(m *data.UserMosaic, _ int) error {
		if m.Layout != data.MosaicLayoutGrid {
			t.Fatalf("created layout = %q", m.Layout)
		}
		m.UUID = uuid.New()
		return nil
	})
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Layout: "grid"}); err != nil {
		t.Fatalf("create grid: %v", err)
	}
	if _, err := svc.Create(7, MosaicCreateInput{Name: "x", Layout: "spiral"}); !apperrors.IsValidation(err) {
		t.Fatalf("unknown layout = %v", err)
	}
	if l, err := normalizeLayout(""); err != nil || l != data.MosaicLayoutSmart {
		t.Fatalf("default layout = %q %v", l, err)
	}

	m := deps.seed()
	deps.store.m.Layout = data.MosaicLayoutSmart
	grid := "grid"
	view, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 3, Layout: &grid})
	if err != nil || view.Layout != data.MosaicLayoutGrid || view.Version != 4 {
		t.Fatalf("switch to grid = %+v %v", view, err)
	}
	nextMosaicEvent(t, deps.events)
	bad := "x"
	if _, err := svc.Update(7, m.UUID.String(), MosaicUpdateInput{ExpectedVersion: 4, Layout: &bad}); !apperrors.IsValidation(err) {
		t.Fatalf("bad layout = %v", err)
	}
}

type stubMosaicSettings struct {
	max *int
	err error
}

func (s stubMosaicSettings) Get() (*data.AppSettingsRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &data.AppSettingsRecord{ID: 1, MosaicMaxPerUser: s.max}, nil
}

func TestMosaicLimits(t *testing.T) {
	tests := []struct {
		name     string
		settings MosaicSettings
		want     int
	}{
		{"config value without settings", nil, 20},
		{"config value while the setting is empty", stubMosaicSettings{}, 20},
		{"setting", stubMosaicSettings{max: intPtr(1000)}, 1000},
		{"setting without limit", stubMosaicSettings{max: intPtr(0)}, 0},
		{"setting above the bound", stubMosaicSettings{max: intPtr(MaxMosaicsPerUser + 1)}, MaxMosaicsPerUser},
		{"settings unreadable", stubMosaicSettings{err: errors.New("down")}, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newMosaicTestService(t, 20)
			if tt.settings != nil {
				svc.SetAppSettings(tt.settings)
			}
			if got := svc.MaxPerUser(); got != tt.want {
				t.Fatalf("MaxPerUser = %d, want %d", got, tt.want)
			}
			if got := svc.Limits().Default; got != 20 {
				t.Fatalf("Default = %d, want 20", got)
			}
		})
	}
}
