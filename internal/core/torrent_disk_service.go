package core

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// TorrentDiskGuardTag is the qBittorrent tag of the torrents the disk guard stopped: it is
// the record of what to start again (it survives restarts of GoonHub and qBittorrent).
const TorrentDiskGuardTag = "goonhub:disk-guard"

// TorrentDiskGuardEvent is published when the disk guard stops or starts torrents.
const TorrentDiskGuardEvent = "torrent:disk_guard"

const gib = int64(1) << 30

// TorrentDiskPath is the free space of one mapped storage path.
type TorrentDiskPath struct {
	StoragePathID uint   `json:"storage_path_id"`
	Name          string `json:"name"`
	ReadOnly      bool   `json:"read_only"`
	Free          int64  `json:"free"`
	Total         int64  `json:"total"`
	Reserve       int64  `json:"reserve"`
	// Error: the space could not be read (path missing, not mounted)
	Error string `json:"error,omitempty"`
	// LowSpace: free below the reserve; GuardStopped: torrents of this path stopped by the
	// disk guard (tagged)
	LowSpace     bool `json:"low_space"`
	GuardStopped int  `json:"guard_stopped"`
}

// TorrentDiskStatus is GET /torrents/disk.
type TorrentDiskStatus struct {
	Paths []TorrentDiskPath `json:"paths"`
	// AutoPick: new torrents without a storage path go to SuggestedStoragePathID
	AutoPick               bool  `json:"auto_pick"`
	SuggestedStoragePathID *uint `json:"suggested_storage_path_id"`
	RefuseAdd              bool  `json:"refuse_add"`
	Reserve                int64 `json:"reserve"`
	GuardEnabled           bool  `json:"guard_enabled"`
	GuardStopBelow         int64 `json:"guard_stop_below"`
	GuardResumeAbove       int64 `json:"guard_resume_above"`
	GuardStopped           int   `json:"guard_stopped"`
}

// TorrentDiskService watches the free space of the mapped storage paths: it is shown in the
// Add dialog (inspect annotation, GET /torrents/disk) and on the health page, checked before
// an add (warning, or refusal when configured), used to auto-pick the storage path of new
// torrents, and by the disk guard (stops downloads when space runs low, starts exactly those
// again once it is back). Seeding torrents are never stopped.
type TorrentDiskService struct {
	integration     *TorrentIntegration
	storagePathRepo data.StoragePathRepository
	settings        *TorrentOpsSettingsService
	eventBus        *EventBus
	logger          *zap.Logger
	// diskSpace reads the free and total bytes of a path (statfs; replaced in tests)
	diskSpace func(path string) (free, total int64, err error)
	now       func() time.Time

	mu       sync.Mutex
	cached   []TorrentDiskPath
	cachedAt time.Time
}

// torrentDiskCacheTTL bounds how often the storage paths are statfs'd for the UI.
const torrentDiskCacheTTL = 10 * time.Second

// NewTorrentDiskService creates the service and registers its inspect annotator, its
// pre-add check, its storage path picker and the disk guard.
func NewTorrentDiskService(integration *TorrentIntegration, storagePathRepo data.StoragePathRepository, settings *TorrentOpsSettingsService, eventBus *EventBus, logger *zap.Logger) *TorrentDiskService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentDiskService{
		integration: integration, storagePathRepo: storagePathRepo, settings: settings, eventBus: eventBus,
		logger: logger.With(zap.String("component", "torrent_disk")), diskSpace: statfsDiskSpace, now: time.Now,
	}
	h := integration.Hooks()
	h.AddInspectAnnotator(s)
	h.AddPreAddCheck(s.checkAdd)
	h.SetStoragePathPicker(s.pickStoragePath)
	h.AddBackgroundTask("torrent_disk_guard", s.runGuard)
	return s
}

// paths returns the free space of every mapped storage path (cached 10 s unless fresh).
func (s *TorrentDiskService) paths(fresh bool) ([]TorrentDiskPath, error) {
	s.mu.Lock()
	if !fresh && s.cached != nil && s.now().Sub(s.cachedAt) < torrentDiskCacheTTL {
		out := slices.Clone(s.cached)
		s.mu.Unlock()
		return out, nil
	}
	s.mu.Unlock()
	all, err := s.storagePathRepo.List()
	if err != nil {
		return nil, fmt.Errorf("failed to list storage paths: %w", err)
	}
	byID := make(map[uint]data.StoragePath, len(all))
	for _, p := range all {
		byID[p.ID] = p
	}
	reserve := int64(s.settings.Config().DiskReserveGiB) * gib
	var out []TorrentDiskPath
	for _, id := range s.integration.Mapper().StoragePathIDs() {
		sp, ok := byID[id]
		if !ok {
			continue
		}
		dp := TorrentDiskPath{StoragePathID: id, Name: sp.Name, ReadOnly: sp.ReadOnly, Reserve: reserve}
		free, total, err := s.diskSpace(sp.Path)
		if err != nil {
			dp.Error = "free space unavailable"
			s.logger.Debug("statfs failed", zap.Uint("storage_path_id", id), zap.Error(err))
		} else {
			dp.Free, dp.Total = free, total
			dp.LowSpace = free < reserve
		}
		out = append(out, dp)
	}
	s.mu.Lock()
	s.cached, s.cachedAt = slices.Clone(out), s.now()
	s.mu.Unlock()
	return out, nil
}

