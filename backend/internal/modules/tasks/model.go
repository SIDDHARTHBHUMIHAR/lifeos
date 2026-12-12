// Package tasks owns tasks, projects and task categories (SOP §6.3).
package tasks

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/recurrence"
)

const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusBlocked    = "blocked"
	StatusDone       = "done"

	maxTags      = 10
	maxTagLength = 30
)

var (
	ErrNotFound      = errors.New("not found")
	ErrDuplicateName = errors.New("name already in use")

	validStatuses = map[string]bool{StatusTodo: true, StatusInProgress: true, StatusBlocked: true, StatusDone: true}
	// Colors are named palette slots, so the frontend owns the actual hex values (and dark mode).
	validColors = map[string]bool{"blue": true, "orange": true, "aqua": true, "yellow": true, "magenta": true, "green": true, "violet": true, "red": true}
)

// Shared field types (see platform/fields).
type (
	Date            = fields.Date
	TimeOfDay       = fields.TimeOfDay
	Tags            = fields.Tags
	ValidationError = fields.ValidationError
)

type Optional[T any] = fields.Optional[T]

type Recurrence = recurrence.Recurrence

const (
	FreqDaily   = recurrence.FreqDaily
	FreqWeekly  = recurrence.FreqWeekly
	FreqMonthly = recurrence.FreqMonthly
	FreqYearly  = recurrence.FreqYearly
)

var ErrRecurrenceEnded = recurrence.ErrEnded

var ParseDate = fields.ParseDate

type Project struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid" json:"-"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	Color       string     `json:"color"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	OpenTasks int `gorm:"->;-:migration" json:"open_tasks"`
	DoneTasks int `gorm:"->;-:migration" json:"done_tasks"`
}

type Category struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID    uuid.UUID `gorm:"type:uuid" json:"-"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

func (Category) TableName() string { return "task_categories" }

type Task struct {
	ID          uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID   `gorm:"type:uuid" json:"-"`
	ProjectID   *uuid.UUID  `gorm:"type:uuid" json:"project_id"`
	CategoryID  *uuid.UUID  `gorm:"type:uuid" json:"category_id"`
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	Status      string      `json:"status"`
	Priority    int16       `json:"priority"`
	Tags        Tags        `gorm:"type:text[]" json:"tags"`
	DueDate     *Date       `gorm:"type:date" json:"due_date"`
	DueTime     *TimeOfDay  `gorm:"type:time" json:"due_time"`
	Recurrence  *Recurrence `gorm:"type:jsonb" json:"recurrence"`
	SeriesID    *uuid.UUID  `gorm:"type:uuid" json:"series_id"`
	Position    float64     `json:"position"`
	CompletedAt *time.Time  `json:"completed_at"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// TaskPatch is the body for creating (all fields optional except title) and updating a task.
type TaskPatch struct {
	Title       Optional[string]     `json:"title"`
	Description Optional[string]     `json:"description"`
	Status      Optional[string]     `json:"status"`
	Priority    Optional[int16]      `json:"priority"`
	Tags        Optional[[]string]   `json:"tags"`
	DueDate     Optional[Date]       `json:"due_date"`
	DueTime     Optional[TimeOfDay]  `json:"due_time"`
	Recurrence  Optional[Recurrence] `json:"recurrence"`
	ProjectID   Optional[uuid.UUID]  `json:"project_id"`
	CategoryID  Optional[uuid.UUID]  `json:"category_id"`
	Position    Optional[float64]    `json:"position"`
}

