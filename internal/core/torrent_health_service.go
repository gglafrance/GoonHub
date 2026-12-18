package core

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// TorrentHealthEvent is published when a health check ends (the health page reloads).
const TorrentHealthEvent = "torrent:health"

// torrentHealthFirstDelay lets the first sync fetch the file lists before the first check.
const torrentHealthFirstDelay = 2 * time.Minute

// torrentStallObserveEvery throttles the stall tracking (OnSync runs every poll).
const torrentStallObserveEvery = 30 * time.Second

// torrentHealthMaxPage bounds a page of items.
const torrentHealthMaxPage = 500

// TorrentImporter imports local files into the library (the health "Import" repair). The
// default starts a library scan (it imports every new file); the link feature can provide a
// targeted import with TorrentHealthService.SetImporter.
type TorrentImporter func(ctx context.Context, paths []string) error

// TorrentScanStarter starts a library scan (core.ScanService).
type TorrentScanStarter interface {
	StartScan(ctx context.Context) (*data.ScanHistory, error)
}

// torrentHealthResult is the last check (unredacted).
type torrentHealthResult struct {
	CheckedAt time.Time
	Duration  time.Duration
	Errors    []string
	Items     map[string][]torrentHealthItem
	Orphans   *orphanScan
}

// TorrentHealthService runs the health checks of the torrents (Torrents > Health,
// torrents:health): errored torrents, selected files complete in qBittorrent but missing on
// disk, files on disk not imported, stalled downloads, unmapped save paths, automatic
// management, and orphan files under the mapped save roots. It is IO friendly: directory
// listings only (one per directory, bounded concurrency), never a read of a file, never a
// write; the orphan scan is bounded and cached. Repairs never delete anything.
type TorrentHealthService struct {
	integration *TorrentIntegration
	settings    *TorrentOpsSettingsService
	repo        data.TorrentOpsRepository
	disk        *TorrentDiskService
	eventBus    *EventBus
	logger      *zap.Logger
	listDir     dirLister
	now         func() time.Time

	stall       *torrentStallTracker
	stallMu     sync.Mutex
	stallSeenAt time.Time

	mu        sync.Mutex
	running   bool
	result    *torrentHealthResult
	trigger   chan bool // true: also scan the orphans
	importer  TorrentImporter
	startedAt time.Time
}

// NewTorrentHealthService creates the service and registers its sync hook and background
// task. scan (may be nil) gives the default importer.
func NewTorrentHealthService(integration *TorrentIntegration, settings *TorrentOpsSettingsService, repo data.TorrentOpsRepository, disk *TorrentDiskService, scan TorrentScanStarter, eventBus *EventBus, logger *zap.Logger) *TorrentHealthService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentHealthService{
		integration: integration, settings: settings, repo: repo, disk: disk, eventBus: eventBus,
		logger: logger.With(zap.String("component", "torrent_health")), listDir: osDirLister, now: time.Now,
		stall: newTorrentStallTracker(), trigger: make(chan bool, 1),
	}
	if scan != nil {
		s.importer = func(ctx context.Context, _ []string) error {
			if _, err := scan.StartScan(ctx); err != nil {
				return apperrors.NewConflictError("scan", "could not start a library scan: "+err.Error())
			}
			return nil
		}
	}
	h := integration.Hooks()
	h.OnSync(s.onSync)
	h.AddBackgroundTask("torrent_health", s.run)
	return s
}

// SetImporter replaces the importer of the "Import" repair (wiring time).
func (s *TorrentHealthService) SetImporter(fn TorrentImporter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.importer = fn
}

func (s *TorrentHealthService) onSync(_ context.Context, snap *TorrentSnapshot) {
	now := s.now()
	s.stallMu.Lock()
	due := now.Sub(s.stallSeenAt) >= torrentStallObserveEvery
	if due {
		s.stallSeenAt = now
	}
	s.stallMu.Unlock()
	if due {
		s.stall.observe(snap, now)
	}
}

