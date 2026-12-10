package core

import (
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

var planNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// seedT builds a complete torrent (stopped, unmanaged, past the default minimum of 60 min,
// ratio 2: satisfied) of tracker "a.example"; opts change it.
func seedT(hash string, opts ...func(*SeedTorrent)) SeedTorrent {
	t := SeedTorrent{DBID: uint(len(hash)*1000) + uint(hash[0]), Hash: hash, Name: "T " + hash, Host: "a.example",
		State: qbittorrent.StateStoppedUP, Progress: 1, Ratio: 2, SeedingTime: 7200, Size: 100,
		AddedAt: planNow.Add(-48 * time.Hour), LastActivity: planNow.Add(-time.Minute)}
	for _, o := range opts {
		o(&t)
	}
	return t
}

func running(t *SeedTorrent)                 { t.State = qbittorrent.StateStalledUP }
func managed(t *SeedTorrent)                 { t.Managed = true }
func host(h string) func(*SeedTorrent)       { return func(t *SeedTorrent) { t.Host = h } }
func ratio(r float64) func(*SeedTorrent)     { return func(t *SeedTorrent) { t.Ratio = r } }
func seedingTime(s int64) func(*SeedTorrent) { return func(t *SeedTorrent) { t.SeedingTime = s } }
func leechers(n int64) func(*SeedTorrent)    { return func(t *SeedTorrent) { t.Leechers = n } }
func lastAction(a string, ago time.Duration) func(*SeedTorrent) {
	return func(t *SeedTorrent) {
		at := planNow.Add(-ago)
		t.Seed.LastAction, t.Seed.LastActionAt = a, &at
	}
}

func basePolicy() data.TorrentSeedingPolicy {
	return data.TorrentSeedingPolicy{ID: 1, Enabled: true, MinSeedingMinutes: 60, TargetRatio: 1, SeedSatisfied: true,
		PriorityOrder: []string{SeedByHnR, SeedByRatio, SeedByLeechers, SeedByOldest}}
}

func baseSettings(maxActive int) data.TorrentSeedingSettings {
	return data.TorrentSeedingSettings{MaxActive: maxActive, MinActiveMinutes: 60, MaxChangesPerRun: 50, ManagedTag: "goonhub:seeding"}
}

func hashesOfItems(items []SeedPlanItem) string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Hash
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func TestPlanSeeding(t *testing.T) {
	tests := []struct {
		name      string
		settings  data.TorrentSeedingSettings
		policies  func() []data.TorrentSeedingPolicy
		torrents  []SeedTorrent
		start     string
		stop      string
		overrides map[string]string
		reasons   map[string]string
		after     int
	}{
		{
			name:     "global cap, hit-and-run first then lowest ratio",
			settings: baseSettings(2),
			torrents: []SeedTorrent{
				seedT("sat"),
				seedT("lowratio", ratio(0.2)),
				seedT("hnr", seedingTime(60)),
				seedT("midratio", ratio(0.5)),
			},
			start:   "hnr,lowratio",
			reasons: map[string]string{"hnr": SeedReasonSelectedHnR, "lowratio": SeedReasonSelectedRatio, "midratio": SeedReasonGlobalCap, "sat": SeedReasonGlobalCap},
			after:   2,
		},
		{
			name:     "furthest from the minimum seeding time first",
			settings: baseSettings(1),
			torrents: []SeedTorrent{seedT("almost", seedingTime(3500)), seedT("far", seedingTime(10))},
			start:    "far",
		},
		{
			name:     "leechers break ratio ties",
			settings: baseSettings(1),
			torrents: []SeedTorrent{seedT("few", ratio(0.5), leechers(1)), seedT("many", ratio(0.5), leechers(9))},
			start:    "many",
		},
		{
			name:     "per tracker cap",
			settings: baseSettings(3),
			policies: func() []data.TorrentSeedingPolicy {
				a := basePolicy()
				a.ID, a.TrackerHost, a.MaxActive = 2, "a.example", 1
				return []data.TorrentSeedingPolicy{basePolicy(), a}
			},
			torrents: []SeedTorrent{
				seedT("a1", ratio(0.1)), seedT("a2", ratio(0.2)),
				seedT("b1", host("b.example"), ratio(0.3)), seedT("b2", host("b.example"), ratio(0.4)), seedT("b3", host("b.example"), ratio(0.5)),
			},
			start:   "a1,b1,b2",
			reasons: map[string]string{"a2": SeedReasonTrackerCap, "b3": SeedReasonGlobalCap},
		},
		{
			name:     "round robin across trackers inside a group",
			settings: baseSettings(2),
			torrents: []SeedTorrent{
				seedT("a1", seedingTime(0)), seedT("a2", seedingTime(1)),
				seedT("b1", host("b.example"), seedingTime(5)), seedT("b2", host("b.example"), seedingTime(6)),
			},
			start: "a1,b1",
		},
		{
			name:     "unmanaged seeding torrents take the slots",
			settings: baseSettings(2),
			torrents: []SeedTorrent{seedT("u1", running), seedT("u2", running), seedT("cand", ratio(0.1))},
			start:    "",
			stop:     "",
			reasons:  map[string]string{"u1": SeedReasonUnmanaged, "cand": SeedReasonGlobalCap},
			after:    2,
		},
		{
			name:     "a managed torrent is displaced by a higher priority one",
			settings: baseSettings(1),
			torrents: []SeedTorrent{
				seedT("old", running, managed, lastAction(data.SeedActionStart, 5*time.Hour)),
				seedT("hnr", seedingTime(0)),
			},
			start: "hnr",
			stop:  "old",
			after: 1,
		},
		{
			name:     "a running torrent is not swapped for a stopped one of its group",
			settings: baseSettings(1),
			torrents: []SeedTorrent{
				seedT("run", running, managed, seedingTime(3000), lastAction(data.SeedActionStart, 5*time.Hour)),
				seedT("far", seedingTime(0)),
			},
			start:   "",
			stop:    "",
			reasons: map[string]string{"run": SeedReasonSelectedHnR, "far": SeedReasonGlobalCap},
		},
		{
			name:     "a recently started torrent stays (min active time)",
			settings: baseSettings(1),
			torrents: []SeedTorrent{
				seedT("fresh", running, managed, lastAction(data.SeedActionStart, 10*time.Minute)),
				seedT("hnr", seedingTime(0)),
			},
			start:   "",
			stop:    "",
			reasons: map[string]string{"fresh": SeedReasonSticky, "hnr": SeedReasonGlobalCap},
		},
		{
			name:      "user stopped a torrent the rotation started: override, never restarted",
			settings:  baseSettings(5),
			torrents:  []SeedTorrent{seedT("x", managed, ratio(0.1), lastAction(data.SeedActionStart, time.Hour))},
			start:     "",
			overrides: map[string]string{"x": data.SeedOverrideStopped},
			reasons:   map[string]string{"x": SeedReasonOverrideStopped},
		},
		{
			name:      "user started a torrent the rotation stopped: override, never stopped",
			settings:  baseSettings(0),
			torrents:  []SeedTorrent{seedT("x", managed, running, lastAction(data.SeedActionStop, time.Hour))},
			stop:      "",
			overrides: map[string]string{"x": data.SeedOverrideStarted},
			reasons:   map[string]string{"x": SeedReasonOverrideStarted},
			after:     1,
		},
		{
			name:     "no override right after an action (grace)",
			settings: baseSettings(5),
			torrents: []SeedTorrent{seedT("x", managed, ratio(0.1), lastAction(data.SeedActionStart, 30*time.Second))},
			start:    "x",
		},
		{
			name:     "a stored override stays until re-enabled",
			settings: baseSettings(5),
			torrents: []SeedTorrent{seedT("x", managed, ratio(0.1), func(t *SeedTorrent) { t.Seed.Override = data.SeedOverrideStopped })},
			start:    "",
			reasons:  map[string]string{"x": SeedReasonOverrideStopped},
		},
		{
			name:     "exclusions, errors, missing files, unregistered, downloading",
			settings: baseSettings(50),
			policies: func() []data.TorrentSeedingPolicy {
				p := basePolicy()
				p.ExcludeCategories, p.ExcludeTags = []string{"private-stuff"}, []string{"keep"}
				return []data.TorrentSeedingPolicy{p}
			},
			torrents: []SeedTorrent{
				seedT("cat", ratio(0.1), func(t *SeedTorrent) { t.Category = "Private-Stuff" }),
				seedT("tag", ratio(0.1), func(t *SeedTorrent) { t.Tags = []string{"x", "keep"} }),
				seedT("user", ratio(0.1), func(t *SeedTorrent) { t.Seed.Excluded = true }),
				seedT("err", ratio(0.1), func(t *SeedTorrent) { t.State = qbittorrent.StateMissingFiles }),
				seedT("missing", ratio(0.1), func(t *SeedTorrent) { t.Missing = true }),
				seedT("unreg", ratio(0.1), func(t *SeedTorrent) { t.Unregistered = true }),
				seedT("dl", ratio(0.1), func(t *SeedTorrent) { t.Progress, t.State = 0.5, qbittorrent.StateStoppedDL }),
				seedT("ok", ratio(0.1)),
			},
			start: "ok",
			reasons: map[string]string{"cat": SeedReasonExcludedCat, "tag": SeedReasonExcludedTag, "user": SeedReasonExcluded,
				"err": SeedReasonError, "missing": SeedReasonMissingFiles, "unreg": SeedReasonUnregistered, "dl": SeedReasonDownloading},
		},
		{
			name:     "downloading torrents are never stopped nor counted",
			settings: baseSettings(0),
			torrents: []SeedTorrent{seedT("dl", managed, func(t *SeedTorrent) { t.Progress, t.State = 0.3, qbittorrent.StateDownloading })},
			stop:     "",
			after:    0,
		},
		{
			name:     "managed unregistered or missing torrents are stopped",
			settings: baseSettings(10),
			torrents: []SeedTorrent{
				seedT("unreg", running, managed, func(t *SeedTorrent) { t.Unregistered = true }),
				seedT("gone", running, managed, func(t *SeedTorrent) { t.Missing = true }),
				seedT("userrun", running, func(t *SeedTorrent) { t.Unregistered = true }),
			},
			stop: "gone,unreg",
		},
		{
			name:     "pinned torrents always seed, above the cap",
			settings: baseSettings(1),
			torrents: []SeedTorrent{seedT("u", running), seedT("pin", func(t *SeedTorrent) { t.Seed.Pinned = true })},
			start:    "pin",
			after:    2,
		},
		{
			name:     "change limit",
			settings: data.TorrentSeedingSettings{MaxActive: 10, MaxChangesPerRun: 2},
			torrents: []SeedTorrent{seedT("a", ratio(0.1)), seedT("b", ratio(0.2)), seedT("c", ratio(0.3))},
			start:    "a,b",
			reasons:  map[string]string{"c": SeedReasonChangeLimit},
		},
		{
			name:     "idle managed torrents are rotated out, rotated-out ones cool down",
			settings: baseSettings(10),
			policies: func() []data.TorrentSeedingPolicy {
				p := basePolicy()
				p.IdleMinutes, p.CooldownMinutes = 360, 1440
				return []data.TorrentSeedingPolicy{p}
			},
			torrents: []SeedTorrent{
				seedT("idle", running, managed, lastAction(data.SeedActionStart, 10*time.Hour), func(t *SeedTorrent) { t.LastActivity = planNow.Add(-8 * time.Hour) }),
				seedT("busy", running, managed, lastAction(data.SeedActionStart, 10*time.Hour)),
				seedT("idlehnr", running, managed, seedingTime(0), lastAction(data.SeedActionStart, 10*time.Hour), func(t *SeedTorrent) { t.LastActivity = planNow.Add(-8 * time.Hour) }),
				seedT("cool", func(t *SeedTorrent) { at := planNow.Add(-time.Hour); t.Seed.RotatedOutAt = &at }),
				seedT("warm", func(t *SeedTorrent) { at := planNow.Add(-48 * time.Hour); t.Seed.RotatedOutAt = &at }),
			},
			start:   "warm",
			stop:    "idle",
			reasons: map[string]string{"idle": SeedReasonIdle, "cool": SeedReasonCooldown, "idlehnr": SeedReasonSelectedHnR},
		},
		{
			name:     "maximum seeding time and satisfied torrents when the policy does not keep them",
			settings: baseSettings(10),
			policies: func() []data.TorrentSeedingPolicy {
				p := basePolicy()
				limit := 100
				p.MaxSeedingMinutes = &limit
				b := basePolicy()
				b.ID, b.TrackerHost, b.SeedSatisfied = 2, "b.example", false
				return []data.TorrentSeedingPolicy{p, b}
			},
			torrents: []SeedTorrent{
				seedT("old", running, managed, seedingTime(7000)),
				seedT("oldlowratio", seedingTime(7000), ratio(0.1)),
				seedT("bsat", host("b.example"), running, managed),
				seedT("bratio", host("b.example"), ratio(0.5)),
			},
			start:   "bratio,oldlowratio",
			stop:    "bsat,old",
			reasons: map[string]string{"old": SeedReasonMaxSeedingTime, "bsat": SeedReasonSatisfied},
		},
		{
			name:     "a disabled policy leaves its tracker alone",
			settings: baseSettings(10),
			policies: func() []data.TorrentSeedingPolicy {
				b := basePolicy()
				b.ID, b.TrackerHost, b.Enabled = 2, "b.example", false
				return []data.TorrentSeedingPolicy{basePolicy(), b}
			},
			torrents: []SeedTorrent{seedT("b1", host("B.example"), ratio(0.1)), seedT("b2", host("b.example"), running, managed), seedT("a1", ratio(0.1))},
			start:    "a1",
			reasons:  map[string]string{"b1": SeedReasonPolicyDisabled, "b2": SeedReasonPolicyDisabled},
		},
		{
			name:     "lowering the cap stops the lowest priority managed torrents first",
			settings: baseSettings(1),
			torrents: []SeedTorrent{
				seedT("hi", running, managed, ratio(0.1), lastAction(data.SeedActionStart, 5*time.Hour)),
				seedT("lo", running, managed, ratio(0.9), lastAction(data.SeedActionStart, 5*time.Hour)),
			},
			stop:  "lo",
			after: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			policies := []data.TorrentSeedingPolicy{basePolicy()}
			if tc.policies != nil {
				policies = tc.policies()
			}
			plan := PlanSeeding(SeedPlanInput{Now: planNow, Settings: tc.settings, Policies: policies, Torrents: tc.torrents})
			if got := hashesOfItems(plan.Start); got != tc.start {
				t.Errorf("start = %q, want %q", got, tc.start)
			}
			if got := hashesOfItems(plan.Stop); got != tc.stop {
				t.Errorf("stop = %q, want %q", got, tc.stop)
			}
			gotOv := map[string]string{}
			for _, o := range plan.Overrides {
				gotOv[o.Hash] = o.Override
			}
			if len(gotOv) != len(tc.overrides) {
				t.Errorf("overrides = %v, want %v", gotOv, tc.overrides)
			}
			for h, want := range tc.overrides {
				if gotOv[h] != want {
					t.Errorf("override of %s = %q, want %q", h, gotOv[h], want)
				}
			}
			for h, want := range tc.reasons {
				if got := plan.Decisions[h].Reason; got != want {
					t.Errorf("reason of %s = %q, want %q", h, got, want)
				}
			}
			if tc.after != 0 && plan.ActiveAfter != tc.after {
				t.Errorf("active after = %d, want %d", plan.ActiveAfter, tc.after)
			}
			if plan.ActiveAfter > max(tc.settings.MaxActive, plan.ActiveNow) && !hasPinned(tc.torrents) {
				t.Errorf("active after %d above the cap %d", plan.ActiveAfter, tc.settings.MaxActive)
			}
		})
	}
}

