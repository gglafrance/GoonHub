package core

import (
	"fmt"

	"goonhub/internal/data"
)

// Where new items go in the watch later queue (user_settings.watch_later_add_position,
// docs/WATCH_LATER.md).
const (
	WatchLaterAddTop    = "top"
	WatchLaterAddBottom = "bottom"
)

var allowedWatchLaterAddPositions = map[string]bool{WatchLaterAddTop: true, WatchLaterAddBottom: true}

// WithWatchLaterAutoRemove sets whether an item leaves the watch later queue once watched to
// the end; nil keeps the current value (on for a new row).
func WithWatchLaterAutoRemove(enabled *bool) SettingsOption {
	return func(settings *data.UserSettings) error {
		if enabled != nil {
			settings.WatchLaterAutoRemove = *enabled
		}
		return nil
	}
}

// WithWatchLaterAddPosition sets where new items go in the watch later queue (top or bottom);
// nil keeps the current value (bottom for a new row).
func WithWatchLaterAddPosition(position *string) SettingsOption {
	return func(settings *data.UserSettings) error {
		if position == nil {
			return nil
		}
		if !allowedWatchLaterAddPositions[*position] {
			return fmt.Errorf("invalid watch later add position: %q", *position)
		}
		settings.WatchLaterAddPosition = *position
		return nil
	}
}
