package core

import (
	"testing"

	"goonhub/internal/data"
)

func TestWithPlaylistView(t *testing.T) {
	for _, view := range PlaylistViews {
		s := &data.UserSettings{PlaylistView: DefaultPlaylistView}
		if err := WithPlaylistView(ptr(view))(s); err != nil || s.PlaylistView != view {
			t.Fatalf("view %q: %v, got %q", view, err, s.PlaylistView)
		}
	}
	s := &data.UserSettings{PlaylistView: PlaylistViewList}
	if err := WithPlaylistView(nil)(s); err != nil || s.PlaylistView != PlaylistViewList {
		t.Fatalf("nil must keep the view: %v, %q", err, s.PlaylistView)
	}
	for _, bad := range []string{"", "grid", "Player", "table"} {
		if err := WithPlaylistView(ptr(bad))(s); err == nil {
			t.Fatalf("view %q accepted", bad)
		}
	}
	if s.PlaylistView != PlaylistViewList {
		t.Fatalf("a refused view changed the setting: %q", s.PlaylistView)
	}
	if defaultUserSettings(1).PlaylistView != DefaultPlaylistView {
		t.Fatal("new accounts must get the default view")
	}
}