// run is the background task: a first check once the first sync had time to fetch the file
// lists, then every HealthIntervalMinutes (0 = on demand only), and on demand.
func (s *TorrentHealthService) run(ctx context.Context) {
	s.mu.Lock()
	s.startedAt = s.now()
	s.mu.Unlock()
	next := time.After(torrentHealthFirstDelay)
	for {
		orphans := false
		select {
		case <-ctx.Done():
			return
		case orphans = <-s.trigger:
		case <-next:
		}
		cfg := s.settings.Config()
		if err := s.Check(ctx, orphans); err != nil && ctx.Err() == nil {
			s.logger.Warn("Torrent health check failed", zap.Error(err))
		}
		if cfg.HealthIntervalMinutes > 0 {
			next = time.After(time.Duration(cfg.HealthIntervalMinutes) * time.Minute)
		} else {
			next = nil
		}
	}
}

// RunNow asks the background task for a check (orphans: scan the orphans too).
func (s *TorrentHealthService) RunNow(orphans bool) error {
	if _, err := s.integration.Client(); err != nil {
		return err
	}
	select {
	case s.trigger <- orphans:
	default:
		// a check is already queued
	}
	return nil
}

// Check runs one health check now (blocking). Orphans are scanned when asked or when the
// cached scan is older than OrphanIntervalHours.
func (s *TorrentHealthService) Check(ctx context.Context, scanOrphansNow bool) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = true
	prev := s.result
	s.mu.Unlock()
	s.publish(true, nil)
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	start := s.now()
	cfg := s.settings.Config()
	snap := s.integration.Snapshot()
	mapper := s.integration.Mapper()
	res := &torrentHealthResult{CheckedAt: start, Items: map[string][]torrentHealthItem{}}

	for kind, items := range detectTorrentStates(snap, s.stall, time.Duration(cfg.StallMinutes)*time.Minute, start) {
		res.Items[kind] = items
	}

	stored, err := s.repo.ListHealthFiles()
	if err != nil {
		return fmt.Errorf("failed to read the torrent files: %w", err)
	}
	files := healthFilesOf(snap, stored, mapper)
	files, unavailable := s.dropUnavailableRoots(files)
	res.Errors = append(res.Errors, unavailable...)
	missing, candidates, ferr := detectFiles(ctx, files, s.listDir, cfg.HealthConcurrency)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if ferr != nil {
		res.Errors = append(res.Errors, ferr.Error())
	}
	res.Items[TorrentHealthMissing] = missing
	notImported, err := s.filterImported(candidates)
	if err != nil {
		return err
	}
	res.Items[TorrentHealthNotImported] = notImported

	res.Orphans = nil
	if prev != nil {
		res.Orphans = prev.Orphans
	}
	orphanDue := res.Orphans == nil && cfg.OrphanIntervalHours > 0 ||
		res.Orphans != nil && cfg.OrphanIntervalHours > 0 && start.Sub(res.Orphans.At) >= time.Duration(cfg.OrphanIntervalHours)*time.Hour
	if scanOrphansNow || orphanDue {
		known := make(map[string]bool, len(files))
		// files of every torrent, selected or not, complete or not: unselected parts and
		// partial files are not orphans
		for _, f := range healthFilesOf(snap, stored, mapper) {
			if f.localPath != "" {
				known[f.localPath] = true
			}
		}
		scan := scanOrphans(ctx, orphanRoots(s.integration.Settings().PathMappings, mapper), known,
			contentWithoutFiles(snap, stored, mapper), cfg.OrphanMaxEntries)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res.Orphans = &scan
	}
	res.Duration = s.now().Sub(start)

	s.mu.Lock()
	s.result = res
	s.mu.Unlock()
	s.logger.Info("Torrent health check done", zap.Duration("duration", res.Duration), zap.Int("errored", len(res.Items[TorrentHealthErrored])),
		zap.Int("missing_files", len(missing)), zap.Int("not_imported", len(notImported)))
	s.publish(false, res)
	return nil
}

