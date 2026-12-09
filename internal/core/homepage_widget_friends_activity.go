package core

import "goonhub/internal/data"

// friends_activity: the latest activities of the people the user follows and of their friends
// (docs/ACTIVITY_FEED.md). The widget reads them itself from GET /social/feed (the feed is
// paginated and kept live by its SSE event), so the section only says whether it is allowed.
// Config: limit (feed items shown, the section limit, default 6).
// Widget payload: {"forbidden": true} without feed:view, else {}

type friendsActivityWidgetPayload struct {
	Forbidden bool `json:"forbidden,omitempty"`
}

func init() {
	registerHomepageWidget("friends_activity", HomepageWidgetSpec{Fetch: fetchFriendsActivityWidget})
}

func fetchFriendsActivityWidget(s *HomepageService, userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	return emptyWidgetData(section, friendsActivityWidgetPayload{Forbidden: !s.userHas(userID, PermFeedView)}), nil
}
