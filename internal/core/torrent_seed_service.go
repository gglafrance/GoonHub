package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TorrentSeedService runs the seeding rotation (torrent_seed_planner.go) and serves the
// seeding settings, policies, per-torrent seeding state and the tracker dashboard
// (docs/TORRENTS.md, "Seeding policies, trackers and RSS"). Background tasks (while the
// integration is enabled): the rotation loop (only when its switch is on), and the tracker
// statistics loop (tracker messages of the running torrents, daily snapshots, purges).
//
// Safety: the rotation only starts and stops complete torrents through qBittorrent
// (torrents/start, torrents/stop) and adds/removes its tag. It never deletes, moves or
// rechecks anything, never touches downloading torrents.
type TorrentSeedService struct {
	integration *TorrentIntegration
	torrents    data.TorrentRepository
	repo        data.TorrentSeedRepository
	logger      *zap.Logger

	runMu    sync.Mutex
	wake     chan struct{}
	messages trackerMessageCache
	missing  sync.Map // hash -> seedMissingEntry
	statFn   func(path string) (os.FileInfo, error)
	nowFn    func() time.Time

	lastMu  sync.RWMutex
	lastRun *SeedRunSummary
}

// seedMissingEntry caches a disk check of a torrent's files.
type seedMissingEntry struct {
	missing   bool
	checkedAt time.Time
}

// seedMissingTTL is how long a disk check of a torrent's files is trusted.
const seedMissingTTL = 6 * time.Hour

// seedLogKeep bounds the activity log rows.
const seedLogKeep = 20000

// NewTorrentSeedService creates the service and registers its background tasks.
func NewTorrentSeedService(integration *TorrentIntegration, torrents data.TorrentRepository, repo data.TorrentSeedRepository, logger *zap.Logger) *TorrentSeedService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentSeedService{integration: integration, torrents: torrents, repo: repo,
		logger: logger.With(zap.String("component", "torrent_seeding")), wake: make(chan struct{}, 1),
		statFn: os.Stat, nowFn: time.Now}
	h := integration.Hooks()
	h.AddBackgroundTask("torrent_seeding", s.rotationLoop)
	h.AddBackgroundTask("torrent_tracker_stats", s.statsLoop)
	return s
}

// SeedRunSummary is the outcome of one rotation run.
type SeedRunSummary struct {
	At          time.Time `json:"at"`
	DryRun      bool      `json:"dry_run"`
	Started     int       `json:"started"`
	Stopped     int       `json:"stopped"`
	Overrides   int       `json:"overrides"`
	ActiveNow   int       `json:"active_now"`
	ActiveAfter int       `json:"active_after"`
	Error       string    `json:"error,omitempty"`
}

// SeedRunResult is a run (or a dry run): the plan and its summary.
type SeedRunResult struct {
	Summary SeedRunSummary `json:"summary"`
	Plan    *SeedPlan      `json:"plan"`
}

// --- settings and policies ---

// settings returns the stored settings or the defaults.
func (s *TorrentSeedService) settings() (data.TorrentSeedingSettings, error) {
	row, err := s.repo.GetSettings()
	if err != nil {
		return data.TorrentSeedingSettings{}, apperrors.NewInternalError("failed to read the seeding settings", err)
	}
	if row == nil {
		return data.DefaultTorrentSeedingSettings(), nil
	}
	return *row, nil
}

// TorrentSeedSettingsView is GET /admin/torrents/seeding.
type TorrentSeedSettingsView struct {
	Settings data.TorrentSeedingSettings `json:"settings"`
	Policies []data.TorrentSeedingPolicy `json:"policies"`
	Criteria []SeedCriterionInfo         `json:"criteria"`
	LastRun  *SeedRunSummary             `json:"last_run"`
	// Trackers are the tracker hosts of the torrents (to create policies)
	Trackers []string `json:"trackers"`
}

// SettingsView returns the settings, the policies and the last run.
func (s *TorrentSeedService) SettingsView() (*TorrentSeedSettingsView, error) {
	set, err := s.settings()
	if err != nil {
		return nil, err
	}
	policies, err := s.repo.ListPolicies()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the seeding policies", err)
	}
	if policies == nil {
		policies = []data.TorrentSeedingPolicy{}
	}
	hosts := map[string]bool{}
	if rows, err := s.torrents.List(false); err == nil {
		for _, r := range rows {
			if r.TrackerHost != "" {
				hosts[r.TrackerHost] = true
			}
		}
	}
	return &TorrentSeedSettingsView{Settings: set, Policies: policies, Criteria: SeedCriteria, LastRun: s.LastRun(), Trackers: sortedKeys(hosts)}, nil
}

// TorrentSeedSettingsUpdate is PUT /admin/torrents/seeding.
type TorrentSeedSettingsUpdate struct {
	Enabled               bool   `json:"enabled"`
	IntervalSeconds       int    `json:"interval_seconds"`
	MaxActive             int    `json:"max_active"`
	MinActiveMinutes      int    `json:"min_active_minutes"`
	MaxChangesPerRun      int    `json:"max_changes_per_run"`
	ManagedTag            string `json:"managed_tag"`
	TrackerCheckMinutes   int    `json:"tracker_check_minutes"`
	SnapshotRetentionDays int    `json:"snapshot_retention_days"`
	LogRetentionDays      int    `json:"log_retention_days"`
}

