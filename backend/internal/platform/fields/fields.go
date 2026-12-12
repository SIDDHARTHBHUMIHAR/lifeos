// Package fields holds request/DB value types shared by modules: civil dates and times, text[]
// arrays, PATCH-style optional fields and field-level validation errors.
package fields

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Date is a calendar date with no time or zone ("2026-12-12"), stored in a Postgres date column.
type Date struct{ time.Time }

func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	return Date{t}, err
}

func (d Date) String() string { return d.Format(time.DateOnly) }

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return fmt.Errorf("must be a date like 2026-12-31")
	}
	d.Time = t
	return nil
}

func (d Date) Value() (driver.Value, error) { return d.String(), nil }

func (d *Date) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		d.Time = time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
		return nil
	case string:
		return d.parse(v)
	case []byte:
		return d.parse(string(v))
	}
	return fmt.Errorf("Date: unsupported type %T", src)
}

func (d *Date) parse(s string) error {
	t, err := time.Parse(time.DateOnly, s[:min(len(s), 10)])
	d.Time = t
	return err
}

// TimeOfDay is a wall-clock time ("09:30"), stored in a Postgres time column.
type TimeOfDay struct{ H, M int }

func ParseTimeOfDay(s string) (TimeOfDay, error) {
	t, err := time.Parse("15:04", s[:min(len(s), 5)])
	if err != nil {
		return TimeOfDay{}, fmt.Errorf("must be a time like 09:30")
	}
	return TimeOfDay{t.Hour(), t.Minute()}, nil
}

func (t TimeOfDay) String() string { return fmt.Sprintf("%02d:%02d", t.H, t.M) }

func (t TimeOfDay) MarshalJSON() ([]byte, error) { return json.Marshal(t.String()) }

func (t *TimeOfDay) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := ParseTimeOfDay(s)
	*t = parsed
	return err
}

func (t TimeOfDay) Value() (driver.Value, error) { return t.String() + ":00", nil }

func (t *TimeOfDay) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	case time.Time:
		*t = TimeOfDay{v.Hour(), v.Minute()}
		return nil
	default:
		return fmt.Errorf("TimeOfDay: unsupported type %T", src)
	}
	parsed, err := ParseTimeOfDay(s)
	*t = parsed
	return err
}

// Tags maps a Go string slice to a Postgres text[] column.
type Tags []string

func (t Tags) Value() (driver.Value, error) {
	quoted := make([]string, len(t))
	for i, s := range t {
		quoted[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	return "{" + strings.Join(quoted, ",") + "}", nil
}

func (t *Tags) Scan(src any) error {
	var out []string
	if err := pgtype.NewMap().SQLScanner(&out).Scan(src); err != nil {
		return err
	}
	if out == nil {
		out = []string{}
	}
	*t = out
	return nil
}

// Optional distinguishes "field absent" from "field set to null" in PATCH bodies.
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// ValidationError maps JSON field names to problems; handlers return it as a 422.
type ValidationError map[string]string

func (v ValidationError) Error() string { return "validation failed" }

// Ints maps a Go int slice to a Postgres smallint[]/int[] column.
type Ints []int

func (a Ints) Value() (driver.Value, error) {
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = fmt.Sprint(v)
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

func (a *Ints) Scan(src any) error {
	var out []int
	if err := pgtype.NewMap().SQLScanner(&out).Scan(src); err != nil {
		return err
	}
	if out == nil {
		out = []int{}
	}
	*a = out
	return nil
}
