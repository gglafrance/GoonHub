package core

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// TorrentStatusEvent is the SSE event telling the integration state changed (enabled,
// connected); torrents:view holders receive it.
const TorrentStatusEvent = "torrent:status"

// TorrentIntegrationStatus is the live state of the integration (GET /torrents/status).
type TorrentIntegrationStatus struct {
	Enabled       bool       `json:"enabled"`
	Configured    bool       `json:"configured"`
	Connected     bool       `json:"connected"`
	Error         string     `json:"error,omitempty"`
	Version       string     `json:"version,omitempty"`
	WebAPIVersion string     `json:"webapi_version,omitempty"`
	LastSyncAt    *time.Time `json:"last_sync_at,omitempty"`
	TorrentCount  int        `json:"torrent_count"`
	// Load on qBittorrent (docs/TORRENTS.md, "Load on qBittorrent"): the moving average of
	// its answer time, Busy when it answers slowly (the pages show data from the last sync),
	// the current poll interval (adaptive) and the torrents whose files were never read yet
	ClientLatencyMS int64 `json:"client_latency_ms"`
	Busy            bool  `json:"busy"`
	PollIntervalMS  int64 `json:"poll_interval_ms"`
	FilesPending    int   `json:"files_pending"`
}

// TorrentIntegration is the runtime of the qBittorrent integration: it holds the client of
// the current settings, the path mapper and the sync worker, and starts or stops them when
// the integration is enabled or disabled (no restart needed). Services get the client with
// Client(), which answers apperrors.ErrTorrentsDisabled when the integration is off.
type TorrentIntegration struct {
	settingsRepo    data.QBittorrentSettingsRepository
	storagePathRepo data.StoragePathRepository
	torrentRepo     data.TorrentRepository
	factory         qbittorrent.Factory
	hooks           *TorrentHooks
	eventBus        *EventBus
	logger          *zap.Logger
	envPassword     string

	reloadMu sync.Mutex
	mu       sync.RWMutex
	settings data.QBittorrentSettings
	mapper   *TorrentPathMapper
	client   qbittorrent.Client
	cancel   context.CancelFunc
	done     *sync.WaitGroup
	worker   *TorrentSyncWorker
	started  bool
	status   TorrentIntegrationStatus

	snapshot atomic.Pointer[TorrentSnapshot]
	guard    torrentGuardIndex

	// load of the current client (nil when disabled), busy flag with hysteresis
	limiter      *qbittorrent.Limiter
	busyMu       sync.Mutex
	busyFlag     bool
	pollInterval atomic.Int64 // ms, set by the worker
	filesPending atomic.Int64 // set by the worker
}

// NewTorrentIntegration creates the runtime (stopped until Start).
func NewTorrentIntegration(
	settingsRepo data.QBittorrentSettingsRepository,
	storagePathRepo data.StoragePathRepository,
	torrentRepo data.TorrentRepository,
	factory qbittorrent.Factory,
	hooks *TorrentHooks,
	eventBus *EventBus,
	envPassword string,
	logger *zap.Logger,
) *TorrentIntegration {
	if logger == nil {
		logger = zap.NewNop()
	}
	ti := &TorrentIntegration{
		settingsRepo:    settingsRepo,
		storagePathRepo: storagePathRepo,
		torrentRepo:     torrentRepo,
		factory:         factory,
		hooks:           hooks,
		eventBus:        eventBus,
		envPassword:     envPassword,
		logger:          logger.With(zap.String("component", "torrent_integration")),
	}
	ti.snapshot.Store(emptySnapshot())
	return ti
}

// Hooks returns the extension registry.
func (ti *TorrentIntegration) Hooks() *TorrentHooks { return ti.hooks }

// Start loads the settings and starts the sync worker when the integration is enabled.
// Called once by the server at startup.
func (ti *TorrentIntegration) Start() {
	ti.mu.Lock()
	ti.started = true
	ti.mu.Unlock()
	if err := ti.Reload(); err != nil {
		ti.logger.Error("Failed to start the qBittorrent integration", zap.Error(err))
	}
}

// Stop stops the worker and the background tasks (server shutdown).
func (ti *TorrentIntegration) Stop() {
	ti.mu.Lock()
	ti.started = false
	cancel, done := ti.cancel, ti.done
	ti.cancel, ti.done, ti.worker = nil, nil, nil
	ti.mu.Unlock()
	if cancel != nil {
		cancel()
		done.Wait()
	}
}

