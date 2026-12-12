// Package knowledge is the knowledge hub: notes, bookmarks, learning resources and search
// across them (SOP §6.6).
package knowledge

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("already saved")
)

type Note struct {
	ID         uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID   `gorm:"type:uuid" json:"-"`
	Title      string      `json:"title"`
	Body       string      `json:"body"`
	Tags       fields.Tags `gorm:"type:text[]" json:"tags"`
	Pinned     bool        `json:"pinned"`
	ArchivedAt *time.Time  `json:"archived_at"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type NoteInput struct {
	Title    fields.Optional[string]   `json:"title"`
	Body     fields.Optional[string]   `json:"body"`
	Tags     fields.Optional[[]string] `json:"tags"`
	Pinned   fields.Optional[bool]     `json:"pinned"`
	Archived fields.Optional[bool]     `json:"archived"`
}

func (in NoteInput) apply(n *Note) fields.ValidationError {
	setString(in.Title, &n.Title)
	if in.Body.Set {
		n.Body = ""
		if in.Body.Value != nil {
			n.Body = *in.Body.Value
		}
	}
	setTags(in.Tags, &n.Tags)
	if in.Pinned.Set && in.Pinned.Value != nil {
		n.Pinned = *in.Pinned.Value
	}
	setArchived(in.Archived, &n.ArchivedAt)
	errs := fields.ValidationError{}
	if n.Title == "" {
		// A note can be just a body: use its first line as the title.
		first, _, _ := strings.Cut(strings.TrimSpace(n.Body), "\n")
		n.Title = truncate(strings.TrimLeft(first, "# "), 200)
	}
	if n.Title == "" {
		errs["title"] = "is required"
	} else if utf8.RuneCountInString(n.Title) > 200 {
		errs["title"] = "must be at most 200 characters"
	}
	if len(n.Body) > 100000 {
		errs["body"] = "is too long (100,000 characters max)"
	}
	validateTags(n.Tags, errs)
	return errs
}

type Bookmark struct {
	ID          uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID   `gorm:"type:uuid" json:"-"`
	URL         string      `gorm:"column:url" json:"url"`
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	Tags        fields.Tags `gorm:"type:text[]" json:"tags"`
	ReadAt      *time.Time  `json:"read_at"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

type BookmarkInput struct {
	URL         fields.Optional[string]   `json:"url"`
	Title       fields.Optional[string]   `json:"title"`
	Description fields.Optional[string]   `json:"description"`
	Tags        fields.Optional[[]string] `json:"tags"`
	Read        fields.Optional[bool]     `json:"read"`
}

func (in BookmarkInput) apply(b *Bookmark) fields.ValidationError {
	errs := fields.ValidationError{}
	if in.URL.Set && in.URL.Value != nil {
		b.URL = strings.TrimSpace(*in.URL.Value)
	}
	u, err := url.Parse(b.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(b.URL) > 2048 {
		errs["url"] = "must be an http(s) URL"
	}
	setString(in.Title, &b.Title)
	if b.Title == "" && u != nil {
		b.Title = strings.TrimPrefix(u.Host, "www.") // no server-side fetch (SSRF); host is a fine default
	}
	if utf8.RuneCountInString(b.Title) > 300 {
		errs["title"] = "must be at most 300 characters"
	}
	setOptString(in.Description, &b.Description)
	setTags(in.Tags, &b.Tags)
	if in.Read.Set && in.Read.Value != nil {
		if *in.Read.Value && b.ReadAt == nil {
			now := time.Now().UTC()
			b.ReadAt = &now
		} else if !*in.Read.Value {
			b.ReadAt = nil
		}
	}
	validateTags(b.Tags, errs)
	return errs
}

const (
	StatusWant       = "want"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
	StatusDropped    = "dropped"
)

var validKinds = map[string]bool{"book": true, "course": true, "article": true, "video": true, "podcast": true, "other": true}

type Resource struct {
	ID              uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID          uuid.UUID    `gorm:"type:uuid" json:"-"`
	Kind            string       `json:"kind"`
	Title           string       `json:"title"`
	Creator         *string      `json:"creator"`
	URL             *string      `gorm:"column:url" json:"url"`
	Status          string       `json:"status"`
	ProgressCurrent int          `json:"progress_current"`
	ProgressTotal   *int         `json:"progress_total"`
	Unit            *string      `json:"unit"`
	Rating          *int         `json:"rating"`
	Notes           *string      `json:"notes"`
	Tags            fields.Tags  `gorm:"type:text[]" json:"tags"`
	StartedOn       *fields.Date `gorm:"type:date" json:"started_on"`
	FinishedOn      *fields.Date `gorm:"type:date" json:"finished_on"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

func (Resource) TableName() string { return "learning_resources" }

type ResourceInput struct {
	Kind            fields.Optional[string]   `json:"kind"`
	Title           fields.Optional[string]   `json:"title"`
	Creator         fields.Optional[string]   `json:"creator"`
	URL             fields.Optional[string]   `json:"url"`
	Status          fields.Optional[string]   `json:"status"`
	ProgressCurrent fields.Optional[int]      `json:"progress_current"`
	ProgressTotal   fields.Optional[int]      `json:"progress_total"`
	Unit            fields.Optional[string]   `json:"unit"`
	Rating          fields.Optional[int]      `json:"rating"`
	Notes           fields.Optional[string]   `json:"notes"`
	Tags            fields.Optional[[]string] `json:"tags"`
}

// apply merges the input; status changes stamp started_on/finished_on (today is the user's date).
func (in ResourceInput) apply(r *Resource, today fields.Date) fields.ValidationError {
	errs := fields.ValidationError{}
	if in.Kind.Set && in.Kind.Value != nil {
		r.Kind = *in.Kind.Value
	}
	setString(in.Title, &r.Title)
	setOptString(in.Creator, &r.Creator)
	setOptString(in.URL, &r.URL)
	setOptString(in.Unit, &r.Unit)
	setOptString(in.Notes, &r.Notes)
	setTags(in.Tags, &r.Tags)
	if in.ProgressCurrent.Set && in.ProgressCurrent.Value != nil {
		r.ProgressCurrent = *in.ProgressCurrent.Value
	}
	if in.ProgressTotal.Set {
		r.ProgressTotal = in.ProgressTotal.Value
	}
	if in.Rating.Set {
		r.Rating = in.Rating.Value
	}
	oldStatus := r.Status
	if in.Status.Set && in.Status.Value != nil {
		r.Status = *in.Status.Value
	}
	// Logging progress on a "want" item starts it; reaching the total finishes it.
	if in.ProgressCurrent.Set && r.ProgressCurrent > 0 && r.Status == StatusWant && !in.Status.Set {
		r.Status = StatusInProgress
	}
	if r.ProgressTotal != nil && r.ProgressCurrent >= *r.ProgressTotal && r.Status == StatusInProgress && !in.Status.Set {
		r.Status = StatusDone
	}
	if r.Status != oldStatus {
		switch r.Status {
		case StatusInProgress:
			if r.StartedOn == nil {
				r.StartedOn = &today
			}
			r.FinishedOn = nil
		case StatusDone:
			if r.StartedOn == nil {
				r.StartedOn = &today
			}
			r.FinishedOn = &today
			if r.ProgressTotal != nil {
				r.ProgressCurrent = *r.ProgressTotal
			}
		case StatusWant:
			r.StartedOn, r.FinishedOn = nil, nil
		}
	}

	if !validKinds[r.Kind] {
		errs["kind"] = "must be one of: book, course, article, video, podcast, other"
	}
	if n := utf8.RuneCountInString(r.Title); n == 0 || n > 300 {
		errs["title"] = "is required (at most 300 characters)"
	}
	switch r.Status {
	case StatusWant, StatusInProgress, StatusDone, StatusDropped:
	default:
		errs["status"] = "must be one of: want, in_progress, done, dropped"
	}
	if r.URL != nil {
		if u, err := url.Parse(*r.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs["url"] = "must be an http(s) URL"
		}
	}
	if r.ProgressCurrent < 0 {
		errs["progress_current"] = "cannot be negative"
	}
	if r.ProgressTotal != nil && *r.ProgressTotal <= 0 {
		errs["progress_total"] = "must be greater than 0"
	}
	if r.Rating != nil && (*r.Rating < 1 || *r.Rating > 5) {
		errs["rating"] = "must be 1 to 5"
	}
	validateTags(r.Tags, errs)
	return errs
}

func setString(o fields.Optional[string], dst *string) {
	if o.Set {
		*dst = ""
		if o.Value != nil {
			*dst = strings.TrimSpace(*o.Value)
		}
	}
}

func setOptString(o fields.Optional[string], dst **string) {
	if o.Set {
		*dst = nil
		if o.Value != nil && strings.TrimSpace(*o.Value) != "" {
			v := strings.TrimSpace(*o.Value)
			*dst = &v
		}
	}
}

func setTags(o fields.Optional[[]string], dst *fields.Tags) {
	if !o.Set {
		return
	}
	out := fields.Tags{}
	seen := map[string]bool{}
	if o.Value != nil {
		for _, t := range *o.Value {
			t = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#")))
			if t != "" && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	*dst = out
}

func setArchived(o fields.Optional[bool], dst **time.Time) {
	if o.Set && o.Value != nil {
		if *o.Value && *dst == nil {
			now := time.Now().UTC()
			*dst = &now
		} else if !*o.Value {
			*dst = nil
		}
	}
}

func validateTags(tags fields.Tags, errs fields.ValidationError) {
	if len(tags) > 15 {
		errs["tags"] = "at most 15 tags"
	}
	for _, t := range tags {
		if utf8.RuneCountInString(t) > 40 {
			errs["tags"] = "each tag must be at most 40 characters"
		}
	}
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}