// UpdateSettings validates and stores the settings, then wakes the loops.
func (s *TorrentSeedService) UpdateSettings(userID uint, req TorrentSeedSettingsUpdate) (*data.TorrentSeedingSettings, error) {
	tag := strings.TrimSpace(req.ManagedTag)
	switch {
	case req.IntervalSeconds < 30 || req.IntervalSeconds > 86400:
		return nil, apperrors.NewValidationErrorWithField("interval_seconds", "the interval must be between 30 seconds and 1 day")
	case req.MaxActive < 0 || req.MaxActive > 100000:
		return nil, apperrors.NewValidationErrorWithField("max_active", "invalid maximum of seeding torrents")
	case req.MinActiveMinutes < 0 || req.MinActiveMinutes > 100000:
		return nil, apperrors.NewValidationErrorWithField("min_active_minutes", "invalid minimum active time")
	case req.MaxChangesPerRun < 1 || req.MaxChangesPerRun > 5000:
		return nil, apperrors.NewValidationErrorWithField("max_changes_per_run", "between 1 and 5000 changes per run")
	case tag == "" || strings.ContainsAny(tag, ",\x00\r\n") || len([]rune(tag)) > 100:
		return nil, apperrors.NewValidationErrorWithField("managed_tag", "invalid tag")
	case req.TrackerCheckMinutes < 1 || req.TrackerCheckMinutes > 1440:
		return nil, apperrors.NewValidationErrorWithField("tracker_check_minutes", "between 1 minute and 1 day")
	case req.SnapshotRetentionDays < 1 || req.SnapshotRetentionDays > 3650:
		return nil, apperrors.NewValidationErrorWithField("snapshot_retention_days", "between 1 and 3650 days")
	case req.LogRetentionDays < 1 || req.LogRetentionDays > 3650:
		return nil, apperrors.NewValidationErrorWithField("log_retention_days", "between 1 and 3650 days")
	}
	row := data.TorrentSeedingSettings{ID: 1, Enabled: req.Enabled, IntervalSeconds: req.IntervalSeconds, MaxActive: req.MaxActive,
		MinActiveMinutes: req.MinActiveMinutes, MaxChangesPerRun: req.MaxChangesPerRun, ManagedTag: tag,
		TrackerCheckMinutes: req.TrackerCheckMinutes, SnapshotRetentionDays: req.SnapshotRetentionDays,
		LogRetentionDays: req.LogRetentionDays, UpdatedBy: &userID}
	if err := s.repo.SaveSettings(&row); err != nil {
		return nil, apperrors.NewInternalError("failed to save the seeding settings", err)
	}
	s.logger.Info("Seeding settings updated", zap.Uint("user_id", userID), zap.Bool("enabled", row.Enabled), zap.Int("max_active", row.MaxActive))
	s.poke()
	saved, err := s.settings()
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// TorrentSeedPolicyInput is the body of the policy routes.
type TorrentSeedPolicyInput struct {
	TrackerHost       string   `json:"tracker_host"`
	Enabled           bool     `json:"enabled"`
	MinSeedingMinutes int      `json:"min_seeding_minutes"`
	TargetRatio       float64  `json:"target_ratio"`
	MaxSeedingMinutes *int     `json:"max_seeding_minutes"`
	MaxActive         int      `json:"max_active"`
	SeedSatisfied     bool     `json:"seed_satisfied"`
	IdleMinutes       int      `json:"idle_minutes"`
	CooldownMinutes   int      `json:"cooldown_minutes"`
	PriorityOrder     []string `json:"priority_order"`
	ExcludeCategories []string `json:"exclude_categories"`
	ExcludeTags       []string `json:"exclude_tags"`
}

// normalizeTrackerHost accepts a host or an announce URL and returns the lower-case host.
func normalizeTrackerHost(in string) string {
	in = strings.TrimSpace(in)
	if strings.Contains(in, "://") {
		return torrentmeta.TrackerHost(in)
	}
	if i := strings.IndexAny(in, "/?#"); i >= 0 {
		in = in[:i]
	}
	if i := strings.LastIndex(in, ":"); i >= 0 && !strings.Contains(in[i+1:], "]") {
		in = in[:i]
	}
	return strings.ToLower(strings.Trim(in, "[]"))
}

// validatePolicy checks a policy input and builds the row (host normalized).
func validatePolicy(in TorrentSeedPolicyInput, isDefault bool) (data.TorrentSeedingPolicy, error) {
	host := ""
	if !isDefault {
		host = normalizeTrackerHost(in.TrackerHost)
		if host == "" {
			return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("tracker_host", "a tracker host is required")
		}
	}
	switch {
	case in.MinSeedingMinutes < 0 || in.MinSeedingMinutes > 525600:
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("min_seeding_minutes", "between 0 and 365 days")
	case in.TargetRatio < 0 || in.TargetRatio > 1000 || math.IsNaN(in.TargetRatio):
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("target_ratio", "invalid ratio")
	case in.MaxSeedingMinutes != nil && *in.MaxSeedingMinutes < in.MinSeedingMinutes:
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("max_seeding_minutes", "the maximum seeding time must be at least the minimum")
	case in.MaxActive < 0 || in.MaxActive > 100000:
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("max_active", "invalid maximum")
	case in.IdleMinutes < 0 || in.IdleMinutes > 525600:
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("idle_minutes", "invalid idle time")
	case in.CooldownMinutes < 0 || in.CooldownMinutes > 525600:
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("cooldown_minutes", "invalid cooldown")
	}
	order := []string{}
	seen := map[string]bool{}
	for _, c := range in.PriorityOrder {
		if !isSeedCriterion(c) {
			return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("priority_order", "unknown criterion: "+c)
		}
		if !seen[c] {
			seen[c] = true
			order = append(order, c)
		}
	}
	cats, err := cleanTags(in.ExcludeCategories)
	if err != nil {
		return data.TorrentSeedingPolicy{}, apperrors.NewValidationErrorWithField("exclude_categories", "invalid category")
	}
	tags, err := cleanTags(in.ExcludeTags)
	if err != nil {
		return data.TorrentSeedingPolicy{}, err
	}
	return data.TorrentSeedingPolicy{TrackerHost: host, Enabled: in.Enabled, MinSeedingMinutes: in.MinSeedingMinutes,
		TargetRatio: in.TargetRatio, MaxSeedingMinutes: in.MaxSeedingMinutes, MaxActive: in.MaxActive,
		SeedSatisfied: in.SeedSatisfied, IdleMinutes: in.IdleMinutes, CooldownMinutes: in.CooldownMinutes,
		PriorityOrder: order, ExcludeCategories: cats, ExcludeTags: tags}, nil
}

// CreatePolicy adds the policy of a tracker host.
func (s *TorrentSeedService) CreatePolicy(in TorrentSeedPolicyInput) (*data.TorrentSeedingPolicy, error) {
	p, err := validatePolicy(in, false)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.ListPolicies()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the seeding policies", err)
	}
	for _, e := range existing {
		if e.TrackerHost == p.TrackerHost {
			return nil, apperrors.NewConflictError("seeding policy", "this tracker already has a policy")
		}
	}
	if err := s.repo.CreatePolicy(&p); err != nil {
		return nil, apperrors.NewInternalError("failed to create the seeding policy", err)
	}
	s.poke()
	return &p, nil
}

