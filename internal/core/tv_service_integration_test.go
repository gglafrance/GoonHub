package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/persistence/migrator"
)

// tvLab is the TV service on PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable
// database), with a library of its own, a clock and a disk the test moves.
type tvLab struct {
	t       *testing.T
	db      *gorm.DB
	repo    *data.TVRepositoryImpl
	service *TVService
	history *tvFakeHistory
	mu      sync.Mutex
	clock   time.Time
	missing map[string]bool
	scenes  []data.Scene
	user    *data.User
}

// tvFakeSearch finds the scenes of the test whose title holds the query.
type tvFakeSearch struct {
	lab *tvLab
	err error
}

func (f *tvFakeSearch) GetMaxTotalHits() int64 { return 1000 }
func (f *tvFakeSearch) SearchIDs(p data.SceneSearchParams) (*SearchIDsResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	if p.UserID != 0 || !p.HideFilePaths {
		return nil, fmt.Errorf("a channel was resolved for someone: %+v", p)
	}
	ids := []uint{}
	if err := f.lab.db.Raw("SELECT id FROM scenes WHERE stored_path LIKE '/tv-lab/%' AND title LIKE ?", "%"+p.Query+"%").Scan(&ids).Error; err != nil {
		return nil, err
	}
	return &SearchIDsResult{IDs: ids, Total: int64(len(ids))}, nil
}

type tvFakeHistory struct{ watched []uint }

func (h *tvFakeHistory) RecordWatchKeepResume(_, sceneID uint, _ int) error {
	h.watched = append(h.watched, sceneID)
	return nil
}

