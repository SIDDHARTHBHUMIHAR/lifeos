package habits

import "time"

const day = 24 * time.Hour

// Stats summarises a habit as of `today` (the user's local date).
type Stats struct {
	DoneToday      bool    `json:"done_today"`
	ScheduledToday bool    `json:"scheduled_today"`
	CurrentStreak  int     `json:"current_streak"` // days, or weeks for weekly habits
	LongestStreak  int     `json:"longest_streak"` // within the last year
	StreakUnit     string  `json:"streak_unit"`    // "day" or "week"
	ThisWeek       int     `json:"this_week"`      // logs Monday..today
	Completion30d  float64 `json:"completion_30d"` // 0..1
}

type schedule struct {
	kind          string
	weekdays      map[time.Weekday]bool
	targetPerWeek int
	created       time.Time // first day the habit counts
}

func (s schedule) scheduledOn(d time.Time) bool {
	switch s.kind {
	case ScheduleDaily:
		return true
	case ScheduleWeekdays:
		return s.weekdays[d.Weekday()]
	default: // weekly habits can be done any day
		return true
	}
}

// computeStats derives streaks and completion from the set of logged days ("YYYY-MM-DD").
// Missing today does not break a streak: the day isn't over yet.
func computeStats(s schedule, logs map[string]bool, today time.Time) Stats {
	done := func(d time.Time) bool { return logs[d.Format(time.DateOnly)] }
	st := Stats{DoneToday: done(today), ScheduledToday: s.kind == ScheduleWeekly || s.scheduledOn(today)}

	monday := mondayOf(today)
	for d := monday; !d.After(today); d = d.Add(day) {
		if done(d) {
			st.ThisWeek++
		}
	}

	if s.kind == ScheduleWeekly {
		// Due today while the weekly target is still open (or if already logged today).
		st.ScheduledToday = st.DoneToday || st.ThisWeek < s.targetPerWeek
		st.StreakUnit = "week"
		st.CurrentStreak, st.LongestStreak = weeklyStreaks(s, done, today)
		st.Completion30d = weeklyCompletion(s, done, today)
		return st
	}

	st.StreakUnit = "day"
	// Current streak: walk back over scheduled days; unscheduled days neither count nor break.
	cursor := today
	if !done(today) {
		cursor = today.Add(-day)
	}
	for !cursor.Before(s.created) {
		if s.scheduledOn(cursor) {
			if !done(cursor) {
				break
			}
			st.CurrentStreak++
		}
		cursor = cursor.Add(-day)
	}

	// Longest streak over the last year.
	run := 0
	start := maxTime(s.created, today.AddDate(0, 0, -365))
	for d := start; !d.After(today); d = d.Add(day) {
		if !s.scheduledOn(d) {
			continue
		}
		if done(d) {
			run++
			st.LongestStreak = max(st.LongestStreak, run)
		} else if !d.Equal(today) {
			run = 0
		}
	}

	// Completion over the last 30 days: done scheduled days / scheduled days. Today only counts
	// once it is done, so the rate doesn't dip every morning.
	scheduled, completed := 0, 0
	for d := maxTime(s.created, today.AddDate(0, 0, -29)); !d.After(today); d = d.Add(day) {
		if !s.scheduledOn(d) || (d.Equal(today) && !done(d)) {
			continue
		}
		scheduled++
		if done(d) {
			completed++
		}
	}
	if scheduled > 0 {
		st.Completion30d = float64(completed) / float64(scheduled)
	}
	return st
}

func weekCount(done func(time.Time) bool, monday, today time.Time) int {
	n := 0
	for d := monday; d.Before(monday.AddDate(0, 0, 7)) && !d.After(today); d = d.Add(day) {
		if done(d) {
			n++
		}
	}
	return n
}

// weeklyStreaks counts consecutive weeks meeting the target. The current week counts once its
// target is met; until then the streak runs through last week.
func weeklyStreaks(s schedule, done func(time.Time) bool, today time.Time) (current, longest int) {
	firstWeek := mondayOf(s.created)
	week := mondayOf(today)
	if weekCount(done, week, today) < s.targetPerWeek {
		week = week.AddDate(0, 0, -7)
	}
	for !week.Before(firstWeek) && weekCount(done, week, today) >= s.targetPerWeek {
		current++
		week = week.AddDate(0, 0, -7)
	}

	run := 0
	for w := maxTime(firstWeek, mondayOf(today.AddDate(0, 0, -365))); !w.After(today); w = w.AddDate(0, 0, 7) {
		if weekCount(done, w, today) >= s.targetPerWeek {
			run++
			longest = max(longest, run)
		} else if !w.Equal(mondayOf(today)) {
			run = 0
		}
	}
	return current, longest
}

// weeklyCompletion: share of the target met over the last 4 full weeks (capped per week).
func weeklyCompletion(s schedule, done func(time.Time) bool, today time.Time) float64 {
	got, want := 0, 0
	for i := 1; i <= 4; i++ {
		w := mondayOf(today).AddDate(0, 0, -7*i)
		if w.AddDate(0, 0, 6).Before(s.created) {
			continue
		}
		got += min(weekCount(done, w, today), s.targetPerWeek)
		want += s.targetPerWeek
	}
	if want == 0 {
		// Brand-new habit: judge the current week so far.
		return min(1, float64(weekCount(done, mondayOf(today), today))/float64(s.targetPerWeek))
	}
	return float64(got) / float64(want)
}

func mondayOf(t time.Time) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