// UpdatePolicy changes a policy (the host of the default policy stays "").
func (s *TorrentSeedService) UpdatePolicy(id uint, in TorrentSeedPolicyInput) (*data.TorrentSeedingPolicy, error) {
	current, err := s.repo.GetPolicy(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("seeding policy", id)
		}
		return nil, apperrors.NewInternalError("failed to read the seeding policy", err)
	}
	p, err := validatePolicy(in, current.TrackerHost == "")
	if err != nil {
		return nil, err
	}
	if p.TrackerHost != current.TrackerHost {
		existing, err := s.repo.ListPolicies()
		if err != nil {
			return nil, apperrors.NewInternalError("failed to list the seeding policies", err)
		}
		for _, e := range existing {
			if e.TrackerHost == p.TrackerHost {
				return nil, apperrors.NewConflictError("seeding policy", "this tracker already has a policy")
			}
		}
	}
	p.ID, p.CreatedAt = current.ID, current.CreatedAt
	if err := s.repo.UpdatePolicy(&p); err != nil {
		return nil, apperrors.NewInternalError("failed to update the seeding policy", err)
	}
	s.poke()
	return &p, nil
}

// DeletePolicy removes the policy of a tracker (the default one cannot be removed).
func (s *TorrentSeedService) DeletePolicy(id uint) error {
	current, err := s.repo.GetPolicy(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("seeding policy", id)
		}
		return apperrors.NewInternalError("failed to read the seeding policy", err)
	}
	if current.TrackerHost == "" {
		return apperrors.NewValidationError("the default policy cannot be removed")
	}
	if err := s.repo.DeletePolicy(id); err != nil {
		return apperrors.NewInternalError("failed to delete the seeding policy", err)
	}
	s.poke()
	return nil
}

// poke wakes the rotation loop (settings changed).
func (s *TorrentSeedService) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// LastRun returns the summary of the last run (nil before the first one).
func (s *TorrentSeedService) LastRun() *SeedRunSummary {
	s.lastMu.RLock()
	defer s.lastMu.RUnlock()
	if s.lastRun == nil {
		return nil
	}
	cp := *s.lastRun
	return &cp
}

// --- inputs ---

