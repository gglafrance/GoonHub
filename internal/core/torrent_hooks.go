package core

import (
	"context"
	"fmt"
	"sync"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// TorrentHooks is the extension registry of the qBittorrent integration (docs/TORRENTS.md,
// "Extension points"). Features register their callbacks once, at wiring time (wire.go),
// before the integration starts:
//
//	hooks.OnTorrentCompleted(func(ctx context.Context, t *core.LiveTorrent) { ... })
//
// Sync hooks (added, removed, completed, file completed, state changed, sync) run one at a
// time, in order, on a dispatcher goroutine fed by the sync worker: they never block the
// sync loop but a slow hook delays the next ones (and, when its queue is full, the sync).
// Keep them short; start long work on your own bounded worker. A panic is recovered and
// logged. The context is cancelled when the integration stops.
type TorrentHooks struct {
	mu               sync.RWMutex
	added            []func(ctx context.Context, t *LiveTorrent)
	removed          []func(ctx context.Context, t *LiveTorrent)
	completed        []func(ctx context.Context, t *LiveTorrent)
	fileCompleted    []func(ctx context.Context, t *LiveTorrent, f qbittorrent.TorrentFile)
	stateChanged     []func(ctx context.Context, t *LiveTorrent, oldState string)
	synced           []func(ctx context.Context, s *TorrentSnapshot)
	userAdded        []func(ctx context.Context, a *TorrentUserAdd)
	annotators       []InspectAnnotator
	addModes         []TorrentAddMode
	backgroundTasks  []torrentBackgroundTask
	sceneLinkLookups []func(ctx context.Context, sceneID uint) ([]TorrentFileRef, error)
	preAddChecks     []func(ctx context.Context, plan *TorrentAddPlan) error
	storagePicker    func(ctx context.Context) (uint, bool)
	logger           *zap.Logger
}

type torrentBackgroundTask struct {
	name string
	run  func(ctx context.Context)
}

// TorrentFileRef points at one file of a torrent (for the scene Source tab, deletion sync).
type TorrentFileRef struct {
	TorrentDBID uint
	TorrentID   string
	FileIndex   int
}

// TorrentUserAdd describes a torrent a user just added through GoonHub (after it reached
// qBittorrent and the file selection was applied).
type TorrentUserAdd struct {
	TorrentDBID uint
	TorrentID   string
	UserID      uint
	// Meta is the parsed .torrent (nil for a magnet whose metadata is not known yet)
	Meta *torrentmeta.Torrent
	// Selected are the wanted file indexes (nil = every file, or a magnet)
	Selected []int
	// Mode is the start mode chosen ("start", "stopped" or a registered TorrentAddMode id)
	Mode string
	// StoragePathID is the storage path the torrent is saved under
	StoragePathID uint
	SavePath      string
}

// NewTorrentHooks creates an empty registry.
func NewTorrentHooks(logger *zap.Logger) *TorrentHooks {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentHooks{logger: logger.With(zap.String("component", "torrent_hooks"))}
}

// OnTorrentAdded is called when a torrent appears in qBittorrent (also at the first sync for
// torrents GoonHub did not know yet; not again after a qBittorrent restart).
func (h *TorrentHooks) OnTorrentAdded(fn func(ctx context.Context, t *LiveTorrent)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.added = append(h.added, fn)
}

// OnTorrentRemoved is called when a torrent leaves qBittorrent (its row is kept).
func (h *TorrentHooks) OnTorrentRemoved(fn func(ctx context.Context, t *LiveTorrent)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removed = append(h.removed, fn)
}

// OnTorrentCompleted is called when a torrent's progress reaches 1 (every wanted file is
// complete). Not called for torrents already complete when first seen.
func (h *TorrentHooks) OnTorrentCompleted(fn func(ctx context.Context, t *LiveTorrent)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.completed = append(h.completed, fn)
}

// OnFileCompleted is called when a file's progress reaches 1 between two file syncs of the
// torrent (files are synced when the torrent changes). Not called for files already complete
// when first seen.
func (h *TorrentHooks) OnFileCompleted(fn func(ctx context.Context, t *LiveTorrent, f qbittorrent.TorrentFile)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fileCompleted = append(h.fileCompleted, fn)
}

// OnStateChanged is called when a torrent's state changes (oldState is the previous one).
func (h *TorrentHooks) OnStateChanged(fn func(ctx context.Context, t *LiveTorrent, oldState string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stateChanged = append(h.stateChanged, fn)
}

// OnSync is called after every successful sync with the new snapshot (every poll interval,
// 2 s by default): throttle your own work.
func (h *TorrentHooks) OnSync(fn func(ctx context.Context, s *TorrentSnapshot)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.synced = append(h.synced, fn)
}

// OnUserAdd is called (synchronously, at the end of the add request) when a user added a
// torrent through GoonHub. An error is logged, not returned to the user.
func (h *TorrentHooks) OnUserAdd(fn func(ctx context.Context, a *TorrentUserAdd)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.userAdded = append(h.userAdded, fn)
}

// AddInspectAnnotator registers an annotator of the Add dialog (inspect endpoint).
func (h *TorrentHooks) AddInspectAnnotator(a InspectAnnotator) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.annotators = append(h.annotators, a)
}

// RegisterAddMode registers a start mode of the Add dialog (besides "start" and "stopped").
func (h *TorrentHooks) RegisterAddMode(mode TorrentAddMode) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addModes = append(h.addModes, mode)
}

// AddBackgroundTask registers a goroutine run while the integration is enabled: started when
// it is enabled (or at startup), its context cancelled when it is disabled or the server
// stops (it must then return quickly). Use it for periodic work (rotation, health checks).
func (h *TorrentHooks) AddBackgroundTask(name string, run func(ctx context.Context)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.backgroundTasks = append(h.backgroundTasks, torrentBackgroundTask{name: name, run: run})
}

