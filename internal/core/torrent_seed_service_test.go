package core

import (
	"context"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// memSeedRepo is an in-memory data.TorrentSeedRepository.
type memSeedRepo struct {
	mu        sync.Mutex
	settings  data.TorrentSeedingSettings
	policies  map[uint]data.TorrentSeedingPolicy
	nextID    uint
	states    map[uint]data.TorrentSeedingState
	log       []data.TorrentSeedingLogEntry
	snapshots map[string]data.TorrentTrackerSnapshot
}

func newMemSeedRepo(set data.TorrentSeedingSettings, policies ...data.TorrentSeedingPolicy) *memSeedRepo {
	r := &memSeedRepo{settings: set, policies: map[uint]data.TorrentSeedingPolicy{}, states: map[uint]data.TorrentSeedingState{},
		snapshots: map[string]data.TorrentTrackerSnapshot{}}
	for _, p := range policies {
		r.nextID++
		p.ID = r.nextID
		r.policies[p.ID] = p
	}
	return r
}

func (r *memSeedRepo) GetSettings() (*data.TorrentSeedingSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.settings
	return &s, nil
}

func (r *memSeedRepo) SaveSettings(s *data.TorrentSeedingSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settings = *s
	return nil
}

func (r *memSeedRepo) ListPolicies() ([]data.TorrentSeedingPolicy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]data.TorrentSeedingPolicy, 0, len(r.policies))
	for _, p := range r.policies {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TrackerHost < out[j].TrackerHost })
	return out, nil
}

func (r *memSeedRepo) GetPolicy(id uint) (*data.TorrentSeedingPolicy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.policies[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &p, nil
}

func (r *memSeedRepo) CreatePolicy(p *data.TorrentSeedingPolicy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	p.ID = r.nextID
	r.policies[p.ID] = *p
	return nil
}

func (r *memSeedRepo) UpdatePolicy(p *data.TorrentSeedingPolicy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.policies[p.ID] = *p
	return nil
}

func (r *memSeedRepo) DeletePolicy(id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.policies, id)
	return nil
}

func (r *memSeedRepo) ListStates() ([]data.TorrentSeedingState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]data.TorrentSeedingState, 0, len(r.states))
	for _, s := range r.states {
		out = append(out, s)
	}
	return out, nil
}

func (r *memSeedRepo) GetState(id uint) (*data.TorrentSeedingState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.states[id]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (r *memSeedRepo) SaveStates(states []data.TorrentSeedingState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range states {
		r.states[s.TorrentID] = s
	}
	return nil
}

func (r *memSeedRepo) AddLog(entries []data.TorrentSeedingLogEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log = append(r.log, entries...)
	return nil
}

func (r *memSeedRepo) ListLog(torrentID *uint, limit, offset int) ([]data.TorrentSeedingLogEntry, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentSeedingLogEntry
	for i := len(r.log) - 1; i >= 0; i-- {
		e := r.log[i]
		if torrentID == nil || (e.TorrentID != nil && *e.TorrentID == *torrentID) {
			out = append(out, e)
		}
	}
	total := int64(len(out))
	if offset < len(out) {
		out = out[offset:min(len(out), offset+limit)]
	} else {
		out = nil
	}
	return out, total, nil
}

func (r *memSeedRepo) PurgeLog(before time.Time, keep int) (int64, error) { return 0, nil }

func (r *memSeedRepo) UpsertSnapshots(rows []data.TorrentTrackerSnapshot) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range rows {
		r.snapshots[s.Day.Format("2006-01-02")+"|"+s.TrackerHost] = s
	}
	return nil
}

func (r *memSeedRepo) ListSnapshots(since time.Time) ([]data.TorrentTrackerSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.TorrentTrackerSnapshot
	for _, s := range r.snapshots {
		out = append(out, s)
	}
	return out, nil
}

func (r *memSeedRepo) PurgeSnapshots(before time.Time) (int64, error) { return 0, nil }

