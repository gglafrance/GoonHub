package core

import (
	"encoding/json"
	"fmt"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// LibraryMapConfig holds the instance settings of the library map (docs/LIBRARY_MAP.md,
// Settings > Instance > Library map, library_map:manage), stored as one JSON object
// (library_map_settings, migration 152); a missing key keeps its default.
type LibraryMapConfig struct {
	Enabled bool `json:"enabled"`
	// A scene counts as watched once the seconds watched, all sessions together, reach
	// WatchedMinSeconds or WatchedMinPercent of its duration, whichever is lower.
	WatchedMinSeconds int `json:"watched_min_seconds"`
	WatchedMinPercent int `json:"watched_min_percent"`
	// CountImportedViews also counts the views imported without a watched time
	CountImportedViews bool `json:"count_imported_views"`
	// Scenes of an expedition: by default, and at most
	ExpeditionDefault int `json:"expedition_default"`
	ExpeditionMax     int `json:"expedition_max"`
	// MaxZones is the most zones sent at once (the others are grouped)
	MaxZones int `json:"max_zones"`
	// CompareMinScenes: a zone with fewer scenes tells nothing about a friend
	CompareMinScenes int `json:"compare_min_scenes"`
}

// LibraryMapCompareFloor is the smallest CompareMinScenes: below, a zone would tell which scenes
// a friend watched.
const LibraryMapCompareFloor = 10

// DefaultLibraryMapConfig returns the defaults.
func DefaultLibraryMapConfig() LibraryMapConfig {
	return LibraryMapConfig{
		Enabled: true, WatchedMinSeconds: 30, WatchedMinPercent: 50, CountImportedViews: true,
		ExpeditionDefault: 5, ExpeditionMax: 20, MaxZones: 120, CompareMinScenes: 20,
	}
}

// Validate checks the bounds of the settings.
func (c LibraryMapConfig) Validate() error {
	for _, ch := range []struct {
		field           string
		value, min, max int
	}{
		{"watched_min_seconds", c.WatchedMinSeconds, 1, 3600},
		{"watched_min_percent", c.WatchedMinPercent, 1, 100},
		{"expedition_max", c.ExpeditionMax, 1, 100},
		{"expedition_default", c.ExpeditionDefault, 1, c.ExpeditionMax},
		{"max_zones", c.MaxZones, 10, 500},
		{"compare_min_scenes", c.CompareMinScenes, LibraryMapCompareFloor, 1000},
	} {
		if ch.value < ch.min || ch.value > ch.max {
			return apperrors.NewValidationErrorWithField(ch.field, fmt.Sprintf("%s must be between %d and %d", ch.field, ch.min, ch.max))
		}
	}
	return nil
}

func (c LibraryMapConfig) watchRule() data.LibraryMapWatchRule {
	return data.LibraryMapWatchRule{MinSeconds: c.WatchedMinSeconds, MinPercent: c.WatchedMinPercent, CountUntimed: c.CountImportedViews}
}

// Config returns the instance settings (read once, then kept until UpdateConfig).
func (s *LibraryMapService) Config() LibraryMapConfig {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if s.cfg != nil {
		return *s.cfg
	}
	cfg := DefaultLibraryMapConfig()
	row, err := s.repo.GetSettings()
	if err != nil {
		s.logger.Warn("Failed to read the library map settings, using the defaults", zap.Error(err))
		return cfg
	}
	if row != nil && len(row.Settings) > 0 {
		stored := cfg
		if err := json.Unmarshal(row.Settings, &stored); err != nil || stored.Validate() != nil {
			s.logger.Warn("Stored library map settings are invalid, using the defaults", zap.Error(err))
		} else {
			cfg = stored
		}
	}
	s.cfg = &cfg
	return cfg
}

// UpdateConfig saves the instance settings and forgets everything computed with the old ones.
func (s *LibraryMapService) UpdateConfig(cfg LibraryMapConfig, updatedBy uint) (LibraryMapConfig, error) {
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return cfg, fmt.Errorf("failed to encode the library map settings: %w", err)
	}
	s.cfgMu.Lock()
	err = s.repo.SaveSettings(raw, updatedBy)
	if err == nil {
		s.cfg = &cfg
	}
	s.cfgMu.Unlock()
	if err != nil {
		return cfg, err
	}
	s.library.clear("")
	s.users.clear("")
	return cfg, nil
}

// enabled returns the settings, or the error of a feature turned off.
func (s *LibraryMapService) enabled() (LibraryMapConfig, error) {
	cfg := s.Config()
	if !cfg.Enabled {
		return cfg, apperrors.ErrLibraryMapDisabled
	}
	return cfg, nil
}
