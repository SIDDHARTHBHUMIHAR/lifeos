package habits

import (
	"math"
	"testing"
	"time"
)

// Saturday 2026-12-12.
var today = time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

func ago(n int) time.Time { return today.AddDate(0, 0, -n) }

func logsFor(days ...int) map[string]bool {
	m := map[string]bool{}
	for _, n := range days {
		m[ago(n).Format(time.DateOnly)] = true
	}
	return m
}

func TestDailyStreaks(t *testing.T) {
	s := schedule{kind: ScheduleDaily, created: ago(60)}

	st := computeStats(s, logsFor(0, 1, 2, 4, 5, 6, 7), today)
	if !st.DoneToday || st.CurrentStreak != 3 || st.LongestStreak != 4 || st.StreakUnit != "day" {
		t.Errorf("done today: %+v", st)
	}
	// Not done yet today: the streak through yesterday still stands.
	if st := computeStats(s, logsFor(1, 2), today); st.CurrentStreak != 2 || st.DoneToday {
		t.Errorf("not yet today: %+v", st)
	}
	// Missed yesterday: broken.
	if st := computeStats(s, logsFor(2, 3), today); st.CurrentStreak != 0 || st.LongestStreak != 2 {
		t.Errorf("missed yesterday: %+v", st)
	}
}

func TestWeekdayHabitSkipsUnscheduledDays(t *testing.T) {
	// Mon/Wed/Fri. Today is Saturday (unscheduled); Fri 11, Wed 9, Mon 7 done; Fri 4 missed.
	s := schedule{kind: ScheduleWeekdays, weekdays: map[time.Weekday]bool{time.Monday: true, time.Wednesday: true, time.Friday: true}, created: ago(30)}
	st := computeStats(s, logsFor(1, 3, 5), today)
	if st.ScheduledToday || st.CurrentStreak != 3 {
		t.Errorf("weekday streak: %+v", st)
	}
	// Completion: only scheduled days in the window count.
	scheduled := 0
	for d := ago(29); !d.After(today); d = d.AddDate(0, 0, 1) {
		if s.scheduledOn(d) {
			scheduled++
		}
	}
	if want := 3.0 / float64(scheduled); math.Abs(st.Completion30d-want) > 1e-9 {
		t.Errorf("completion = %v, want %v", st.Completion30d, want)
	}
}

func TestWeeklyTarget(t *testing.T) {
	// 3 times a week. This week (Mon 7 .. Sat 12): 2 so far. Last week: 3. Week before: 3. Before that: 1.
	s := schedule{kind: ScheduleWeekly, targetPerWeek: 3, created: ago(40)}
	logs := logsFor(0, 2, 7, 9, 11, 14, 15, 16, 21)
	st := computeStats(s, logs, today)
	if st.ThisWeek != 2 || st.CurrentStreak != 2 || st.StreakUnit != "week" {
		t.Errorf("weekly before target: %+v", st)
	}
	// Hitting the target this week extends the streak.
	logs[ago(1).Format(time.DateOnly)] = true
	if st := computeStats(s, logs, today); st.ThisWeek != 3 || st.CurrentStreak != 3 || st.LongestStreak != 3 {
		t.Errorf("weekly after target: %+v", st)
	}
	// Last 4 full weeks: 3 + 3 + 1 + 0 of 3 each.
	if want := 7.0 / 12; math.Abs(st.Completion30d-want) > 1e-9 {
		t.Errorf("weekly completion = %v, want %v", st.Completion30d, want)
	}
}

func TestNewHabitDoesNotCountDaysBeforeCreation(t *testing.T) {
	s := schedule{kind: ScheduleDaily, created: ago(1)}
	st := computeStats(s, logsFor(0, 1), today)
	if st.Completion30d != 1 || st.CurrentStreak != 2 {
		t.Errorf("new habit: %+v", st)
	}
}
