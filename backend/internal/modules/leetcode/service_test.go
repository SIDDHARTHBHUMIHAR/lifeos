package leetcode

import (
	"testing"
	"time"
)

func TestStreaks(t *testing.T) {
	today := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	day := func(offset, count int) DayCount {
		return DayCount{Day: today.AddDate(0, 0, offset).Format("2006-01-02"), Count: count}
	}

	cases := []struct {
		name                     string
		days                     []DayCount
		current, longest, active int
	}{
		{"empty", nil, 0, 0, 0},
		{"active today", []DayCount{day(0, 1), day(-1, 2), day(-2, 1), day(-4, 1)}, 3, 3, 4},
		{"today not yet active keeps yesterday's streak", []DayCount{day(-1, 1), day(-2, 1)}, 2, 2, 2},
		{"gap of two days breaks it", []DayCount{day(-2, 1), day(-3, 1)}, 0, 2, 2},
		{"zero counts are inactive", []DayCount{day(0, 0), day(-1, 1)}, 1, 1, 1},
		{"longest earlier in the year", []DayCount{day(0, 1), day(-100, 1), day(-101, 1), day(-102, 1), day(-103, 1)}, 1, 4, 5},
	}
	for _, tc := range cases {
		cur, long, act := Streaks(tc.days, today)
		if cur != tc.current || long != tc.longest || act != tc.active {
			t.Errorf("%s: got current=%d longest=%d active=%d, want %d/%d/%d", tc.name, cur, long, act, tc.current, tc.longest, tc.active)
		}
	}
}
