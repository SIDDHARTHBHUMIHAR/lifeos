// Package calendar owns calendar events and the combined calendar view of events and tasks
// (SOP §6.7).
package calendar

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/recurrence"
)

const maxReminderMinutes = 4 * 7 * 24 * 60 // four weeks

var (
	ErrNotFound = errors.New("event not found")
	validColors = map[string]bool{"blue": true, "orange": true, "aqua": true, "yellow": true, "magenta": true, "green": true, "violet": true, "red": true}
)

type Event struct {
	ID              uuid.UUID              `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID          uuid.UUID              `gorm:"type:uuid" json:"-"`
	Title           string                 `json:"title"`
	Description     *string                `json:"description"`
	Location        *string                `json:"location"`
	Color           string                 `json:"color"`
	AllDay          bool                   `json:"all_day"`
	StartsAt        time.Time              `json:"starts_at"`
	EndsAt          time.Time              `json:"ends_at"`
	Timezone        string                 `json:"timezone"`
	Recurrence      *recurrence.Recurrence `gorm:"type:jsonb" json:"recurrence"`
	ReminderMinutes fields.Ints            `gorm:"type:int[]" json:"reminder_minutes"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

// Input creates or updates an event. Timed events use starts_at/ends_at (RFC 3339 instants);
// all-day events use start_date/end_date (inclusive local dates).
type Input struct {
	Title           fields.Optional[string]                `json:"title"`
	Description     fields.Optional[string]                `json:"description"`
	Location        fields.Optional[string]                `json:"location"`
	Color           fields.Optional[string]                `json:"color"`
	AllDay          fields.Optional[bool]                  `json:"all_day"`
	StartsAt        fields.Optional[time.Time]             `json:"starts_at"`
	EndsAt          fields.Optional[time.Time]             `json:"ends_at"`
	StartDate       fields.Optional[fields.Date]           `json:"start_date"`
	EndDate         fields.Optional[fields.Date]           `json:"end_date"`
	Timezone        fields.Optional[string]                `json:"timezone"`
	Recurrence      fields.Optional[recurrence.Recurrence] `json:"recurrence"`
	ReminderMinutes fields.Optional[[]int]                 `json:"reminder_minutes"`
}

// apply merges the input into e. defaultTZ is the user's timezone, used for new events.
func (in Input) apply(e *Event, defaultTZ string) fields.ValidationError {
	errs := fields.ValidationError{}
	text := func(o fields.Optional[string], dst **string) {
		if o.Set {
			*dst = nil
			if o.Value != nil && strings.TrimSpace(*o.Value) != "" {
				v := strings.TrimSpace(*o.Value)
				*dst = &v
			}
		}
	}
	if in.Title.Set {
		e.Title = ""
		if in.Title.Value != nil {
			e.Title = strings.TrimSpace(*in.Title.Value)
		}
	}
	text(in.Description, &e.Description)
	text(in.Location, &e.Location)
	if in.Color.Set && in.Color.Value != nil {
		e.Color = *in.Color.Value
	}
	if in.Timezone.Set && in.Timezone.Value != nil {
		e.Timezone = *in.Timezone.Value
	}
	if e.Timezone == "" {
		e.Timezone = defaultTZ
	}
	loc, err := time.LoadLocation(e.Timezone)
	if err != nil {
		errs["timezone"] = "must be a valid IANA timezone"
		loc = time.UTC
	}
	if in.AllDay.Set && in.AllDay.Value != nil {
		e.AllDay = *in.AllDay.Value
	}

	if e.AllDay {
		// Keep the current dates unless new ones are given.
		start := e.StartsAt.In(loc)
		startDate := fields.Date{Time: time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)}
		end := e.EndsAt.In(loc).Add(-time.Nanosecond)
		endDate := fields.Date{Time: time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)}
		if in.StartDate.Set && in.StartDate.Value != nil {
			startDate = *in.StartDate.Value
			if !in.EndDate.Set {
				endDate = startDate
			}
		}
		if in.EndDate.Set && in.EndDate.Value != nil {
			endDate = *in.EndDate.Value
		}
		if e.StartsAt.IsZero() && !in.StartDate.Set {
			errs["start_date"] = "is required for all-day events"
		}
		if endDate.Before(startDate.Time) {
			errs["end_date"] = "must be on or after start_date"
		}
		e.StartsAt = time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, loc)
		e.EndsAt = time.Date(endDate.Year(), endDate.Month(), endDate.Day()+1, 0, 0, 0, 0, loc)
	} else {
		if in.StartsAt.Set && in.StartsAt.Value != nil {
			dur := e.EndsAt.Sub(e.StartsAt)
			e.StartsAt = *in.StartsAt.Value
			if !in.EndsAt.Set { // moving the start keeps the duration
				e.EndsAt = e.StartsAt.Add(max(dur, 0))
			}
		}
		if in.EndsAt.Set && in.EndsAt.Value != nil {
			e.EndsAt = *in.EndsAt.Value
		}
		if e.StartsAt.IsZero() {
			errs["starts_at"] = "is required"
		}
		if e.EndsAt.IsZero() {
			e.EndsAt = e.StartsAt.Add(time.Hour)
		}
		if e.EndsAt.Before(e.StartsAt) {
			errs["ends_at"] = "must be after starts_at"
		}
	}

	// Instants are always returned in UTC; the event's timezone says how to display them.
	e.StartsAt, e.EndsAt = e.StartsAt.UTC(), e.EndsAt.UTC()

	if in.Recurrence.Set {
		e.Recurrence = nil
		if in.Recurrence.Value != nil {
			r := in.Recurrence.Value.Normalized()
			e.Recurrence = &r
		}
	}
	if in.ReminderMinutes.Set {
		e.ReminderMinutes = fields.Ints{}
		if in.ReminderMinutes.Value != nil {
			mins := slices.Clone(*in.ReminderMinutes.Value)
			slices.Sort(mins)
			e.ReminderMinutes = slices.Compact(mins)
		}
	}

	if n := utf8.RuneCountInString(e.Title); n == 0 {
		errs["title"] = "is required"
	} else if n > 200 {
		errs["title"] = "must be at most 200 characters"
	}
	if !validColors[e.Color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
	if e.Recurrence != nil {
		switch e.Recurrence.Freq {
		case recurrence.FreqDaily, recurrence.FreqWeekly, recurrence.FreqMonthly, recurrence.FreqYearly:
		default:
			errs["recurrence"] = "freq must be one of: daily, weekly, monthly, yearly"
		}
		for _, d := range e.Recurrence.Weekdays {
			if d < 0 || d > 6 {
				errs["recurrence"] = "weekdays are 0 (Sunday) to 6 (Saturday)"
			}
		}
		if e.Recurrence.Until != "" {
			if _, err := time.Parse(time.DateOnly, e.Recurrence.Until); err != nil {
				errs["recurrence"] = "until must be a date like 2026-12-31"
			}
		}
	}
	if len(e.ReminderMinutes) > 5 {
		errs["reminder_minutes"] = "at most 5 reminders"
	}
	for _, m := range e.ReminderMinutes {
		if m < 0 || m > maxReminderMinutes {
			errs["reminder_minutes"] = "each reminder must be 0 to 40320 minutes before the start"
		}
	}
	return errs
}