// hostIndex maps torrent hashes to the host of their first tracker URL (sync/maindata).
func hostIndex(snap *TorrentSnapshot) map[string]string {
	out := map[string]string{}
	urls := make([]string, 0, len(snap.TrackerTorrents))
	for u := range snap.TrackerTorrents {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	for _, u := range urls {
		host := torrentmeta.TrackerHost(u)
		if host == "" {
			continue
		}
		for _, h := range snap.TrackerTorrents[u] {
			if _, ok := out[h]; !ok {
				out[h] = host
			}
		}
	}
	return out
}

// seedInputs builds the planner's view of every torrent in qBittorrent.
func (s *TorrentSeedService) seedInputs(snap *TorrentSnapshot, tag string) ([]SeedTorrent, map[uint]*data.Torrent, error) {
	rows, err := s.torrents.List(false)
	if err != nil {
		return nil, nil, apperrors.NewInternalError("failed to list torrents", err)
	}
	states, err := s.repo.ListStates()
	if err != nil {
		return nil, nil, apperrors.NewInternalError("failed to list the seeding states", err)
	}
	byTorrentID := make(map[string]*data.Torrent, len(rows))
	byDBID := make(map[uint]*data.Torrent, len(rows))
	for i := range rows {
		byTorrentID[rows[i].TorrentID] = &rows[i]
		byDBID[rows[i].ID] = &rows[i]
	}
	stateOf := make(map[uint]data.TorrentSeedingState, len(states))
	for _, st := range states {
		stateOf[st.TorrentID] = st
	}
	hosts := hostIndex(snap)
	messages := s.messages.all()
	now := s.nowFn()
	out := make([]SeedTorrent, 0, len(snap.Torrents))
	for hash, lt := range snap.Torrents {
		i := lt.Info
		row := byTorrentID[hash]
		dbID := lt.DBID
		if dbID == 0 && row != nil {
			dbID = row.ID
		}
		host := ""
		if row != nil {
			host = row.TrackerHost
		}
		if host == "" {
			host = torrentmeta.TrackerHost(i.Tracker)
		}
		if host == "" {
			host = hosts[hash]
		}
		tags := i.TagList()
		t := SeedTorrent{DBID: dbID, Hash: hash, Name: i.Name, Host: host, Category: i.Category, Tags: tags, State: i.State,
			Progress: i.Progress, Ratio: i.Ratio, SeedingTime: i.SeedingTime, Size: i.Size, Uploaded: i.Uploaded,
			Downloaded: i.Downloaded, Leechers: i.NumIncomplete, Seeders: i.NumComplete, Managed: containsExact(tags, tag)}
		if t.Leechers <= 0 {
			t.Leechers = i.NumLeechs
		}
		if t.Seeders <= 0 {
			t.Seeders = i.NumSeeds
		}
		if i.AddedOn > 0 {
			t.AddedAt = time.Unix(i.AddedOn, 0)
		}
		if i.LastActivity > 0 {
			t.LastActivity = time.Unix(i.LastActivity, 0)
		}
		if m, ok := messages[hash]; ok {
			t.Unregistered = m.Unregistered
		}
		if e, ok := s.missing.Load(hash); ok {
			entry := e.(seedMissingEntry)
			if now.Sub(entry.checkedAt) < seedMissingTTL {
				t.Missing = entry.missing
			}
		}
		if dbID != 0 {
			if st, ok := stateOf[dbID]; ok {
				t.Seed = st
			}
			t.Seed.TorrentID = dbID
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hash < out[j].Hash })
	return out, byDBID, nil
}

func containsExact(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// checkMissing stats the wanted files of a torrent (its content from qBittorrent) and caches
// the result. Unmapped torrents are reported present (nothing to check).
func (s *TorrentSeedService) checkMissing(lt *LiveTorrent) bool {
	mapper := s.integration.Mapper()
	missing := false
	files := lt.Files
	if files == nil && lt.DBID != 0 {
		if rows, err := s.torrents.ListFiles(lt.DBID); err == nil {
			for _, f := range rows {
				files = append(files, qbittorrent.TorrentFile{Index: f.FileIndex, Name: f.Path, Priority: f.Priority, Progress: f.Progress})
			}
		}
	}
	checked := 0
	for _, f := range files {
		if f.Priority == qbittorrent.PriorityDoNotDownload {
			continue
		}
		local, _, ok := mapper.LocalFilePath(lt.Info.SavePath, f.Name)
		if !ok {
			continue
		}
		checked++
		if _, err := s.statFn(local); err != nil && errors.Is(err, os.ErrNotExist) {
			missing = true
			break
		}
	}
	if checked == 0 && files == nil && lt.Info.ContentPath != "" {
		if local, _, ok := mapper.ToLocal(lt.Info.ContentPath); ok {
			if _, err := s.statFn(local); err != nil && errors.Is(err, os.ErrNotExist) {
				missing = true
			}
		}
	}
	s.missing.Store(lt.ID(), seedMissingEntry{missing: missing, checkedAt: s.nowFn()})
	return missing
}

// plan computes the rotation plan. With checkDisk, the files of the torrents to start are
// checked on disk first (missing ones are excluded and the plan computed again).
func (s *TorrentSeedService) plan(snap *TorrentSnapshot, set data.TorrentSeedingSettings, checkDisk bool) (*SeedPlan, map[uint]*data.Torrent, []SeedTorrent, error) {
	policies, err := s.repo.ListPolicies()
	if err != nil {
		return nil, nil, nil, apperrors.NewInternalError("failed to list the seeding policies", err)
	}
	for attempt := 0; ; attempt++ {
		inputs, rows, err := s.seedInputs(snap, set.ManagedTag)
		if err != nil {
			return nil, nil, nil, err
		}
		plan := PlanSeeding(SeedPlanInput{Now: s.nowFn(), Settings: set, Policies: policies, Torrents: inputs})
		if !checkDisk || attempt >= 3 {
			return plan, rows, inputs, nil
		}
		found := false
		for _, it := range plan.Start {
			if lt, ok := snap.Torrent(it.Hash); ok && s.checkMissing(lt) {
				found = true
			}
		}
		if !found {
			return plan, rows, inputs, nil
		}
	}
}

// --- runs ---

// Preview computes what the rotation would do now (nothing is changed).
func (s *TorrentSeedService) Preview(ctx context.Context) (*SeedRunResult, error) {
	return s.Run(ctx, nil, true)
}

// Run computes the plan and applies it (unless dryRun). userID is the user asking for it
// (nil: the scheduled rotation).
func (s *TorrentSeedService) Run(ctx context.Context, userID *uint, dryRun bool) (*SeedRunResult, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	snap := s.integration.Snapshot()
	if snap.SyncedAt.IsZero() {
		return nil, apperrors.NewConflictError("torrents", "qBittorrent is not synced yet")
	}
	set, err := s.settings()
	if err != nil {
		return nil, err
	}
	s.runMu.Lock()
	defer s.runMu.Unlock()
	plan, rows, _, err := s.plan(snap, set, true)
	if err != nil {
		return nil, err
	}
	now := s.nowFn()
	res := &SeedRunResult{Plan: plan, Summary: SeedRunSummary{At: now, DryRun: dryRun, Started: len(plan.Start),
		Stopped: len(plan.Stop), Overrides: len(plan.Overrides), ActiveNow: plan.ActiveNow, ActiveAfter: plan.ActiveAfter}}
	if dryRun {
		return res, nil
	}
	if err := s.apply(ctx, client, plan, rows, set, userID, now); err != nil {
		res.Summary.Error = err.Error()
		s.setLastRun(res.Summary)
		return res, err
	}
	s.setLastRun(res.Summary)
	if len(plan.Start)+len(plan.Stop) > 0 {
		s.logger.Info("Seeding rotation applied", zap.Int("started", len(plan.Start)), zap.Int("stopped", len(plan.Stop)),
			zap.Int("overrides", len(plan.Overrides)), zap.Int("active_after", plan.ActiveAfter))
		s.integration.RequestSync()
	}
	return res, nil
}

func (s *TorrentSeedService) setLastRun(sum SeedRunSummary) {
	s.lastMu.Lock()
	defer s.lastMu.Unlock()
	s.lastRun = &sum
}

// apply sends the stops and starts of a plan and records the states and the log.
func (s *TorrentSeedService) apply(ctx context.Context, client qbittorrent.Client, plan *SeedPlan, rows map[uint]*data.Torrent, set data.TorrentSeedingSettings, userID *uint, now time.Time) error {
	states, err := s.repo.ListStates()
	if err != nil {
		return apperrors.NewInternalError("failed to list the seeding states", err)
	}
	stateOf := make(map[uint]data.TorrentSeedingState, len(states))
	for _, st := range states {
		stateOf[st.TorrentID] = st
	}
	changed := map[uint]data.TorrentSeedingState{}
	state := func(id uint) data.TorrentSeedingState {
		if st, ok := changed[id]; ok {
			return st
		}
		st := stateOf[id]
		st.TorrentID = id
		return st
	}
	var logs []data.TorrentSeedingLogEntry
	logEntry := func(it SeedPlanItem, action, reason string) {
		var tid *uint
		if it.DBID != 0 {
			id := it.DBID
			tid = &id
		}
		logs = append(logs, data.TorrentSeedingLogEntry{TorrentID: tid, TorrentName: it.Name, TrackerHost: it.Host,
			Action: action, Reason: reason, UserID: userID, CreatedAt: now})
	}
	t := now

	for _, ov := range plan.Overrides {
		if ov.DBID == 0 {
			continue
		}
		st := state(ov.DBID)
		st.Override, st.OverrideAt = ov.Override, &t
		changed[ov.DBID] = st
		logEntry(ov.SeedPlanItem, data.SeedLogOverride, "override_"+ov.Override)
	}

	var firstErr error
	if hashes := planHashes(plan.Stop); len(hashes) > 0 {
		if err := chunked(hashes, 200, func(h []string) error { return client.Stop(ctx, h) }); err != nil {
			firstErr = mapClientError(err)
			for _, it := range plan.Stop {
				logEntry(it, data.SeedLogError, "stop failed: "+err.Error())
			}
		} else {
			for _, it := range plan.Stop {
				if it.DBID != 0 {
					st := state(it.DBID)
					st.LastAction, st.LastActionAt, st.RotatedOutAt = data.SeedActionStop, &t, &t
					changed[it.DBID] = st
				}
				logEntry(it, data.SeedLogStop, it.Reason)
			}
		}
	}
	if hashes := planHashes(plan.Start); len(hashes) > 0 && firstErr == nil {
		err := chunked(hashes, 200, func(h []string) error {
			if err := client.AddTags(ctx, h, []string{set.ManagedTag}); err != nil {
				return err
			}
			return client.Start(ctx, h)
		})
		if err != nil {
			firstErr = mapClientError(err)
			for _, it := range plan.Start {
				logEntry(it, data.SeedLogError, "start failed: "+err.Error())
			}
		} else {
			for _, it := range plan.Start {
				if it.DBID != 0 {
					st := state(it.DBID)
					st.LastAction, st.LastActionAt = data.SeedActionStart, &t
					changed[it.DBID] = st
				}
				logEntry(it, data.SeedLogStart, it.Reason)
			}
		}
	}
	if len(changed) > 0 {
		list := make([]data.TorrentSeedingState, 0, len(changed))
		for id, st := range changed {
			if _, ok := rows[id]; !ok {
				continue // no torrents row (FK): nothing to remember
			}
			list = append(list, st)
		}
		if err := s.repo.SaveStates(list); err != nil && firstErr == nil {
			firstErr = apperrors.NewInternalError("failed to save the seeding states", err)
		}
	}
	if err := s.repo.AddLog(logs); err != nil {
		s.logger.Warn("Failed to write the seeding log", zap.Error(err))
	}
	return firstErr
}

func planHashes(items []SeedPlanItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Hash)
	}
	return out
}

