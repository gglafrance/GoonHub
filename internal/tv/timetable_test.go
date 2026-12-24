package tv

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func paris(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return loc
}

func clock(t *testing.T, s string) int {
	t.Helper()
	m, err := ParseClock(s)
	if err != nil {
		t.Fatalf("ParseClock(%q): %v", s, err)
	}
	return m
}

func everyDay() [7]bool { return [7]bool{true, true, true, true, true, true, true} }

func TestParseClock(t *testing.T) {
	for s, want := range map[string]int{"00:00": 0, "07:05": 425, "23:59": 1439, "24:00": 0} {
		if got := clock(t, s); got != want {
			t.Errorf("ParseClock(%q) = %d, want %d", s, got, want)
		}
	}
	for _, s := range []string{"", "7:00", "24:01", "25:00", "12:60", "12", "ab:cd", "-1:00", "12:5"} {
		if _, err := ParseClock(s); err == nil {
			t.Errorf("ParseClock(%q) accepted", s)
		}
	}
}

// A slot from Friday 22:00 to 04:00 belongs to Friday, its end to Saturday morning.
func TestTimetableAcrossMidnight(t *testing.T) {
	loc := paris(t)
	var friday [7]bool
	friday[time.Friday] = true
	tt := Timetable{Location: loc, Slots: []Slot{{Days: friday, Start: clock(t, "22:00"), End: clock(t, "04:00")}}}
	// 2026-12-18 is a Friday
	cases := []struct {
		at   time.Time
		want int
	}{
		{time.Date(2026, 12, 18, 21, 59, 59, 0, loc), BaseRule},
		{time.Date(2026, 12, 18, 22, 0, 0, 0, loc), 0},
		{time.Date(2026, 12, 19, 0, 0, 0, 0, loc), 0},
		{time.Date(2026, 12, 19, 3, 59, 0, 0, loc), 0},
		{time.Date(2026, 12, 19, 4, 0, 0, 0, loc), BaseRule},
		{time.Date(2026, 12, 18, 2, 0, 0, 0, loc), BaseRule},  // Friday early morning
		{time.Date(2026, 12, 19, 23, 0, 0, 0, loc), BaseRule}, // Saturday evening
	}
	for _, c := range cases {
		if got := tt.At(c.at); got != c.want {
			t.Errorf("At(%s) = %d, want %d", c.at, got, c.want)
		}
	}
	until := time.Date(2026, 12, 25, 0, 0, 0, 0, loc)
	if got := tt.NextChange(time.Date(2026, 12, 18, 12, 0, 30, 0, loc), until); !got.Equal(time.Date(2026, 12, 18, 22, 0, 0, 0, loc)) {
		t.Errorf("start of the slot = %s", got)
	}
	if got := tt.NextChange(time.Date(2026, 12, 18, 23, 0, 0, 0, loc), until); !got.Equal(time.Date(2026, 12, 19, 4, 0, 0, 0, loc)) {
		t.Errorf("end of the slot = %s", got)
	}
	if got := tt.NextChange(time.Date(2026, 12, 19, 5, 0, 0, 0, loc), until); !got.Equal(until) {
		t.Errorf("no change left = %s", got)
	}
}

// Saturday night into Sunday: the week wraps around.
func TestTimetableWeekWrap(t *testing.T) {
	var saturday [7]bool
	saturday[time.Saturday] = true
	tt := Timetable{Slots: []Slot{{Days: saturday, Start: 23 * 60, End: 60}}}
	if tt.At(time.Date(2026, 12, 20, 0, 30, 0, 0, time.UTC)) != 0 { // Sunday
		t.Fatal("Sunday 00:30 should belong to the Saturday slot")
	}
}

func TestTimetableWholeDayAndPriority(t *testing.T) {
	var monday [7]bool
	monday[time.Monday] = true
	tt := Timetable{Slots: []Slot{
		{Days: everyDay(), Start: 12 * 60, End: 13 * 60},
		{Days: monday, Start: 0, End: 0},
	}}
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // Monday
	for hour, want := range map[int]int{0: 1, 12: 0, 13: 1, 23: 1, 24: BaseRule, 36: 0} {
		if got := tt.At(day.Add(time.Duration(hour) * time.Hour)); got != want {
			t.Errorf("hour %d = %d, want %d", hour, got, want)
		}
	}
}

// Europe/Paris 2026: 02:00 becomes 03:00 on 29 March, 03:00 becomes 02:00 on 25 October.
func TestTimetableDaylightSaving(t *testing.T) {
	loc := paris(t)
	slot := func(start, end string) Timetable {
		return Timetable{Location: loc, Slots: []Slot{{Days: everyDay(), Start: clock(t, start), End: clock(t, end)}}}
	}
	covered := func(tt Timetable, day time.Time) time.Duration {
		var total time.Duration
		for at := day; at.Before(day.Add(26 * time.Hour)); at = at.Add(time.Minute) {
			if at.In(loc).Day() == day.Day() && tt.At(at) == 0 {
				total += time.Minute
			}
		}
		return total
	}
	spring := time.Date(2026, 3, 29, 0, 0, 0, 0, loc)
	autumn := time.Date(2026, 10, 25, 0, 0, 0, 0, loc)
	if got := covered(slot("02:00", "03:00"), spring); got != 0 {
		t.Errorf("an hour that does not exist lasted %s", got)
	}
	if got := covered(slot("02:00", "03:00"), autumn); got != 2*time.Hour {
		t.Errorf("an hour lived twice lasted %s", got)
	}
	// 01:00 to 05:00: three hours in spring, five in autumn
	if got := covered(slot("01:00", "05:00"), spring); got != 3*time.Hour {
		t.Errorf("spring night = %s", got)
	}
	if got := covered(slot("01:00", "05:00"), autumn); got != 5*time.Hour {
		t.Errorf("autumn night = %s", got)
	}
	// The slot ends inside the skipped hour: it ends when the clock jumps
	tt := slot("01:00", "02:30")
	jump := time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)
	if got := tt.NextChange(spring.Add(90*time.Minute), spring.Add(24*time.Hour)); !got.Equal(jump) {
		t.Errorf("end inside the skipped hour = %s, want %s", got.UTC(), jump)
	}
	// 02:00 to 02:30 in autumn: on air twice, off between
	tt = slot("02:00", "02:30")
	var changes []time.Time
	for at, until := autumn, autumn.Add(6*time.Hour); at.Before(until); {
		at = tt.NextChange(at, until)
		if at.Before(until) {
			changes = append(changes, at)
		}
	}
	if len(changes) != 4 {
		t.Errorf("changes of the repeated half hour = %v", changes)
	}
}