// dropUnavailableRoots skips the files of the storage paths whose root cannot be listed or is
// empty (an unmounted NFS share must not report every file as missing).
func (s *TorrentHealthService) dropUnavailableRoots(files []healthFile) ([]healthFile, []string) {
	mapper := s.integration.Mapper()
	roots := orphanRoots(s.integration.Settings().PathMappings, mapper)
	bad := map[string]bool{}
	var errs []string
	for _, r := range roots {
		names, err := s.listDir(r)
		if err != nil || len(names) == 0 {
			bad[r] = true
			errs = append(errs, "a mapped save root is unavailable or empty: its files were not checked")
		}
	}
	if len(bad) == 0 {
		return files, nil
	}
	out := files[:0:0]
	for _, f := range files {
		skip := false
		for r := range bad {
			if f.localPath != "" && pathHasPrefix(f.localPath, r) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, f)
		}
	}
	return out, errs
}

// filterImported removes the candidates whose path is a scene or a copy of one.
func (s *TorrentHealthService) filterImported(candidates []torrentHealthItem) ([]torrentHealthItem, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	paths := make([]string, len(candidates))
	for i, c := range candidates {
		paths[i] = c.LocalPath
	}
	known, err := s.repo.ExistingScenePaths(paths)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the library: %w", err)
	}
	var out []torrentHealthItem
	for _, c := range candidates {
		if _, ok := known[c.LocalPath]; !ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *TorrentHealthService) publish(running bool, res *torrentHealthResult) {
	if s.eventBus == nil {
		return
	}
	d := map[string]any{"running": running}
	if res != nil {
		d["checked_at"] = res.CheckedAt
		counts := map[string]int{}
		for _, k := range TorrentHealthKinds {
			counts[k] = len(res.Items[k])
		}
		if res.Orphans != nil {
			counts[TorrentHealthOrphans] = len(res.Orphans.Files)
		}
		d["counts"] = counts
	}
	s.eventBus.Publish(SceneEvent{Type: TorrentHealthEvent, Data: d})
}

// TorrentHealthSummary is GET /torrents/health.
type TorrentHealthSummary struct {
	Running   bool           `json:"running"`
	CheckedAt *time.Time     `json:"checked_at"`
	Duration  int64          `json:"duration_ms"`
	Errors    []string       `json:"errors"`
	Counts    map[string]int `json:"counts"`
	// MissingTorrents: torrents with at least one missing file
	MissingTorrents int `json:"missing_torrents"`
	// Orphans: the cached orphan scan (nil before the first one)
	Orphans *TorrentOrphanSummary `json:"orphans"`
	// IntervalMinutes, StallMinutes, OrphanIntervalHours: the settings
	IntervalMinutes     int                `json:"interval_minutes"`
	StallMinutes        int                `json:"stall_minutes"`
	OrphanIntervalHours int                `json:"orphan_interval_hours"`
	Disk                *TorrentDiskStatus `json:"disk,omitempty"`
}

// TorrentOrphanSummary describes the cached orphan scan.
type TorrentOrphanSummary struct {
	ScannedAt  time.Time `json:"scanned_at"`
	DurationMs int64     `json:"duration_ms"`
	Entries    int       `json:"entries"`
	Truncated  bool      `json:"truncated"`
	// Size of the orphans (files:view_size)
	Size *int64 `json:"size,omitempty"`
}

// Summary returns the counts of the last check, the state of the orphan scan and the disk.
func (s *TorrentHealthService) Summary(ctx context.Context, access *UserAccess) (*TorrentHealthSummary, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	cfg := s.settings.Config()
	out := &TorrentHealthSummary{Errors: []string{}, Counts: map[string]int{},
		IntervalMinutes: cfg.HealthIntervalMinutes, StallMinutes: cfg.StallMinutes, OrphanIntervalHours: cfg.OrphanIntervalHours}
	for _, k := range TorrentHealthKinds {
		out.Counts[k] = 0
	}
	s.mu.Lock()
	res := s.result
	out.Running = s.running
	if res != nil {
		t := res.CheckedAt
		out.CheckedAt, out.Duration = &t, res.Duration.Milliseconds()
		out.Errors = append(out.Errors, res.Errors...)
		for k, items := range res.Items {
			out.Counts[k] = len(items)
		}
		seen := map[uint]bool{}
		for _, it := range res.Items[TorrentHealthMissing] {
			seen[it.DBID] = true
		}
		out.MissingTorrents = len(seen)
		if o := res.Orphans; o != nil {
			out.Counts[TorrentHealthOrphans] = len(o.Files)
			out.Orphans = &TorrentOrphanSummary{ScannedAt: o.At, DurationMs: o.Duration.Milliseconds(), Entries: o.Scanned, Truncated: o.Truncated}
			if access.Has(PermFilesViewSize) {
				var n int64
				for _, f := range o.Files {
					n += f.Size
				}
				out.Orphans.Size = &n
			}
		}
	}
	s.mu.Unlock()
	if s.disk != nil {
		if d, err := s.disk.Status(ctx); err == nil {
			out.Disk = d
		}
	}
	return out, nil
}