func chunked(items []string, size int, fn func([]string) error) error {
	for start := 0; start < len(items); start += size {
		if err := fn(items[start:min(start+size, len(items))]); err != nil {
			return err
		}
	}
	return nil
}

// rotationLoop runs the rotation every interval while its switch is on (background task).
func (s *TorrentSeedService) rotationLoop(ctx context.Context) {
	// wait for the first sync
	for s.integration.Snapshot().SyncedAt.IsZero() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	for {
		interval := 5 * time.Minute
		set, err := s.settings()
		if err == nil {
			interval = time.Duration(set.IntervalSeconds) * time.Second
			if set.Enabled {
				if _, err := s.Run(ctx, nil, false); err != nil && ctx.Err() == nil {
					s.logger.Warn("Seeding rotation failed", zap.Error(err))
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		case <-s.wake:
		}
	}
}

// --- per torrent ---

// TorrentSeedingView is GET /torrents/:id/seeding.
type TorrentSeedingView struct {
	RotationEnabled bool                          `json:"rotation_enabled"`
	Live            bool                          `json:"live"`
	TrackerHost     string                        `json:"tracker_host"`
	Policy          data.TorrentSeedingPolicy     `json:"policy"`
	SeedingTime     int64                         `json:"seeding_time"`
	MinSeedingTime  int64                         `json:"min_seeding_time"`
	MaxSeedingTime  *int64                        `json:"max_seeding_time"`
	HnRRemaining    int64                         `json:"hnr_remaining"`
	Ratio           float64                       `json:"ratio"`
	TargetRatio     float64                       `json:"target_ratio"`
	Managed         bool                          `json:"managed"`
	ManagedTag      string                        `json:"managed_tag"`
	State           data.TorrentSeedingState      `json:"state"`
	Decision        *SeedDecision                 `json:"decision"`
	TrackerMessage  string                        `json:"tracker_message,omitempty"`
	Unregistered    bool                          `json:"unregistered"`
	ShareLimits     TorrentShareLimits            `json:"share_limits"`
	Log             []data.TorrentSeedingLogEntry `json:"log"`
}

// TorrentSeeding returns the seeding state of one torrent and why the rotation keeps it
// active or stopped (decision of a dry run).
func (s *TorrentSeedService) TorrentSeeding(id uint) (*TorrentSeedingView, error) {
	row, err := s.torrents.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("torrent", id)
		}
		return nil, apperrors.NewInternalError("failed to read the torrent", err)
	}
	set, err := s.settings()
	if err != nil {
		return nil, err
	}
	policies, err := s.repo.ListPolicies()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the seeding policies", err)
	}
	st, err := s.repo.GetState(id)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the seeding state", err)
	}
	snap := s.integration.Snapshot()
	lt, live := snap.Torrent(row.TorrentID)
	host := row.TrackerHost
	if host == "" && live {
		host = torrentmeta.TrackerHost(lt.Info.Tracker)
		if host == "" {
			host = hostIndex(snap)[row.TorrentID]
		}
	}
	p := *newSeedPolicies(policies).forHost(host)
	view := &TorrentSeedingView{RotationEnabled: set.Enabled, Live: live, TrackerHost: host, Policy: p,
		SeedingTime: row.SeedingTime, Ratio: row.Ratio, TargetRatio: p.TargetRatio, ManagedTag: set.ManagedTag,
		MinSeedingTime: int64(p.MinSeedingMinutes) * 60}
	if p.MaxSeedingMinutes != nil {
		v := int64(*p.MaxSeedingMinutes) * 60
		view.MaxSeedingTime = &v
	}
	if st != nil {
		view.State = *st
	}
	view.State.TorrentID = id
	if live {
		i := lt.Info
		view.SeedingTime, view.Ratio = i.SeedingTime, i.Ratio
		view.Managed = containsExact(i.TagList(), set.ManagedTag)
		view.ShareLimits = TorrentShareLimits{RatioLimit: i.RatioLimit, SeedingTimeLimit: i.SeedingTimeLimit, InactiveSeedingTimeLimit: i.InactiveSeedingTimeLimit}
		if m, ok := s.messages.get(row.TorrentID); ok {
			view.TrackerMessage, view.Unregistered = m.Msg, m.Unregistered
		}
		if !snap.SyncedAt.IsZero() {
			if plan, _, _, err := s.plan(snap, set, false); err == nil {
				if d, ok := plan.Decisions[row.TorrentID]; ok {
					view.Decision = &d
				}
			}
		}
	}
	view.HnRRemaining = SeedHnRRemaining(view.SeedingTime, &p)
	logs, _, err := s.repo.ListLog(&id, 20, 0)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the seeding log", err)
	}
	if logs == nil {
		logs = []data.TorrentSeedingLogEntry{}
	}
	view.Log = logs
	return view, nil
}