// Status returns the free space of the mapped storage paths and the disk settings.
func (s *TorrentDiskService) Status(ctx context.Context) (*TorrentDiskStatus, error) {
	if _, err := s.integration.Client(); err != nil {
		return nil, err
	}
	paths, err := s.paths(false)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the free space", err)
	}
	cfg := s.settings.Config()
	stoppedBy := s.guardStoppedBySP(s.integration.Snapshot())
	total := 0
	for i := range paths {
		paths[i].GuardStopped = stoppedBy[paths[i].StoragePathID]
	}
	for _, n := range stoppedBy {
		total += n
	}
	st := &TorrentDiskStatus{
		Paths: paths, AutoPick: cfg.DiskAutoPick, RefuseAdd: cfg.DiskRefuseAdd, Reserve: int64(cfg.DiskReserveGiB) * gib,
		GuardEnabled: cfg.DiskGuardEnabled, GuardStopBelow: int64(cfg.DiskGuardStopBelowGiB) * gib,
		GuardResumeAbove: int64(cfg.DiskGuardResumeAboveGiB) * gib, GuardStopped: total,
	}
	if id, ok := mostFreeStoragePath(paths); ok {
		st.SuggestedStoragePathID = &id
	}
	return st, nil
}

// mostFreeStoragePath is the writable path with the most free space.
func mostFreeStoragePath(paths []TorrentDiskPath) (uint, bool) {
	best := -1
	for i, p := range paths {
		if p.ReadOnly || p.Error != "" {
			continue
		}
		if best < 0 || p.Free > paths[best].Free {
			best = i
		}
	}
	if best < 0 {
		return 0, false
	}
	return paths[best].StoragePathID, true
}

// pickStoragePath is the storage path picker (auto-pick on).
func (s *TorrentDiskService) pickStoragePath(_ context.Context) (uint, bool) {
	if !s.settings.Config().DiskAutoPick {
		return 0, false
	}
	paths, err := s.paths(true)
	if err != nil {
		return 0, false
	}
	return mostFreeStoragePath(paths)
}

// planBytes is the size of the files a plan downloads.
func planBytes(plan *TorrentAddPlan) int64 {
	if plan.Meta == nil {
		return 0
	}
	var n int64
	for _, f := range plan.Meta.Files {
		if plan.Priorities[f.Index] > 0 {
			n += f.Size
		}
	}
	return n
}

// checkAdd refuses an add that does not fit (free - reserve) when the settings say so.
func (s *TorrentDiskService) checkAdd(_ context.Context, plan *TorrentAddPlan) error {
	cfg := s.settings.Config()
	if !cfg.DiskRefuseAdd {
		return nil
	}
	paths, err := s.paths(true)
	if err != nil {
		return nil
	}
	need := planBytes(plan)
	for _, p := range paths {
		if p.StoragePathID != plan.StoragePathID || p.Error != "" {
			continue
		}
		if avail := p.Free - p.Reserve; need > avail {
			return apperrors.NewValidationErrorWithField("storage_path_id", fmt.Sprintf(
				"not enough free space on %s: %s selected, %s free with a reserve of %s",
				p.Name, formatWebhookBytes(need), formatWebhookBytes(p.Free), formatWebhookBytes(p.Reserve)))
		}
	}
	return nil
}

// ID implements InspectAnnotator.
func (s *TorrentDiskService) ID() string { return "disk_space" }

