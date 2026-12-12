package assistant

import (
	"testing"
	"time"
)

func TestReportDue(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, ist)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	longAgo := at("2026-01-01 00:00")
	cases := []struct {
		now, joined time.Time
		want        string
		ok          bool
	}{
		{at("2026-12-13 18:00"), longAgo, "2026-12-07", true},                 // Sunday evening: this week
		{at("2026-12-13 17:59"), longAgo, "2026-11-30", true},                 // Sunday before 18:00: last week
		{at("2026-12-14 09:00"), longAgo, "2026-12-07", true},                 // Monday: catch up on last week
		{at("2026-12-16 12:00"), longAgo, "2026-12-07", true},                 // Wednesday: last week
		{at("2026-12-16 12:00"), at("2026-12-15 10:00"), "2026-12-07", false}, // joined after it ended
		{at("2026-12-13 20:00"), at("2026-12-13 19:00"), "2026-12-07", true},  // joined during the week
	}
	for _, c := range cases {
		got, ok := reportDue(c.now, c.joined)
		if got.Format(time.DateOnly) != c.want || ok != c.ok {
			t.Errorf("reportDue(%v, %v) = %s %v, want %s %v", c.now, c.joined, got.Format(time.DateOnly), ok, c.want, c.ok)
		}
	}
}

func TestWeekOfAndLabels(t *testing.T) {
	day := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC) // a Sunday
	s, e := weekOf(day)
	if s.Format(time.DateOnly) != "2026-12-07" || e.Format(time.DateOnly) != "2026-12-13" {
		t.Errorf("weekOf = %v..%v", s, e)
	}
	if got := periodLabel(s, e); got != "7–13 Dec 2026" {
		t.Errorf("label %q", got)
	}
	if got := periodLabel(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)); got != "28 Dec – 3 Jan 2027" {
		t.Errorf("cross-year label %q", got)
	}
	for in, want := range map[float64]string{1234567.5: "1,234,567.50", 999: "999", 1000: "1,000", -2500.25: "-2,500.25"} {
		if got := formatThousands(in); got != want {
			t.Errorf("formatThousands(%v) = %q, want %q", in, got, want)
		}
	}
}