// TorrentSeedingUpdate is PUT /torrents/:id/seeding.
type TorrentSeedingUpdate struct {
	Pinned   *bool `json:"pinned"`
	Excluded *bool `json:"excluded"`
	// ReEnable clears a manual override: the rotation manages the torrent again from its
	// current state
	ReEnable bool `json:"re_enable"`
}

// UpdateTorrentSeeding pins, excludes or re-enables a torrent. Excluding it removes the
// rotation's tag (the torrent keeps running or stopped as it is).
func (s *TorrentSeedService) UpdateTorrentSeeding(ctx context.Context, userID, id uint, req TorrentSeedingUpdate) (*TorrentSeedingView, error) {
	row, err := s.torrents.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("torrent", id)
		}
		return nil, apperrors.NewInternalError("failed to read the torrent", err)
	}
	if req.Pinned != nil && req.Excluded != nil && *req.Pinned && *req.Excluded {
		return nil, apperrors.NewValidationError("a torrent cannot be pinned and excluded")
	}
	set, err := s.settings()
	if err != nil {
		return nil, err
	}
	if err := s.updateState(ctx, userID, row, set, req); err != nil {
		return nil, err
	}
	return s.TorrentSeeding(id)
}

// updateState applies a seeding update (serialized with the runs).
func (s *TorrentSeedService) updateState(ctx context.Context, userID uint, row *data.Torrent, set data.TorrentSeedingSettings, req TorrentSeedingUpdate) error {
	id := row.ID
	s.runMu.Lock()
	defer s.runMu.Unlock()
	cur, err := s.repo.GetState(id)
	if err != nil {
		return apperrors.NewInternalError("failed to read the seeding state", err)
	}
	st := data.TorrentSeedingState{TorrentID: id}
	if cur != nil {
		st = *cur
	}
	uid := userID
	now := s.nowFn()
	var reasons []string
	if req.Pinned != nil && *req.Pinned != st.Pinned {
		st.Pinned = *req.Pinned
		if st.Pinned {
			st.Excluded = false
			reasons = append(reasons, "pinned")
		} else {
			reasons = append(reasons, "unpinned")
		}
	}
	if req.Excluded != nil && *req.Excluded != st.Excluded {
		st.Excluded = *req.Excluded
		if st.Excluded {
			st.Pinned = false
			st.LastAction, st.LastActionAt = "", nil
			reasons = append(reasons, "excluded")
			if lt, ok := s.integration.Snapshot().Torrent(row.TorrentID); ok && containsExact(lt.Info.TagList(), set.ManagedTag) {
				if client, err := s.integration.Client(); err == nil {
					if err := client.RemoveTags(ctx, []string{lt.ID()}, []string{set.ManagedTag}); err != nil {
						return mapClientError(err)
					}
					s.integration.RequestSync()
				}
			}
		} else {
			reasons = append(reasons, "included")
		}
	}
	if req.ReEnable && st.Override != "" {
		st.Override, st.OverrideAt = "", nil
		st.LastAction, st.LastActionAt = "", nil
		reasons = append(reasons, "re-enabled")
	}
	if len(reasons) > 0 {
		if err := s.repo.SaveStates([]data.TorrentSeedingState{st}); err != nil {
			return apperrors.NewInternalError("failed to save the seeding state", err)
		}
		tid := id
		entries := make([]data.TorrentSeedingLogEntry, 0, len(reasons))
		for _, r := range reasons {
			entries = append(entries, data.TorrentSeedingLogEntry{TorrentID: &tid, TorrentName: row.Name, TrackerHost: row.TrackerHost,
				Action: data.SeedLogOverride, Reason: "user: " + r, UserID: &uid, CreatedAt: now})
		}
		if err := s.repo.AddLog(entries); err != nil {
			s.logger.Warn("Failed to write the seeding log", zap.Error(err))
		}
		s.poke()
	}
	return nil
}