func newTVLab(t *testing.T) *tvLab {
	t.Helper()
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run TV integration tests")
	}
	if err := migrator.Run(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec("DELETE FROM tv_channels")
		db.Exec("UPDATE tv_settings SET settings = '{}'")
		db.Exec("DELETE FROM scenes WHERE stored_path LIKE '/tv-lab/%'")
		db.Exec("DELETE FROM users WHERE username = 'tv-lab'")
	}
	clean()
	t.Cleanup(func() {
		clean()
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	lab := &tvLab{t: t, db: db, repo: data.NewTVRepository(db), history: &tvFakeHistory{}, missing: map[string]bool{}, clock: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}
	lab.user = &data.User{Username: "tv-lab", Password: "x", Role: "user"}
	if err := db.Create(lab.user).Error; err != nil {
		t.Fatal(err)
	}
	lab.service = lab.newService()
	return lab
}

func (l *tvLab) newService() *TVService {
	s := NewTVService(TVServiceDeps{Repo: l.repo, Search: &tvFakeSearch{lab: l}, History: l.history, Logger: zap.NewNop()})
	s.now = func() time.Time {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.clock
	}
	s.fileMissing = func(path string) bool { return l.missing[path] }
	return s
}

func (l *tvLab) wait(d time.Duration) {
	l.mu.Lock()
	l.clock = l.clock.Add(d)
	l.mu.Unlock()
	l.service.views.clear()
}

func (l *tvLab) addScenes(title string, durations ...int) []data.Scene {
	l.t.Helper()
	var added []data.Scene
	for _, d := range durations {
		n := len(l.scenes)
		scene := data.Scene{Title: fmt.Sprintf("%s %d", title, n), StoredPath: fmt.Sprintf("/tv-lab/%d.mp4", n), Duration: d, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
		if err := l.db.Create(&scene).Error; err != nil {
			l.t.Fatal(err)
		}
		l.scenes, added = append(l.scenes, scene), append(added, scene)
	}
	return added
}

func (l *tvLab) set(patch string) {
	l.t.Helper()
	if _, err := l.service.UpdateSettings([]byte(patch), l.user.ID); err != nil {
		l.t.Fatalf("settings %s: %v", patch, err)
	}
}

func (l *tvLab) create(in TVChannelInput) *data.TVChannel {
	l.t.Helper()
	if in.Name == nil {
		in.Name = ptrTo("Test")
	}
	ch, err := l.service.CreateChannel(context.Background(), TVScope{}, l.user.ID, in)
	if err != nil {
		l.t.Fatalf("create: %v", err)
	}
	return ch
}

// schedule reads the whole schedule of a channel and checks that programmes follow each other:
// no overlap, no hole longer than the gap (but those allowed).
func (l *tvLab) schedule(id uint, holes int) []data.TVProgrammeRow {
	l.t.Helper()
	rows, err := l.repo.Programmes([]uint{id}, time.Unix(0, 0), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		l.t.Fatal(err)
	}
	for i := 1; i < len(rows); i++ {
		gap := rows[i].StartsAt.Sub(rows[i-1].EndsAt)
		if gap < 0 {
			l.t.Fatalf("programme %d starts %v before the previous one ends", i, -gap)
		}
		if gap > 3*time.Second {
			holes--
		}
	}
	if holes < 0 {
		l.t.Fatalf("%d unexpected holes", -holes)
	}
	return rows
}

func tvStarts(rows []data.TVProgrammeRow) map[int64]uint {
	out := map[int64]uint{}
	for _, row := range rows {
		if row.SceneID != nil {
			out[row.StartsAt.Unix()] = *row.SceneID
		}
	}
	return out
}

func durations(n, from, step int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = from + i*step
	}
	return out
}

// Nothing happens while the TV is off; once on, the schedule is made to the horizon, extended as
// time goes, without ever changing what was announced, and old programmes are dropped.
func TestTVSchedule_LifeCycle(t *testing.T) {
	l := newTVLab(t)
	ctx := context.Background()
	l.addScenes("life", durations(200, 600, 7)...)
	ch := l.create(TVChannelInput{})
	if !ch.Outdated || len(l.schedule(ch.ID, 0)) != 0 {
		t.Fatal("a schedule was made while the TV is off")
	}
	l.service.Tick(ctx)
	if len(l.schedule(ch.ID, 0)) != 0 {
		t.Fatal("the background work ran while the TV is off")
	}
	viewer := NewUserAccess(l.user.ID, "user", false, PermTVWatch)
	if _, err := l.service.OnNow(viewer); !errors.Is(err, apperrors.ErrTVDisabled) {
		t.Fatalf("on now while off = %v", err)
	}

	l.set(`{"enabled": true}`)
	l.service.Tick(ctx)
	first := l.schedule(ch.ID, 0)
	if len(first) == 0 || !first[0].StartsAt.Equal(l.clock) || first[len(first)-1].EndsAt.Before(l.clock.Add(36*time.Hour)) {
		t.Fatalf("first schedule: %d programmes", len(first))
	}
	l.service.Tick(ctx)
	if again := l.schedule(ch.ID, 0); len(again) != len(first) {
		t.Fatal("a schedule long enough was extended")
	}
	// Scenes added later do not change what was announced
	l.addScenes("life", 100, 200, 300)
	for range 8 {
		l.wait(7 * time.Hour)
		l.service.Tick(ctx)
	}
	rows := l.schedule(ch.ID, 0)
	last := rows[len(rows)-1]
	if last.EndsAt.Before(l.clock.Add(30 * time.Hour)) {
		t.Fatalf("the schedule ends at %v, now is %v", last.EndsAt, l.clock)
	}
	if rows[0].EndsAt.Before(l.clock.Add(-25 * time.Hour)) {
		t.Fatalf("an old programme was kept: %v", rows[0].EndsAt)
	}
	starts := tvStarts(rows)
	for _, row := range first {
		if id, ok := starts[row.StartsAt.Unix()]; row.EndsAt.After(l.clock.Add(-20*time.Hour)) && (!ok || id != *row.SceneID) {
			t.Fatalf("the programme announced at %v changed", row.StartsAt)
		}
	}
	if got, _ := l.repo.GetChannel(ch.ID); got.Outdated || got.ScheduleError != "" {
		t.Fatalf("state = %+v", got)
	}

	// Back after a long stop: it starts again now
	l.wait(100 * time.Hour)
	l.service.Tick(ctx)
	if now := l.schedule(ch.ID, 1); !now[len(now)-1].EndsAt.After(l.clock.Add(30 * time.Hour)) {
		t.Fatal("the schedule did not resume")
	}
	if on, err := l.service.OnNow(viewer); err != nil || len(on) != 1 || on[0].Now == nil || on[0].Next == nil {
		t.Fatalf("on now = %+v, %v", on, err)
	}
}

// Several servers, and changes meanwhile: one schedule, without overlap.
func TestTVSchedule_Concurrent(t *testing.T) {
	l := newTVLab(t)
	ctx := context.Background()
	l.addScenes("many", durations(100, 300, 11)...)
	l.set(`{"enabled": true}`)
	ch := l.create(TVChannelInput{})
	services := []*TVService{l.service, l.newService(), l.newService(), l.newService()}
	for range 5 {
		l.wait(7 * time.Hour)
		var wg sync.WaitGroup
		for i, s := range services {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.Tick(ctx)
				if i == 1 {
					_, _ = s.Regenerate(ctx, TVScope{}, ch.ID, nil)
				}
				s.Tick(ctx)
			}()
		}
		wg.Wait()
		rows := l.schedule(ch.ID, 0)
		if rows[len(rows)-1].EndsAt.Before(l.clock.Add(29 * time.Hour)) {
			t.Fatal("the schedule is too short")
		}
	}
}

