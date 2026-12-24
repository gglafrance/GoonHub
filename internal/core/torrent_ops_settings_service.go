package core

import (
	"encoding/json"
	"fmt"
	"sync"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// TorrentOpsConfig holds the settings of the torrent ops feature (Settings > Torrents >
// Operations, torrents:policies): health check, disk guard, stream throttling and
// notifications. Stored as one JSON object (torrent_ops_settings.settings, migration 128);
// a missing key keeps its default (DefaultTorrentOpsConfig).
type TorrentOpsConfig struct {
	// Health check: every HealthIntervalMinutes (0 = only on demand), listing at most
	// HealthConcurrency directories at a time; a download without progress for StallMinutes
	// is stalled; the orphan scan runs at most every OrphanIntervalHours (0 = only on demand)
	// and stops after OrphanMaxEntries entries.
	HealthIntervalMinutes int `json:"health_interval_minutes"`
	HealthConcurrency     int `json:"health_concurrency"`
	StallMinutes          int `json:"stall_minutes"`
	OrphanIntervalHours   int `json:"orphan_interval_hours"`
	OrphanMaxEntries      int `json:"orphan_max_entries"`

	// Disk space: the reserve kept free on every mapped storage path (GiB); a torrent whose
	// selected size does not fit (free - reserve) is refused when DiskRefuseAdd, else the Add
	// dialog warns. DiskAutoPick sends new torrents without an explicit storage path to the
	// mapped one with the most free space.
	DiskReserveGiB int  `json:"disk_reserve_gib"`
	DiskRefuseAdd  bool `json:"disk_refuse_add"`
	DiskAutoPick   bool `json:"disk_auto_pick"`
	// Disk guard: below DiskGuardStopBelowGiB free on a storage path, its downloading
	// torrents are stopped (and tagged); above DiskGuardResumeAboveGiB they are started again.
	DiskGuardEnabled         bool `json:"disk_guard_enabled"`
	DiskGuardStopBelowGiB    int  `json:"disk_guard_stop_below_gib"`
	DiskGuardResumeAboveGiB  int  `json:"disk_guard_resume_above_gib"`
	DiskGuardIntervalSeconds int  `json:"disk_guard_interval_seconds"`

	// Stream-aware throttling: while GoonHub serves videos, qBittorrent's alternative speed
	// limits (written to its preferences on save, KiB/s, 0 = unlimited) are turned on; off
	// again after ThrottleIdleSeconds without streams.
	ThrottleEnabled     bool  `json:"throttle_enabled"`
	ThrottleAltDlKiB    int64 `json:"throttle_alt_dl_kib"`
	ThrottleAltUpKiB    int64 `json:"throttle_alt_up_kib"`
	ThrottleIdleSeconds int   `json:"throttle_idle_seconds"`

	// Live toasts (torrents:view holders) and their live events.
	NotifyCompleted bool `json:"notify_completed"`
	NotifyImported  bool `json:"notify_imported"`
	NotifyError     bool `json:"notify_error"`
	NotifyDiskGuard bool `json:"notify_disk_guard"`
}

// DefaultTorrentOpsConfig returns the defaults: hourly health check, orphans daily, 50 GiB
// reserve with a warning only, automatic actions (guard, throttling) off, every toast on.
func DefaultTorrentOpsConfig() TorrentOpsConfig {
	return TorrentOpsConfig{
		HealthIntervalMinutes: 60, HealthConcurrency: 4, StallMinutes: 60,
		OrphanIntervalHours: 24, OrphanMaxEntries: 300000,
		DiskReserveGiB:        50,
		DiskGuardStopBelowGiB: 20, DiskGuardResumeAboveGiB: 40, DiskGuardIntervalSeconds: 60,
		ThrottleAltDlKiB: 10240, ThrottleAltUpKiB: 5120, ThrottleIdleSeconds: 120,
		NotifyCompleted: true, NotifyImported: true, NotifyError: true, NotifyDiskGuard: true,
	}
}

// Validate checks the bounds of the settings.
func (c TorrentOpsConfig) Validate() error {
	checks := []struct {
		field    string
		value    int64
		min, max int64
	}{
		{"health_interval_minutes", int64(c.HealthIntervalMinutes), 0, 7 * 24 * 60},
		{"health_concurrency", int64(c.HealthConcurrency), 1, 32},
		{"stall_minutes", int64(c.StallMinutes), 1, 30 * 24 * 60},
		{"orphan_interval_hours", int64(c.OrphanIntervalHours), 0, 24 * 30},
		{"orphan_max_entries", int64(c.OrphanMaxEntries), 1000, 5000000},
		{"disk_reserve_gib", int64(c.DiskReserveGiB), 0, 1 << 20},
		{"disk_guard_stop_below_gib", int64(c.DiskGuardStopBelowGiB), 1, 1 << 20},
		{"disk_guard_resume_above_gib", int64(c.DiskGuardResumeAboveGiB), 1, 1 << 20},
		{"disk_guard_interval_seconds", int64(c.DiskGuardIntervalSeconds), 10, 3600},
		{"throttle_alt_dl_kib", c.ThrottleAltDlKiB, 0, 10 << 20},
		{"throttle_alt_up_kib", c.ThrottleAltUpKiB, 0, 10 << 20},
		{"throttle_idle_seconds", int64(c.ThrottleIdleSeconds), 10, 3600},
	}
	for _, ch := range checks {
		if ch.value < ch.min || ch.value > ch.max {
			return apperrors.NewValidationErrorWithField(ch.field, fmt.Sprintf("must be between %d and %d", ch.min, ch.max))
		}
	}
	if c.DiskGuardResumeAboveGiB <= c.DiskGuardStopBelowGiB {
		return apperrors.NewValidationErrorWithField("disk_guard_resume_above_gib", "must be above the stop threshold (hysteresis)")
	}
	return nil
}

// TorrentOpsSettingsService reads and writes the ops settings and tells the ops services
// when they change (they read Config() at every tick).
type TorrentOpsSettingsService struct {
	repo   data.TorrentOpsRepository
	logger *zap.Logger

	mu        sync.RWMutex
	cfg       TorrentOpsConfig
	loaded    bool
	listeners []func(old, cur TorrentOpsConfig)
}

// NewTorrentOpsSettingsService creates the service (settings loaded lazily).
func NewTorrentOpsSettingsService(repo data.TorrentOpsRepository, logger *zap.Logger) *TorrentOpsSettingsService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentOpsSettingsService{repo: repo, logger: logger.With(zap.String("component", "torrent_ops_settings")), cfg: DefaultTorrentOpsConfig()}
}