// TorrentSeedLogPage is GET /torrents/seeding/log.
type TorrentSeedLogPage struct {
	Entries []data.TorrentSeedingLogEntry `json:"entries"`
	Total   int64                         `json:"total"`
}

// Log returns the activity log (newest first).
func (s *TorrentSeedService) Log(torrentID *uint, limit, offset int) (*TorrentSeedLogPage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	offset = max(0, offset)
	entries, total, err := s.repo.ListLog(torrentID, limit, offset)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the seeding log", err)
	}
	if entries == nil {
		entries = []data.TorrentSeedingLogEntry{}
	}
	return &TorrentSeedLogPage{Entries: entries, Total: total}, nil
}

// --- tracker dashboard and statistics ---

// TrackerHistoryPoint is one day of a tracker's history (sizes need files:view_size).
type TrackerHistoryPoint struct {
	Day         string   `json:"day"`
	Host        string   `json:"tracker_host"`
	Torrents    int      `json:"torrents"`
	Seeding     int      `json:"seeding"`
	HnRRisk     int      `json:"hnr_risk"`
	SeedingTime int64    `json:"seeding_time"`
	Ratio       *float64 `json:"ratio"`
	Uploaded    *int64   `json:"uploaded,omitempty"`
	Downloaded  *int64   `json:"downloaded,omitempty"`
	TotalSize   *int64   `json:"total_size,omitempty"`
}

// TrackerDashboard is GET /torrents/trackers.
type TrackerDashboard struct {
	Trackers          []TrackerStats        `json:"trackers"`
	History           []TrackerHistoryPoint `json:"history"`
	TrackerCheckedAt  *time.Time            `json:"tracker_checked_at"`
	SyncedAt          *time.Time            `json:"synced_at"`
	SnapshotRetention int                   `json:"snapshot_retention_days"`
	RotationEnabled   bool                  `json:"rotation_enabled"`
	CanSeeTrackerURLs bool                  `json:"can_see_tracker_urls"`
}

