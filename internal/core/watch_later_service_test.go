package core

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
)

type watchLaterTestDeps struct {
	repo     *mocks.MockWatchLaterRepository
	scenes   *mocks.MockSceneRepository
	settings *mocks.MockUserSettingsRepository
	bus      *EventBus
}

func newWatchLaterTestService(t *testing.T, maxItems int) (*WatchLaterService, watchLaterTestDeps) {
	t.Helper()
	ctrl := gomock.NewController(t)
	deps := watchLaterTestDeps{
		repo:     mocks.NewMockWatchLaterRepository(ctrl),
		scenes:   mocks.NewMockSceneRepository(ctrl),
		settings: mocks.NewMockUserSettingsRepository(ctrl),
		bus:      NewEventBus(zap.NewNop()),
	}
	svc := NewWatchLaterService(deps.repo, deps.scenes, deps.settings, deps.bus, maxItems, zap.NewNop())
	return svc, deps
}

// changedEvents counts the watch_later:changed events received by the user's stream.
func changedEvents(t *testing.T, events <-chan SceneEvent) int {
	t.Helper()
	n := 0
	for {
		select {
		case e := <-events:
			if e.Type == WatchLaterChangedEvent {
				n++
			}
		case <-time.After(20 * time.Millisecond):
			return n
		}
	}
}

func TestWatchLaterAdd_Validation(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 0)
	if _, err := svc.Add(1, nil, []uint{0}, ""); !errors.Is(err, apperrors.ErrWatchLaterEmptyRequest) {
		t.Fatalf("empty request: %v", err)
	}
	if _, err := svc.Add(1, []uint{1}, nil, "middle"); !apperrors.IsValidation(err) {
		t.Fatalf("bad position: %v", err)
	}
	many := make([]uint, watchLaterMaxPerRequest+1)
	for i := range many {
		many[i] = uint(i + 1)
	}
	if _, err := svc.Add(1, many, nil, ""); !errors.Is(err, apperrors.ErrWatchLaterTooMany) {
		t.Fatalf("too many: %v", err)
	}

	// A trashed or unknown scene fails the whole request
	deps.repo.EXPECT().FilterLiveSceneIDs([]uint{4, 5}).Return([]uint{4}, nil)
	if _, err := svc.Add(1, []uint{4, 5, 4}, nil, "bottom"); !errors.Is(err, apperrors.ErrWatchLaterSceneNotFound) {
		t.Fatalf("hidden scene: %v", err)
	}
	// A marker the user does not see answers like an unknown one
	deps.repo.EXPECT().FilterVisibleMarkerIDs(uint(1), []uint{9}).Return([]uint{}, nil)
	if _, err := svc.Add(1, nil, []uint{9}, "top"); !errors.Is(err, apperrors.ErrWatchLaterMarkerNotFound) {
		t.Fatalf("hidden marker: %v", err)
	}
}

func TestWatchLaterAdd_PositionAndResult(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 50)
	_, events := deps.bus.SubscribeUser(1)

	// No position: the user's setting (top)
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(&data.UserSettings{WatchLaterAddPosition: WatchLaterAddTop}, nil)
	deps.repo.EXPECT().FilterLiveSceneIDs([]uint{3, 2}).Return([]uint{3, 2}, nil)
	deps.repo.EXPECT().FilterVisibleMarkerIDs(uint(1), []uint{7}).Return([]uint{7}, nil)
	deps.repo.EXPECT().Add(uint(1), []data.WatchLaterRef{{SceneID: 3}, {SceneID: 2}, {MarkerID: 7}}, true, 50).Return(2, nil)
	got, err := svc.Add(1, []uint{3, 2}, []uint{7}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed != 2 || got.Skipped != 1 {
		t.Fatalf("result = %+v", got)
	}
	if n := changedEvents(t, events); n != 1 {
		t.Fatalf("events = %d", n)
	}

	// No settings row: bottom
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)
	deps.repo.EXPECT().FilterLiveSceneIDs([]uint{3}).Return([]uint{3}, nil)
	deps.repo.EXPECT().Add(uint(1), []data.WatchLaterRef{{SceneID: 3}}, false, 50).Return(0, data.ErrWatchLaterFull)
	if _, err := svc.Add(1, []uint{3}, nil, ""); !errors.Is(err, apperrors.ErrWatchLaterFull) {
		t.Fatalf("full queue: %v", err)
	}
}

