package analytics

import (
	"testing"
	"time"
)

func TestBuildReport(t *testing.T) {
	today := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) // a Saturday
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	rows := []Day{
		{Day: day(0), Commits: 2},
		{Day: day(-1), ProblemsSolved: 1, LeetCodeSubmissions: 3},
		{Day: day(-2), GitHubContributions: 4},
		{Day: day(-6), Commits: 1},  // Sunday last week
		{Day: day(-20), Commits: 0}, // a row with no activity is not an active day
	}
	weekStart := mondayOf(today).AddDate(0, 0, -7*(weeksShown-1))
	rep := buildReport(rows, today.AddDate(0, 0, -29), weekStart, today)

	if len(rep.Days) != 30 || rep.Days[29].Day != day(0) || rep.Days[29].Commits != 2 || rep.Days[0].Commits != 0 {
		t.Fatalf("days: len=%d last=%+v", len(rep.Days), rep.Days[len(rep.Days)-1])
	}
	if len(rep.Weeks) != weeksShown || rep.Weeks[weeksShown-1].WeekStart != "2026-12-07" {
		t.Fatalf("weeks: %+v", rep.Weeks[weeksShown-1])
	}
	this, last := rep.Weeks[weeksShown-1], rep.Weeks[weeksShown-2]
	if this.ActiveDays != 3 || this.Commits != 2 || this.ProblemsSolved != 1 || this.GitHubContributions != 4 {
		t.Errorf("this week: %+v", this)
	}
	if last.ActiveDays != 1 || last.Commits != 1 {
		t.Errorf("last week: %+v", last)
	}
	s := rep.Summary
	if s.CurrentStreak != 3 || s.LongestStreak != 3 || s.ActiveDays != 4 {
		t.Errorf("streaks: %+v", s)
	}
	if s.AvgActiveDaysPerWeek != 4.0/12 {
		t.Errorf("avg active days/week = %v", s.AvgActiveDaysPerWeek)
	}
	if s.ThisWeek.ActiveDays != 3 || s.LastWeek.Commits != 1 {
		t.Errorf("this/last week totals: %+v / %+v", s.ThisWeek, s.LastWeek)
	}
}

func TestMondayOf(t *testing.T) {
	for in, want := range map[string]string{"2026-12-12": "2026-12-07", "2026-12-07": "2026-12-07", "2026-12-13": "2026-12-07", "2026-12-14": "2026-12-14"} {
		d, _ := time.Parse("2006-01-02", in)
		if got := mondayOf(d).Format("2006-01-02"); got != want {
			t.Errorf("mondayOf(%s) = %s, want %s", in, got, want)
		}
	}
}