// Annotate adds the free space of the default target to an inspected .torrent (warning when
// the whole torrent does not fit).
func (s *TorrentDiskService) Annotate(_ context.Context, in *InspectContext) error {
	if in.Meta == nil || in.AlreadyInClient {
		return nil
	}
	paths, err := s.paths(false)
	if err != nil || len(paths) == 0 {
		return err
	}
	cfg := s.settings.Config()
	target, ok := uint(0), false
	if cfg.DiskAutoPick {
		target, ok = mostFreeStoragePath(paths)
	}
	if !ok {
		if def := s.integration.Settings().DefaultStoragePathID; def != nil {
			target, ok = *def, true
		} else {
			target, ok = paths[0].StoragePathID, true
		}
	}
	for _, p := range paths {
		if p.StoragePathID != target || p.Error != "" {
			continue
		}
		a := TorrentAnnotation{Kind: "disk_space", Tone: AnnotationInfo, Label: formatWebhookBytes(p.Free) + " free on " + p.Name,
			Data: map[string]any{"storage_path_id": p.StoragePathID, "free": p.Free, "reserve": p.Reserve}}
		if in.Meta.TotalSize > p.Free-p.Reserve {
			a.Tone = AnnotationWarning
			a.Label = "Low disk space on " + p.Name
			a.Detail = fmt.Sprintf("%s free with a reserve of %s: select fewer files or another storage path", formatWebhookBytes(p.Free), formatWebhookBytes(p.Reserve))
			if cfg.DiskRefuseAdd {
				a.Tone = AnnotationDanger
			}
		}
		in.AnnotateTorrent(a)
	}
	return nil
}

// isDownloadingState reports whether a torrent in this state writes data (the guard stops
// those; seeding, stopped, checking and errored torrents are left alone).
func isDownloadingState(state string) bool {
	switch state {
	case qbittorrent.StateDownloading, qbittorrent.StateStalledDL, qbittorrent.StateForcedDL, qbittorrent.StateQueuedDL,
		qbittorrent.StateMetaDL, qbittorrent.StateForcedMetaDL, qbittorrent.StateAllocating:
		return true
	}
	return false
}

func hasTag(t *LiveTorrent, tag string) bool {
	return slices.Contains(t.Info.TagList(), tag)
}

// guardStoppedBySP counts the torrents tagged by the guard per storage path.
func (s *TorrentDiskService) guardStoppedBySP(snap *TorrentSnapshot) map[uint]int {
	out := map[uint]int{}
	for _, t := range snap.Torrents {
		if hasTag(t, TorrentDiskGuardTag) && t.StoragePathID != nil {
			out[*t.StoragePathID]++
		}
	}
	return out
}

// diskGuardPlan is what the guard does on one round.
type diskGuardPlan struct {
	// Stop: downloading torrents of a storage path under the stop threshold (to tag + stop)
	Stop map[uint][]*LiveTorrent
	// Resume: tagged torrents of a storage path above the resume threshold (to start +
	// untag); Untag: tagged torrents already running again (only untagged)
	Resume map[uint][]*LiveTorrent
	Untag  map[uint][]*LiveTorrent
}

// decideDiskGuard decides one round of the guard from the free space per storage path
// (paths missing from free are left alone): under stopBelow, the downloading torrents of the
// path are stopped; above resumeAbove, the torrents the guard stopped (tagged) are started;
// in between nothing changes (hysteresis). Only tagged torrents are ever started.
func decideDiskGuard(snap *TorrentSnapshot, free map[uint]int64, stopBelow, resumeAbove int64) diskGuardPlan {
	plan := diskGuardPlan{Stop: map[uint][]*LiveTorrent{}, Resume: map[uint][]*LiveTorrent{}, Untag: map[uint][]*LiveTorrent{}}
	for _, t := range snap.Torrents {
		if t.StoragePathID == nil {
			continue
		}
		sp := *t.StoragePathID
		f, known := free[sp]
		if !known {
			continue
		}
		tagged := hasTag(t, TorrentDiskGuardTag)
		switch {
		case f < stopBelow:
			if !t.Complete() && isDownloadingState(t.Info.State) && !tagged {
				plan.Stop[sp] = append(plan.Stop[sp], t)
			}
		case f > resumeAbove && tagged:
			if t.Stopped() {
				plan.Resume[sp] = append(plan.Resume[sp], t)
			} else {
				plan.Untag[sp] = append(plan.Untag[sp], t)
			}
		}
	}
	for _, m := range []map[uint][]*LiveTorrent{plan.Stop, plan.Resume, plan.Untag} {
		for sp := range m {
			sort.Slice(m[sp], func(i, j int) bool { return m[sp][i].ID() < m[sp][j].ID() })
		}
	}
	return plan
}

