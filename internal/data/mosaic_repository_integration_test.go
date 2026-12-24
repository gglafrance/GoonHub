package data

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Integration test of the saved mosaics (docs/MOSAIC.md), on the disposable import test
// database (GOONHUB_TEST_IMPORT_POSTGRES_DSN): create with the per-user limit (also under
// concurrent creations), JSON tiles round trip, Mutate (version, stop, errors, owner scope),
// recency order and Touch, deletion, and the playability lookups (trashed scenes, markers no
// longer shared).
func TestMosaicRepository(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewMosaicRepository(db)
	suffix := uuid.NewString()[:8]
	userID := f.user.ID
	t.Cleanup(func() { db.Where("user_id = ?", userID).Delete(&UserMosaic{}) })

	other := User{Username: "mosaic-other-" + suffix, Password: "x", Role: "user"}
	sharer := User{Username: "mosaic-sharer-" + suffix, Password: "x", Role: "user", ShareMarkers: true}
	for _, u := range []*User{&other, &sharer} {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	t.Cleanup(func() { db.Delete(&other); db.Delete(&sharer) })

	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	newScene := func(name string, duration int) *Scene {
		s := &Scene{Title: name, StoredPath: base + name + ".mp4", Duration: duration, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
		return s
	}
	a, b := newScene("mos-a", 600), newScene("mos-b", 120)
	own := &UserSceneMarker{UserID: userID, SceneID: a.ID, Timestamp: 10}
	shared := &UserSceneMarker{UserID: sharer.ID, SceneID: b.ID, Timestamp: 20}
	private := &UserSceneMarker{UserID: other.ID, SceneID: a.ID, Timestamp: 30}
	for _, m := range []*UserSceneMarker{own, shared, private} {
		if err := db.Create(m).Error; err != nil {
			t.Fatalf("create marker: %v", err)
		}
	}
	t.Cleanup(func() {
		db.Where("user_id IN ?", []uint{userID, sharer.ID, other.ID}).Delete(&UserSceneMarker{})
	})

	// Create, with the tiles round trip
	first := &UserMosaic{UserID: userID, Name: "First", MasterVolume: 80, FocusIndex: -1, Tiles: MosaicTiles{
		{Kind: MosaicTileScene, SceneID: a.ID, Volume: 100},
		{Kind: MosaicTileRange, SceneID: b.ID, Start: 1.5, End: 9, Volume: 40, Muted: true},
		{Kind: MosaicTileMarker, MarkerID: shared.ID, Volume: 100, Muted: true},
	}}
	if err := repo.Create(first, 3); err != nil {
		t.Fatalf("create: %v", err)
	}
	if first.UUID == uuid.Nil || first.Version != 1 {
		t.Fatalf("created = %+v", first)
	}
	got, err := repo.Get(userID, first.UUID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Tiles) != 3 || got.Tiles[1] != first.Tiles[1] || got.MasterVolume != 80 || got.Name != "First" || got.Layout != MosaicLayoutSmart {
		t.Fatalf("round trip = %+v", got)
	}
	if _, err := repo.Get(other.ID, first.UUID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("another user's mosaic = %v", err)
	}
	empty := &UserMosaic{UserID: userID, Name: "Empty", MasterVolume: 100, FocusIndex: -1}
	if err := repo.Create(empty, 3); err != nil {
		t.Fatalf("create empty: %v", err)
	}
	if got, _ := repo.Get(userID, empty.UUID); got == nil || got.Tiles == nil || len(got.Tiles) != 0 {
		t.Fatalf("empty tiles = %+v", got)
	}

	// The limit holds under concurrent creations: one more fits (3), the others are refused
	var wg sync.WaitGroup
	var mu sync.Mutex
	created, refused := 0, 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := repo.Create(&UserMosaic{UserID: userID, Name: "Race", MasterVolume: 100, FocusIndex: -1}, 3)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				created++
			case errors.Is(err, ErrMosaicLimit):
				refused++
			default:
				t.Errorf("concurrent create: %v", err)
			}
		}()
	}
	wg.Wait()
	if created != 1 || refused != 3 {
		t.Fatalf("concurrent creations: %d created, %d refused", created, refused)
	}

	// Mutate: new version, stop, error, owner scope
	updated, err := repo.Mutate(userID, first.UUID, func(m *UserMosaic) error {
		m.Name = "Renamed"
		m.Tiles = m.Tiles[:2]
		m.FocusIndex = 1
		m.Layout = MosaicLayoutGrid
		return nil
	})
	if err != nil || updated.Version != 2 || updated.Name != "Renamed" || len(updated.Tiles) != 2 {
		t.Fatalf("mutate = %+v %v", updated, err)
	}
	same, err := repo.Mutate(userID, first.UUID, func(m *UserMosaic) error { return ErrMosaicStop })
	if err != nil || same.Version != 2 {
		t.Fatalf("stop = %+v %v", same, err)
	}
	boom := errors.New("boom")
	if _, err := repo.Mutate(userID, first.UUID, func(m *UserMosaic) error { m.Name = "x"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("mutate error = %v", err)
	}
	if got, _ := repo.Get(userID, first.UUID); got.Name != "Renamed" || got.Version != 2 || got.FocusIndex != 1 || got.Layout != MosaicLayoutGrid {
		t.Fatalf("after a failed mutate = %+v", got)
	}
	if _, err := repo.Mutate(other.ID, first.UUID, func(m *UserMosaic) error { return nil }); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("mutate another user's mosaic = %v", err)
	}

	// Concurrent mutations are serialized by the row lock: every version is counted
	var wg2 sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			if _, err := repo.Mutate(userID, first.UUID, func(m *UserMosaic) error {
				m.MasterVolume--
				return nil
			}); err != nil {
				t.Errorf("concurrent mutate: %v", err)
			}
		}()
	}
	wg2.Wait()
	if got, _ := repo.Get(userID, first.UUID); got.Version != 7 || got.MasterVolume != 75 {
		t.Fatalf("after concurrent mutations = version %d, master %d", got.Version, got.MasterVolume)
	}

	// Recency: the last changed first, Touch moves one up
	list, err := repo.List(userID)
	if err != nil || len(list) != 3 || list[0].UUID != first.UUID {
		t.Fatalf("list = %d %v", len(list), err)
	}
	if err := repo.Touch(userID, empty.UUID, time.Now().Add(time.Minute)); err != nil {
		t.Fatalf("touch: %v", err)
	}
	if list, _ := repo.List(userID); list[0].UUID != empty.UUID {
		t.Fatal("touch did not move the mosaic first")
	}
	if err := repo.Touch(other.ID, empty.UUID, time.Now()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("touch another user's mosaic = %v", err)
	}

	// Playability lookups
	durations, err := repo.LiveSceneDurations([]uint{a.ID, b.ID, a.ID, 0})
	if err != nil || durations[a.ID] != 600 || durations[b.ID] != 120 || len(durations) != 2 {
		t.Fatalf("durations = %v %v", durations, err)
	}
	markers, err := repo.VisibleMarkerScenes(userID, []uint{own.ID, shared.ID, private.ID})
	if err != nil || markers[own.ID] != a.ID || markers[shared.ID] != b.ID || len(markers) != 2 {
		t.Fatalf("markers = %v %v", markers, err)
	}
	if err := db.Model(&Scene{}).Where("id = ?", b.ID).Update("trashed_at", time.Now()).Error; err != nil {
		t.Fatalf("trash: %v", err)
	}
	durations, _ = repo.LiveSceneDurations([]uint{a.ID, b.ID})
	markers, _ = repo.VisibleMarkerScenes(userID, []uint{own.ID, shared.ID})
	if _, ok := durations[b.ID]; ok || len(markers) != 1 {
		t.Fatalf("trashed scene: durations %v, markers %v", durations, markers)
	}
	if err := db.Model(&Scene{}).Where("id = ?", b.ID).Update("trashed_at", nil).Error; err != nil {
		t.Fatalf("restore: %v", err)
	}
	if err := db.Model(&User{}).Where("id = ?", sharer.ID).Update("share_markers", false).Error; err != nil {
		t.Fatalf("unshare: %v", err)
	}
	if markers, _ := repo.VisibleMarkerScenes(userID, []uint{shared.ID}); len(markers) != 0 {
		t.Fatalf("marker no longer shared = %v", markers)
	}

	// Delete: own only
	if ok, err := repo.Delete(other.ID, first.UUID); err != nil || ok {
		t.Fatalf("delete another user's mosaic = %v %v", ok, err)
	}
	if ok, err := repo.Delete(userID, first.UUID); err != nil || !ok {
		t.Fatalf("delete = %v %v", ok, err)
	}
	if ok, _ := repo.Delete(userID, first.UUID); ok {
		t.Fatal("deleted twice")
	}
}