// Gone scenes are replaced where they were; the rest does not move, unless nothing fits.
func TestTVSchedule_Repair(t *testing.T) {
	l := newTVLab(t)
	ctx := context.Background()
	l.addScenes("fix", durations(120, 400, 13)...)
	l.addScenes("fix", 20, 30, 45, 61, 70, 90, 110)
	l.set(`{"enabled": true, "short_mode": "mix"}`)
	ch := l.create(TVChannelInput{})
	before := l.schedule(ch.ID, 0)
	// In a long programme, with enough of it left to be worth replacing
	on := 0
	for before[on].EndsAt.Sub(before[on].StartsAt) < 400*time.Second {
		on++
	}
	l.wait(before[on].StartsAt.Sub(l.clock) + 100*time.Second)
	current, later, deleted := *before[on].SceneID, *before[on+5].SceneID, *before[on+9].SceneID
	gone := map[uint]bool{current: true, later: true, deleted: true}
	l.db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id IN ?", []uint{current, later})
	l.db.Exec("DELETE FROM scenes WHERE id = ?", deleted)
	l.service.Tick(ctx)
	after := l.schedule(ch.ID, 20) // seconds left at the end of a filled hole
	starts := tvStarts(after)
	for _, row := range before {
		if id := starts[row.StartsAt.Unix()]; !gone[*row.SceneID] && id != *row.SceneID {
			t.Fatalf("the programme at %v moved", row.StartsAt)
		}
	}
	for _, row := range after {
		if row.EndsAt.After(l.clock) && !row.Live {
			t.Fatalf("a gone scene is still scheduled at %v", row.StartsAt)
		}
	}
	for i := 1; i < len(after); i++ {
		if hole := after[i].StartsAt.Sub(after[i-1].EndsAt); hole > tvHoleMax+3*time.Second {
			t.Fatalf("a hole of %v was left", hole)
		}
	}
	if on, err := l.service.OnNow(NewUserAccess(1, "admin", true)); err != nil || on[0].Now == nil || !on[0].Now.StartsAt.Equal(l.clock) {
		t.Fatalf("the scene on air was not replaced now: %+v, %v", on, err)
	}

	// A file gone before its programme is about to air: each file is checked once, then
	upcoming := l.schedule(ch.ID, 20)
	var next data.TVProgrammeRow
	for _, row := range upcoming {
		if row.StartsAt.After(l.clock.Add(tvFileLookahead)) {
			next = row
			break
		}
	}
	for _, scene := range l.scenes {
		if scene.ID == *next.SceneID {
			l.missing[scene.StoredPath] = true
		}
	}
	l.wait(next.StartsAt.Sub(l.clock) - tvFileLookahead/2)
	l.service.Tick(ctx)
	for _, row := range l.schedule(ch.ID, 40) {
		if row.EndsAt.After(l.clock) && *row.SceneID == *next.SceneID && row.StartsAt.Before(l.clock.Add(tvFileLookahead)) {
			t.Fatal("a missing video is still about to air")
		}
	}

	// Nothing short enough: the rest comes earlier
	l.db.Exec("DELETE FROM tv_channels")
	l.addScenes("long", 3600, 3601, 3602, 3603)
	long := l.create(TVChannelInput{Rules: &data.TVRules{Filters: data.Filters{Query: "long"}}})
	rows := l.schedule(long.ID, 0)
	l.wait(10 * time.Minute)
	l.db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id = ?", *rows[0].SceneID)
	l.service.Tick(ctx)
	moved := l.schedule(long.ID, 40) // a scene a second shorter leaves a second
	if !moved[0].EndsAt.Equal(l.clock) || moved[1].StartsAt.Sub(l.clock) > 3*time.Second || *moved[1].SceneID != *rows[1].SceneID {
		t.Fatalf("after the current one was trashed: %v then %v (now %v)", moved[0].EndsAt, moved[1].StartsAt, l.clock)
	}
}