// AddSceneLinkLookup registers a lookup of the torrent files linked to a scene (the link
// feature provides it).
func (h *TorrentHooks) AddSceneLinkLookup(fn func(ctx context.Context, sceneID uint) ([]TorrentFileRef, error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sceneLinkLookups = append(h.sceneLinkLookups, fn)
}

// AddPreAddCheck registers a check run on every .torrent added through GoonHub, once its
// plan is complete (start mode applied), before anything is sent to qBittorrent: an error
// refuses the add (the inspect token stays usable). Used by the disk space guard.
func (h *TorrentHooks) AddPreAddCheck(fn func(ctx context.Context, plan *TorrentAddPlan) error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.preAddChecks = append(h.preAddChecks, fn)
}

// SetStoragePathPicker sets the function choosing the storage path of a new torrent added
// without an explicit one (before the default of the settings): false = no choice, the
// default applies. Used by the disk space auto-pick.
func (h *TorrentHooks) SetStoragePathPicker(fn func(ctx context.Context) (uint, bool)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.storagePicker = fn
}

// runPreAddChecks runs the pre-add checks, stopping at the first error.
func (h *TorrentHooks) runPreAddChecks(ctx context.Context, plan *TorrentAddPlan) error {
	h.mu.RLock()
	fns := append([]func(context.Context, *TorrentAddPlan) error{}, h.preAddChecks...)
	h.mu.RUnlock()
	for _, fn := range fns {
		if err := fn(ctx, plan); err != nil {
			return err
		}
	}
	return nil
}

// pickStoragePath asks the storage path picker, if any.
func (h *TorrentHooks) pickStoragePath(ctx context.Context) (uint, bool) {
	h.mu.RLock()
	fn := h.storagePicker
	h.mu.RUnlock()
	if fn == nil {
		return 0, false
	}
	return fn(ctx)
}

// Annotators returns the registered inspect annotators.
func (h *TorrentHooks) Annotators() []InspectAnnotator {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]InspectAnnotator(nil), h.annotators...)
}

// AddModes returns the registered add modes.
func (h *TorrentHooks) AddModes() []TorrentAddMode {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]TorrentAddMode(nil), h.addModes...)
}

// addMode returns a registered add mode by id.
func (h *TorrentHooks) addMode(id string) (TorrentAddMode, bool) {
	for _, m := range h.AddModes() {
		if m.ID == id {
			return m, true
		}
	}
	return TorrentAddMode{}, false
}

func (h *TorrentHooks) tasks() []torrentBackgroundTask {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]torrentBackgroundTask(nil), h.backgroundTasks...)
}

// SceneLinks returns the torrent files linked to a scene, from every registered lookup.
func (h *TorrentHooks) SceneLinks(ctx context.Context, sceneID uint) ([]TorrentFileRef, error) {
	h.mu.RLock()
	lookups := append([]func(context.Context, uint) ([]TorrentFileRef, error)(nil), h.sceneLinkLookups...)
	h.mu.RUnlock()
	var out []TorrentFileRef
	for _, fn := range lookups {
		refs, err := fn(ctx, sceneID)
		if err != nil {
			return nil, err
		}
		out = append(out, refs...)
	}
	return out, nil
}

// safeCall runs a hook, recovering and logging a panic.
func (h *TorrentHooks) safeCall(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			h.logger.Error("Torrent hook panicked", zap.String("hook", name), zap.String("panic", fmt.Sprint(r)))
		}
	}()
	fn()
}

// torrentHookEvent is one event queued for the dispatcher.
type torrentHookEvent struct {
	kind     string // added, removed, completed, file_completed, state_changed, sync
	torrent  *LiveTorrent
	file     qbittorrent.TorrentFile
	oldState string
	snapshot *TorrentSnapshot
}

// dispatch runs the hooks of one event (dispatcher goroutine).
func (h *TorrentHooks) dispatch(ctx context.Context, ev torrentHookEvent) {
	h.mu.RLock()
	var fns []func()
	switch ev.kind {
	case "added":
		for _, fn := range h.added {
			fns = append(fns, func() { fn(ctx, ev.torrent) })
		}
	case "removed":
		for _, fn := range h.removed {
			fns = append(fns, func() { fn(ctx, ev.torrent) })
		}
	case "completed":
		for _, fn := range h.completed {
			fns = append(fns, func() { fn(ctx, ev.torrent) })
		}
	case "file_completed":
		for _, fn := range h.fileCompleted {
			fns = append(fns, func() { fn(ctx, ev.torrent, ev.file) })
		}
	case "state_changed":
		for _, fn := range h.stateChanged {
			fns = append(fns, func() { fn(ctx, ev.torrent, ev.oldState) })
		}
	case "sync":
		for _, fn := range h.synced {
			fns = append(fns, func() { fn(ctx, ev.snapshot) })
		}
	}
	h.mu.RUnlock()
	for _, fn := range fns {
		if ctx.Err() != nil {
			return
		}
		h.safeCall(ev.kind, fn)
	}
}

// hasSyncHooks reports whether any OnSync hook is registered (skips queuing otherwise).
func (h *TorrentHooks) hasSyncHooks() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.synced) > 0
}

// runUserAdd calls the OnUserAdd hooks.
func (h *TorrentHooks) runUserAdd(ctx context.Context, a *TorrentUserAdd) {
	h.mu.RLock()
	fns := append([]func(context.Context, *TorrentUserAdd){}, h.userAdded...)
	h.mu.RUnlock()
	for _, fn := range fns {
		h.safeCall("user_add", func() { fn(ctx, a) })
	}
}
