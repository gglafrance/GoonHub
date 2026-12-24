package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// fakeLibraryMapRepo is a small library in memory: every scene lasts 100 s; tags and folders are
// the only groupings with several values.
type fakeLibraryMapRepo struct {
	data.LibraryMapRepository
	scenes   map[uint]fakeMapScene
	watched  map[uint][]uint // per user, last discovered first
	deleted  map[string]bool // zones without a name
	settings []byte

	zonesCalls, watchedCalls int
	drawn                    []int64 // exclusions of the last draw
}

type fakeMapScene struct {
	tags   []uint
	folder string
	host   string
}

func (r *fakeLibraryMapRepo) in(id uint, scope data.LibraryMapScope) bool {
	s, ok := r.scenes[id]
	if !ok {
		return false
	}
	for _, f := range scope {
		pass := false
		switch f.By {
		case data.LibraryMapByTag:
			pass = f.None && len(s.tags) == 0 || !f.None && slices.Contains(s.tags, f.ID)
		case data.LibraryMapByFolder:
			rest, inside := strings.CutPrefix("/media/"+s.folder, f.FolderPrefix)
			pass = inside && (!f.Direct || !strings.Contains(rest, "/"))
		case data.LibraryMapBySite:
			pass = slices.Contains(f.Hosts, s.host)
		}
		if !pass {
			return false
		}
	}
	return true
}

func (r *fakeLibraryMapRepo) each(scope data.LibraryMapScope, only []int64, fn func(uint, fakeMapScene)) {
	ids := make([]uint, 0, len(r.scenes))
	for id := range r.scenes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if r.in(id, scope) && (only == nil || slices.Contains(only, int64(id))) {
			fn(id, r.scenes[id])
		}
	}
}

func (r *fakeLibraryMapRepo) keys(by data.LibraryMapGrouping, scope data.LibraryMapScope, s fakeMapScene) []string {
	switch by {
	case data.LibraryMapByTag:
		if len(s.tags) == 0 {
			return []string{""}
		}
		out := make([]string, len(s.tags))
		for i, t := range s.tags {
			out[i] = strconv.Itoa(int(t))
		}
		return out
	case data.LibraryMapByFolder:
		for _, f := range scope {
			if f.By == data.LibraryMapByFolder {
				rest := strings.TrimPrefix("/media/"+s.folder, f.FolderPrefix)
				name, _, sub := strings.Cut(rest, "/")
				if !sub {
					name = ""
				}
				return []string{name}
			}
		}
		return []string{"1"}
	case data.LibraryMapBySite:
		return []string{s.host}
	}
	return []string{""}
}

func (r *fakeLibraryMapRepo) Total(_ context.Context, scope data.LibraryMapScope, only []int64) (data.LibraryMapCount, error) {
	var c data.LibraryMapCount
	r.each(scope, only, func(uint, fakeMapScene) { c.Scenes++; c.Duration += 100 })
	return c, nil
}

func (r *fakeLibraryMapRepo) Zones(_ context.Context, by data.LibraryMapGrouping, scope data.LibraryMapScope, only []int64) ([]data.LibraryMapZoneCount, error) {
	r.zonesCalls++
	counts := map[string]int64{}
	r.each(scope, only, func(_ uint, s fakeMapScene) {
		for _, k := range r.keys(by, scope, s) {
			counts[k]++
		}
	})
	var out []data.LibraryMapZoneCount
	for k, n := range counts {
		out = append(out, data.LibraryMapZoneCount{Key: k, Scenes: n, Duration: n * 100})
	}
	return out, nil
}

func (r *fakeLibraryMapRepo) Watched(_ context.Context, userID uint, _ data.LibraryMapWatchRule) ([]data.LibraryMapWatch, error) {
	r.watchedCalls++
	var out []data.LibraryMapWatch
	for i, id := range r.watched[userID] {
		if _, live := r.scenes[id]; live {
			out = append(out, data.LibraryMapWatch{SceneID: id, FirstWatchedAt: time.Unix(int64(1000-i), 0)})
		}
	}
	return out, nil
}

