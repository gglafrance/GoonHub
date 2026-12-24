package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // the instance time zone must load whatever the host or image has

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/tv"
)

// TVSettings are the instance settings of the TV channels (Settings > TV, docs/TV_CHANNELS.md),
// stored as one JSON object (tv_settings, migration 148); a missing key keeps its default.
type TVSettings struct {
	// Enabled is the master switch: off, there is no page, no nav entry, no widget and nothing
	// is computed
	Enabled bool `json:"enabled"`
	// TimeZone is the IANA zone the time slots of the channels are in ("": the server's)
	TimeZone string `json:"time_zone"`

	// Schedule: hours generated ahead, minimum time before a scene airs again on a channel,
	// length of the programmes (seconds, 0: no limit)
	HorizonHours int `json:"horizon_hours"`
	RepeatHours  int `json:"repeat_hours"`
	MinDuration  int `json:"min_duration"`
	MaxDuration  int `json:"max_duration"`
	// Short videos (at most ShortMaxSeconds): mix, block (of ShortBlockMinutes) or skip
	ShortMode         string `json:"short_mode"`
	ShortMaxSeconds   int    `json:"short_max_seconds"`
	ShortBlockMinutes int    `json:"short_block_minutes"`
	// GapSeconds is the time between two programmes, showing what comes next when Bumper
	GapSeconds int  `json:"gap_seconds"`
	Bumper     bool `json:"bumper"`
	// OverrunMinutes is how far a programme may run into the next time slot
	OverrunMinutes int `json:"overrun_minutes"`

	// Viewing: CountViews adds what is watched to the history and the view counts, after
	// CountAfterSeconds on a programme; ShareActivity shows it as the user's current activity
	// (presence, under the privacy of the user)
	CountViews        bool `json:"count_views"`
	CountAfterSeconds int  `json:"count_after_seconds"`
	ShareActivity     bool `json:"share_activity"`
	ShowViewers       bool `json:"show_viewers"`
	GuideEnabled      bool `json:"guide_enabled"`
	GuideHours        int  `json:"guide_hours"`
	AllowRestart      bool `json:"allow_restart"`

	// Live side (tv_live.go), each channel may turn it off: messages kept per channel, their
	// longest length, and what a user may send per 10 seconds. ReactionEmojis is the quick bar:
	// emoji, or :name: of the emotes of the server
	ChatEnabled       bool     `json:"chat_enabled"`
	ChatHistory       int      `json:"chat_history"`
	ChatMaxLength     int      `json:"chat_max_length"`
	ChatRateLimit     int      `json:"chat_rate_limit"`
	ReactionsEnabled  bool     `json:"reactions_enabled"`
	ReactionRateLimit int      `json:"reaction_rate_limit"`
	ReactionEmojis    []string `json:"reaction_emojis"`

	MaxChannels int `json:"max_channels"`
	// Personal channels: made by the users holding tv:personal, seen by their owner only
	PersonalEnabled    bool `json:"personal_enabled"`
	MaxPersonalPerUser int  `json:"max_personal_per_user"`
}

// DefaultTVSettings returns the defaults: everything off until an administrator turns it on.
func DefaultTVSettings() TVSettings {
	return TVSettings{
		HorizonHours: 36, RepeatHours: 24,
		ShortMode: tv.ShortBlock, ShortMaxSeconds: 60, ShortBlockMinutes: 10,
		GapSeconds: 3, Bumper: true, OverrunMinutes: 15,
		CountViews: true, CountAfterSeconds: 10, ShareActivity: true, ShowViewers: true,
		GuideEnabled: true, GuideHours: 12, AllowRestart: true,
		ChatEnabled: true, ChatHistory: 100, ChatMaxLength: 500, ChatRateLimit: 5,
		ReactionsEnabled: true, ReactionRateLimit: 20, ReactionEmojis: []string{"🔥", "😂", "😍", "😱", "👀", "💦", "👍", "❤️"},
		MaxChannels: 20, MaxPersonalPerUser: 2,
	}
}

// tvMaxQuickReactions bounds the quick bar.
const tvMaxQuickReactions = 24

// tvBounds are the limits of a number setting.
type tvBounds struct{ min, max int }

// Limits shared by the settings and the options of a channel.
var (
	tvRepeatBounds   = tvBounds{1, 24 * 30}
	tvDurationBounds = tvBounds{0, 24 * 3600}
	tvGapBounds      = tvBounds{0, 60}
)

func (b tvBounds) check(field string, value int) error {
	if value < b.min || value > b.max {
		return apperrors.NewValidationErrorWithField(field, fmt.Sprintf("%s must be between %d and %d", field, b.min, b.max))
	}
	return nil
}

func validTVShortMode(mode string) bool {
	return mode == tv.ShortMix || mode == tv.ShortBlock || mode == tv.ShortSkip
}