// Trackers returns the statistics per tracker host and their history (days back).
func (s *TorrentSeedService) Trackers(access *UserAccess, days int) (*TrackerDashboard, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	if days <= 0 || days > 3650 {
		days = 90
	}
	set, err := s.settings()
	if err != nil {
		return nil, err
	}
	policies, err := s.repo.ListPolicies()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the seeding policies", err)
	}
	snap := s.integration.Snapshot()
	inputs, _, err := s.seedInputs(snap, set.ManagedTag)
	if err != nil {
		return nil, err
	}
	stats := aggregateTrackerStats(inputs, policies, s.messages.all())
	sizes := access.Has(PermFilesViewSize)
	full := access.Has(PermTorrentsTrackers)
	var urlsByHost map[string][]string
	if full {
		urlsByHost = map[string][]string{}
		for u := range snap.TrackerTorrents {
			h := torrentmeta.TrackerHost(u)
			urlsByHost[h] = append(urlsByHost[h], u)
		}
	}
	for i := range stats {
		st := &stats[i]
		if sizes {
			st.TotalSize, st.Uploaded, st.Downloaded = i64(st.totalSize), i64(st.uploaded), i64(st.downloaded)
		}
		if full {
			urls := urlsByHost[st.Host]
			sort.Strings(urls)
			st.URLs = urls
		}
	}
	rows, err := s.repo.ListSnapshots(s.nowFn().AddDate(0, 0, -days))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the tracker history", err)
	}
	history := make([]TrackerHistoryPoint, 0, len(rows))
	for _, r := range rows {
		pt := TrackerHistoryPoint{Day: r.Day.Format("2006-01-02"), Host: r.TrackerHost, Torrents: r.Torrents, Seeding: r.Seeding,
			HnRRisk: r.HnrRisk, SeedingTime: r.SeedingTime}
		if r.Downloaded > 0 {
			ratio := float64(r.Uploaded) / float64(r.Downloaded)
			pt.Ratio = &ratio
		}
		if sizes {
			pt.Uploaded, pt.Downloaded, pt.TotalSize = i64(r.Uploaded), i64(r.Downloaded), i64(r.TotalSize)
		}
		history = append(history, pt)
	}
	out := &TrackerDashboard{Trackers: stats, History: history, SnapshotRetention: set.SnapshotRetentionDays,
		RotationEnabled: set.Enabled, CanSeeTrackerURLs: full}
	if c := s.messages.lastCheck(); !c.IsZero() {
		out.TrackerCheckedAt = &c
	}
	if !snap.SyncedAt.IsZero() {
		at := snap.SyncedAt
		out.SyncedAt = &at
	}
	return out, nil
}

// refreshTrackerMessages reads the trackers of the running torrents (and the errored ones),
// one request at a time (background priority), pausing while qBittorrent is busy: the round
// stops when it stays busy (the messages read so far are kept, the others at the next round).
func (s *TorrentSeedService) refreshTrackerMessages(ctx context.Context) {
	client, err := s.integration.Client()
	if err != nil {
		return
	}
	snap := s.integration.Snapshot()
	present := make(map[string]bool, len(snap.Torrents))
	var targets []string
	for hash, lt := range snap.Torrents {
		present[hash] = true
		if seedRunning(lt.Info.State) || IsErrorState(lt.Info.State) {
			targets = append(targets, hash)
		}
	}
	sort.Strings(targets)
	now := s.nowFn()
	msgs := map[string]trackerMessage{}
	for _, hash := range targets {
		if !s.integration.WaitResponsive(ctx, seedBusyWait) {
			s.logger.Debug("Tracker check paused: qBittorrent is busy", zap.Int("read", len(msgs)), zap.Int("targets", len(targets)))
			break
		}
		trackers, err := client.Trackers(ctx, hash)
		if err != nil {
			continue
		}
		msgs[hash] = trackerMessageOf(trackers, now)
	}
	s.messages.update(msgs, present, now)
}

// seedBusyWait is how long a background round waits for a busy qBittorrent before giving up.
const seedBusyWait = 30 * time.Second

// WriteSnapshot writes today's statistics per tracker host.
func (s *TorrentSeedService) WriteSnapshot() error {
	set, err := s.settings()
	if err != nil {
		return err
	}
	policies, err := s.repo.ListPolicies()
	if err != nil {
		return fmt.Errorf("failed to list the seeding policies: %w", err)
	}
	snap := s.integration.Snapshot()
	if snap.SyncedAt.IsZero() || len(snap.Torrents) == 0 {
		return nil
	}
	inputs, _, err := s.seedInputs(snap, set.ManagedTag)
	if err != nil {
		return err
	}
	rows := trackerSnapshotRows(aggregateTrackerStats(inputs, policies, s.messages.all()), s.nowFn().UTC())
	return s.repo.UpsertSnapshots(rows)
}

// purge applies the retention of the snapshots and the log.
func (s *TorrentSeedService) purge() {
	set, err := s.settings()
	if err != nil {
		return
	}
	now := s.nowFn()
	if _, err := s.repo.PurgeSnapshots(now.AddDate(0, 0, -set.SnapshotRetentionDays)); err != nil {
		s.logger.Warn("Failed to purge the tracker snapshots", zap.Error(err))
	}
	if _, err := s.repo.PurgeLog(now.AddDate(0, 0, -set.LogRetentionDays), seedLogKeep); err != nil {
		s.logger.Warn("Failed to purge the seeding log", zap.Error(err))
	}
}

// statsLoop reads the tracker messages every tracker_check_minutes, writes the daily
// snapshot every hour and purges once a day (background task).
func (s *TorrentSeedService) statsLoop(ctx context.Context) {
	s.messages.reset()
	for s.integration.Snapshot().SyncedAt.IsZero() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	var lastSnapshot, lastPurge, lastCheck time.Time
	for {
		now := s.nowFn()
		check := 15 * time.Minute
		if set, err := s.settings(); err == nil {
			check = time.Duration(set.TrackerCheckMinutes) * time.Minute
		}
		if now.Sub(lastCheck) >= check {
			s.refreshTrackerMessages(ctx)
			lastCheck = now
		}
		if now.Sub(lastSnapshot) >= time.Hour {
			if err := s.WriteSnapshot(); err != nil {
				s.logger.Warn("Failed to write the tracker snapshot", zap.Error(err))
			}
			lastSnapshot = now
		}
		if now.Sub(lastPurge) >= 24*time.Hour {
			s.purge()
			lastPurge = now
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