// TorrentHealthItem is one problem of GET /torrents/health/items.
type TorrentHealthItem struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	// ID is the torrents.id (the detail page), TorrentID the qBittorrent id
	ID        uint       `json:"id,omitempty"`
	TorrentID string     `json:"torrent_id,omitempty"`
	Name      string     `json:"name,omitempty"`
	State     string     `json:"state,omitempty"`
	FileIndex *int       `json:"file_index,omitempty"`
	File      string     `json:"file,omitempty"`
	Detail    string     `json:"detail,omitempty"`
	Since     *time.Time `json:"since,omitempty"`
	// SceneID: an orphan file that is a scene of the library
	SceneID *uint `json:"scene_id,omitempty"`
	// files:view_size / files:view_paths
	Size      *int64  `json:"size,omitempty"`
	LocalPath *string `json:"local_path,omitempty"`
}

// TorrentHealthItems is a page of items.
type TorrentHealthItems struct {
	Items []TorrentHealthItem `json:"items"`
	Total int                 `json:"total"`
}

// itemsOf returns the items of a kind in the last result (orphans as items).
func (s *TorrentHealthService) itemsOf(kind string) ([]torrentHealthItem, error) {
	known := false
	for _, k := range TorrentHealthKinds {
		known = known || k == kind
	}
	if !known {
		return nil, apperrors.NewValidationErrorWithField("kind", "unknown kind")
	}
	s.mu.Lock()
	res := s.result
	var items []torrentHealthItem
	if res != nil {
		items = res.Items[kind]
	}
	s.mu.Unlock()
	if res == nil {
		return nil, nil
	}
	if kind != TorrentHealthOrphans {
		return items, nil
	}
	if res.Orphans == nil {
		return nil, nil
	}
	out := make([]torrentHealthItem, len(res.Orphans.Files))
	for i, f := range res.Orphans.Files {
		mt := f.ModTime
		out[i] = torrentHealthItem{Key: f.Path, Kind: TorrentHealthOrphans, FileIndex: -1, Size: f.Size, LocalPath: f.Path, Since: &mt}
	}
	return out, nil
}