func (r *memSeedRepo) logActions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.log))
	for i, e := range r.log {
		out[i] = e.Action + ":" + e.TorrentName
	}
	return out
}

// existingFS makes every path exist except the given ones.
type fakeFileInfo struct{ fs.FileInfo }

func statExcept(missing ...string) func(string) (os.FileInfo, error) {
	return func(p string) (os.FileInfo, error) {
		for _, m := range missing {
			if strings.HasPrefix(p, m) {
				return nil, os.ErrNotExist
			}
		}
		return fakeFileInfo{}, nil
	}
}

// seedEnv is a running integration against the fake with the seeding service.
type seedEnv struct {
	*torrentTestEnv
	repo *memSeedRepo
	svc  *TorrentSeedService
	now  time.Time
	mu   sync.Mutex
}

func (e *seedEnv) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *seedEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func newSeedEnv(t *testing.T, set data.TorrentSeedingSettings, seed func(env *torrentTestEnv)) *seedEnv {
	t.Helper()
	se := &seedEnv{repo: newMemSeedRepo(set, basePolicy()), now: time.Now()}
	se.torrentTestEnv = newTorrentTestEnv(t, func(env *torrentTestEnv) {
		se.svc = NewTorrentSeedService(env.ti, env.repo, se.repo, zap.NewNop())
		se.svc.statFn = statExcept()
		se.svc.nowFn = se.clock
		seed(env)
	})
	return se
}

// waitSynced waits until every torrent of the fake is in the snapshot with its row.
func (e *seedEnv) waitSynced(t *testing.T, cond func(s *TorrentSnapshot) bool) {
	t.Helper()
	waitFor(t, "snapshot", func() bool {
		s := e.ti.Snapshot()
		if len(s.Torrents) != len(e.fake.Hashes()) {
			return false
		}
		for _, lt := range s.Torrents {
			if lt.DBID == 0 {
				return false
			}
		}
		return cond == nil || cond(s)
	})
}

func seedStateOf(env *torrentTestEnv, hash string) string {
	info, _ := env.fake.Torrent(hash)
	return info.State
}

func tagsOf(env *torrentTestEnv, hash string) string {
	info, _ := env.fake.Torrent(hash)
	return info.Tags
}

