package data

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

func tvTestScenes(t *testing.T, db *gorm.DB, f *importFixture, durations ...int) []Scene {
	t.Helper()
	base := "/import-test/" + f.user.Username[len("import-test-"):] + "/"
	scenes := make([]Scene, len(durations))
	for i, d := range durations {
		scenes[i] = Scene{Title: "tv " + string(rune('a'+i)), StoredPath: base + "tv-" + string(rune('a'+i)) + ".mp4", Duration: d, Width: 1080, Height: 1920,
			ThumbnailPath: "x.webp", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := db.Create(&scenes[i]).Error; err != nil {
			t.Fatalf("create scene: %v", err)
		}
	}
	return scenes
}

func tvTestChannel(t *testing.T, repo *TVRepositoryImpl, name string) *TVChannel {
	t.Helper()
	ch := &TVChannel{Name: name, Enabled: true, Audience: TVAudienceEveryone, Seed: 1}
	if err := repo.CreateChannel(ch, 100, 1); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	t.Cleanup(func() { _, _ = repo.DeleteChannel(ch.ID) })
	return ch
}

// Channels: round trip of the JSON columns, numbers (first free, taken), limit under concurrent
// creations, versions, order and renumbering, roles, logo, personal channels apart.
func TestTVRepository_Channels(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewTVRepository(db)
	db.Exec("DELETE FROM tv_channels")
	t.Cleanup(func() { db.Exec("DELETE FROM tv_channels") })

	short, repeat := "skip", 5
	first := &TVChannel{Name: "First", Enabled: true, Audience: TVAudienceRoles, Roles: []string{"user", "admin"}, Seed: 42, Color: "#112233",
		Rules:   TVRules{Filters: Filters{Query: "beach", SelectedTags: []string{"x"}}, MinYear: 2000, Orientation: "portrait", Order: "random"},
		Slots:   TVSlots{{Name: "Night", Days: []int{0, 6}, Start: "22:00", End: "06:00", Rules: TVRules{Order: "newest"}}},
		Options: TVChannelOptions{ShortMode: &short, RepeatHours: &repeat}, CreatedBy: &f.user.ID}
	if err := repo.CreateChannel(first, 5, 1); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.GetChannel(first.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Number != 1 || got.Position != 1 || got.Version != 1 || !reflect.DeepEqual(got.Rules, first.Rules) || !reflect.DeepEqual(got.Slots, first.Slots) ||
		!reflect.DeepEqual(got.Options, first.Options) || !reflect.DeepEqual(got.Roles, []string{"admin", "user"}) || got.LogoUpdatedAt != nil {
		t.Fatalf("round trip = %+v", got)
	}
	third := &TVChannel{Name: "Third", Number: 3, Audience: TVAudienceEveryone, Seed: 1}
	if err := repo.CreateChannel(third, 5, 1); err != nil {
		t.Fatalf("create with a number: %v", err)
	}
	if err := repo.CreateChannel(&TVChannel{Name: "Again", Number: 3, Audience: TVAudienceEveryone, Seed: 1}, 5, 1); !errors.Is(err, ErrTVNumberTaken) {
		t.Fatalf("number taken = %v", err)
	}
	mine := &TVChannel{Name: "Mine", OwnerUserID: &f.user.ID, Audience: TVAudienceEveryone, Seed: 1}
	if err := repo.CreateChannel(mine, 1, 900); err != nil || mine.Number != 900 {
		t.Fatalf("personal channel = %d, %v", mine.Number, err)
	}

	// Five at most, however many come at once: two exist
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- repo.CreateChannel(&TVChannel{Name: "Many", Audience: TVAudienceEveryone, Seed: 1}, 5, 1)
		}()
	}
	wg.Wait()
	close(errs)
	created := 0
	for err := range errs {
		if err == nil {
			created++
		} else if !errors.Is(err, ErrTVChannelLimit) {
			t.Fatalf("concurrent creation: %v", err)
		}
	}
	list, err := repo.ListChannels(nil)
	if err != nil || created != 3 || len(list) != 5 {
		t.Fatalf("%d created, %d channels, %v", created, len(list), err)
	}

	updated, err := repo.UpdateChannel(first.ID, func(ch *TVChannel) error {
		ch.Name, ch.Audience, ch.Roles, ch.Outdated = "Renamed", TVAudienceEveryone, nil, true
		ch.ChatEnabled = true
		return nil
	})
	if err != nil || updated.Version != 2 {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if _, err := repo.UpdateChannel(first.ID, func(ch *TVChannel) error { ch.Number = 3; return nil }); !errors.Is(err, ErrTVNumberTaken) {
		t.Fatalf("update to a taken number = %v", err)
	}
	if got, _ := repo.GetChannel(first.ID); got.Name != "Renamed" || len(got.Roles) != 0 || !got.Outdated || !got.ChatEnabled || got.ReactionsEnabled || got.Version != 2 {
		t.Fatalf("after the update = %+v", got)
	}

	if err := repo.ReorderChannels(nil, []uint{third.ID, first.ID, mine.ID}, true, 1); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	list, _ = repo.ListChannels(nil)
	for i, ch := range list {
		if ch.Number != i+1 || ch.Position != i+1 {
			t.Fatalf("channel %d = number %d, position %d", i, ch.Number, ch.Position)
		}
	}
	if list[0].ID != third.ID || list[1].ID != first.ID {
		t.Fatalf("order = %d, %d", list[0].ID, list[1].ID)
	}
	if all, _ := repo.ListAllChannels(); len(all) != 6 || all[5].ID != mine.ID || all[5].Number != 900 {
		t.Fatalf("all channels = %+v", all)
	}

	if err := repo.SetLogo(first.ID, []byte("one")); err != nil {
		t.Fatalf("logo: %v", err)
	}
	if err := repo.SetLogo(first.ID, []byte("two")); err != nil {
		t.Fatalf("logo again: %v", err)
	}
	if image, _, err := repo.Logo(first.ID); err != nil || string(image) != "two" {
		t.Fatalf("logo = %q, %v", image, err)
	}
	if got, _ := repo.GetChannel(first.ID); got.LogoUpdatedAt == nil {
		t.Fatal("the channel does not say it has a logo")
	}
	if err := repo.DeleteLogo(first.ID); err != nil {
		t.Fatalf("delete logo: %v", err)
	}
	if _, _, err := repo.Logo(first.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("deleted logo = %v", err)
	}
	if ok, err := repo.DeleteChannel(first.ID); !ok || err != nil {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	if _, err := repo.GetChannel(first.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("deleted channel = %v", err)
	}
}

// Programmes: reads by channel, gone scenes, files, changes of a locked schedule, one writer at
// a time, version check, pruning.
func TestTVRepository_Programmes(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewTVRepository(db)
	scenes := tvTestScenes(t, db, f, 600, 300, 300)
	ch, other := tvTestChannel(t, repo, "Programmes"), tvTestChannel(t, repo, "Empty")
	t0 := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }
	programme := func(scene *Scene, from, to int) TVProgramme {
		return TVProgramme{SceneID: &scene.ID, StartsAt: at(from), EndsAt: at(to)}
	}
	edit := func(fn func(tx TVScheduleEditor) error) {
		t.Helper()
		if err := repo.EditSchedule(ch.ID, ch.Version, fn); err != nil {
			t.Fatalf("edit: %v", err)
		}
	}
	edit(func(tx TVScheduleEditor) error {
		if _, ok, err := tx.End(); ok || err != nil {
			t.Fatalf("end of an empty schedule = %v, %v", ok, err)
		}
		return tx.Insert([]TVProgramme{programme(&scenes[0], 0, 10), programme(&scenes[1], 10, 15), programme(&scenes[2], 15, 20), programme(&scenes[0], 20, 30)})
	})
	ids := []uint{ch.ID, other.ID}

	rows, err := repo.NextProgrammes(ids, at(12), 2)
	if err != nil || len(rows) != 2 || *rows[0].SceneID != scenes[1].ID || !rows[0].Live || rows[0].Title != "tv b" || rows[0].Duration != 300 ||
		!rows[0].HasThumbnail || rows[0].Height != 1920 || !rows[0].StartsAt.Equal(at(10)) || !rows[1].StartsAt.Equal(at(15)) {
		t.Fatalf("next = %+v, %v", rows, err)
	}
	if rows, err := repo.Programmes(ids, at(10), at(15)); err != nil || len(rows) != 1 {
		t.Fatalf("window = %d rows, %v", len(rows), err)
	}
	if ends, err := repo.ScheduleEnds(ids); err != nil || len(ends) != 1 || !ends[ch.ID].Equal(at(30)) {
		t.Fatalf("ends = %v, %v", ends, err)
	}
	for _, c := range []struct {
		scene    uint
		from, to int
		want     bool
	}{{scenes[1].ID, 0, 12, true}, {scenes[1].ID, 16, 40, false}, {scenes[2].ID, 0, 12, false}} {
		if got, err := repo.SceneAired(ch.ID, c.scene, at(c.from), at(c.to)); err != nil || got != c.want {
			t.Errorf("scene %d aired in %d-%d = %v, %v", c.scene, c.from, c.to, got, err)
		}
	}
	if files, err := repo.UpcomingFiles(ids, at(12), at(20)); err != nil || len(files) != 2 || files[0].StoredPath != scenes[1].StoredPath {
		t.Fatalf("files = %+v, %v", files, err)
	}

	if gone, err := repo.ChannelsWithGoneScenes(at(0)); err != nil || len(gone) != 0 {
		t.Fatalf("gone = %v, %v", gone, err)
	}
	db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id = ?", scenes[1].ID)
	db.Unscoped().Delete(&scenes[2])
	if gone, err := repo.ChannelsWithGoneScenes(at(0)); err != nil || !reflect.DeepEqual(gone, []uint{ch.ID}) {
		t.Fatalf("gone = %v, %v", gone, err)
	}
	if gone, _ := repo.ChannelsWithGoneScenes(at(20)); len(gone) != 0 {
		t.Fatalf("gone after them = %v", gone)
	}
	rows, _ = repo.Programmes(ids, at(0), at(30))
	if len(rows) != 4 || rows[1].Live || rows[1].Title != "" || rows[2].Live || rows[2].SceneID != nil || !rows[3].Live {
		t.Fatalf("with gone scenes = %+v", rows)
	}

	edit(func(tx TVScheduleEditor) error {
		if airings, err := tx.Airings(at(0)); err != nil || len(airings[scenes[0].ID]) != 2 || !airings[scenes[0].ID][1].Equal(at(20)) {
			t.Fatalf("airings = %v, %v", airings, err)
		}
		if err := tx.Delete([]uint{rows[1].ID, rows[2].ID}); err != nil {
			return err
		}
		if err := tx.Shift(at(20), -10*time.Minute); err != nil {
			return err
		}
		if err := tx.Cut(rows[0].ID, at(5)); err != nil {
			return err
		}
		return tx.SetScheduled("fine", at(0))
	})
	rows, _ = repo.Programmes(ids, at(0), at(30))
	if len(rows) != 2 || !rows[0].EndsAt.Equal(at(5)) || !rows[1].StartsAt.Equal(at(10)) || !rows[1].EndsAt.Equal(at(20)) {
		t.Fatalf("after the changes = %+v", rows)
	}
	if got, _ := repo.GetChannel(ch.ID); got.ScheduleError != "fine" || got.Version != ch.Version || got.GeneratedAt == nil {
		t.Fatalf("state = %+v", got)
	}

	if err := repo.EditSchedule(ch.ID, ch.Version+1, func(TVScheduleEditor) error { return nil }); !errors.Is(err, ErrTVChannelChanged) {
		t.Fatalf("another version = %v", err)
	}
	failure := errors.New("no")
	if err := repo.EditSchedule(ch.ID, ch.Version, func(tx TVScheduleEditor) error {
		if err := tx.DeleteFrom(at(0)); err != nil {
			return err
		}
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("failed edit = %v", err)
	}
	if rows, _ := repo.Programmes(ids, at(0), at(30)); len(rows) != 2 {
		t.Fatalf("a failed edit left %d programmes", len(rows))
	}
	if n, err := repo.PruneProgrammes(at(6)); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
}

// The pool of a rule: only the scenes that can air.
func TestTVRepository_PoolScenes(t *testing.T) {
	db := importTestDB(t)
	f := newImportFixture(t, db)
	repo := NewTVRepository(db)
	scenes := tvTestScenes(t, db, f, 100, 100, 100, 0, 100)
	db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id = ?", scenes[1].ID)
	db.Exec("UPDATE scenes SET is_corrupted = TRUE WHERE id = ?", scenes[2].ID)
	var checkID uint
	if err := db.Raw(`INSERT INTO library_health_checks (kind, status) VALUES ('missing_files', 'completed') RETURNING id`).Row().Scan(&checkID); err != nil {
		t.Fatalf("check: %v", err)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM library_health_checks WHERE id = ?", checkID) })
	if err := db.Exec(`INSERT INTO library_health_check_items (check_id, scene_id, reason, stored_path) VALUES (?, ?, 'missing', '')`, checkID, scenes[4].ID).Error; err != nil {
		t.Fatalf("item: %v", err)
	}
	ids := make([]uint, len(scenes))
	for i := range scenes {
		ids[i] = scenes[i].ID
	}
	pool, err := repo.PoolScenes(ids)
	if err != nil || len(pool) != 1 || pool[0].ID != scenes[0].ID || pool[0].Duration != 100 || pool[0].Height != 1920 || pool[0].CreatedAt.IsZero() {
		t.Fatalf("pool = %+v, %v", pool, err)
	}
	if infos, err := repo.SceneInfos(ids); err != nil || len(infos) != 4 || infos[scenes[0].ID].Title != "tv a" {
		t.Fatalf("infos = %+v, %v", infos, err)
	}
	if names, err := repo.RoleNames(); err != nil || len(names) == 0 {
		t.Fatalf("roles = %v, %v", names, err)
	}
}
