// Package tv computes the programmes of the TV channels (docs/TV_CHANNELS.md): which scene
// plays from when to when. It is pure (no clock, database nor randomness of its own): the same
// input always gives the same schedule. The service (core.TVService) stores what it returns.
package tv

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// BaseRule is the rule index of the channel's own rules (no time slot applies).
const BaseRule = -1

// Slot is a part of the week with its own rules, in the wall clock of the timetable's time
// zone: from Start to End (minutes of the day), on Days (0 = Sunday). End before Start runs
// past midnight, into the day after; End equal to Start is the whole day (24 hours from Start).
type Slot struct {
	Days  [7]bool
	Start int
	End   int
}

// Timetable tells which rule applies at an instant: the first slot that covers it, else the
// channel's own rules. Slots follow the wall clock, so a daylight-saving change needs nothing:
// an hour that does not exist is skipped, an hour lived twice applies twice.
type Timetable struct {
	Location *time.Location
	Slots    []Slot
}

func (t Timetable) location() *time.Location {
	if t.Location == nil {
		return time.UTC
	}
	return t.Location
}

// covers reports whether the slot covers a weekday and minute of the day.
func (s Slot) covers(day time.Weekday, minute int) bool {
	today, yesterday := s.Days[day], s.Days[(day+6)%7]
	if s.Start < s.End {
		return today && minute >= s.Start && minute < s.End
	}
	return (today && minute >= s.Start) || (yesterday && minute < s.End)
}

// At returns the index of the slot that applies at an instant, BaseRule when none does.
func (t Timetable) At(at time.Time) int {
	if len(t.Slots) == 0 {
		return BaseRule
	}
	local := at.In(t.location())
	day, minute := local.Weekday(), local.Hour()*60+local.Minute()
	for i, s := range t.Slots {
		if s.covers(day, minute) {
			return i
		}
	}
	return BaseRule
}

// NextChange returns the first instant after at where another rule applies, or until when none
// does before. It reads the rule of every minute rather than computing the edges of the slots:
// right by construction around the daylight-saving changes, and cheap (a week is 10 080 minutes).
func (t Timetable) NextChange(at, until time.Time) time.Time {
	if len(t.Slots) == 0 {
		return until
	}
	current := t.At(at)
	for next := at.Truncate(time.Minute).Add(time.Minute); next.Before(until); next = next.Add(time.Minute) {
		if t.At(next) != current {
			return next
		}
	}
	return until
}

// ParseClock reads "HH:MM" (24-hour clock, "24:00" being midnight) as minutes of the day.
func ParseClock(s string) (int, error) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return 0, fmt.Errorf("a time is HH:MM, got %q", s)
	}
	hours, err1 := strconv.Atoi(h)
	minutes, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hours < 0 || minutes < 0 || minutes > 59 || hours > 24 || (hours == 24 && minutes != 0) {
		return 0, fmt.Errorf("a time is HH:MM, got %q", s)
	}
	return (hours*60 + minutes) % (24 * 60), nil
}
