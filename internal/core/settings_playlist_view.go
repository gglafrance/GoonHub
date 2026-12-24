package core

import (
	"fmt"

	"goonhub/internal/data"
)

// Views of the playlist page (user_settings.playlist_view, docs/PLAYLISTS.md "Views"): the
// view a playlist opens in when neither its link (?view=) nor the last view used on it (kept by
// the browser) says otherwise.
const (
	PlaylistViewPlayer  = "player"
	PlaylistViewGallery = "gallery"
	PlaylistViewList    = "list"
	PlaylistViewCompact = "compact"
	// DefaultPlaylistView is the view of a new account
	DefaultPlaylistView = PlaylistViewPlayer
)

// PlaylistViews lists the views of the playlist page.
var PlaylistViews = []string{PlaylistViewPlayer, PlaylistViewGallery, PlaylistViewList, PlaylistViewCompact}

// WithPlaylistView sets the default view of the playlist page; nil keeps the current value
// (DefaultPlaylistView for a new row).
func WithPlaylistView(view *string) SettingsOption {
	return func(settings *data.UserSettings) error {
		if view == nil {
			return nil
		}
		for _, v := range PlaylistViews {
			if v == *view {
				settings.PlaylistView = v
				return nil
			}
		}
		return fmt.Errorf("invalid playlist view: %q", *view)
	}
}
