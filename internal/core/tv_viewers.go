package core

import (
	"context"
	"sync"
	"time"
)

const (
	// tvViewerTTL is how long a tab counts after its last heartbeat (sent every 30 s)
	tvViewerTTL = 75 * time.Second
	// tvViewerTabs bounds the tabs remembered for one user
	tvViewerTabs = 10
)

type tvTab struct {
	userID uint
	tabID  string
}

type tvTabState struct {
	channelID uint
	seen      time.Time
	// hidden: the user is invisible, nobody may guess they are there
	hidden bool
}

// tvViewers counts who watches each channel, in memory: a number, never names. Users in the
// invisible mode of the presence are not counted.
type tvViewers struct {
	presence TVInvisibleChecker
	mu       sync.Mutex
	tabs     map[tvTab]tvTabState
}

func newTVViewers(presence TVInvisibleChecker) *tvViewers {
	return &tvViewers{presence: presence, tabs: map[tvTab]tvTabState{}}
}

func (v *tvViewers) beat(ctx context.Context, userID uint, tabID string, channelID uint, now time.Time) {
	hidden := false
	if v.presence != nil {
		invisible, err := v.presence.Invisible(ctx, userID)
		hidden = invisible || err != nil // unknown: rather not counted than shown
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, mine := tvTab{userID, tabID}, 0
	var oldest tvTab
	for tab, state := range v.tabs {
		if now.Sub(state.seen) > tvViewerTTL {
			delete(v.tabs, tab)
			continue
		}
		if tab.userID == userID && tab != key {
			mine++
			if mine == 1 || state.seen.Before(v.tabs[oldest].seen) {
				oldest = tab
			}
		}
	}
	if mine >= tvViewerTabs {
		delete(v.tabs, oldest)
	}
	v.tabs[key] = tvTabState{channelID: channelID, seen: now, hidden: hidden}
}

func (v *tvViewers) leave(userID uint, tabID string) {
	v.mu.Lock()
	delete(v.tabs, tvTab{userID, tabID})
	v.mu.Unlock()
}

// count is the number of people on a channel, each once whatever their tabs.
func (v *tvViewers) count(channelID uint, now time.Time) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	users := map[uint]bool{}
	for tab, state := range v.tabs {
		if state.channelID == channelID && !state.hidden && now.Sub(state.seen) <= tvViewerTTL {
			users[tab.userID] = true
		}
	}
	return len(users)
}