func (r *fakeLibraryMapRepo) Covers(_ context.Context, by data.LibraryMapGrouping, scope data.LibraryMapScope, keys []string, only []int64, perZone int) (map[string][]uint, error) {
	out := map[string][]uint{}
	r.each(scope, only, func(id uint, s fakeMapScene) {
		for _, k := range r.keys(by, scope, s) {
			if slices.Contains(keys, k) && len(out[k]) < perZone {
				out[k] = append(out[k], id)
			}
		}
	})
	return out, nil
}

func (r *fakeLibraryMapRepo) ZoneInfo(_ context.Context, by data.LibraryMapGrouping, keys []string) (map[string]data.LibraryMapZoneInfo, error) {
	out := map[string]data.LibraryMapZoneInfo{}
	for _, k := range keys {
		if !r.deleted[k] {
			out[k] = data.LibraryMapZoneInfo{Name: string(by) + " " + k}
		}
	}
	return out, nil
}

func (r *fakeLibraryMapRepo) FolderPrefix(_ context.Context, _ uint, folder string) (string, error) {
	if folder == "" {
		return "/media/", nil
	}
	return "/media/" + folder + "/", nil
}

func (r *fakeLibraryMapRepo) Draw(_ context.Context, scope data.LibraryMapScope, exclude []int64, limit int) ([]uint, error) {
	r.drawn = exclude
	var out []uint
	r.each(scope, nil, func(id uint, _ fakeMapScene) {
		if len(out) < limit && !slices.Contains(exclude, int64(id)) {
			out = append(out, id)
		}
	})
	return out, nil
}

func (r *fakeLibraryMapRepo) Scenes(_ context.Context, scope data.LibraryMapScope, among, exclude []int64, limit, offset int) ([]data.Scene, error) {
	var out []data.Scene
	r.each(scope, among, func(id uint, _ fakeMapScene) {
		if !slices.Contains(exclude, int64(id)) {
			out = append(out, data.Scene{ID: id})
		}
	})
	return out[min(offset, len(out)):min(offset+limit, len(out))], nil
}

func (r *fakeLibraryMapRepo) LiveScenes(_ context.Context, ids []uint) ([]data.Scene, error) {
	var out []data.Scene
	for _, id := range ids {
		if _, ok := r.scenes[id]; ok {
			out = append(out, data.Scene{ID: id})
		}
	}
	return out, nil
}

func (r *fakeLibraryMapRepo) GetSettings() (*data.LibraryMapSettings, error) {
	if r.settings == nil {
		return nil, nil
	}
	return &data.LibraryMapSettings{Settings: r.settings}, nil
}

func (r *fakeLibraryMapRepo) SaveSettings(raw []byte, _ uint) error {
	r.settings = raw
	return nil
}

type libraryMapEnv struct {
	*LibraryMapService
	repo    *fakeLibraryMapRepo
	privacy *mocks.MockPrivacyRepository
	social  *mocks.MockSocialRepository
	bus     *EventBus
}

func newLibraryMapEnv(t *testing.T) *libraryMapEnv {
	privacy, privacyRepo, social := newTestPrivacyService(t)
	repo := &fakeLibraryMapRepo{scenes: map[uint]fakeMapScene{}, watched: map[uint][]uint{}, deleted: map[string]bool{}}
	bus := NewEventBus(zap.NewNop())
	return &libraryMapEnv{NewLibraryMapService(repo, social, privacy, bus, zap.NewNop()), repo, privacyRepo, social, bus}
}

// add adds n scenes with the same tags, in a folder, and returns their ids.
func (e *libraryMapEnv) add(n int, folder string, tags ...uint) []uint {
	ids := make([]uint, n)
	for i := range ids {
		ids[i] = uint(len(e.repo.scenes) + 1)
		e.repo.scenes[ids[i]] = fakeMapScene{tags: tags, folder: fmt.Sprintf("%s%d.mp4", folder, ids[i])}
	}
	return ids
}

func (e *libraryMapEnv) view(t *testing.T, user uint, q LibraryMapQuery) *LibraryMapView {
	t.Helper()
	if q.By == "" {
		q.By = data.LibraryMapByTag
	}
	v, err := e.Map(context.Background(), user, q)
	if err != nil {
		t.Fatalf("map %+v: %v", q, err)
	}
	return v
}

func zoneList(zones []LibraryMapZone) string {
	out := make([]string, len(zones))
	for i, z := range zones {
		out[i] = fmt.Sprintf("%s %d/%d", z.Ref, z.Watched, z.Scenes)
	}
	return strings.Join(out, ", ")
}

