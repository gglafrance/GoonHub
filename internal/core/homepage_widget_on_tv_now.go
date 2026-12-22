package core

import "goonhub/internal/data"

// on_tv_now: what is on the TV channels (docs/TV_CHANNELS.md). The widget reads the channels
// itself from GET /tv/channels (they change all the time), so the section only says whether
// there is a TV for the user.
// Config: limit (channels shown, the section limit, default 6).
// Widget payload: {"available": bool}

type onTVNowWidgetPayload struct {
	Available bool `json:"available"`
}

func init() {
	registerHomepageWidget("on_tv_now", HomepageWidgetSpec{Fetch: fetchOnTVNowWidget})
}

func fetchOnTVNowWidget(s *HomepageService, userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	service := s.WidgetDeps().TV
	available := service != nil && service.Settings().Enabled && s.userHas(userID, PermTVWatch) && s.userHas(userID, PermScenesView)
	return emptyWidgetData(section, onTVNowWidgetPayload{Available: available}), nil
}
