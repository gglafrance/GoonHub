package core

import (
	"context"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Live events of the torrent notifications (torrents:view holders; toasts and webhooks).
const (
	// TorrentErrorEvent: a torrent entered an error state (error, missing files)
	TorrentErrorEvent = "torrent:error"
	// TorrentImportedEvent: files of a torrent became scenes (one event per torrent and burst)
	TorrentImportedEvent = "torrent:imported"
)

// torrentImportFlush gathers the scenes imported from one torrent into one event.
const torrentImportFlush = 3 * time.Second

// TorrentNotifySettings is GET /torrents/notifications: which toasts the app shows.
type TorrentNotifySettings struct {
	Completed bool `json:"completed"`
	Imported  bool `json:"imported"`
	Error     bool `json:"error"`
	DiskGuard bool `json:"disk_guard"`
}

// TorrentNotifyService publishes the torrent notifications: torrent:error when a torrent
// enters an error state, torrent:imported when the library scan turns files of a torrent
// into scenes (torrent:completed is the sync worker's, torrent:disk_guard the disk guard's).
// The toasts follow the notification settings; the webhooks their own subscriptions.
type TorrentNotifyService struct {
	integration *TorrentIntegration
	settings    *TorrentOpsSettingsService
	eventBus    *EventBus
	logger      *zap.Logger

	mu      sync.Mutex
	index   map[string]torrentFileOwner
	indexOf *TorrentSnapshot
	indexAt time.Time
	pending map[uint]*torrentImport
}

// torrentFileOwner is the torrent of a local file path.
type torrentFileOwner struct {
	DBID uint
	Hash string
	Name string
}

type torrentImport struct {
	owner   torrentFileOwner
	count   int
	sceneID uint
	title   string
}

// NewTorrentNotifyService creates the service and registers its hooks.
func NewTorrentNotifyService(integration *TorrentIntegration, settings *TorrentOpsSettingsService, eventBus *EventBus, logger *zap.Logger) *TorrentNotifyService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentNotifyService{integration: integration, settings: settings, eventBus: eventBus,
		logger: logger.With(zap.String("component", "torrent_notify")), pending: map[uint]*torrentImport{}}
	h := integration.Hooks()
	h.OnStateChanged(s.onStateChanged)
	h.AddBackgroundTask("torrent_notify_imports", s.runImports)
	return s
}

// Settings returns the toast settings.
func (s *TorrentNotifyService) Settings() TorrentNotifySettings {
	c := s.settings.Config()
	return TorrentNotifySettings{Completed: c.NotifyCompleted, Imported: c.NotifyImported, Error: c.NotifyError, DiskGuard: c.NotifyDiskGuard}
}

func (s *TorrentNotifyService) onStateChanged(_ context.Context, t *LiveTorrent, oldState string) {
	if s.eventBus == nil || !IsErrorState(t.Info.State) || IsErrorState(oldState) {
		return
	}
	s.eventBus.Publish(SceneEvent{Type: TorrentErrorEvent, Data: map[string]any{
		"id": t.DBID, "torrent_id": t.ID(), "name": t.Info.Name, "state": t.Info.State,
	}})
}

// runImports follows the scenes added by the scans and publishes the imports of torrent files.
func (s *TorrentNotifyService) runImports(ctx context.Context) {
	if s.eventBus == nil {
		return
	}
	id, ch := s.eventBus.SubscribeBuffered(512)
	defer s.eventBus.Unsubscribe(id)
	ticker := time.NewTicker(torrentImportFlush)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.flushImports()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if ev.Type != "scan:scene_added" {
				continue
			}
			d, _ := ev.Data.(map[string]any)
			path, _ := d["scene_path"].(string)
			title, _ := d["title"].(string)
			var sceneID uint
			switch v := d["scene_id"].(type) {
			case uint:
				sceneID = v
			case int:
				sceneID = uint(v)
			}
			s.noteImport(path, sceneID, title)
		}
	}
}

// ownerOf returns the torrent a local path belongs to (index rebuilt from the snapshot at
// most every 30 s).
func (s *TorrentNotifyService) ownerOf(path string) (torrentFileOwner, bool) {
	snap := s.integration.Snapshot()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index == nil || (s.indexOf != snap && time.Since(s.indexAt) > 30*time.Second) {
		s.index = buildTorrentFileIndex(snap, s.integration.Mapper())
		s.indexOf, s.indexAt = snap, time.Now()
	}
	o, ok := s.index[cleanSlashPath(path)]
	return o, ok
}

// buildTorrentFileIndex maps the local path of every known torrent file to its torrent.
func buildTorrentFileIndex(snap *TorrentSnapshot, mapper *TorrentPathMapper) map[string]torrentFileOwner {
	out := map[string]torrentFileOwner{}
	for hash, t := range snap.Torrents {
		owner := torrentFileOwner{DBID: t.DBID, Hash: hash, Name: t.Info.Name}
		for _, f := range t.Files {
			if local, _, ok := mapper.LocalFilePath(t.Info.SavePath, f.Name); ok {
				out[local] = owner
			}
		}
	}
	return out
}

func (s *TorrentNotifyService) noteImport(path string, sceneID uint, title string) {
	if path == "" {
		return
	}
	owner, ok := s.ownerOf(path)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending[owner.DBID]
	if p == nil {
		p = &torrentImport{owner: owner, sceneID: sceneID, title: title}
		s.pending[owner.DBID] = p
	}
	p.count++
}

// flushImports publishes the gathered imports (one event per torrent).
func (s *TorrentNotifyService) flushImports() {
	s.mu.Lock()
	pending := s.pending
	s.pending = map[uint]*torrentImport{}
	s.mu.Unlock()
	ids := make([]uint, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		p := pending[id]
		s.eventBus.Publish(SceneEvent{Type: TorrentImportedEvent, Data: map[string]any{
			"id": p.owner.DBID, "torrent_id": p.owner.Hash, "name": p.owner.Name,
			"count": p.count, "scene_id": p.sceneID, "title": p.title,
		}})
	}
}