func TestLibraryMapOverlapAndNone(t *testing.T) {
	e := newLibraryMapEnv(t)
	both := e.add(4, "", 1, 2)
	e.add(3, "", 1)
	bare := e.add(5, "")
	e.repo.watched[7] = []uint{both[0], both[1], bare[0], 999} // 999: trashed since

	v := e.view(t, 7, LibraryMapQuery{})
	if got := zoneList(v.Zones); got != "tag:1 2/7, tag:2 2/4" {
		t.Errorf("zones = %s", got)
	}
	if v.None == nil || v.None.Ref != "tag:none" || !v.None.None || v.None.Watched != 1 || v.None.Scenes != 5 {
		t.Errorf("none = %+v", v.None)
	}
	// the overall figures count each scene once, whatever the zones add up to
	if v.Total.Scenes != 12 || v.Watched.Scenes != 3 || !v.Overlaps {
		t.Errorf("total %+v, watched %+v, overlaps %v", v.Total, v.Watched, v.Overlaps)
	}
	if v.ZonesTotal != 2 || v.ZonesStarted != 2 || v.ZonesDone != 0 || v.Others != nil {
		t.Errorf("view = %+v", v)
	}
	if !slices.Equal(v.Zones[0].Covers, both[:2]) {
		t.Errorf("covers = %v", v.Zones[0].Covers)
	}
	// zoomed into a tag, by tag is refused, by folder is not
	if _, err := e.Map(context.Background(), 7, LibraryMapQuery{By: data.LibraryMapByTag, In: []string{"tag:1"}}); !apperrors.IsValidation(err) {
		t.Errorf("tag in tag: %v", err)
	}
	if v := e.view(t, 7, LibraryMapQuery{By: data.LibraryMapByFolder, In: []string{"tag:1"}}); v.Total.Scenes != 7 || v.Overlaps || !v.Path[0].Known {
		t.Errorf("folders of a tag = %+v", v)
	}
}

func TestLibraryMapOthers(t *testing.T) {
	e := newLibraryMapEnv(t)
	for tag := uint(1); tag <= 15; tag++ {
		e.add(int(20-tag), "", tag)
	}
	e.add(1, "")
	v := e.view(t, 1, LibraryMapQuery{Limit: 12})
	if len(v.Zones) != 12 || v.Others == nil || v.Others.Zones != 3 || v.Others.Scenes != 7+6+5 || v.None == nil {
		t.Fatalf("first page: %d zones, others %+v", len(v.Zones), v.Others)
	}
	if len(v.Neglected) != libraryMapNeglected || v.Neglected[0].Ref != "tag:1" {
		t.Errorf("neglected = %s", zoneList(v.Neglected))
	}
	v = e.view(t, 1, LibraryMapQuery{Limit: 12, Offset: 12})
	if got := zoneList(v.Zones); got != "tag:13 0/7, tag:14 0/6, tag:15 0/5" || v.Others != nil || v.None != nil || v.Neglected != nil {
		t.Errorf("others opened = %s, %+v", got, v)
	}
	if v = e.view(t, 1, LibraryMapQuery{Offset: 100}); len(v.Zones) != 0 {
		t.Errorf("past the end = %s", zoneList(v.Zones))
	}
	// never more zones than the instance allows
	cfg := e.Config()
	cfg.MaxZones = 10
	if _, err := e.UpdateConfig(cfg, 1); err != nil {
		t.Fatal(err)
	}
	if v = e.view(t, 1, LibraryMapQuery{Limit: 500}); len(v.Zones) != 10 {
		t.Errorf("%d zones, want the limit of the instance", len(v.Zones))
	}
	// a deleted zone is dropped
	e.repo.deleted["1"] = true
	if v = e.view(t, 1, LibraryMapQuery{}); v.Zones[0].Ref != "tag:2" {
		t.Errorf("deleted zone kept: %s", zoneList(v.Zones))
	}
}