// effectiveConfig is the client configuration of settings (env password override).
func (ti *TorrentIntegration) effectiveConfig(s data.QBittorrentSettings) qbittorrent.Config {
	password := s.Password
	if ti.envPassword != "" {
		password = ti.envPassword
	}
	return qbittorrent.Config{BaseURL: s.BaseURL, Username: s.Username, Password: password}
}

// PasswordFromEnv reports whether GOONHUB_QBITTORRENT_PASSWORD overrides the stored one.
func (ti *TorrentIntegration) PasswordFromEnv() bool { return ti.envPassword != "" }

// Reload reads the settings and the storage paths again and applies them: the worker is
// (re)started when enabled, stopped when disabled.
func (ti *TorrentIntegration) Reload() error {
	ti.reloadMu.Lock()
	defer ti.reloadMu.Unlock()
	settings, err := ti.settingsRepo.Get()
	if err != nil {
		return err
	}
	if settings == nil {
		settings = &data.QBittorrentSettings{ID: 1, PollIntervalMs: 2000, DefaultCategory: "goonhub"}
	}
	paths, err := ti.storagePathRepo.List()
	if err != nil {
		return fmt.Errorf("failed to list storage paths: %w", err)
	}
	mapper := NewTorrentPathMapper(settings.PathMappings, paths)

	ti.mu.Lock()
	oldCancel, oldDone := ti.cancel, ti.done
	ti.cancel, ti.done, ti.worker, ti.client, ti.limiter = nil, nil, nil, nil, nil
	ti.settings = *settings
	ti.mapper = mapper
	enabled := settings.Enabled && settings.BaseURL != "" && ti.started
	ti.status = TorrentIntegrationStatus{Enabled: settings.Enabled, Configured: settings.BaseURL != ""}
	ti.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
		oldDone.Wait()
	}
	ti.snapshot.Store(emptySnapshot())
	ti.guard.reset()

	if enabled {
		// every request goes through the limiter (docs/TORRENTS.md, "Load on qBittorrent")
		limiter := qbittorrent.NewLimiter(qbittorrent.DefaultMaxInFlight, qbittorrent.DefaultBusyLatency)
		client := qbittorrent.NewLimitedClient(ti.factory(ti.effectiveConfig(*settings)), limiter)
		ctx, cancel := context.WithCancel(context.Background())
		done := &sync.WaitGroup{}
		worker := newTorrentSyncWorker(ti, client, time.Duration(settings.PollIntervalMs)*time.Millisecond)
		ti.busyMu.Lock()
		ti.busyFlag = false
		ti.busyMu.Unlock()
		ti.pollInterval.Store(int64(worker.interval / time.Millisecond))
		ti.filesPending.Store(0)
		ti.mu.Lock()
		ti.client, ti.cancel, ti.done, ti.worker, ti.limiter = client, cancel, done, worker, limiter
		ti.mu.Unlock()
		done.Add(1)
		go func() {
			defer done.Done()
			worker.run(ctx)
		}()
		for _, task := range ti.hooks.tasks() {
			done.Add(1)
			go func() {
				defer done.Done()
				defer func() {
					if r := recover(); r != nil {
						ti.logger.Error("Torrent background task panicked", zap.String("task", task.name), zap.String("panic", fmt.Sprint(r)))
					}
				}()
				task.run(ctx)
			}()
		}
		ti.logger.Info("qBittorrent integration started", zap.Int("poll_interval_ms", settings.PollIntervalMs))
	}
	ti.publishStatus()
	return nil
}

// Enabled reports whether the integration is turned on (and configured).
func (ti *TorrentIntegration) Enabled() bool {
	ti.mu.RLock()
	defer ti.mu.RUnlock()
	return ti.client != nil
}

// Client returns the client of the current settings, or apperrors.ErrTorrentsDisabled.
func (ti *TorrentIntegration) Client() (qbittorrent.Client, error) {
	ti.mu.RLock()
	defer ti.mu.RUnlock()
	if ti.client == nil {
		return nil, apperrors.ErrTorrentsDisabled()
	}
	return ti.client, nil
}

// Settings returns a copy of the current settings (with the stored password: never send it).
func (ti *TorrentIntegration) Settings() data.QBittorrentSettings {
	ti.mu.RLock()
	defer ti.mu.RUnlock()
	s := ti.settings
	s.PathMappings = append(data.QBittorrentPathMappings(nil), ti.settings.PathMappings...)
	return s
}

// Mapper returns the current path mapper (never nil).
func (ti *TorrentIntegration) Mapper() *TorrentPathMapper {
	ti.mu.RLock()
	defer ti.mu.RUnlock()
	if ti.mapper == nil {
		return &TorrentPathMapper{}
	}
	return ti.mapper
}