// runGuard is the disk guard background task.
func (s *TorrentDiskService) runGuard(ctx context.Context) {
	for {
		cfg := s.settings.Config()
		interval := time.Duration(cfg.DiskGuardIntervalSeconds) * time.Second
		if interval <= 0 {
			interval = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		if cfg = s.settings.Config(); cfg.DiskGuardEnabled {
			if err := s.GuardOnce(ctx); err != nil && ctx.Err() == nil {
				s.logger.Warn("Disk guard round failed", zap.Error(err))
			}
		}
	}
}

// GuardOnce runs one round of the disk guard (whatever the enabled setting: the caller
// checks it).
func (s *TorrentDiskService) GuardOnce(ctx context.Context) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	snap := s.integration.Snapshot()
	if snap.SyncedAt.IsZero() {
		return nil
	}
	paths, err := s.paths(true)
	if err != nil {
		return err
	}
	cfg := s.settings.Config()
	free := map[uint]int64{}
	names := map[uint]string{}
	for _, p := range paths {
		names[p.StoragePathID] = p.Name
		if p.Error == "" {
			free[p.StoragePathID] = p.Free
		}
	}
	plan := decideDiskGuard(snap, free, int64(cfg.DiskGuardStopBelowGiB)*gib, int64(cfg.DiskGuardResumeAboveGiB)*gib)
	changed := false
	for sp, ts := range plan.Stop {
		hashes := hashesOf(ts)
		// tag first: the tag is the record of what the guard stopped
		if err := client.AddTags(ctx, hashes, []string{TorrentDiskGuardTag}); err != nil {
			return fmt.Errorf("failed to tag the torrents to stop: %w", err)
		}
		if err := client.Stop(ctx, hashes); err != nil {
			return fmt.Errorf("failed to stop the torrents: %w", err)
		}
		changed = true
		s.logger.Warn("Disk guard stopped downloads", zap.Uint("storage_path_id", sp), zap.Int64("free", free[sp]), zap.Int("torrents", len(ts)))
		s.publish("stopped", sp, names[sp], free[sp], ts)
	}
	for sp, ts := range plan.Resume {
		hashes := hashesOf(ts)
		if err := client.Start(ctx, hashes); err != nil {
			return fmt.Errorf("failed to start the torrents again: %w", err)
		}
		if err := client.RemoveTags(ctx, hashes, []string{TorrentDiskGuardTag}); err != nil {
			return fmt.Errorf("failed to untag the started torrents: %w", err)
		}
		changed = true
		s.logger.Info("Disk guard started downloads again", zap.Uint("storage_path_id", sp), zap.Int64("free", free[sp]), zap.Int("torrents", len(ts)))
		s.publish("resumed", sp, names[sp], free[sp], ts)
	}
	for _, ts := range plan.Untag {
		if err := client.RemoveTags(ctx, hashesOf(ts), []string{TorrentDiskGuardTag}); err != nil {
			return fmt.Errorf("failed to untag torrents: %w", err)
		}
		changed = true
	}
	if changed {
		s.integration.RequestSync()
	}
	return nil
}

// Release starts the torrents the guard stopped (all, or those of one storage path) and
// removes their tag, whatever the free space (POST /torrents/disk/release).
func (s *TorrentDiskService) Release(ctx context.Context, storagePathID *uint) (int, error) {
	client, err := s.integration.Client()
	if err != nil {
		return 0, err
	}
	var stopped, running []*LiveTorrent
	for _, t := range s.integration.Snapshot().Torrents {
		if !hasTag(t, TorrentDiskGuardTag) {
			continue
		}
		if storagePathID != nil && (t.StoragePathID == nil || *t.StoragePathID != *storagePathID) {
			continue
		}
		if t.Stopped() {
			stopped = append(stopped, t)
		} else {
			running = append(running, t)
		}
	}
	if len(stopped) > 0 {
		if err := client.Start(ctx, hashesOf(stopped)); err != nil {
			return 0, mapClientError(err)
		}
	}
	if all := append(stopped, running...); len(all) > 0 {
		if err := client.RemoveTags(ctx, hashesOf(all), []string{TorrentDiskGuardTag}); err != nil {
			return 0, mapClientError(err)
		}
	}
	s.integration.RequestSync()
	return len(stopped), nil
}

// publish sends the disk guard live event (toasts, webhooks).
func (s *TorrentDiskService) publish(action string, sp uint, name string, free int64, ts []*LiveTorrent) {
	if s.eventBus == nil {
		return
	}
	names := make([]string, 0, min(len(ts), 5))
	for i, t := range ts {
		if i == 5 {
			break
		}
		names = append(names, t.Info.Name)
	}
	s.eventBus.Publish(SceneEvent{Type: TorrentDiskGuardEvent, Data: map[string]any{
		"action": action, "storage_path_id": sp, "storage_name": name, "free": free, "count": len(ts), "names": names,
	}})
}