// apply copies set fields onto t. Status changes are handled by the service (completion logic).
func (p TaskPatch) apply(t *Task) {
	if p.Title.Set {
		t.Title = ""
		if p.Title.Value != nil {
			t.Title = strings.TrimSpace(*p.Title.Value)
		}
	}
	if p.Description.Set {
		t.Description = nil
		if v := p.Description.Value; v != nil && strings.TrimSpace(*v) != "" {
			s := strings.TrimSpace(*v)
			t.Description = &s
		}
	}
	if p.Priority.Set {
		t.Priority = 0
		if p.Priority.Value != nil {
			t.Priority = *p.Priority.Value
		}
	}
	if p.Tags.Set {
		t.Tags = normalizeTags(p.Tags.Value)
	}
	if p.DueDate.Set {
		t.DueDate = p.DueDate.Value
	}
	if p.DueTime.Set {
		t.DueTime = p.DueTime.Value
	}
	if p.Recurrence.Set {
		t.Recurrence = p.Recurrence.Value
	}
	if p.ProjectID.Set {
		t.ProjectID = p.ProjectID.Value
	}
	if p.CategoryID.Set {
		t.CategoryID = p.CategoryID.Value
	}
	if p.Position.Set && p.Position.Value != nil {
		t.Position = *p.Position.Value
	}
}

func normalizeTags(in *[]string) Tags {
	out := Tags{}
	if in == nil {
		return out
	}
	seen := map[string]bool{}
	for _, tag := range *in {
		tag = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "#")))
		if tag != "" && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	return out
}

// validate checks a task after a patch has been applied.
func (t *Task) validate() error {
	errs := ValidationError{}
	if n := utf8.RuneCountInString(t.Title); n == 0 {
		errs["title"] = "is required"
	} else if n > 300 {
		errs["title"] = "must be at most 300 characters"
	}
	if t.Description != nil && utf8.RuneCountInString(*t.Description) > 10000 {
		errs["description"] = "must be at most 10000 characters"
	}
	if !validStatuses[t.Status] {
		errs["status"] = "must be one of: todo, in_progress, blocked, done"
	}
	if t.Priority < 0 || t.Priority > 4 {
		errs["priority"] = "must be between 0 (none) and 4 (urgent)"
	}
	if len(t.Tags) > maxTags {
		errs["tags"] = "at most 10 tags"
	}
	for _, tag := range t.Tags {
		if utf8.RuneCountInString(tag) > maxTagLength {
			errs["tags"] = "each tag must be at most 30 characters"
		}
	}
	if t.DueTime != nil && t.DueDate == nil {
		errs["due_time"] = "requires a due date"
	}
	if t.Recurrence != nil {
		r := t.Recurrence.Normalized()
		switch {
		case t.DueDate == nil:
			errs["recurrence"] = "requires a due date"
		case r.Freq != FreqDaily && r.Freq != FreqWeekly && r.Freq != FreqMonthly && r.Freq != FreqYearly:
			errs["recurrence"] = "freq must be one of: daily, weekly, monthly, yearly"
		case r.Interval > 365:
			errs["recurrence"] = "interval must be at most 365"
		case len(t.Recurrence.Weekdays) != len(r.Weekdays):
			errs["recurrence"] = "weekdays must be distinct values from 0 (Sunday) to 6 (Saturday)"
		case r.Until != "":
			if until, err := time.Parse(time.DateOnly, r.Until); err != nil {
				errs["recurrence"] = "until must be a date like 2026-12-31"
			} else if until.Before(t.DueDate.Time) {
				errs["recurrence"] = "until must be on or after the due date"
			}
		}
		if _, set := errs["recurrence"]; !set {
			t.Recurrence = &r
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// ProjectInput creates or updates a project (all fields optional on update).
type ProjectInput struct {
	Name        Optional[string] `json:"name"`
	Description Optional[string] `json:"description"`
	Color       Optional[string] `json:"color"`
	Archived    Optional[bool]   `json:"archived"`
}

type CategoryInput struct {
	Name  Optional[string] `json:"name"`
	Color Optional[string] `json:"color"`
}

func validateName(name string, max int, errs ValidationError) {
	if n := utf8.RuneCountInString(name); n == 0 {
		errs["name"] = "is required"
	} else if n > max {
		errs["name"] = "is too long"
	}
}

func validateColor(color string, errs ValidationError) {
	if !validColors[color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
}