func TestWatchLaterRemove(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 0)
	_, events := deps.bus.SubscribeUser(1)
	deps.repo.EXPECT().Remove(uint(1), []data.WatchLaterRef{{SceneID: 2}, {MarkerID: 5}}).Return(int64(1), nil)
	got, err := svc.Remove(1, []uint{2, 2}, []uint{5})
	if err != nil || got.Changed != 1 || got.Skipped != 1 {
		t.Fatalf("remove = %+v, %v", got, err)
	}
	// Nothing removed: no event
	deps.repo.EXPECT().RemoveItems(uint(1), []uint{8}).Return(int64(0), nil)
	if got, err := svc.RemoveItems(1, []uint{8}); err != nil || got.Changed != 0 {
		t.Fatalf("remove items = %+v, %v", got, err)
	}
	if n := changedEvents(t, events); n != 1 {
		t.Fatalf("events = %d", n)
	}
	if _, err := svc.RemoveItems(1, nil); !errors.Is(err, apperrors.ErrWatchLaterEmptyRequest) {
		t.Fatalf("empty items: %v", err)
	}
}

func TestWatchLaterReorderAndClear(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 10)
	if err := svc.Reorder(1, nil); !errors.Is(err, apperrors.ErrWatchLaterEmptyRequest) {
		t.Fatalf("empty reorder: %v", err)
	}
	deps.repo.EXPECT().Reorder(uint(1), []uint{3, 1, 2}).Return(nil)
	if err := svc.Reorder(1, []uint{3, 1, 3, 2}); err != nil {
		t.Fatal(err)
	}
	deps.repo.EXPECT().ClearWatched(uint(1)).Return(int64(2), nil)
	if n, err := svc.Clear(1, true); err != nil || n != 2 {
		t.Fatalf("clear watched = %d, %v", n, err)
	}
	deps.repo.EXPECT().Clear(uint(1)).Return(int64(5), nil)
	if n, err := svc.Clear(1, false); err != nil || n != 5 {
		t.Fatalf("clear = %d, %v", n, err)
	}
}

func TestWatchLaterCompleted_FollowsTheSetting(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 0)
	_, events := deps.bus.SubscribeUser(1)

	// Default (no settings row): removed
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(nil, gorm.ErrRecordNotFound)
	deps.repo.EXPECT().Remove(uint(1), []data.WatchLaterRef{{SceneID: 4}}).Return(int64(1), nil)
	if err := svc.SceneCompleted(1, 4); err != nil {
		t.Fatal(err)
	}
	// Auto remove off: marked watched
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(&data.UserSettings{WatchLaterAutoRemove: false}, nil)
	deps.repo.EXPECT().MarkWatched(uint(1), data.WatchLaterRef{MarkerID: 6}, gomock.Any()).Return(int64(1), nil)
	if err := svc.MarkerCompleted(1, 6); err != nil {
		t.Fatal(err)
	}
	// Not queued: nothing changes, no event
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(&data.UserSettings{WatchLaterAutoRemove: true}, nil)
	deps.repo.EXPECT().Remove(uint(1), []data.WatchLaterRef{{SceneID: 9}}).Return(int64(0), nil)
	svc.OnSceneCompleted(1, 9)
	if n := changedEvents(t, events); n != 2 {
		t.Fatalf("events = %d", n)
	}
	// A failure is only logged by OnSceneCompleted
	deps.settings.EXPECT().GetByUserID(uint(1)).Return(nil, errors.New("db down"))
	svc.OnSceneCompleted(1, 4)
}

