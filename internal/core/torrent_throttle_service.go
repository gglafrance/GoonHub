package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// StreamActivitySource tells whether GoonHub is serving videos: the logical streams being
// served and the last stream request (streaming.StreamLimiter).
type StreamActivitySource interface {
	StreamActivity() (active int, last time.Time)
}

// TorrentThrottleEvent tells the throttling state changed (settings page).
const TorrentThrottleEvent = "torrent:throttle"

// throttleTick is how often the throttling looks at the streams.
const throttleTick = 5 * time.Second

// throttleAction is what one round of the throttling does.
type throttleAction int

const (
	throttleNone throttleAction = iota
	throttleTurnOn
	throttleTurnOff
)

// throttleState is the memory of the throttling: Engaged when GoonHub itself turned the
// alternative speed limits on (only then does it turn them off), Suppressed when the user
// turned them off while GoonHub had them on (not turned on again until the streams stop).
type throttleState struct {
	Engaged    bool
	Suppressed bool
}

// throttleInput is what the throttling sees on one round.
type throttleInput struct {
	Enabled   bool
	Scheduler bool // qBittorrent's own scheduler is on: it owns the alternative mode
	Streaming bool // a stream now, or a stream request within the idle delay
	AltOn     bool
}

// decideThrottle is the state machine of the stream-aware throttling. It never fights a
// manual toggle: alternative limits the user (or qBittorrent's scheduler) turned on are left
// on, and limits the user turned off while GoonHub had them on stay off until the streams
// stop.
func decideThrottle(st throttleState, in throttleInput) (throttleAction, throttleState) {
	if in.Scheduler {
		// the scheduler owns the mode: forget our change without touching it
		return throttleNone, throttleState{}
	}
	if !in.Enabled {
		if st.Engaged && in.AltOn {
			return throttleTurnOff, throttleState{}
		}
		return throttleNone, throttleState{}
	}
	if st.Engaged {
		if !in.AltOn {
			// turned off by hand while streaming: respect it
			return throttleNone, throttleState{Suppressed: in.Streaming}
		}
		if !in.Streaming {
			return throttleTurnOff, throttleState{}
		}
		return throttleNone, st
	}
	if !in.Streaming {
		return throttleNone, throttleState{}
	}
	if st.Suppressed || in.AltOn {
		// turned off by hand, or already on (by the user or someone else): not ours
		return throttleNone, st
	}
	return throttleTurnOn, throttleState{Engaged: true}
}

// TorrentThrottleStatus is the state of the throttling (Settings > Torrents > Operations).
type TorrentThrottleStatus struct {
	Enabled          bool       `json:"enabled"`
	Engaged          bool       `json:"engaged"`
	EngagedAt        *time.Time `json:"engaged_at,omitempty"`
	Suppressed       bool       `json:"suppressed"`
	AltOn            bool       `json:"alt_on"`
	SchedulerEnabled bool       `json:"scheduler_enabled"`
	ActiveStreams    int        `json:"active_streams"`
	LastStreamAt     *time.Time `json:"last_stream_at,omitempty"`
	Error            string     `json:"error,omitempty"`
}

// TorrentThrottleService switches qBittorrent to its alternative speed limits while GoonHub
// serves videos, and back after ThrottleIdleSeconds without streams (only when it turned
// them on itself: the state is stored, so a restart in between still undoes it).
type TorrentThrottleService struct {
	integration *TorrentIntegration
	settings    *TorrentOpsSettingsService
	repo        data.TorrentOpsRepository
	streams     StreamActivitySource
	eventBus    *EventBus
	logger      *zap.Logger
	now         func() time.Time

	mu          sync.Mutex
	state       throttleState
	engagedAt   *time.Time
	loaded      bool
	schedCache  bool
	schedReadAt time.Time
	lastErr     string
	// toggledAt is when the worker last toggled the alternative speed limits: a snapshot
	// synced after it tells the current mode without a request
	toggledAt time.Time
}

// NewTorrentThrottleService creates the service and registers its background task.
func NewTorrentThrottleService(integration *TorrentIntegration, settings *TorrentOpsSettingsService, repo data.TorrentOpsRepository, streams StreamActivitySource, eventBus *EventBus, logger *zap.Logger) *TorrentThrottleService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentThrottleService{
		integration: integration, settings: settings, repo: repo, streams: streams, eventBus: eventBus,
		logger: logger.With(zap.String("component", "torrent_throttle")), now: time.Now,
	}
	integration.Hooks().AddBackgroundTask("torrent_throttle", s.run)
	return s
}

func (s *TorrentThrottleService) loadState() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return
	}
	row, err := s.repo.GetSettings()
	if err != nil {
		s.logger.Warn("Failed to read the throttling state", zap.Error(err))
		return
	}
	if row != nil {
		s.state.Engaged, s.engagedAt = row.ThrottleEngaged, row.ThrottleEngagedAt
	}
	s.loaded = true
}

func (s *TorrentThrottleService) run(ctx context.Context) {
	s.loadState()
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.mu.Lock()
			s.lastErr = err.Error()
			s.mu.Unlock()
			s.logger.Debug("Throttling round failed", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(throttleTick):
		}
	}
}

// streaming reports whether videos are being served (or were, within the idle delay).
func (s *TorrentThrottleService) streaming(idle time.Duration) (bool, int, time.Time) {
	if s.streams == nil {
		return false, 0, time.Time{}
	}
	active, last := s.streams.StreamActivity()
	return active > 0 || (!last.IsZero() && s.now().Sub(last) < idle), active, last
}