// A change of the rules keeps the programme on air; the preview shows what a save gives; a
// change of the name touches nothing.
func TestTVSchedule_EditAndPreview(t *testing.T) {
	l := newTVLab(t)
	ctx := context.Background()
	l.addScenes("one", durations(60, 500, 9)...)
	l.addScenes("two", durations(60, 505, 9)...)
	l.set(`{"enabled": true}`)
	ch := l.create(TVChannelInput{Rules: &data.TVRules{Filters: data.Filters{Query: "one"}}})
	before := l.schedule(ch.ID, 0)
	l.wait(100 * time.Second)
	if _, err := l.service.UpdateChannel(ctx, TVScope{}, ch.ID, TVChannelInput{Name: ptrTo("Other"), Number: ptrTo(12)}); err != nil {
		t.Fatal(err)
	}
	if again := l.schedule(ch.ID, 0); !reflect.DeepEqual(tvStarts(again), tvStarts(before)) {
		t.Fatal("a new name changed the schedule")
	}

	change := TVChannelInput{Rules: &data.TVRules{Filters: data.Filters{Query: "two"}}}
	preview, err := l.service.PreviewChannel(TVScope{}, ch.ID, change)
	if err != nil {
		t.Fatal(err)
	}
	if again := l.schedule(ch.ID, 0); !reflect.DeepEqual(tvStarts(again), tvStarts(before)) {
		t.Fatal("a preview changed the schedule")
	}
	if preview.Scenes == 0 || preview.Rules[0].Matching != 60 || preview.Entries[0].Scene.Title == "" || !preview.From.Equal(before[0].EndsAt.Add(3*time.Second)) {
		t.Fatalf("preview = %+v", preview)
	}
	l.wait(30 * time.Second)
	change.Seed = &preview.Seed
	if _, err := l.service.UpdateChannel(ctx, TVScope{}, ch.ID, change); err != nil {
		t.Fatal(err)
	}
	after := l.schedule(ch.ID, 0)
	if *after[0].SceneID != *before[0].SceneID || !after[0].EndsAt.Equal(before[0].EndsAt) {
		t.Fatal("the programme on air changed")
	}
	for i, entry := range preview.Entries {
		if row := after[i+1]; *row.SceneID != entry.SceneID || !row.StartsAt.Equal(entry.StartsAt) {
			t.Fatalf("programme %d: %d at %v, the preview said %d at %v", i, *row.SceneID, row.StartsAt, entry.SceneID, entry.StartsAt)
		}
	}

	// The search is down: the schedule stays, the channel says so and it is tried again later
	good := l.service.search
	l.service.search = &tvFakeSearch{lab: l, err: errors.New("down")}
	got, err := l.service.UpdateChannel(ctx, TVScope{}, ch.ID, TVChannelInput{Rules: &data.TVRules{Filters: data.Filters{Query: "o"}}})
	if err != nil || got.ScheduleError == "" || !got.Outdated {
		t.Fatalf("search down: %+v, %v", got, err)
	}
	if again := l.schedule(ch.ID, 0); len(again) != len(after) {
		t.Fatal("the schedule was lost")
	}
	l.service.search = good
	l.service.Tick(ctx)
	if got, _ := l.repo.GetChannel(ch.ID); !got.Outdated {
		t.Fatal("tried again without waiting")
	}
	l.wait(tvRetryDelay + time.Second)
	l.service.Tick(ctx)
	if got, _ := l.repo.GetChannel(ch.ID); got.Outdated || got.ScheduleError != "" {
		t.Fatalf("after the search is back: %+v", got)
	}

	// Nothing matches: off air after the current programme, with a reason
	empty, err := l.service.UpdateChannel(ctx, TVScope{}, ch.ID, TVChannelInput{Rules: &data.TVRules{Filters: data.Filters{Query: "nothing"}}})
	if err != nil || empty.ScheduleError != tvNothingMatches {
		t.Fatalf("empty = %+v, %v", empty, err)
	}
	l.wait(time.Hour)
	l.service.Tick(ctx)
	if on, err := l.service.OnNow(NewUserAccess(1, "admin", true)); err != nil || len(on) != 1 || on[0].Now != nil || on[0].Next != nil {
		t.Fatalf("on now off air = %+v, %v", on, err)
	}
}