// decodeTorrentOpsConfig decodes a stored object over the defaults.
func decodeTorrentOpsConfig(raw []byte) TorrentOpsConfig {
	cfg := DefaultTorrentOpsConfig()
	if len(raw) > 0 {
		c := cfg
		if err := json.Unmarshal(raw, &c); err == nil && c.Validate() == nil {
			cfg = c
		}
	}
	return cfg
}

// Config returns the current settings (read from the database the first time).
func (s *TorrentOpsSettingsService) Config() TorrentOpsConfig {
	s.mu.RLock()
	if s.loaded {
		defer s.mu.RUnlock()
		return s.cfg
	}
	s.mu.RUnlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		row, err := s.repo.GetSettings()
		if err != nil {
			s.logger.Warn("Failed to read the torrent ops settings, using the defaults", zap.Error(err))
			return s.cfg
		}
		if row != nil {
			s.cfg = decodeTorrentOpsConfig(row.Settings)
		}
		s.loaded = true
	}
	return s.cfg
}

// OnChange registers a listener called after the settings changed (wiring time).
func (s *TorrentOpsSettingsService) OnChange(fn func(old, cur TorrentOpsConfig)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, fn)
}

// Update validates and saves the settings, then calls the listeners.
func (s *TorrentOpsSettingsService) Update(cfg TorrentOpsConfig, userID uint) (TorrentOpsConfig, error) {
	if err := cfg.Validate(); err != nil {
		return TorrentOpsConfig{}, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return TorrentOpsConfig{}, apperrors.NewInternalError("failed to encode the settings", err)
	}
	var by *uint
	if userID != 0 {
		by = &userID
	}
	old := s.Config()
	if err := s.repo.SaveSettings(raw, by); err != nil {
		return TorrentOpsConfig{}, apperrors.NewInternalError("failed to save the settings", err)
	}
	s.mu.Lock()
	s.cfg, s.loaded = cfg, true
	listeners := append([]func(old, cur TorrentOpsConfig){}, s.listeners...)
	s.mu.Unlock()
	for _, fn := range listeners {
		fn(old, cfg)
	}
	s.logger.Info("Torrent ops settings saved", zap.Uint("user_id", userID), zap.Bool("disk_guard", cfg.DiskGuardEnabled), zap.Bool("throttle", cfg.ThrottleEnabled))
	return cfg, nil
}