// Snapshot returns the last synced state (empty before the first sync or when disabled).
func (ti *TorrentIntegration) Snapshot() *TorrentSnapshot {
	return ti.snapshot.Load()
}

// Status returns the live state of the integration.
func (ti *TorrentIntegration) Status() TorrentIntegrationStatus {
	ti.mu.RLock()
	st := ti.status
	enabled := ti.client != nil
	ti.mu.RUnlock()
	st.TorrentCount = len(ti.snapshot.Load().Torrents)
	if enabled {
		busy, load := ti.busyState()
		st.ClientLatencyMS, st.Busy = load.LatencyMS, busy
		st.PollIntervalMS = ti.pollInterval.Load()
		st.FilesPending = int(ti.filesPending.Load())
	}
	return st
}

// Load is the load of the current client (zero when disabled).
func (ti *TorrentIntegration) Load() qbittorrent.Load {
	ti.mu.RLock()
	l := ti.limiter
	ti.mu.RUnlock()
	if l == nil {
		return qbittorrent.Load{}
	}
	return l.Load()
}

// Busy reports whether qBittorrent answers slowly right now: background work (feature
// workers, backfill) skips or delays its requests while it is.
func (ti *TorrentIntegration) Busy() bool {
	return ti.Load().Busy
}

// busyRecoverRatio: the busy flag shown to users is cleared once the latency is back under
// this share of the busy threshold (no flapping).
const busyRecoverRatio = 0.7

// busyState is the busy flag shown to users (with hysteresis) and the load.
func (ti *TorrentIntegration) busyState() (bool, qbittorrent.Load) {
	load := ti.Load()
	ti.busyMu.Lock()
	defer ti.busyMu.Unlock()
	switch {
	case load.Busy:
		ti.busyFlag = true
	case float64(load.LatencyMS) < busyRecoverRatio*float64(qbittorrent.DefaultBusyLatency.Milliseconds()):
		ti.busyFlag = false
	}
	return ti.busyFlag, load
}

// WaitResponsive waits (up to max) until qBittorrent is not busy; false when it still is
// (or ctx ended). Background workers call it before each request of a batch.
func (ti *TorrentIntegration) WaitResponsive(ctx context.Context, max time.Duration) bool {
	deadline := time.Now().Add(max)
	for {
		if ctx.Err() != nil {
			return false
		}
		if !ti.Busy() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		t := time.NewTimer(min(time.Second, time.Until(deadline)))
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-t.C:
		}
	}
}

// noteLoad publishes a status event when the busy flag shown to users changed (worker,
// after each poll).
func (ti *TorrentIntegration) noteLoad() {
	ti.busyMu.Lock()
	before := ti.busyFlag
	ti.busyMu.Unlock()
	if after, _ := ti.busyState(); after != before {
		ti.publishStatus()
	}
}

// RequestSync asks the worker to sync now (after an action), without waiting.
func (ti *TorrentIntegration) RequestSync() {
	ti.mu.RLock()
	w := ti.worker
	ti.mu.RUnlock()
	if w != nil {
		w.requestSync()
	}
}

// rowWritten tells the worker that the row of a torrent is being written by something else.
// Called before and after the write: the worker then saves the next live state it sees.
func (ti *TorrentIntegration) rowWritten(torrentID string) {
	ti.mu.RLock()
	w := ti.worker
	ti.mu.RUnlock()
	if w != nil {
		w.markRowStale(torrentID)
	}
}

// RefreshFiles asks the worker to fetch the files of a torrent again at the next sync.
func (ti *TorrentIntegration) RefreshFiles(torrentID string) {
	ti.mu.RLock()
	w := ti.worker
	ti.mu.RUnlock()
	if w != nil {
		w.markFilesStale(torrentID)
	}
}

// setConnection updates the connection part of the status (worker), publishing a status
// event when it changes.
func (ti *TorrentIntegration) setConnection(connected bool, errMsg, version, webapi string, syncedAt *time.Time) {
	ti.mu.Lock()
	// the version is only given by the first sync after a connection
	changed := ti.status.Connected != connected || ti.status.Error != errMsg || (version != "" && ti.status.Version != version)
	ti.status.Connected = connected
	ti.status.Error = errMsg
	if version != "" {
		ti.status.Version = version
	}
	if webapi != "" {
		ti.status.WebAPIVersion = webapi
	}
	if syncedAt != nil {
		ti.status.LastSyncAt = syncedAt
	}
	ti.mu.Unlock()
	if changed || ti.loadNews() {
		ti.publishStatus()
	}
}