// Validate checks the settings.
func (c TVSettings) Validate() error {
	for _, f := range []struct {
		field  string
		value  int
		bounds tvBounds
	}{
		{"horizon_hours", c.HorizonHours, tvBounds{6, 24 * 7}},
		{"repeat_hours", c.RepeatHours, tvRepeatBounds},
		{"min_duration", c.MinDuration, tvDurationBounds},
		{"max_duration", c.MaxDuration, tvDurationBounds},
		{"short_max_seconds", c.ShortMaxSeconds, tvBounds{5, 600}},
		{"short_block_minutes", c.ShortBlockMinutes, tvBounds{1, 60}},
		{"gap_seconds", c.GapSeconds, tvGapBounds},
		{"overrun_minutes", c.OverrunMinutes, tvBounds{0, 240}},
		{"count_after_seconds", c.CountAfterSeconds, tvBounds{1, 600}},
		{"guide_hours", c.GuideHours, tvBounds{2, 48}},
		{"chat_history", c.ChatHistory, tvBounds{10, 500}},
		{"chat_max_length", c.ChatMaxLength, tvBounds{20, 2000}},
		{"chat_rate_limit", c.ChatRateLimit, tvBounds{1, 100}},
		{"reaction_rate_limit", c.ReactionRateLimit, tvBounds{1, 200}},
		{"max_channels", c.MaxChannels, tvBounds{1, 100}},
		{"max_personal_per_user", c.MaxPersonalPerUser, tvBounds{1, 20}},
	} {
		if err := f.bounds.check(f.field, f.value); err != nil {
			return err
		}
	}
	if c.MaxDuration > 0 && c.MaxDuration < c.MinDuration {
		return apperrors.NewValidationErrorWithField("max_duration", "max_duration must be above min_duration")
	}
	if !validTVShortMode(c.ShortMode) {
		return apperrors.NewValidationErrorWithField("short_mode", "short_mode must be mix, block or skip")
	}
	if len(c.ReactionEmojis) > tvMaxQuickReactions {
		return apperrors.NewValidationErrorWithField("reaction_emojis", fmt.Sprintf("at most %d reactions in the bar", tvMaxQuickReactions))
	}
	for i, key := range c.ReactionEmojis {
		if _, emote := EmoteName(key); (!emote && !ValidEmoji(key)) || slices.Contains(c.ReactionEmojis[:i], key) {
			return apperrors.NewValidationErrorWithField("reaction_emojis", fmt.Sprintf("%q is not an emoji or an emote, or is there twice", key))
		}
	}
	if _, err := time.LoadLocation(c.TimeZone); err != nil || len(c.TimeZone) > 64 {
		return apperrors.NewValidationErrorWithField("time_zone", "unknown time zone")
	}
	return nil
}

// Location is the time zone of the time slots.
func (c TVSettings) Location() *time.Location {
	if c.TimeZone == "" {
		return time.Local
	}
	if loc, err := time.LoadLocation(c.TimeZone); err == nil {
		return loc
	}
	return time.Local
}

// affectsSchedule reports whether the schedules already made do not follow the settings anymore.
func (c TVSettings) affectsSchedule(old TVSettings) bool {
	key := func(s TVSettings) [9]any {
		return [9]any{s.TimeZone, s.RepeatHours, s.MinDuration, s.MaxDuration, s.ShortMode, s.ShortMaxSeconds, s.ShortBlockMinutes, s.GapSeconds, s.OverrunMinutes}
	}
	return key(c) != key(old)
}

// decodeTVSettings reads a stored object over the defaults (the defaults when it is invalid).
func decodeTVSettings(raw []byte) (TVSettings, error) {
	cfg := DefaultTVSettings()
	if len(raw) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return DefaultTVSettings(), err
	}
	if err := cfg.Validate(); err != nil {
		return DefaultTVSettings(), err
	}
	return cfg, nil
}

// Settings returns the current settings (read from the database the first time; the defaults,
// so off, while it can't be read).
func (s *TVService) Settings() TVSettings {
	s.settingsMu.RLock()
	cfg := s.settings
	s.settingsMu.RUnlock()
	if cfg != nil {
		return *cfg
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if s.settings != nil {
		return *s.settings
	}
	raw, err := s.repo.GetSettings()
	if err != nil {
		s.logger.Warn("Failed to read the TV settings, TV stays off", zap.Error(err))
		return DefaultTVSettings()
	}
	loaded, err := decodeTVSettings(raw)
	if err != nil {
		s.logger.Error("Invalid stored TV settings, using the defaults", zap.Error(err))
	}
	s.settings = &loaded
	return loaded
}

// TVSettingsUpdate is the result of UpdateSettings. SchedulesOutdated: the schedules already
// made follow the old settings until they are rebuilt (RegenerateAll) or run out.
type TVSettingsUpdate struct {
	Settings          TVSettings
	SchedulesOutdated bool
}

// UpdateSettings merges a JSON object into the settings, checks and stores them.
func (s *TVService) UpdateSettings(patch []byte, userID uint) (*TVSettingsUpdate, error) {
	old := s.Settings()
	next := old
	next.ReactionEmojis = slices.Clone(old.ReactionEmojis) // decoding writes in the slice it finds
	if err := json.Unmarshal(patch, &next); err != nil {
		return nil, apperrors.NewValidationError("invalid settings")
	}
	if next.ReactionEmojis == nil {
		next.ReactionEmojis = []string{}
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the TV settings: %w", err)
	}
	if err := s.repo.SaveSettings(raw, userID); err != nil {
		return nil, fmt.Errorf("failed to save the TV settings: %w", err)
	}
	s.settingsMu.Lock()
	s.settings = &next
	s.settingsMu.Unlock()
	s.forgetRetries()
	s.changed()
	s.Wake()
	return &TVSettingsUpdate{Settings: next, SchedulesOutdated: next.affectsSchedule(old)}, nil
}
