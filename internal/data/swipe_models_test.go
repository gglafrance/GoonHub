package data

import (
	"testing"
	"time"
)

func TestSwipeIsMatch(t *testing.T) {
	tests := []struct {
		name    string
		rule    string
		members int
		tally   SwipeTally
		want    bool
	}{
		{"two, one vote", SwipeRuleAll, 2, SwipeTally{ActiveYes: 1}, false},
		{"two agree", SwipeRuleAll, 2, SwipeTally{ActiveYes: 2}, true},
		{"two, one refusal", SwipeRuleAll, 2, SwipeTally{ActiveYes: 1, ActiveNo: 1}, false},
		{"three, one missing", SwipeRuleAll, 3, SwipeTally{ActiveYes: 2}, false},
		{"three agree", SwipeRuleAll, 3, SwipeTally{ActiveYes: 3}, true},
		{"left without voting: not waited for", SwipeRuleAll, 2, SwipeTally{ActiveYes: 2}, true},
		{"left after refusing: never a match", SwipeRuleAll, 2, SwipeTally{ActiveYes: 2, GoneNo: 1}, false},
		{"left after liking", SwipeRuleAll, 2, SwipeTally{ActiveYes: 2, GoneYes: 1}, true},
		{"alone", SwipeRuleAll, 1, SwipeTally{ActiveYes: 1}, false},
		{"majority of three", SwipeRuleMajority, 3, SwipeTally{ActiveYes: 2}, true},
		{"majority of three, one yes", SwipeRuleMajority, 3, SwipeTally{ActiveYes: 1, ActiveNo: 1}, false},
		{"half of four is not a majority", SwipeRuleMajority, 4, SwipeTally{ActiveYes: 2}, false},
		{"three of four", SwipeRuleMajority, 4, SwipeTally{ActiveYes: 3, ActiveNo: 1}, true},
		{"majority counts who left after voting", SwipeRuleMajority, 3, SwipeTally{ActiveYes: 2, GoneNo: 1}, false},
		{"majority, left without voting", SwipeRuleMajority, 2, SwipeTally{ActiveYes: 2}, true},
		{"majority, alone", SwipeRuleMajority, 1, SwipeTally{ActiveYes: 1, GoneYes: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SwipeIsMatch(tt.rule, tt.members, tt.tally); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSwipeSessionRunning(t *testing.T) {
	now := time.Now()
	s := SwipeSession{Status: SwipeSessionActive, ExpiresAt: now.Add(time.Minute)}
	if !s.Running(now) {
		t.Error("an active session is not running")
	}
	if s.Running(now.Add(time.Minute)) {
		t.Error("an expired session still runs before the sweep")
	}
	s.Status = SwipeSessionEnded
	if s.Running(now) {
		t.Error("an ended session runs")
	}
}
