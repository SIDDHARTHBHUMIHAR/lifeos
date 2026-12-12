package calendar

import (
	"errors"
	"sort"
	"time"

	"github.com/siddharth/lifeos/backend/internal/platform/recurrence"
)

// maxIterations bounds expansion work (a daily event that started decades ago is still cheap).
const maxIterations = 50000

// Occurrence is one instance of an event within a requested window.
type Occurrence struct {
	Event
	OccurrenceStart time.Time `json:"occurrence_start"`
	OccurrenceEnd   time.Time `json:"occurrence_end"`
	OccurrenceKey   string    `json:"occurrence_key"` // "<event id>:<local start date>"
}

// Expand returns the occurrences of the events that overlap [from, to), sorted by start.
// Recurring events repeat on local dates in the event's timezone, keeping the local start time.
func Expand(events []Event, from, to time.Time) []Occurrence {
	var out []Occurrence
	for _, e := range events {
		loc, err := time.LoadLocation(e.Timezone)
		if err != nil {
			loc = time.UTC
		}
		dur := e.EndsAt.Sub(e.StartsAt)
		add := func(start time.Time) {
			end := start.Add(dur)
			if start.Before(to) && (end.After(from) || (dur == 0 && !start.Before(from))) {
				out = append(out, Occurrence{
					Event: e, OccurrenceStart: start, OccurrenceEnd: end,
					OccurrenceKey: e.ID.String() + ":" + start.In(loc).Format(time.DateOnly),
				})
			}
		}
		if e.Recurrence == nil {
			add(e.StartsAt)
			continue
		}

		local := e.StartsAt.In(loc)
		h, m, s := local.Clock()
		date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		for i := 0; i < maxIterations; i++ {
			start := time.Date(date.Year(), date.Month(), date.Day(), h, m, s, 0, loc)
			if !start.Before(to) {
				break
			}
			add(start)
			next, err := e.Recurrence.Next(date)
			if errors.Is(err, recurrence.ErrEnded) || err != nil {
				break
			}
			date = next
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].OccurrenceStart.Equal(out[j].OccurrenceStart) {
			return out[i].OccurrenceStart.Before(out[j].OccurrenceStart)
		}
		return out[i].AllDay && !out[j].AllDay // all-day first
	})
	return out
}