// schedulerEnabled reads qBittorrent's scheduler_enabled preference (cached one minute).
func (s *TorrentThrottleService) schedulerEnabled(ctx context.Context) (bool, error) {
	s.mu.Lock()
	if !s.schedReadAt.IsZero() && s.now().Sub(s.schedReadAt) < time.Minute {
		v := s.schedCache
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()
	client, err := s.integration.Client()
	if err != nil {
		return false, err
	}
	prefs, err := client.Preferences(ctx)
	if err != nil {
		return false, err
	}
	var on bool
	if raw, ok := prefs["scheduler_enabled"]; ok {
		_ = json.Unmarshal(raw, &on)
	}
	s.mu.Lock()
	s.schedCache, s.schedReadAt = on, s.now()
	s.mu.Unlock()
	return on, nil
}

// altSpeedMode reads whether the alternative speed limits are on for the status: from the
// snapshot when it was synced after the last toggle of the worker, else from qBittorrent.
func (s *TorrentThrottleService) altSpeedMode(ctx context.Context, client qbittorrent.Client) (bool, error) {
	snap := s.integration.Snapshot()
	s.mu.Lock()
	toggled := s.toggledAt
	s.mu.Unlock()
	if !snap.SyncedAt.IsZero() && snap.SyncedAt.After(toggled) && time.Since(snap.SyncedAt) < time.Minute {
		return snap.Server.UseAltSpeedLimits, nil
	}
	return client.SpeedLimitsMode(ctx)
}

// Tick runs one round of the throttling.
func (s *TorrentThrottleService) Tick(ctx context.Context) error {
	s.loadState()
	client, err := s.integration.Client()
	if err != nil {
		return nil
	}
	cfg := s.settings.Config()
	streaming, _, _ := s.streaming(time.Duration(cfg.ThrottleIdleSeconds) * time.Second)
	s.mu.Lock()
	st := s.state
	s.mu.Unlock()
	if (!cfg.ThrottleEnabled && !st.Engaged) || (!streaming && !st.Engaged && !st.Suppressed) {
		return nil // nothing to do: no request to qBittorrent
	}
	if s.integration.Busy() {
		return nil // next round (docs/TORRENTS.md, "Load on qBittorrent")
	}
	scheduler, err := s.schedulerEnabled(ctx)
	if err != nil {
		return fmt.Errorf("failed to read the scheduler preference: %w", err)
	}
	// read live: the decision must not act on a snapshot a poll late
	altOn, err := client.SpeedLimitsMode(ctx)
	if err != nil {
		return fmt.Errorf("failed to read the speed limits mode: %w", err)
	}
	action, next := decideThrottle(st, throttleInput{Enabled: cfg.ThrottleEnabled, Scheduler: scheduler, Streaming: streaming, AltOn: altOn})
	switch action {
	case throttleTurnOn, throttleTurnOff:
		if err := client.ToggleSpeedLimitsMode(ctx); err != nil {
			return fmt.Errorf("failed to toggle the alternative speed limits: %w", err)
		}
		s.mu.Lock()
		s.toggledAt = time.Now() // compared with the snapshot's (wall clock) sync time
		s.mu.Unlock()
		s.integration.RequestSync()
		s.logger.Info("Alternative speed limits toggled for streams", zap.Bool("on", action == throttleTurnOn))
	}
	s.mu.Lock()
	changed := s.state.Engaged != next.Engaged
	s.state, s.lastErr = next, ""
	if changed {
		if next.Engaged {
			t := s.now()
			s.engagedAt = &t
		} else {
			s.engagedAt = nil
		}
	}
	s.mu.Unlock()
	if changed {
		if err := s.repo.SetThrottleEngaged(next.Engaged, s.now()); err != nil {
			s.logger.Warn("Failed to save the throttling state", zap.Error(err))
		}
		if s.eventBus != nil {
			s.eventBus.Publish(SceneEvent{Type: TorrentThrottleEvent, Data: map[string]any{"engaged": next.Engaged}})
		}
	}
	return nil
}

// ApplyAltLimits writes the configured alternative speed limits to qBittorrent's
// preferences (KiB/s in GoonHub, bytes/s in qBittorrent; 0 = unlimited).
func (s *TorrentThrottleService) ApplyAltLimits(ctx context.Context, cfg TorrentOpsConfig) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if err := client.SetPreferences(ctx, map[string]any{
		"alt_dl_limit": cfg.ThrottleAltDlKiB * 1024,
		"alt_up_limit": cfg.ThrottleAltUpKiB * 1024,
	}); err != nil {
		return mapClientError(err)
	}
	return nil
}

// Status returns the state of the throttling (live speed mode and scheduler).
func (s *TorrentThrottleService) Status(ctx context.Context) TorrentThrottleStatus {
	s.loadState()
	cfg := s.settings.Config()
	_, active, last := s.streaming(time.Duration(cfg.ThrottleIdleSeconds) * time.Second)
	s.mu.Lock()
	out := TorrentThrottleStatus{Enabled: cfg.ThrottleEnabled, Engaged: s.state.Engaged, EngagedAt: s.engagedAt,
		Suppressed: s.state.Suppressed, ActiveStreams: active, Error: s.lastErr}
	s.mu.Unlock()
	if !last.IsZero() {
		out.LastStreamAt = &last
	}
	client, err := s.integration.Client()
	if err != nil {
		out.Error = apperrors.ErrTorrentsDisabled().Error()
		return out
	}
	if on, err := s.altSpeedMode(ctx, client); err == nil {
		out.AltOn = on
	} else {
		out.Error = connectionErrorMessage(err)
	}
	if sched, err := s.schedulerEnabled(ctx); err == nil {
		out.SchedulerEnabled = sched
	}
	return out
}