// loadNews reports whether a status event has something to tell about the load: every sync
// while qBittorrent is slow (its answer time changes), and the end of that state.
func (ti *TorrentIntegration) loadNews() bool {
	ti.busyMu.Lock()
	before := ti.busyFlag
	ti.busyMu.Unlock()
	after, _ := ti.busyState()
	return before || after
}

func (ti *TorrentIntegration) publishStatus() {
	if ti.eventBus == nil {
		return
	}
	st := ti.Status()
	ti.eventBus.Publish(SceneEvent{Type: TorrentStatusEvent, Data: map[string]any{
		"enabled": st.Enabled, "connected": st.Connected, "error": st.Error,
		"busy": st.Busy, "client_latency_ms": st.ClientLatencyMS,
	}})
}

// IsIncomplete implements TorrentFileGuard: true when the GoonHub path is a torrent file that
// is not completely downloaded (the library scan skips it).
func (ti *TorrentIntegration) IsIncomplete(localPath string) bool {
	if !ti.Enabled() {
		return false
	}
	return ti.guard.isIncomplete(ti.snapshot.Load(), ti.Mapper(), localPath)
}

// TestConnection logs in with a configuration and reads the versions (Settings > Torrents
// "Test"). The configuration's empty password falls back to the stored one.
func (ti *TorrentIntegration) TestConnection(ctx context.Context, cfg qbittorrent.Config) (*TorrentConnectionTest, error) {
	if cfg.Password == "" {
		cfg.Password = ti.effectiveConfig(ti.Settings()).Password
	}
	client := ti.factory(cfg)
	out := &TorrentConnectionTest{}
	if err := client.Login(ctx); err != nil {
		out.Error = connectionErrorMessage(err)
		return out, nil
	}
	v, err := client.Version(ctx)
	if err != nil {
		out.Error = connectionErrorMessage(err)
		return out, nil
	}
	out.Version = v
	if w, err := client.WebAPIVersion(ctx); err == nil {
		out.WebAPIVersion = w
	}
	if p, err := client.DefaultSavePath(ctx); err == nil {
		out.DefaultSavePath = p
	}
	if cats, err := client.Categories(ctx); err == nil {
		for name, c := range cats {
			out.Categories = append(out.Categories, qbittorrent.Category{Name: name, SavePath: c.SavePath})
		}
	}
	out.OK = true
	return out, nil
}

// TorrentConnectionTest is the result of a connection test.
type TorrentConnectionTest struct {
	OK              bool                   `json:"ok"`
	Error           string                 `json:"error,omitempty"`
	Version         string                 `json:"version,omitempty"`
	WebAPIVersion   string                 `json:"webapi_version,omitempty"`
	DefaultSavePath string                 `json:"default_save_path,omitempty"`
	Categories      []qbittorrent.Category `json:"categories,omitempty"`
}

// connectionErrorMessage turns a client error into a short message for the user (no
// secret: the client never puts credentials in its errors).
func connectionErrorMessage(err error) string {
	switch {
	case errors.Is(err, qbittorrent.ErrUnauthorized):
		return "qBittorrent refused the username or password"
	case errors.Is(err, qbittorrent.ErrBanned):
		return "qBittorrent banned this address after too many failed logins"
	case errors.Is(err, qbittorrent.ErrUnreachable):
		return "qBittorrent is unreachable: " + err.Error()
	case errors.Is(err, qbittorrent.ErrBusy):
		return "qBittorrent is slow to answer"
	default:
		return err.Error()
	}
}

// mapClientError turns a client error into a typed application error.
func mapClientError(err error) error {
	if err == nil {
		return nil
	}
	var appErr apperrors.AppError
	if errors.As(err, &appErr) {
		return err
	}
	switch {
	case errors.Is(err, qbittorrent.ErrUnauthorized), errors.Is(err, qbittorrent.ErrBanned):
		return apperrors.ErrQBittorrentAuth(err)
	case errors.Is(err, qbittorrent.ErrUnreachable):
		return apperrors.ErrQBittorrentUnreachable(err)
	case errors.Is(err, qbittorrent.ErrBusy):
		return apperrors.ErrQBittorrentBusy(err)
	case errors.Is(err, qbittorrent.ErrNotFound):
		return apperrors.NewNotFoundErrorWithCause("torrent", "", err)
	case errors.Is(err, qbittorrent.ErrConflict):
		return apperrors.NewConflictError("torrent", "qBittorrent refused the request (already present or invalid)")
	default:
		return apperrors.ErrQBittorrent("qBittorrent answered an error", err)
	}
}
