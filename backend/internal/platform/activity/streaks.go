// Package activity holds date-series helpers shared by modules that track daily activity.
package activity

import "time"

const DayFormat = "2006-01-02"

// Streaks computes, over the year ending today:
//   - current: consecutive active days ending today, or yesterday if today has no activity yet
//   - longest: the longest run of consecutive active days
//   - active: the number of active days
//
// activeDays holds "YYYY-MM-DD" keys of days with activity.
func Streaks(activeDays map[string]bool, today time.Time) (current, longest, active int) {
	start := today.AddDate(0, 0, -365)
	for d := range activeDays {
		if t, err := time.Parse(DayFormat, d); err == nil && !t.Before(start) && !t.After(today) {
			active++
		}
	}

	key := func(t time.Time) string { return t.Format(DayFormat) }
	cursor := today
	if !activeDays[key(cursor)] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for activeDays[key(cursor)] {
		current++
		cursor = cursor.AddDate(0, 0, -1)
	}

	run := 0
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		if activeDays[key(d)] {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return current, longest, active
}