func TestWatchLaterList(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 0)
	markerID, owner, ts := uint(11), uint(2), 30
	updated := time.UnixMilli(1700000000000)
	deps.repo.EXPECT().List(uint(1), true).Return([]data.WatchLaterRow{
		{ID: 1, Position: 0, SceneID: 5},
		{ID: 2, Position: 1, SceneID: 6, MarkerID: &markerID, MarkerUserID: &owner, Timestamp: &ts, Label: "Intro", ThumbnailPath: "x.webp", MarkerUpdatedAt: &updated},
		{ID: 3, Position: 2, SceneID: 7},
	}, nil)
	// Scene 7 was trashed between the two reads
	deps.scenes.EXPECT().GetByIDs([]uint{5, 6, 7}).Return([]data.Scene{{ID: 5}, {ID: 6}}, nil)
	entries, err := svc.List(1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Kind != WatchLaterKindScene || entries[0].Marker != nil {
		t.Fatalf("scene entry = %+v", entries[0])
	}
	m := entries[1].Marker
	if entries[1].Kind != WatchLaterKindMarker || m == nil || m.ID != 11 || m.UserID != 2 || m.Timestamp != 30 ||
		!m.HasThumbnail || m.ThumbnailVersion != 1700000000000 || entries[1].Scene.ID != 6 {
		t.Fatalf("marker entry = %+v / %+v", entries[1], m)
	}

	deps.repo.EXPECT().List(uint(1), false).Return(nil, nil)
	if entries, err := svc.List(1, false); err != nil || len(entries) != 0 || entries == nil {
		t.Fatalf("empty = %#v, %v", entries, err)
	}
}

func TestWatchLaterRefs(t *testing.T) {
	svc, deps := newWatchLaterTestService(t, 0)
	deps.repo.EXPECT().Refs(uint(1), false).Return([]uint{3, 4}, []uint{}, nil)
	refs, err := svc.Refs(1, false)
	if err != nil || refs.Count != 2 || len(refs.SceneIDs) != 2 {
		t.Fatalf("refs = %+v, %v", refs, err)
	}
}

func TestWatchLaterWidgetScenes(t *testing.T) {
	m, ts := uint(1), 42
	watched := time.Now()
	rows := []data.WatchLaterRow{
		{SceneID: 3, WatchedAt: &watched},
		{SceneID: 4, MarkerID: &m, Timestamp: &ts},
		{SceneID: 4},
		{SceneID: 5},
		{SceneID: 6},
	}
	payload, ids := watchLaterWidgetScenes(rows, true, 2)
	if payload.Total != 4 || payload.Markers != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if f := payload.First; f == nil || f.Pos != 1 || f.SceneID != 4 || f.Start == nil || *f.Start != 42 {
		t.Fatalf("first = %+v", payload.First)
	}
	if len(ids) != 2 || ids[0] != 4 || ids[1] != 5 {
		t.Fatalf("ids = %v", ids)
	}
	payload, ids = watchLaterWidgetScenes(rows, false, 12)
	if payload.Total != 5 || payload.First.Pos != 0 || payload.First.Start != nil || len(ids) != 4 {
		t.Fatalf("with watched: %+v %v", payload, ids)
	}
	if payload, ids := watchLaterWidgetScenes(nil, true, 12); payload.First != nil || len(ids) != 0 {
		t.Fatalf("empty: %+v %v", payload, ids)
	}
}

func TestWatchLaterSettingsOptions(t *testing.T) {
	s := defaultUserSettings(1)
	if !s.WatchLaterAutoRemove || s.WatchLaterAddPosition != WatchLaterAddBottom {
		t.Fatalf("defaults = %v %q", s.WatchLaterAutoRemove, s.WatchLaterAddPosition)
	}
	off := false
	top := WatchLaterAddTop
	if err := WithWatchLaterAutoRemove(&off)(s); err != nil || s.WatchLaterAutoRemove {
		t.Fatalf("auto remove: %v", err)
	}
	if err := WithWatchLaterAddPosition(&top)(s); err != nil || s.WatchLaterAddPosition != "top" {
		t.Fatalf("add position: %v", err)
	}
	bad := "middle"
	if err := WithWatchLaterAddPosition(&bad)(s); err == nil {
		t.Fatal("invalid position accepted")
	}
	if err := WithWatchLaterAddPosition(nil)(s); err != nil || s.WatchLaterAddPosition != "top" {
		t.Fatal("nil must keep the value")
	}
}
