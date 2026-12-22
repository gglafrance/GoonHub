package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

func TestTVSettings_Defaults(t *testing.T) {
	cfg := DefaultTVSettings()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("invalid defaults: %v", err)
	}
	if cfg.Enabled || cfg.PersonalEnabled {
		t.Fatal("a deployment must change nothing until an administrator turns the TV on")
	}
	stored, err := decodeTVSettings([]byte(`{"enabled": true, "gap_seconds": 0}`))
	if err != nil || !stored.Enabled || stored.GapSeconds != 0 || stored.RepeatHours != cfg.RepeatHours {
		t.Fatalf("decoded = %+v, %v", stored, err)
	}
	if broken, err := decodeTVSettings([]byte(`{"enabled": true, "horizon_hours": 0}`)); err == nil || broken.Enabled {
		t.Fatalf("invalid stored settings = %+v, %v", broken, err)
	}
}

func TestTVSettings_Validate(t *testing.T) {
	for name, change := range map[string]func(*TVSettings){
		"zone":     func(s *TVSettings) { s.TimeZone = "Mars/Olympus" },
		"horizon":  func(s *TVSettings) { s.HorizonHours = 1 },
		"repeat":   func(s *TVSettings) { s.RepeatHours = 0 },
		"short":    func(s *TVSettings) { s.ShortMode = "loop" },
		"max<min":  func(s *TVSettings) { s.MinDuration, s.MaxDuration = 100, 50 },
		"channels": func(s *TVSettings) { s.MaxChannels = 0 },
	} {
		cfg := DefaultTVSettings()
		change(&cfg)
		if err := cfg.Validate(); !apperrors.IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	cfg := DefaultTVSettings()
	cfg.TimeZone = "Europe/Paris"
	if err := cfg.Validate(); err != nil || cfg.Location().String() != "Europe/Paris" {
		t.Fatalf("zone = %v, %v", cfg.Location(), err)
	}
	if !cfg.affectsSchedule(DefaultTVSettings()) {
		t.Fatal("another time zone does not outdate the schedules")
	}
	cfg = DefaultTVSettings()
	cfg.Enabled, cfg.ShowViewers = true, false
	if cfg.affectsSchedule(DefaultTVSettings()) {
		t.Fatal("a viewing setting outdates the schedules")
	}
}

func TestValidateTVRules(t *testing.T) {
	yes, one, rating := true, 1, 4.0
	for name, f := range map[string]data.Filters{
		"watched": {Watched: &yes}, "liked": {Liked: &yes}, "rated": {Rated: &yes}, "rating": {MinRating: &rating}, "o": {MinJizzCount: &one},
		"markers": {HasMarkers: &yes}, "labels": {MarkerLabels: []string{"x"}}, "size": {MinSize: &one}, "resolution": {Resolution: "8K+"},
	} {
		if _, err := validateTVRules(data.TVRules{Filters: f}, "rules"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, r := range map[string]data.TVRules{
		"order": {Order: "best"}, "orientation": {Orientation: "round"}, "year": {MinYear: 12}, "years": {MinYear: 2010, MaxYear: 2000},
	} {
		if _, err := validateTVRules(r, "rules"); !apperrors.IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	got, err := validateTVRules(data.TVRules{Filters: data.Filters{Query: " beach ", Sort: SortMyRatingDesc}}, "rules")
	if err != nil || got.Filters.Query != "beach" || got.Filters.Sort != "" || got.Order != TVOrderRandom {
		t.Fatalf("cleaned = %+v, %v", got, err)
	}
}

func TestTVRulesMatch(t *testing.T) {
	released := time.Date(2005, 6, 1, 0, 0, 0, 0, time.UTC)
	scene := &data.TVPoolScene{Width: 1080, Height: 1920, ReleaseDate: &released}
	unknown := &data.TVPoolScene{}
	for _, c := range []struct {
		name  string
		rules data.TVRules
		scene *data.TVPoolScene
		want  bool
	}{
		{"anything", data.TVRules{}, unknown, true},
		{"portrait", data.TVRules{Orientation: "portrait"}, scene, true},
		{"landscape", data.TVRules{Orientation: "landscape"}, scene, false},
		{"unknown shape", data.TVRules{Orientation: "portrait"}, unknown, false},
		{"square", data.TVRules{Orientation: "square"}, &data.TVPoolScene{Width: 1000, Height: 1020}, true},
		{"decade", data.TVRules{MinYear: 2000, MaxYear: 2009}, scene, true},
		{"since", data.TVRules{MinYear: 2006}, scene, false},
		{"until", data.TVRules{MaxYear: 2005}, scene, true},
		{"no date", data.TVRules{MaxYear: 2005}, unknown, false},
	} {
		if got := tvRulesMatch(c.rules, c.scene); got != c.want {
			t.Errorf("%s = %v", c.name, got)
		}
	}
}

func TestApplyTVInput(t *testing.T) {
	slot := data.TVSlot{Days: []int{1}, Start: "22:00", End: "06:00"}
	bad := func(change func(*data.TVSlot)) *[]data.TVSlot {
		s := slot
		change(&s)
		return &[]data.TVSlot{s}
	}
	for name, in := range map[string]TVChannelInput{
		"no name":  {Name: ptrTo("  ")},
		"number":   {Number: ptrTo(10000)},
		"icon":     {Icon: ptrTo("mdi:home")},
		"color":    {Color: ptrTo("red")},
		"audience": {Audience: ptrTo("friends")},
		"no role":  {Audience: ptrTo("roles"), Roles: &[]string{}},
		"no day":   {Slots: bad(func(s *data.TVSlot) { s.Days = nil })},
		"day":      {Slots: bad(func(s *data.TVSlot) { s.Days = []int{7} })},
		"clock":    {Slots: bad(func(s *data.TVSlot) { s.Start = "25:00" })},
		"slot":     {Slots: bad(func(s *data.TVSlot) { s.Rules.Filters.Liked = ptrTo(true) })},
		"option":   {Options: &data.TVChannelOptions{RepeatHours: ptrTo(0)}},
		"seed":     {Seed: ptrTo(int64(0))},
	} {
		ch := &data.TVChannel{Name: "x", Audience: data.TVAudienceEveryone}
		if err := applyTVInput(ch, in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, template := range TVTemplates() {
		ch := &data.TVChannel{Audience: data.TVAudienceEveryone}
		slots := []data.TVSlot(template.Slots)
		if err := applyTVInput(ch, TVChannelInput{Name: &template.Name, Description: &template.Description, Icon: &template.Icon, Color: &template.Color,
			Rules: &template.Rules, Slots: &slots, Options: &template.Options}); err != nil {
			t.Errorf("template %s: %v", template.Key, err)
		}
	}
}

func TestTVEntries(t *testing.T) {
	t0 := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	row := func(id uint, from, seconds int, block int64) data.TVProgrammeRow {
		r := data.TVProgrammeRow{Live: id != 0}
		r.StartsAt, r.Block = t0.Add(time.Duration(from)*time.Second), block
		r.EndsAt = r.StartsAt.Add(time.Duration(seconds) * time.Second)
		if id != 0 {
			r.SceneID = &id
		}
		return r
	}
	// The block started 100 s before the first row
	block := t0.Unix() - 100
	rows := []data.TVProgrammeRow{row(1, 0, 20, block), row(2, 20, 20, block), row(3, 43, 600, 0), row(0, 646, 600, 0),
		row(4, 1249, 30, 0), row(5, 1282, 30, 0), row(6, 1315, 600, 0)}
	type entry struct {
		kind  string
		count int
		scene uint
	}
	check := func(tiny bool, want ...entry) []TVEntry {
		t.Helper()
		got := tvEntries(rows, tiny)
		if len(got) != len(want) {
			t.Fatalf("%d entries, want %d: %+v", len(got), len(want), got)
		}
		for i, w := range want {
			if got[i].Kind != w.kind || got[i].Count != w.count || got[i].SceneID != w.scene {
				t.Errorf("entry %d = %+v, want %+v", i, got[i], w)
			}
		}
		return got
	}
	entries := check(false, entry{TVEntryBlock, 2, 1}, entry{TVEntryScene, 1, 3}, entry{TVEntryUnavailable, 1, 0}, entry{TVEntryScene, 1, 4}, entry{TVEntryScene, 1, 5}, entry{TVEntryScene, 1, 6})
	if entries[0].StartsAt.Unix() != block || !entries[0].EndsAt.Equal(t0.Add(40*time.Second)) {
		t.Fatalf("block = %v to %v", entries[0].StartsAt, entries[0].EndsAt)
	}
	check(true, entry{TVEntryBlock, 2, 1}, entry{TVEntryScene, 1, 3}, entry{TVEntryUnavailable, 1, 0}, entry{TVEntryBlock, 2, 4}, entry{TVEntryScene, 1, 6})
}

type tvFakePresence map[uint]bool

func (p tvFakePresence) Invisible(_ context.Context, userID uint) (bool, error) {
	if userID == 99 {
		return false, errors.New("down")
	}
	return p[userID], nil
}

func TestTVViewers(t *testing.T) {
	v, ctx, now := newTVViewers(tvFakePresence{3: true}), context.Background(), time.Now()
	v.beat(ctx, 1, "a", 10, now)
	v.beat(ctx, 1, "b", 10, now)
	v.beat(ctx, 2, "a", 10, now)
	v.beat(ctx, 3, "a", 10, now)  // invisible
	v.beat(ctx, 99, "a", 10, now) // unknown
	if n := v.count(10, now); n != 2 {
		t.Fatalf("%d viewers, want 2", n)
	}
	v.beat(ctx, 2, "a", 11, now)
	if a, b := v.count(10, now), v.count(11, now); a != 1 || b != 1 {
		t.Fatalf("after zapping: %d and %d", a, b)
	}
	v.leave(2, "a")
	if n := v.count(11, now); n != 0 {
		t.Fatalf("%d viewers after leaving", n)
	}
	if n := v.count(10, now.Add(2*tvViewerTTL)); n != 0 {
		t.Fatalf("%d viewers without heartbeat", n)
	}
	for i := range 50 {
		v.beat(ctx, 5, string(rune('A'+i)), 12, now)
	}
	if len(v.tabs) > tvViewerTabs+5 {
		t.Fatalf("%d tabs kept", len(v.tabs))
	}
}

func TestTVFileMissing(t *testing.T) {
	root := t.TempDir()
	mount, empty := filepath.Join(root, "mount"), filepath.Join(root, "unmounted")
	for _, dir := range []string{mount, empty} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(mount, "a.mp4")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		file:                              false,
		"":                                false,
		filepath.Join(mount, "b.mp4"):     true,
		filepath.Join(mount, "x", "y.ts"): true,
		filepath.Join(empty, "b.mp4"):     false, // the storage is not mounted
		filepath.Join(empty, "x", "y.ts"): false,
	} {
		if got := tvFileMissing(path); got != want {
			t.Errorf("%q missing = %v, want %v", path, got, want)
		}
	}
}

func TestTVMayWatch(t *testing.T) {
	cfg := DefaultTVSettings()
	cfg.Enabled = true
	s := &TVService{settings: &cfg}
	owner := uint(7)
	everyone := &data.TVChannel{Enabled: true, Audience: data.TVAudienceEveryone}
	mods := &data.TVChannel{Enabled: true, Audience: data.TVAudienceRoles, Roles: []string{"moderator"}}
	nobody := &data.TVChannel{Enabled: true, Audience: data.TVAudienceRoles}
	own := &data.TVChannel{Enabled: true, OwnerUserID: &owner}
	user := NewUserAccess(7, "user", false, PermTVWatch, PermTVPersonal)
	admin := NewUserAccess(1, "admin", true)
	check := func(ch *data.TVChannel, viewer *UserAccess, want bool) {
		t.Helper()
		if got := s.mayWatch(ch, viewer); got != want {
			t.Errorf("may watch = %v, want %v", got, want)
		}
	}
	check(everyone, user, true)
	check(everyone, nil, false)
	check(&data.TVChannel{Audience: data.TVAudienceEveryone}, admin, false) // off
	check(mods, user, false)
	check(mods, NewUserAccess(8, "moderator", false), true)
	check(mods, admin, true)
	check(nobody, user, false)
	check(own, user, false) // personal channels are off
	cfg.PersonalEnabled = true
	check(own, user, true)
	check(own, admin, false)
	check(own, NewUserAccess(7, "user", false, PermTVWatch), false)
	cfg.Enabled = false
	check(everyone, admin, false)
}

func TestTVChannelOptions(t *testing.T) {
	cfg := DefaultTVSettings()
	options, minDuration, maxDuration := tvChannelOptions(cfg, data.TVChannelOptions{GapSeconds: ptrTo(0), MinDuration: ptrTo(30), ShortMode: ptrTo(tv.ShortSkip)})
	if options.Gap != 0 || options.Repeat != 24*time.Hour || options.ShortMode != tv.ShortSkip || minDuration != 30 || maxDuration != 0 {
		t.Fatalf("options = %+v, %d, %d", options, minDuration, maxDuration)
	}
}
