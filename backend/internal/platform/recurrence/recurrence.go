// Package recurrence implements the repeat rules shared by tasks and calendar events.
package recurrence

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

const (
	FreqDaily   = "daily"
	FreqWeekly  = "weekly"
	FreqMonthly = "monthly"
	FreqYearly  = "yearly"
)

// Recurrence is a small, explicit subset of iCalendar RRULE: every N days/weeks/months/years,
// optionally on chosen weekdays (weekly), optionally until a date.
type Recurrence struct {
	Freq     string `json:"freq" binding:"required,oneof=daily weekly monthly yearly"`
	Interval int    `json:"interval" binding:"omitempty,min=1,max=365"`
	// Weekdays for weekly rules: 0=Sunday ... 6=Saturday. Empty means the due date's weekday.
	Weekdays []int  `json:"weekdays,omitempty" binding:"omitempty,max=7,dive,min=0,max=6"`
	Until    string `json:"until,omitempty" binding:"omitempty,datetime=2006-01-02"`
}

// ErrEnded means the rule has no occurrence after the given date (past "until").
var ErrEnded = errors.New("recurrence has ended")

// Normalized fills defaults (interval 1) and sorts/deduplicates weekdays.
func (r Recurrence) Normalized() Recurrence {
	if r.Interval < 1 {
		r.Interval = 1
	}
	seen := map[int]bool{}
	days := r.Weekdays[:0:0]
	for _, d := range r.Weekdays {
		if d >= 0 && d <= 6 && !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	sort.Ints(days)
	r.Weekdays = days
	return r
}

// Next returns the first occurrence strictly after `from` (a due date). Schedules are fixed: the
// next date follows the previous due date, not the completion date, so a late completion does
// not drift the series.
func (r Recurrence) Next(from time.Time) (time.Time, error) {
	r = r.Normalized()
	var next time.Time
	switch r.Freq {
	case FreqDaily:
		next = from.AddDate(0, 0, r.Interval)
	case FreqWeekly:
		next = nextWeekly(from, r.Interval, r.Weekdays)
	case FreqMonthly:
		next = addMonthsClamped(from, r.Interval)
	case FreqYearly:
		next = addMonthsClamped(from, 12*r.Interval)
	default:
		return time.Time{}, fmt.Errorf("unknown frequency %q", r.Freq)
	}
	if r.Until != "" {
		until, err := time.Parse(time.DateOnly, r.Until)
		if err == nil && next.After(until) {
			return time.Time{}, ErrEnded
		}
	}
	return next, nil
}

// nextWeekly finds the next chosen weekday. Within the current week it moves forward; after the
// week's last chosen day it jumps `interval` weeks (counting from the start of from's week).
func nextWeekly(from time.Time, interval int, weekdays []int) time.Time {
	if len(weekdays) == 0 {
		return from.AddDate(0, 0, 7*interval)
	}
	wd := int(from.Weekday())
	for _, d := range weekdays {
		if d > wd {
			return from.AddDate(0, 0, d-wd)
		}
	}
	weekStart := from.AddDate(0, 0, -wd) // Sunday of from's week
	return weekStart.AddDate(0, 0, 7*interval+weekdays[0])
}

// addMonthsClamped adds months keeping the day, clamped to the target month's last day
// (Jan 31 + 1 month = Feb 28/29, not Mar 3).
func addMonthsClamped(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	target := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	last := target.AddDate(0, 1, -1).Day()
	return time.Date(target.Year(), target.Month(), min(d, last), 0, 0, 0, 0, t.Location())
}

// Value/Scan store the rule in a jsonb column.
func (r *Recurrence) Value() (driver.Value, error) {
	if r == nil {
		return nil, nil
	}
	b, err := json.Marshal(r.Normalized())
	return string(b), err
}

func (r *Recurrence) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		return nil
	case []byte:
		return json.Unmarshal(v, r)
	case string:
		return json.Unmarshal([]byte(v), r)
	default:
		return fmt.Errorf("Recurrence: unsupported type %T", src)
	}
}