// Items returns a page of the items of a kind (q filters on the names and files; orphans need
// files:view_paths, their path being all they are).
func (s *TorrentHealthService) Items(access *UserAccess, kind, q string, offset, limit int) (*TorrentHealthItems, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	if kind == TorrentHealthOrphans && !access.Has(PermFilesViewPaths) {
		return nil, apperrors.NewForbiddenError("the orphan files list needs the files:view_paths permission")
	}
	items, err := s.itemsOf(kind)
	if err != nil {
		return nil, err
	}
	if q = strings.ToLower(strings.TrimSpace(q)); q != "" {
		filtered := items[:0:0]
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.Name), q) || strings.Contains(strings.ToLower(it.File), q) ||
				(kind == TorrentHealthOrphans && strings.Contains(strings.ToLower(it.LocalPath), q)) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	if limit <= 0 || limit > torrentHealthMaxPage {
		limit = 100
	}
	offset = max(offset, 0)
	out := &TorrentHealthItems{Items: []TorrentHealthItem{}, Total: len(items)}
	if offset >= len(items) {
		return out, nil
	}
	page := items[offset:min(offset+limit, len(items))]
	var scenes map[string]uint
	if kind == TorrentHealthOrphans {
		paths := make([]string, len(page))
		for i, it := range page {
			paths[i] = it.LocalPath
		}
		scenes, _ = s.repo.ExistingScenePaths(paths)
	}
	for _, it := range page {
		o := TorrentHealthItem{Key: it.Key, Kind: it.Kind, ID: it.DBID, TorrentID: it.Hash, Name: it.Name, State: it.State,
			File: it.File, Detail: it.Detail, Since: it.Since}
		if it.FileIndex >= 0 {
			idx := it.FileIndex
			o.FileIndex = &idx
		}
		if id, ok := scenes[it.LocalPath]; ok {
			sid := id
			o.SceneID = &sid
		}
		if access.Has(PermFilesViewSize) && (it.FileIndex >= 0 || kind == TorrentHealthOrphans) {
			sz := it.Size
			o.Size = &sz
		}
		if access.Has(PermFilesViewPaths) && it.LocalPath != "" {
			p := it.LocalPath
			o.LocalPath = &p
		}
		out.Items = append(out.Items, o)
	}
	return out, nil
}

// Health repair actions. None deletes anything.
const (
	TorrentRepairDeselect   = "deselect_missing"
	TorrentRepairStop       = "stop"
	TorrentRepairRecheck    = "recheck"
	TorrentRepairReannounce = "reannounce"
	TorrentRepairImport     = "import"
)

// TorrentHealthRepairRequest is POST /torrents/health/repair: an action on items of a kind
// (keys), or on every item of the kind (all).
type TorrentHealthRepairRequest struct {
	Action string   `json:"action"`
	Kind   string   `json:"kind"`
	Keys   []string `json:"keys"`
	All    bool     `json:"all"`
}