func TestTorrentSeedServiceRotation(t *testing.T) {
	set := baseSettings(2)
	set.MinActiveMinutes = 0
	env := newSeedEnv(t, set, func(env *torrentTestEnv) {
		f := qbittorrent.TorrentFile{Name: "x.mp4", Size: 10, Progress: 1, Priority: 1}
		seedTorrent(env, "aaaa", "A", 1, f)
		seedTorrent(env, "bbbb", "B", 1, f)
		seedTorrent(env, "cccc", "C", 1, f)
		seedTorrent(env, "dddd", "D", 0.5, f)
		for i, h := range []string{"aaaa", "bbbb", "cccc", "dddd"} {
			env.fake.UpdateTorrent(h, func(i2 *qbittorrent.TorrentInfo) { i2.Ratio = 0.1 * float64(i+1) })
		}
	})
	env.waitSynced(t, nil)
	ctx := context.Background()

	// dry run: nothing changes
	prev, err := env.svc.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashesOfItems(prev.Plan.Start); got != "aaaa,bbbb" || seedStateOf(env.torrentTestEnv, "aaaa") != qbittorrent.StateStoppedUP {
		t.Fatalf("preview starts %q, state %s", got, seedStateOf(env.torrentTestEnv, "aaaa"))
	}

	// run: the two lowest ratios start with the tag, the downloading one is never touched
	if _, err := env.svc.Run(ctx, nil, false); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"aaaa", "bbbb"} {
		if seedStateOf(env.torrentTestEnv, h) != qbittorrent.StateStalledUP || !strings.Contains(tagsOf(env.torrentTestEnv, h), "goonhub:seeding") {
			t.Fatalf("%s: state %s tags %q", h, seedStateOf(env.torrentTestEnv, h), tagsOf(env.torrentTestEnv, h))
		}
	}
	if seedStateOf(env.torrentTestEnv, "cccc") != qbittorrent.StateStoppedUP || seedStateOf(env.torrentTestEnv, "dddd") != qbittorrent.StateStoppedDL {
		t.Fatal("c or d changed")
	}
	if acts := env.repo.logActions(); len(acts) != 2 || acts[0] != "start:A" {
		t.Fatalf("log %v", acts)
	}

	// the user stops A by hand: after the grace, the rotation records an override and starts C
	env.fake.UpdateTorrent("aaaa", func(i *qbittorrent.TorrentInfo) { i.State = qbittorrent.StateStoppedUP })
	env.waitSynced(t, func(s *TorrentSnapshot) bool {
		a, _ := s.Torrent("aaaa")
		b, _ := s.Torrent("bbbb")
		return a.Info.State == qbittorrent.StateStoppedUP && b.Info.State == qbittorrent.StateStalledUP && strings.Contains(b.Info.Tags, "goonhub")
	})
	env.advance(5 * time.Minute)
	res, err := env.svc.Run(ctx, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Overrides != 1 || hashesOfItems(res.Plan.Start) != "cccc" {
		t.Fatalf("second run %+v starts %q", res.Summary, hashesOfItems(res.Plan.Start))
	}
	lt, _ := env.ti.Snapshot().Torrent("aaaa")
	view, err := env.svc.TorrentSeeding(lt.DBID)
	if err != nil {
		t.Fatal(err)
	}
	if view.State.Override != data.SeedOverrideStopped || view.Decision == nil || view.Decision.Reason != SeedReasonOverrideStopped || len(view.Log) == 0 {
		t.Fatalf("view %+v decision %+v", view.State, view.Decision)
	}
	env.waitSynced(t, func(s *TorrentSnapshot) bool {
		c, _ := s.Torrent("cccc")
		return c.Info.State == qbittorrent.StateStalledUP
	})
	env.advance(5 * time.Minute)
	if res, err = env.svc.Run(ctx, nil, false); err != nil || len(res.Plan.Start)+len(res.Plan.Stop) != 0 {
		t.Fatalf("third run %+v, %v", res, err)
	}

	// re-enabled: A is a candidate again; excluding B removes its tag and leaves it running
	if _, err := env.svc.UpdateTorrentSeeding(ctx, 1, lt.DBID, TorrentSeedingUpdate{ReEnable: true}); err != nil {
		t.Fatal(err)
	}
	b, _ := env.ti.Snapshot().Torrent("bbbb")
	yes := true
	if _, err := env.svc.UpdateTorrentSeeding(ctx, 1, b.DBID, TorrentSeedingUpdate{Excluded: &yes}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tagsOf(env.torrentTestEnv, "bbbb"), "goonhub:seeding") || seedStateOf(env.torrentTestEnv, "bbbb") != qbittorrent.StateStalledUP {
		t.Fatalf("excluded b: tags %q state %s", tagsOf(env.torrentTestEnv, "bbbb"), seedStateOf(env.torrentTestEnv, "bbbb"))
	}
	if _, err := env.svc.UpdateTorrentSeeding(ctx, 1, b.DBID, TorrentSeedingUpdate{Pinned: &yes, Excluded: &yes}); err == nil {
		t.Fatal("expected pinned and excluded together to be refused")
	}

	// lowering the cap to 1: B (excluded, unmanaged now) keeps the slot, C is stopped
	env.waitSynced(t, func(s *TorrentSnapshot) bool {
		b, _ := s.Torrent("bbbb")
		return !strings.Contains(b.Info.Tags, "goonhub")
	})
	set.MaxActive = 1
	_ = env.repo.SaveSettings(&set)
	res, err = env.svc.Run(ctx, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if hashesOfItems(res.Plan.Stop) != "cccc" || len(res.Plan.Start) != 0 || seedStateOf(env.torrentTestEnv, "cccc") != qbittorrent.StateStoppedUP {
		t.Fatalf("cap 1: stops %q starts %q", hashesOfItems(res.Plan.Stop), hashesOfItems(res.Plan.Start))
	}
	if len(env.fake.Deleted()) != 0 {
		t.Fatal("the rotation deleted a torrent")
	}
}

func TestTorrentSeedServiceMissingFilesAndDashboard(t *testing.T) {
	set := baseSettings(5)
	env := newSeedEnv(t, set, func(env *torrentTestEnv) {
		seedTorrent(env, "aaaa", "Gone", 1, qbittorrent.TorrentFile{Name: "Gone/x.mp4", Size: 10, Progress: 1, Priority: 1})
		seedTorrent(env, "bbbb", "Here", 1, qbittorrent.TorrentFile{Name: "Here/x.mp4", Size: 10, Progress: 1, Priority: 1})
		env.fake.UpdateTorrent("aaaa", func(i *qbittorrent.TorrentInfo) { i.Uploaded, i.Downloaded, i.SeedingTime = 50, 100, 10 })
		env.fake.SetTrackers("bbbb", []qbittorrent.Tracker{{URL: "https://tracker.example.org/abcdef0123456789abcdef0123456789/announce", Status: qbittorrent.TrackerNotWorking, Msg: "Unregistered torrent"}})
	})
	env.svc.statFn = statExcept("/media/data/Gone")
	env.waitSynced(t, func(s *TorrentSnapshot) bool {
		for _, lt := range s.Torrents {
			if lt.Files == nil {
				return false
			}
		}
		return true
	})
	ctx := context.Background()
	res, err := env.svc.Run(ctx, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if hashesOfItems(res.Plan.Start) != "bbbb" || res.Plan.Decisions["aaaa"].Reason != SeedReasonMissingFiles {
		t.Fatalf("starts %q, decision of the missing one %+v", hashesOfItems(res.Plan.Start), res.Plan.Decisions["aaaa"])
	}

	// tracker messages of the running torrents, then the dashboard
	env.waitSynced(t, func(s *TorrentSnapshot) bool {
		b, _ := s.Torrent("bbbb")
		return b.Info.State == qbittorrent.StateStalledUP
	})
	env.svc.refreshTrackerMessages(ctx)
	dash, err := env.svc.Trackers(userAccess(1, PermTorrentsView), 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(dash.Trackers) != 1 || dash.Trackers[0].Host != "tracker.example.org" || dash.Trackers[0].Uploaded != nil || dash.Trackers[0].URLs != nil {
		t.Fatalf("dashboard %+v", dash.Trackers)
	}
	tr := dash.Trackers[0]
	if tr.IssueCount != 2 || tr.HnRRiskCount != 1 || tr.Seeding != 1 {
		t.Fatalf("tracker %+v", tr)
	}
	for _, is := range tr.Issues {
		if strings.Contains(is.Message, "abcdef0123456789") {
			t.Fatalf("passkey in a message: %q", is.Message)
		}
	}
	full, _ := env.svc.Trackers(userAccess(1, PermTorrentsView, PermTorrentsTrackers, PermFilesViewSize), 30)
	if full.Trackers[0].Uploaded == nil || *full.Trackers[0].Uploaded != 50 || len(full.Trackers[0].URLs) == 0 {
		t.Fatalf("full dashboard %+v", full.Trackers[0])
	}
	if err := env.svc.WriteSnapshot(); err != nil {
		t.Fatal(err)
	}
	dash, _ = env.svc.Trackers(userAccess(1, PermTorrentsView), 30)
	if len(dash.History) != 1 || dash.History[0].Torrents != 2 || dash.History[0].Uploaded != nil || dash.History[0].Ratio == nil {
		t.Fatalf("history %+v", dash.History)
	}
}

func TestTorrentSeedServiceSettingsAndPolicies(t *testing.T) {
	repo := newMemSeedRepo(data.DefaultTorrentSeedingSettings(), DefaultTorrentSeedingPolicy())
	ti := NewTorrentIntegration(&memQBSettingsRepo{}, &memStoragePathRepo{}, newMemTorrentRepo(), nil, NewTorrentHooks(nil), nil, "", nil)
	svc := NewTorrentSeedService(ti, newMemTorrentRepo(), repo, nil)

	bad := []TorrentSeedSettingsUpdate{
		{IntervalSeconds: 10, MaxActive: 1, MaxChangesPerRun: 1, ManagedTag: "x", TrackerCheckMinutes: 1, SnapshotRetentionDays: 1, LogRetentionDays: 1},
		{IntervalSeconds: 60, MaxActive: 1, MaxChangesPerRun: 1, ManagedTag: "a,b", TrackerCheckMinutes: 1, SnapshotRetentionDays: 1, LogRetentionDays: 1},
		{IntervalSeconds: 60, MaxActive: 1, MaxChangesPerRun: 0, ManagedTag: "x", TrackerCheckMinutes: 1, SnapshotRetentionDays: 1, LogRetentionDays: 1},
	}
	for i, b := range bad {
		if _, err := svc.UpdateSettings(1, b); err == nil {
			t.Fatalf("bad settings %d accepted", i)
		}
	}
	saved, err := svc.UpdateSettings(1, TorrentSeedSettingsUpdate{Enabled: true, IntervalSeconds: 60, MaxActive: 150, MinActiveMinutes: 30,
		MaxChangesPerRun: 20, ManagedTag: " goonhub:seeding ", TrackerCheckMinutes: 10, SnapshotRetentionDays: 400, LogRetentionDays: 14})
	if err != nil || !saved.Enabled || saved.ManagedTag != "goonhub:seeding" || saved.MaxActive != 150 {
		t.Fatalf("saved %+v, %v", saved, err)
	}

	p, err := svc.CreatePolicy(TorrentSeedPolicyInput{TrackerHost: "https://Tracker.Example.org:443/abc/announce", Enabled: true,
		MinSeedingMinutes: 4320, TargetRatio: 1, PriorityOrder: []string{"ratio", "hnr", "ratio"}, ExcludeTags: []string{" keep "}})
	if err != nil || p.TrackerHost != "tracker.example.org" || strings.Join(p.PriorityOrder, ",") != "ratio,hnr" || p.ExcludeTags[0] != "keep" {
		t.Fatalf("policy %+v, %v", p, err)
	}
	if _, err := svc.CreatePolicy(TorrentSeedPolicyInput{TrackerHost: "tracker.example.org"}); err == nil {
		t.Fatal("duplicate host accepted")
	}
	if _, err := svc.CreatePolicy(TorrentSeedPolicyInput{TrackerHost: "x.org", PriorityOrder: []string{"nope"}}); err == nil {
		t.Fatal("unknown criterion accepted")
	}
	limit := 10
	if _, err := svc.CreatePolicy(TorrentSeedPolicyInput{TrackerHost: "y.org", MinSeedingMinutes: 60, MaxSeedingMinutes: &limit}); err == nil {
		t.Fatal("max below min accepted")
	}
	view, err := svc.SettingsView()
	if err != nil || len(view.Policies) != 2 || len(view.Criteria) != len(SeedCriteria) {
		t.Fatalf("view %+v, %v", view, err)
	}
	var def data.TorrentSeedingPolicy
	for _, pol := range view.Policies {
		if pol.TrackerHost == "" {
			def = pol
		}
	}
	if err := svc.DeletePolicy(def.ID); err == nil {
		t.Fatal("the default policy was deleted")
	}
	upd, err := svc.UpdatePolicy(def.ID, TorrentSeedPolicyInput{TrackerHost: "ignored.org", Enabled: true, MinSeedingMinutes: 10})
	if err != nil || upd.TrackerHost != "" || upd.MinSeedingMinutes != 10 {
		t.Fatalf("default update %+v, %v", upd, err)
	}
	if err := svc.DeletePolicy(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Preview(context.Background()); err == nil {
		t.Fatal("expected the preview to need the integration")
	}
}