// Who sees what, and what is counted.
func TestTVViewing(t *testing.T) {
	l := newTVLab(t)
	ctx := context.Background()
	l.addScenes("see", durations(50, 100, 7)...)
	l.addScenes("see", 10, 20, 30)
	l.set(`{"enabled": true}`)
	open := l.create(TVChannelInput{Name: ptrTo("Open")})
	l.create(TVChannelInput{Name: ptrTo("Mods"), Audience: ptrTo("roles"), Roles: &[]string{"moderator"}})
	l.create(TVChannelInput{Name: ptrTo("Off"), Enabled: ptrTo(false)})
	user := NewUserAccess(l.user.ID, "user", false, PermTVWatch, PermTVPersonal)
	mine := TVScope{Owner: &l.user.ID}
	if _, err := l.service.CreateChannel(ctx, mine, l.user.ID, TVChannelInput{Name: ptrTo("Mine")}); !apperrors.IsForbidden(err) {
		t.Fatalf("a personal channel while they are off = %v", err)
	}
	l.set(`{"personal_enabled": true, "max_personal_per_user": 1}`)
	own, err := l.service.CreateChannel(ctx, mine, l.user.ID, TVChannelInput{Name: ptrTo("Mine"), Audience: ptrTo("roles")})
	if err != nil || own.Number != tvPersonalFirstNumber || own.Audience != data.TVAudienceEveryone {
		t.Fatalf("personal channel = %+v, %v", own, err)
	}
	if _, err := l.service.CreateChannel(ctx, mine, l.user.ID, TVChannelInput{Name: ptrTo("Two")}); !apperrors.IsValidation(err) {
		t.Fatalf("a personal channel too many = %v", err)
	}
	if _, err := l.service.Channel(TVScope{}, own.ID); !errors.Is(err, apperrors.ErrTVChannelNotFound) {
		t.Fatalf("a personal channel among those of the instance = %v", err)
	}
	if _, err := l.service.UpdateChannel(ctx, mine, open.ID, TVChannelInput{Name: ptrTo("Stolen")}); !errors.Is(err, apperrors.ErrTVChannelNotFound) {
		t.Fatalf("a user changed a channel of the instance: %v", err)
	}

	names := func(viewer *UserAccess) []string {
		t.Helper()
		on, err := l.service.OnNow(viewer)
		if err != nil {
			t.Fatal(err)
		}
		_, _, guide, err := l.service.Guide(viewer, time.Time{}, 4)
		if err != nil || len(guide) != len(on) {
			t.Fatalf("guide = %d channels, %d on now, %v", len(guide), len(on), err)
		}
		out := []string{}
		for i, item := range on {
			if item.Now == nil || len(guide[i].Entries) == 0 {
				t.Fatalf("%s is off air", item.Channel.Name)
			}
			out = append(out, item.Channel.Name)
		}
		return out
	}
	if got := names(user); !reflect.DeepEqual(got, []string{"Open", "Mine"}) {
		t.Fatalf("a user sees %v", got)
	}
	if got := names(NewUserAccess(999, "moderator", false, PermTVWatch)); !reflect.DeepEqual(got, []string{"Open", "Mods"}) {
		t.Fatalf("a moderator sees %v", got)
	}
	if got := names(NewUserAccess(998, "admin", true)); !reflect.DeepEqual(got, []string{"Open", "Mods"}) {
		t.Fatalf("an admin sees %v", got)
	}

	_, entries, err := l.service.Tune(user, open.ID)
	if err != nil || len(entries) != tvTuneRows || entries[0].Kind != TVEntryScene {
		t.Fatalf("tune = %d entries, %v", len(entries), err)
	}
	if ok, err := l.service.RecordWatch(user, open.ID, entries[0].SceneID, 30); !ok || err != nil || len(l.history.watched) != 1 {
		t.Fatalf("record = %v, %v", ok, err)
	}
	if _, err := l.service.RecordWatch(user, open.ID, 987654321, 30); !apperrors.IsValidation(err) {
		t.Fatalf("a scene that was not on = %v", err)
	}
	l.set(`{"count_views": false, "guide_enabled": false}`)
	if ok, err := l.service.RecordWatch(user, open.ID, entries[0].SceneID, 30); ok || err != nil || len(l.history.watched) != 1 {
		t.Fatalf("recorded while it is off: %v, %v", ok, err)
	}
	if _, _, _, err := l.service.Guide(user, time.Time{}, 4); !apperrors.IsForbidden(err) {
		t.Fatalf("guide while it is off = %v", err)
	}
	if err := l.service.RegenerateAll(); err != nil {
		t.Fatal(err)
	}
	l.service.Tick(ctx)
	l.schedule(open.ID, 0)
	if _, err := l.service.UpdateSettings([]byte(`{"horizon_hours": 9999}`), 0); !apperrors.IsValidation(err) {
		t.Fatalf("invalid settings = %v", err)
	}
	if s := l.newService().Settings(); !s.Enabled || !s.PersonalEnabled || s.CountViews || s.HorizonHours != 36 {
		t.Fatalf("stored settings = %+v", s)
	}
}

// The whole life of the background work: it starts, reacts to a deletion and stops.
func TestTVService_StartStop(t *testing.T) {
	l := newTVLab(t)
	l.addScenes("run", durations(50, 300, 7)...)
	bus := NewEventBus(zap.NewNop())
	l.service.eventBus = bus
	l.set(`{"enabled": true}`)
	ch := l.create(TVChannelInput{})
	rows := l.schedule(ch.ID, 0)
	_, events := bus.Subscribe()
	l.service.Start()
	l.db.Exec("UPDATE scenes SET trashed_at = NOW() WHERE id = ?", *rows[3].SceneID)
	bus.Publish(SceneEvent{Type: "scene:trashed", SceneID: *rows[3].SceneID})
	deadline := time.After(15 * time.Second)
	for done := false; !done; {
		select {
		case ev := <-events:
			done = ev.Type == TVChangedEvent
		case <-deadline:
			t.Fatal("the schedule was not repaired")
		}
	}
	l.service.Stop()
	l.service.Stop()
	if gone, err := l.repo.ChannelsWithGoneScenes(l.clock); err != nil || len(gone) != 0 {
		t.Fatalf("still scheduled: %v, %v", gone, err)
	}
	never := l.newService()
	never.Stop()
}
