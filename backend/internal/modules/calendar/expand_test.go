package calendar

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/recurrence"
)

func mustLoc(t *testing.T, name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestExpandSingleEventOverlap(t *testing.T) {
	start := time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC)
	e := Event{ID: uuid.New(), Timezone: "UTC", StartsAt: start, EndsAt: start.Add(2 * time.Hour)}
	// Ends on the 13th: visible in a window that starts on the 13th.
	got := Expand([]Event{e}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	if len(got) != 1 {
		t.Fatalf("overlapping event not returned: %v", got)
	}
	if got := Expand([]Event{e}, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)); len(got) != 0 {
		t.Errorf("event outside window returned")
	}
}

func TestExpandWeeklyKeepsLocalTimeAcrossDST(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	// Mondays 09:00 New York, starting 2027-03-01 (EST). DST starts 2027-03-14.
	start := time.Date(2027, 3, 1, 9, 0, 0, 0, ny)
	e := Event{ID: uuid.New(), Timezone: "America/New_York", StartsAt: start, EndsAt: start.Add(30 * time.Minute),
		Recurrence: &recurrence.Recurrence{Freq: recurrence.FreqWeekly, Interval: 1}}
	got := Expand([]Event{e}, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 23, 0, 0, 0, 0, time.UTC))
	if len(got) != 4 { // Mar 1, 8, 15, 22
		t.Fatalf("occurrences = %d, want 4", len(got))
	}
	for _, o := range got {
		if l := o.OccurrenceStart.In(ny); l.Hour() != 9 || l.Weekday() != time.Monday {
			t.Errorf("occurrence %s should be Monday 09:00 New York time", l)
		}
	}
	// UTC offsets differ before and after the DST change.
	if got[0].OccurrenceStart.UTC().Hour() != 14 || got[2].OccurrenceStart.UTC().Hour() != 13 { // EST vs EDT
		t.Errorf("UTC hours: %v, %v", got[0].OccurrenceStart.UTC(), got[2].OccurrenceStart.UTC())
	}
	if got[0].OccurrenceKey != e.ID.String()+":2027-03-01" {
		t.Errorf("occurrence key: %s", got[0].OccurrenceKey)
	}
}

func TestExpandRespectsUntilAndOldSeries(t *testing.T) {
	start := time.Date(2016, 1, 1, 8, 0, 0, 0, time.UTC)
	daily := Event{ID: uuid.New(), Timezone: "UTC", StartsAt: start, EndsAt: start.Add(time.Hour),
		Recurrence: &recurrence.Recurrence{Freq: recurrence.FreqDaily}}
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if got := Expand([]Event{daily}, from, to); len(got) != 7 {
		t.Errorf("ten-year-old daily event: %d occurrences in a week, want 7", len(got))
	}
	ended := daily
	ended.Recurrence = &recurrence.Recurrence{Freq: recurrence.FreqDaily, Until: "2026-12-03"}
	if got := Expand([]Event{ended}, from, to); len(got) != 3 {
		t.Errorf("until: %d occurrences, want 3", len(got))
	}
}

func TestExpandSortsAllDayFirst(t *testing.T) {
	day := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	timed := Event{ID: uuid.New(), Timezone: "UTC", StartsAt: day, EndsAt: day.Add(time.Hour)}
	allDay := Event{ID: uuid.New(), Timezone: "UTC", AllDay: true, StartsAt: day, EndsAt: day.AddDate(0, 0, 1)}
	got := Expand([]Event{timed, allDay}, day, day.AddDate(0, 0, 1))
	if len(got) != 2 || !got[0].AllDay {
		t.Errorf("all-day events should sort first: %v", got)
	}
}
