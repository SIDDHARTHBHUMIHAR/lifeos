package tasks

import (
	"errors"
	"testing"
	"time"
)

func d(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func TestRecurrenceNext(t *testing.T) {
	cases := []struct {
		name string
		rule Recurrence
		from string
		want string
	}{
		{"daily", Recurrence{Freq: FreqDaily}, "2026-12-12", "2026-12-13"},
		{"every 3 days", Recurrence{Freq: FreqDaily, Interval: 3}, "2026-12-30", "2027-01-02"},
		{"weekly same weekday", Recurrence{Freq: FreqWeekly}, "2026-12-12", "2026-12-19"},
		// 2026-12-14 is a Monday. Mon/Wed/Fri:
		{"weekly next chosen day this week", Recurrence{Freq: FreqWeekly, Weekdays: []int{1, 3, 5}}, "2026-12-14", "2026-12-16"},
		{"weekly wraps to next week", Recurrence{Freq: FreqWeekly, Weekdays: []int{5, 1, 3}}, "2026-12-18", "2026-12-21"},
		{"every 2 weeks wraps two weeks", Recurrence{Freq: FreqWeekly, Interval: 2, Weekdays: []int{1}}, "2026-12-14", "2026-12-28"},
		{"monthly", Recurrence{Freq: FreqMonthly}, "2026-12-12", "2027-01-12"},
		{"monthly clamps to month end", Recurrence{Freq: FreqMonthly}, "2027-01-31", "2027-02-28"},
		{"monthly clamps in leap year", Recurrence{Freq: FreqMonthly}, "2028-01-31", "2028-02-29"},
		{"quarterly", Recurrence{Freq: FreqMonthly, Interval: 3}, "2026-11-30", "2027-02-28"},
		{"yearly leap day", Recurrence{Freq: FreqYearly}, "2028-02-29", "2029-02-28"},
	}
	for _, tc := range cases {
		got, err := tc.rule.Next(d(tc.from))
		if err != nil || got.Format(time.DateOnly) != tc.want {
			t.Errorf("%s: Next(%s) = %s, %v; want %s", tc.name, tc.from, got.Format(time.DateOnly), err, tc.want)
		}
	}
}

func TestRecurrenceUntil(t *testing.T) {
	r := Recurrence{Freq: FreqWeekly, Until: "2026-12-20"}
	if got, err := r.Next(d("2026-12-12")); err != nil || got != d("2026-12-19") {
		t.Errorf("before until: %v %v", got, err)
	}
	if _, err := r.Next(d("2026-12-19")); !errors.Is(err, ErrRecurrenceEnded) {
		t.Errorf("after until: %v", err)
	}
}