func TestLibraryMapFoldersAndSites(t *testing.T) {
	e := newLibraryMapEnv(t)
	e.add(3, "a/deep/")
	e.add(2, "a/")
	e.add(1, "")
	for i, host := range []string{"www.example.com", "example.com", "other.org"} {
		s := e.repo.scenes[uint(i+1)]
		s.host = host
		e.repo.scenes[uint(i+1)] = s
	}
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{nil, "folder:1: 0/6"},
		{[]string{"folder:1:"}, "folder:1:a 0/5"},
		{[]string{"folder:1:a"}, "folder:1:a/deep 0/3"},
	} {
		v := e.view(t, 1, LibraryMapQuery{By: data.LibraryMapByFolder, In: tc.in})
		if got := zoneList(v.Zones); got != tc.want {
			t.Errorf("folders in %v = %s, want %s", tc.in, got, tc.want)
		}
		if tc.in != nil && (v.None == nil || !v.None.ScenesOnly || !strings.HasPrefix(v.None.Ref, "files:1:")) {
			t.Errorf("files in %v = %+v", tc.in, v.None)
		}
	}
	page, err := e.Scenes(context.Background(), 1, []string{"files:1:a"}, "", 1, 10)
	if err != nil || len(page.Scenes) != 2 || page.Total.Scenes != 2 || page.Path[0].Known {
		t.Errorf("files of a folder = %+v, %v", page, err)
	}
	// www.example.com and example.com are one site
	v := e.view(t, 1, LibraryMapQuery{By: data.LibraryMapBySite})
	if got := zoneList(v.Zones); got != "site:example.com 0/2, site:other.org 0/1" {
		t.Errorf("sites = %s", got)
	}
	if page, err = e.Scenes(context.Background(), 1, []string{"site:example.com"}, "", 1, 10); err != nil || len(page.Scenes) != 2 {
		t.Errorf("scenes of a site = %+v, %v", page, err)
	}
}