// TorrentItemResult is the result of an action on one item (or torrent).
type TorrentItemResult struct {
	Key   string `json:"key"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// TorrentHealthRepairResponse lists the per-item results.
type TorrentHealthRepairResponse struct {
	Results   []TorrentItemResult `json:"results"`
	Succeeded int                 `json:"succeeded"`
	Failed    int                 `json:"failed"`
}

func (r *TorrentHealthRepairResponse) add(key string, err error) {
	res := TorrentItemResult{Key: key, OK: err == nil}
	if err != nil {
		res.Error = err.Error()
		r.Failed++
	} else {
		r.Succeeded++
	}
	r.Results = append(r.Results, res)
}

// torrentRepairChunk bounds the hashes of one qBittorrent call.
const torrentRepairChunk = 200

// Repair runs a repair action on health items.
func (s *TorrentHealthService) Repair(ctx context.Context, userID uint, req TorrentHealthRepairRequest) (*TorrentHealthRepairResponse, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	if req.Kind == TorrentHealthOrphans {
		return nil, apperrors.NewValidationErrorWithField("kind", "orphan files are listed only: GoonHub never deletes them")
	}
	items, err := s.itemsOf(req.Kind)
	if err != nil {
		return nil, err
	}
	if !req.All {
		if len(req.Keys) == 0 {
			return nil, apperrors.NewValidationErrorWithField("keys", "no item given")
		}
		want := make(map[string]bool, len(req.Keys))
		for _, k := range req.Keys {
			want[k] = true
		}
		sel := items[:0:0]
		for _, it := range items {
			if want[it.Key] {
				sel = append(sel, it)
				delete(want, it.Key)
			}
		}
		items = sel
		if len(want) > 0 {
			return nil, apperrors.NewConflictError("health item", "some items are no longer in the last check: run it again")
		}
	}
	if len(items) == 0 {
		return &TorrentHealthRepairResponse{Results: []TorrentItemResult{}}, nil
	}
	out := &TorrentHealthRepairResponse{}
	switch req.Action {
	case TorrentRepairDeselect:
		if req.Kind != TorrentHealthMissing {
			return nil, apperrors.NewValidationErrorWithField("action", "only missing files can be deselected")
		}
		s.deselect(ctx, client, items, out)
	case TorrentRepairStop, TorrentRepairRecheck, TorrentRepairReannounce:
		s.torrentAction(ctx, client, req.Action, items, out)
	case TorrentRepairImport:
		if req.Kind != TorrentHealthNotImported {
			return nil, apperrors.NewValidationErrorWithField("action", "only files not imported can be imported")
		}
		s.mu.Lock()
		importer := s.importer
		s.mu.Unlock()
		if importer == nil {
			return nil, apperrors.NewConflictError("import", "no importer available")
		}
		paths := make([]string, len(items))
		for i, it := range items {
			paths[i] = it.LocalPath
		}
		ierr := importer(ctx, paths)
		for _, it := range items {
			out.add(it.Key, ierr)
		}
	default:
		return nil, apperrors.NewValidationErrorWithField("action", "unknown action")
	}
	s.logger.Info("Torrent health repair", zap.Uint("user_id", userID), zap.String("action", req.Action), zap.String("kind", req.Kind),
		zap.Int("succeeded", out.Succeeded), zap.Int("failed", out.Failed))
	s.integration.RequestSync()
	return out, nil
}

// deselect sets priority 0 on the missing files (qBittorrent stops expecting them; nothing is
// deleted) and drops them from the last result.
func (s *TorrentHealthService) deselect(ctx context.Context, client qbittorrent.Client, items []torrentHealthItem, out *TorrentHealthRepairResponse) {
	byTorrent := map[string][]torrentHealthItem{}
	var hashes []string
	for _, it := range items {
		if _, ok := byTorrent[it.Hash]; !ok {
			hashes = append(hashes, it.Hash)
		}
		byTorrent[it.Hash] = append(byTorrent[it.Hash], it)
	}
	sort.Strings(hashes)
	done := map[string]bool{}
	for _, h := range hashes {
		group := byTorrent[h]
		indexes := make([]int, len(group))
		for i, it := range group {
			indexes[i] = it.FileIndex
		}
		err := mapClientError(setPrioritiesChunked(ctx, client, h, indexes, qbittorrent.PriorityDoNotDownload))
		for _, it := range group {
			out.add(it.Key, err)
			if err == nil {
				done[it.Key] = true
			}
		}
		if err == nil {
			s.integration.RefreshFiles(h)
		}
	}
	s.dropItems(TorrentHealthMissing, done)
}

// torrentAction runs a torrent action on the torrents of the items (chunked).
func (s *TorrentHealthService) torrentAction(ctx context.Context, client qbittorrent.Client, action string, items []torrentHealthItem, out *TorrentHealthRepairResponse) {
	snap := s.integration.Snapshot()
	byHash := map[string][]torrentHealthItem{}
	var hashes []string
	for _, it := range items {
		if _, live := snap.Torrent(it.Hash); !live {
			out.add(it.Key, apperrors.NewNotFoundError("torrent in qBittorrent", it.DBID))
			continue
		}
		if _, ok := byHash[it.Hash]; !ok {
			hashes = append(hashes, it.Hash)
		}
		byHash[it.Hash] = append(byHash[it.Hash], it)
	}
	sort.Strings(hashes)
	for start := 0; start < len(hashes); start += torrentRepairChunk {
		chunk := hashes[start:min(start+torrentRepairChunk, len(hashes))]
		var err error
		switch action {
		case TorrentRepairStop:
			err = client.Stop(ctx, chunk)
		case TorrentRepairRecheck:
			err = client.Recheck(ctx, chunk)
		case TorrentRepairReannounce:
			err = client.Reannounce(ctx, chunk)
		}
		err = mapClientError(err)
		for _, h := range chunk {
			for _, it := range byHash[h] {
				out.add(it.Key, err)
			}
		}
	}
}

// dropItems removes repaired items from the last result.
func (s *TorrentHealthService) dropItems(kind string, keys map[string]bool) {
	if len(keys) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return
	}
	kept := s.result.Items[kind][:0:0]
	for _, it := range s.result.Items[kind] {
		if !keys[it.Key] {
			kept = append(kept, it)
		}
	}
	s.result.Items[kind] = kept
}