func hasPinned(ts []SeedTorrent) bool {
	for _, t := range ts {
		if t.Seed.Pinned {
			return true
		}
	}
	return false
}

// A big library: the plan respects the caps, starts the most at risk torrents first and is
// stable (same input, same plan).
func TestPlanSeedingLargeLibrary(t *testing.T) {
	var torrents []SeedTorrent
	for i := 0; i < 1800; i++ {
		h := host("a.example")
		if i%3 == 0 {
			h = host("b.example")
		}
		torrents = append(torrents, seedT("x"+strconv.Itoa(i), h, ratio(float64(i%50)/10), seedingTime(int64(i*13%9000))))
	}
	set := baseSettings(200)
	set.MaxChangesPerRun = 5000
	in := SeedPlanInput{Now: planNow, Settings: set, Policies: []data.TorrentSeedingPolicy{basePolicy()}, Torrents: torrents}
	p1 := PlanSeeding(in)
	p2 := PlanSeeding(in)
	if len(p1.Start) != 200 || p1.ActiveAfter != 200 {
		t.Fatalf("starts %d, active after %d", len(p1.Start), p1.ActiveAfter)
	}
	if hashesOfItems(p1.Start) != hashesOfItems(p2.Start) {
		t.Fatal("the plan is not stable")
	}
	for _, it := range p1.Start {
		if it.Group != SeedGroupHnR {
			t.Fatalf("%s started in group %s while hit-and-run torrents wait", it.Hash, it.Group)
		}
	}
}
