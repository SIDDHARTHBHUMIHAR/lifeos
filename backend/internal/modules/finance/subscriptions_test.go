package finance

import (
	"testing"
	"time"
)

func date(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func TestOccurrenceDoesNotDriftAtMonthEnd(t *testing.T) {
	start := date("2026-01-31")
	want := []string{"2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31"}
	for n, w := range want {
		if got := occurrence(start, CycleMonthly, n).Format(time.DateOnly); got != w {
			t.Errorf("monthly #%d = %s, want %s", n, got, w)
		}
	}
	if got := occurrence(date("2028-02-29"), CycleYearly, 1).Format(time.DateOnly); got != "2029-02-28" {
		t.Errorf("yearly from leap day = %s", got)
	}
	if got := occurrence(date("2026-11-30"), CycleQuarterly, 1).Format(time.DateOnly); got != "2027-02-28" {
		t.Errorf("quarterly = %s", got)
	}
}

func TestNextOnOrAfter(t *testing.T) {
	cases := []struct{ start, cycle, from, want string }{
		{"2026-01-31", CycleMonthly, "2026-12-12", "2026-12-31"},
		{"2026-01-31", CycleMonthly, "2026-12-31", "2026-12-31"},
		{"2026-01-31", CycleMonthly, "2027-01-01", "2027-01-31"},
		{"2027-03-01", CycleMonthly, "2026-12-12", "2027-03-01"}, // future start
		{"2020-01-06", CycleWeekly, "2026-12-12", "2026-12-14"},  // Mondays, years later
		{"2025-06-15", CycleYearly, "2026-12-12", "2027-06-15"},
		{"2026-01-10", CycleQuarterly, "2026-12-12", "2027-01-10"},
	}
	for _, c := range cases {
		if got := nextOnOrAfter(date(c.start), c.cycle, date(c.from)).Format(time.DateOnly); got != c.want {
			t.Errorf("%s %s from %s = %s, want %s", c.cycle, c.start, c.from, got, c.want)
		}
	}
}

func TestMonthlyEquivalentAndFormat(t *testing.T) {
	if monthlyEquivalent(1200, CycleYearly) != 100 || monthlyEquivalent(300, CycleQuarterly) != 100 || monthlyEquivalent(1200, CycleWeekly) != 5200 {
		t.Error("monthly equivalents")
	}
	for in, want := range map[string]string{"INR": "449.00 INR", "JPY": "44900 JPY", "KWD": "44.900 KWD"} {
		if got := formatAmount(44900, in); got != want {
			t.Errorf("formatAmount(%s) = %q, want %q", in, got, want)
		}
	}
}