func TestLibraryMapInvalidation(t *testing.T) {
	e := newLibraryMapEnv(t)
	ids := e.add(10, "", 1)
	_, events := e.bus.SubscribeUser(7)
	_, others := e.bus.SubscribeUser(8)
	if v := e.view(t, 7, LibraryMapQuery{}); v.Watched.Scenes != 0 {
		t.Fatalf("watched = %+v", v.Watched)
	}
	e.view(t, 8, LibraryMapQuery{})
	calls, watched := e.repo.zonesCalls, e.repo.watchedCalls
	e.view(t, 7, LibraryMapQuery{})
	if e.repo.zonesCalls != calls || e.repo.watchedCalls != watched {
		t.Fatal("a second view should come from the cache")
	}

	e.repo.watched[7] = ids[:4]
	e.OnWatched(7)
	v := e.view(t, 7, LibraryMapQuery{})
	if v.Watched.Scenes != 4 || v.Zones[0].Watched != 4 || len(v.Zones[0].Covers) != 4 {
		t.Errorf("after watching: %+v, %s", v.Watched, zoneList(v.Zones))
	}
	// the library was not counted again, nor the other user's exploration
	if e.repo.zonesCalls != calls+1 || e.repo.watchedCalls != watched+1 {
		t.Errorf("zones read %d times, watched %d", e.repo.zonesCalls-calls, e.repo.watchedCalls-watched)
	}
	e.view(t, 8, LibraryMapQuery{})
	if e.repo.watchedCalls != watched+1 {
		t.Error("the other user's cache was cleared")
	}
	select {
	case ev := <-events:
		if ev.Type != LibraryMapChangedEvent {
			t.Errorf("event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Error("no event for the user")
	}
	select {
	case ev := <-others:
		t.Errorf("event for another user: %+v", ev)
	default:
	}
	var off *LibraryMapService
	off.OnWatched(7) // nil-safe
}

func TestLibraryMapCache(t *testing.T) {
	c := newLibraryMapCache(time.Minute, 2)
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }
	loads := 0
	get := func(key string) int {
		v, err := libraryMapCached(c, key, func() (int, error) { loads++; return loads, nil })
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if first, again := get("u1|a"), get("u1|a"); first != 1 || again != 1 {
		t.Error("not kept")
	}
	now = now.Add(time.Minute)
	if get("u1|a") != 2 {
		t.Error("kept past its lifetime")
	}
	get("u12|a")
	c.clear("u1|")
	if get("u12|a") != 3 || get("u1|a") != 4 {
		t.Error("clear must forget the entries of that user only")
	}
	now = now.Add(time.Second)
	get("u3|a")
	if len(c.entries) > 2 {
		t.Errorf("%d entries, at most 2", len(c.entries))
	}
	// what is being loaded when the user watches something is not kept
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = libraryMapCached(c, "u4|a", func() (int, error) { close(started); <-release; return -1, nil })
	}()
	<-started
	c.clear("u4|")
	close(release)
	<-done
	if v := get("u4|a"); v == -1 {
		t.Error("a result read before the change was served after it")
	}
	// a failure is not kept
	boom := errors.New("boom")
	if _, err := libraryMapCached(c, "u5|a", func() (int, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
	if get("u5|a") == 0 {
		t.Error("a failure was kept")
	}
}

func TestLibraryMapExpedition(t *testing.T) {
	e := newLibraryMapEnv(t)
	known := e.add(10, "", 1)
	dark := e.add(10, "", 2)
	e.repo.watched[1] = known[:9]
	ctx := context.Background()

	draw, err := e.Expedition(ctx, 1, nil, "", 0)
	if err != nil || len(draw.Scenes) != 5 || draw.Zone != nil {
		t.Fatalf("draw = %+v, %v", draw, err)
	}
	for _, s := range draw.Scenes {
		if slices.Contains(known[:9], s.ID) {
			t.Errorf("scene %d was already watched", s.ID)
		}
	}
	if draw, err = e.Expedition(ctx, 1, nil, "", 500); err != nil || len(draw.Scenes) != 11 {
		t.Errorf("everything dark = %+v, %v", draw, err)
	}
	if draw, err = e.Expedition(ctx, 1, []string{"tag:1"}, "", 5); err != nil || len(draw.Scenes) != 1 || draw.Scenes[0].ID != known[9] {
		t.Errorf("in a zone = %+v, %v", draw, err)
	}
	// a zone that can fill the expedition
	for range 10 {
		draw, err = e.Expedition(ctx, 1, nil, data.LibraryMapByTag, 5)
		if err != nil || draw.Zone == nil || draw.Zone.Ref != "tag:2" || len(draw.Scenes) != 5 {
			t.Fatalf("dark zone = %+v, %v", draw, err)
		}
	}

	e.repo.watched[1] = append(slices.Clone(known[:9]), dark[0], dark[1])
	e.OnWatched(1)
	sum, err := e.ExpeditionSummary(ctx, 1, []uint{dark[0], dark[1], dark[2], 999})
	if err != nil || len(sum.Scenes) != 3 || !sum.Scenes[0].Watched || sum.Scenes[2].Watched {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	if len(sum.Zones) != 1 || sum.Zones[0].Ref != "tag:2" || sum.Zones[0].Gained != 2 || !sum.Zones[0].First || sum.Watched.Scenes != 11 {
		t.Errorf("uncovered = %+v", sum)
	}
	if _, err := e.ExpeditionSummary(ctx, 1, nil); !apperrors.IsValidation(err) {
		t.Errorf("no scene: %v", err)
	}
	// nothing left
	e.repo.watched[1] = append(slices.Clone(known), dark...)
	e.OnWatched(1)
	if draw, err = e.Expedition(ctx, 1, nil, data.LibraryMapByTag, 5); err != nil || len(draw.Scenes) != 0 || draw.Zone != nil {
		t.Errorf("fully explored = %+v, %v", draw, err)
	}
}

func TestLibraryMapScenesAndDiscoveries(t *testing.T) {
	e := newLibraryMapEnv(t)
	ids := e.add(6, "", 1)
	e.repo.watched[1] = []uint{ids[4], ids[0]}
	ctx := context.Background()
	for _, tc := range []struct {
		show     LibraryMapSceneFilter
		scenes   int
		matching int64
	}{{"", 6, 6}, {LibraryMapDarkScenes, 4, 4}, {LibraryMapExploredScenes, 2, 2}} {
		p, err := e.Scenes(ctx, 1, []string{"tag:1"}, tc.show, 1, 50)
		if err != nil || len(p.Scenes) != tc.scenes || p.Matching != tc.matching {
			t.Errorf("show %q = %+v, %v", tc.show, p, err)
			continue
		}
		for _, s := range p.Scenes {
			if s.Watched != slices.Contains(e.repo.watched[1], s.Scene.ID) {
				t.Errorf("show %q: scene %d watched = %v", tc.show, s.Scene.ID, s.Watched)
			}
		}
	}
	if _, err := e.Scenes(ctx, 1, nil, "nope", 1, 50); !apperrors.IsValidation(err) {
		t.Errorf("unknown filter: %v", err)
	}
	list, err := e.Discoveries(ctx, 1, 10)
	if err != nil || len(list) != 2 || list[0].Scene.ID != ids[4] || !list[0].At.After(*list[1].At) {
		t.Errorf("discoveries = %+v, %v", list, err)
	}
	ex, err := e.Exploration(ctx, 1, time.Unix(0, 0))
	if err != nil || ex.Total.Scenes != 6 || ex.Watched.Scenes != 2 || ex.Tags != 1 || ex.TagsStarted != 1 || ex.Suggestion != nil {
		t.Errorf("exploration = %+v, %v", ex, err)
	}
	if ex, err = e.Exploration(ctx, 2, time.Unix(0, 0)); err != nil || ex.Suggestion == nil || ex.Suggestion.Ref != "tag:1" || ex.Suggestion.Name != "tags 1" {
		t.Errorf("exploration of a newcomer = %+v, %v", ex, err)
	}
}

func TestLibraryMapLevelOf(t *testing.T) {
	for _, tc := range []struct {
		watched, scenes int64
		want            LibraryMapLevel
		ok              bool
	}{
		{0, 19, "", false}, {19, 19, "", false}, {0, 0, "", false},
		{0, 20, LibraryMapLevelLittle, true}, {1, 20, LibraryMapLevelLittle, true}, {4, 20, LibraryMapLevelLittle, true},
		{5, 1000, LibraryMapLevelLittle, true}, {20, 1000, LibraryMapLevelSome, true}, {5, 20, LibraryMapLevelPart, true},
		{30, 100, LibraryMapLevelMuch, true}, {60, 100, LibraryMapLevelMost, true}, {100, 100, LibraryMapLevelMost, true},
	} {
		if got, ok := libraryMapLevelOf(tc.watched, tc.scenes, 20); got != tc.want || ok != tc.ok {
			t.Errorf("%d/%d = %q %v, want %q %v", tc.watched, tc.scenes, got, ok, tc.want, tc.ok)
		}
	}
}

// share makes the friend's exploration visible, or not, to user 1.
func (e *libraryMapEnv) share(friend bool, audience Audience) {
	e.social.EXPECT().Relations(gomock.Any(), uint(1), gomock.Any()).Return([]data.UserRelation{{UserID: 2, Friend: friend}}, nil).AnyTimes()
	e.privacy.EXPECT().AudiencesFor(gomock.Any(), gomock.Any(), PrivacyExploration).Return(map[uint]string{2: string(audience)}, nil).AnyTimes()
}

func TestLibraryMapCompare(t *testing.T) {
	ctx := context.Background()
	e := newLibraryMapEnv(t)
	big := e.add(100, "", 1)
	small := e.add(5, "", 2)
	e.repo.watched[1] = big[:50]
	e.repo.watched[2] = append(slices.Clone(big[:10]), small...)
	e.share(true, AudienceFriends)

	c, err := e.Compare(ctx, 1, 2, LibraryMapQuery{By: data.LibraryMapByTag})
	if err != nil {
		t.Fatal(err)
	}
	// the zone of 5 scenes says nothing, though the friend watched it all
	want := &LibraryMapComparison{Mine: LibraryMapLevelMuch, Theirs: LibraryMapLevelPart,
		Zones: map[string]LibraryMapPairLevel{"tag:1": {Mine: LibraryMapLevelMuch, Theirs: LibraryMapLevelPart}}}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("compare = %+v, want %+v", c, want)
	}
	if c, err = e.Compare(ctx, 1, 2, LibraryMapQuery{By: data.LibraryMapByFolder, In: []string{"tag:2"}}); err != nil || c.Theirs != "" || len(c.Zones) != 0 {
		t.Errorf("inside a small zone = %+v, %v", c, err)
	}

	// scenes neither of them watched
	ids, err := e.DrawTogether(ctx, 1, 2, nil, 100)
	if err != nil || len(ids) != 20 {
		t.Fatalf("together = %v, %v", ids, err)
	}
	for _, id := range ids {
		if slices.Contains(big[:50], id) || slices.Contains(small, id) {
			t.Errorf("scene %d was watched by one of them", id)
		}
	}
	// refused on the viewer's own figures: the answer tells nothing about the friend
	if _, err := e.DrawTogether(ctx, 1, 2, []string{"tag:2"}, 5); !errors.Is(err, apperrors.ErrLibraryMapZoneTooSmall) {
		t.Errorf("small zone: %v", err)
	}
	for range 3 {
		if _, err = e.DrawTogether(ctx, 1, 2, nil, 5); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = e.DrawTogether(ctx, 1, 2, nil, 5); !errors.Is(err, apperrors.ErrLibraryMapRateLimited) {
		t.Errorf("draws are not limited: %v", err)
	}
	if _, err := e.Compare(ctx, 1, 1, LibraryMapQuery{By: data.LibraryMapByTag}); !apperrors.IsValidation(err) {
		t.Errorf("with oneself: %v", err)
	}
}

func TestLibraryMapComparePrivacy(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		friend   bool
		audience Audience
	}{"friend who keeps it private": {true, AudiencePrivate}, "stranger, friends only": {false, AudienceFriends}} {
		t.Run(name, func(t *testing.T) {
			e := newLibraryMapEnv(t)
			e.add(100, "", 1)
			e.share(tc.friend, tc.audience)
			if _, err := e.Compare(ctx, 1, 2, LibraryMapQuery{By: data.LibraryMapByTag}); !apperrors.IsPrivacyRestricted(err) {
				t.Errorf("compare: %v", err)
			}
			if _, err := e.DrawTogether(ctx, 1, 2, nil, 5); !apperrors.IsPrivacyRestricted(err) {
				t.Errorf("together: %v", err)
			}
			if e.repo.watchedCalls != 0 || e.repo.drawn != nil {
				t.Error("their history was read")
			}
		})
	}
	// by default nothing is shared
	item, ok := privacyItemByKey(PrivacyExploration)
	if !ok || item.Default != AudiencePrivate {
		t.Errorf("default audience = %+v", item)
	}
	// people: only those who share
	e := newLibraryMapEnv(t)
	e.social.EXPECT().ListFriends(gomock.Any(), uint(1), 1, gomock.Any()).Return([]data.SocialUser{{ID: 2}, {ID: 3}}, int64(2), nil)
	e.social.EXPECT().ListFollowing(gomock.Any(), uint(1), 1, gomock.Any()).Return([]data.SocialUser{{ID: 2}, {ID: 4}}, int64(2), nil)
	e.social.EXPECT().Relations(gomock.Any(), uint(1), gomock.Any()).Return([]data.UserRelation{{UserID: 2, Friend: true}, {UserID: 3, Friend: true}, {UserID: 4, Following: true}}, nil)
	e.privacy.EXPECT().AudiencesFor(gomock.Any(), gomock.Any(), PrivacyExploration).Return(map[uint]string{2: "friends", 4: "friends"}, nil)
	people, err := e.People(ctx, 1)
	if err != nil || len(people) != 1 || people[0].User.ID != 2 || !people[0].Friend {
		t.Errorf("people = %+v, %v", people, err)
	}
}

func TestLibraryMapConfig(t *testing.T) {
	if err := DefaultLibraryMapConfig().Validate(); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	for name, mut := range map[string]func(*LibraryMapConfig){
		"no threshold":           func(c *LibraryMapConfig) { c.WatchedMinSeconds = 0 },
		"percent":                func(c *LibraryMapConfig) { c.WatchedMinPercent = 101 },
		"default above max":      func(c *LibraryMapConfig) { c.ExpeditionDefault = 21 },
		"too many zones":         func(c *LibraryMapConfig) { c.MaxZones = 501 },
		"tiny zones to compare":  func(c *LibraryMapConfig) { c.CompareMinScenes = LibraryMapCompareFloor - 1 },
		"expedition of 0 scenes": func(c *LibraryMapConfig) { c.ExpeditionMax, c.ExpeditionDefault = 0, 0 },
	} {
		c := DefaultLibraryMapConfig()
		mut(&c)
		if !apperrors.IsValidation(c.Validate()) {
			t.Errorf("%s accepted", name)
		}
	}

	// a stored object may miss keys, an invalid one gives the defaults
	e := newLibraryMapEnv(t)
	e.repo.settings = []byte(`{"max_zones": 40}`)
	want := DefaultLibraryMapConfig()
	want.MaxZones = 40
	if got := e.Config(); got != want {
		t.Errorf("config = %+v", got)
	}
	e = newLibraryMapEnv(t)
	e.repo.settings = []byte(`{"max_zones": 0}`)
	if got := e.Config(); got != DefaultLibraryMapConfig() {
		t.Errorf("invalid config = %+v", got)
	}

	// turned off: every read is refused, nothing is published; a new threshold recounts
	e = newLibraryMapEnv(t)
	e.add(3, "", 1)
	e.view(t, 1, LibraryMapQuery{})
	calls := e.repo.watchedCalls
	cfg := e.Config()
	cfg.WatchedMinSeconds = 60
	if _, err := e.UpdateConfig(cfg, 1); err != nil {
		t.Fatal(err)
	}
	e.view(t, 1, LibraryMapQuery{})
	if e.repo.watchedCalls != calls+1 {
		t.Error("the exploration was not read again with the new threshold")
	}
	cfg.Enabled = false
	if _, err := e.UpdateConfig(cfg, 1); err != nil {
		t.Fatal(err)
	}
	var stored LibraryMapConfig
	if err := json.Unmarshal(e.repo.settings, &stored); err != nil || stored != cfg {
		t.Errorf("stored = %s", e.repo.settings)
	}
	ctx := context.Background()
	_, errMap := e.Map(ctx, 1, LibraryMapQuery{By: data.LibraryMapByTag})
	_, errScenes := e.Scenes(ctx, 1, nil, "", 1, 10)
	_, errDraw := e.Expedition(ctx, 1, nil, "", 5)
	_, errPeople := e.People(ctx, 1)
	_, errCompare := e.Compare(ctx, 1, 2, LibraryMapQuery{By: data.LibraryMapByTag})
	_, errTogether := e.DrawTogether(ctx, 1, 2, nil, 5)
	for i, err := range []error{errMap, errScenes, errDraw, errPeople, errCompare, errTogether} {
		if !errors.Is(err, apperrors.ErrLibraryMapDisabled) {
			t.Errorf("read %d while off: %v", i, err)
		}
	}
	if ex, err := e.Exploration(ctx, 1, time.Now()); ex != nil || err != nil {
		t.Errorf("exploration while off = %+v, %v", ex, err)
	}
}

func TestParseLibraryMapRef(t *testing.T) {
	for raw, want := range map[string]string{
		"tag:12": "tag:12", "tag:none": "tag:none", "actor:3": "actor:3", "studio:none": "studio:none",
		"site:WWW.Example.com": "site:example.com", "year:2020": "year:2020", "length:0": "length:0", "length:6": "length:6",
		"folder:2": "folder:2:", "folder:2:/a b/été/": "folder:2:a b/été", "files:2:a:b": "files:2:a:b", "folder:none": "folder:none",
	} {
		r, err := parseLibraryMapRef(raw)
		if err != nil || r.String() != want {
			t.Errorf("%s = %s, %v, want %s", raw, r, err, want)
		}
	}
	for _, raw := range []string{"", "tag", "tag:", "tag:0", "tag:-1", "tag:x", "nope:1", "year:0", "length:7", "length:-1",
		"folder:2:../etc", "folder:2:a/../b", "folder:2:a//b", "folder:x:a", "files:none", "site:", "folder:2:a\x00", "tag:99999999999", "site:" + strings.Repeat("a", 3000)} {
		if r, err := parseLibraryMapRef(raw); !apperrors.IsValidation(err) {
			t.Errorf("%q accepted: %+v, %v", raw, r, err)
		}
	}
	if _, err := parseLibraryMapPath([]string{"tag:1", "tag:2"}); !apperrors.IsValidation(err) {
		t.Errorf("two tags: %v", err)
	}
	if !LibraryMapUsesFolders(data.LibraryMapByFolder, nil) || !LibraryMapUsesFolders("", []string{"tag:1", "files:1:a"}) || LibraryMapUsesFolders("tags", []string{"tag:1"}) {
		t.Error("LibraryMapUsesFolders")
	}
}
