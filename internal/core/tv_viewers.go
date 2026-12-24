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

// beat notes that a tab is on a channel; true when the audience of a channel changed.
func (v *tvViewers) beat(ctx context.Context, userID uint, tabID string, channelID uint, now time.Time) bool {
	hidden := false
	if v.presence != nil {
		invisible, err := v.presence.Invisible(ctx, userID)
		hidden = invisible || err != nil // unknown: rather not counted than shown
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, mine := tvTab{userID, tabID}, 0
	changed := false
	var oldest tvTab
	for tab, state := range v.tabs {
		if now.Sub(state.seen) > tvViewerTTL {
			delete(v.tabs, tab)
			changed = true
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
		changed = true
	}
	before, known := v.tabs[key]
	v.tabs[key] = tvTabState{channelID: channelID, seen: now, hidden: hidden}
	return changed || !known || before.channelID != channelID || before.hidden != hidden
}

func (v *tvViewers) leave(userID uint, tabID string) {
	v.mu.Lock()
	delete(v.tabs, tvTab{userID, tabID})
	v.mu.Unlock()
}

// tvAudience is who is on a channel, each once whatever their tabs: true for those who count,
// false for the invisible ones (they get the events of the channel as well).
type tvAudience map[uint]bool

// visible is the number of people shown.
func (a tvAudience) visible() int {
	n := 0
	for _, shown := range a {
		if shown {
			n++
		}
	}
	return n
}

// rooms returns who is on each channel.
func (v *tvViewers) rooms(now time.Time) map[uint]tvAudience {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := map[uint]tvAudience{}
	for tab, state := range v.tabs {
		if now.Sub(state.seen) > tvViewerTTL {
			delete(v.tabs, tab)
			continue
		}
		if out[state.channelID] == nil {
			out[state.channelID] = tvAudience{}
		}
		out[state.channelID][tab.userID] = out[state.channelID][tab.userID] || !state.hidden
	}
	return out
}

// count is the number of people shown on a channel.
func (v *tvViewers) count(channelID uint, now time.Time) int {
	return v.rooms(now)[channelID].visible()
}
