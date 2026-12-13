// Package habits tracks recurring personal habits with daily logs, streaks and weekly targets
// (SOP §6.4).
package habits

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/modules/fitness"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	ScheduleDaily    = "daily"
	ScheduleWeekdays = "weekdays"
	ScheduleWeekly   = "weekly"

	// logWindow bounds how far back a log can be added or edited.
	logWindow = 366
)

var (
	ErrNotFound = errors.New("not found")
	validColors = map[string]bool{"blue": true, "orange": true, "aqua": true, "yellow": true, "magenta": true, "green": true, "violet": true, "red": true}
)

type Habit struct {
	ID            uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID        uuid.UUID   `gorm:"type:uuid" json:"-"`
	GoalID        *uuid.UUID  `gorm:"type:uuid" json:"goal_id"`
	Name          string      `json:"name"`
	Description   *string     `json:"description"`
	Color         string      `json:"color"`
	Schedule      string      `json:"schedule"`
	Weekdays      fields.Ints `gorm:"type:smallint[]" json:"weekdays"`
	TargetPerWeek *int        `json:"target_per_week"`
	// HealthMetric/HealthTarget: the habit completes itself when the day's Apple Health number
	// reaches the target (e.g. steps ≥ 8000). Both set or both empty.
	HealthMetric *string    `json:"health_metric"`
	HealthTarget *float64   `json:"health_target"`
	ArchivedAt   *time.Time `json:"archived_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	Stats  *Stats   `gorm:"-" json:"stats,omitempty"`
	Recent []string `gorm:"-" json:"recent_logs"` // logged days in the last 14 days
}

type Log struct {
	HabitID   uuid.UUID   `gorm:"type:uuid;primaryKey" json:"-"`
	UserID    uuid.UUID   `gorm:"type:uuid" json:"-"`
	Day       fields.Date `gorm:"type:date;primaryKey" json:"day"`
	Note      *string     `json:"note"`
	CreatedAt time.Time   `json:"-"`
}

func (Log) TableName() string { return "habit_logs" }

type Input struct {
	Name          fields.Optional[string]    `json:"name"`
	Description   fields.Optional[string]    `json:"description"`
	Color         fields.Optional[string]    `json:"color"`
	Schedule      fields.Optional[string]    `json:"schedule"`
	Weekdays      fields.Optional[[]int]     `json:"weekdays"`
	TargetPerWeek fields.Optional[int]       `json:"target_per_week"`
	GoalID        fields.Optional[uuid.UUID] `json:"goal_id"`
	Archived      fields.Optional[bool]      `json:"archived"`
	HealthMetric  fields.Optional[string]    `json:"health_metric"`
	HealthTarget  fields.Optional[float64]   `json:"health_target"`
}

func (in Input) apply(h *Habit) {
	if in.Name.Set {
		h.Name = ""
		if in.Name.Value != nil {
			h.Name = strings.TrimSpace(*in.Name.Value)
		}
	}
	if in.Description.Set {
		h.Description = nil
		if v := in.Description.Value; v != nil && strings.TrimSpace(*v) != "" {
			d := strings.TrimSpace(*v)
			h.Description = &d
		}
	}
	if in.Color.Set && in.Color.Value != nil {
		h.Color = *in.Color.Value
	}
	if in.Schedule.Set && in.Schedule.Value != nil {
		h.Schedule = *in.Schedule.Value
	}
	if in.Weekdays.Set {
		h.Weekdays = fields.Ints{}
		if in.Weekdays.Value != nil {
			days := slices.Clone(*in.Weekdays.Value)
			slices.Sort(days)
			h.Weekdays = slices.Compact(days)
		}
	}
	if in.TargetPerWeek.Set {
		h.TargetPerWeek = in.TargetPerWeek.Value
	}
	if in.GoalID.Set {
		h.GoalID = in.GoalID.Value
	}
	if in.HealthMetric.Set {
		h.HealthMetric = nil
		if v := in.HealthMetric.Value; v != nil && *v != "" {
			h.HealthMetric = v
		}
	}
	if in.HealthTarget.Set {
		h.HealthTarget = in.HealthTarget.Value
	}
	if h.HealthMetric == nil {
		h.HealthTarget = nil
	}
	if in.Archived.Set && in.Archived.Value != nil {
		if *in.Archived.Value && h.ArchivedAt == nil {
			now := time.Now().UTC()
			h.ArchivedAt = &now
		} else if !*in.Archived.Value {
			h.ArchivedAt = nil
		}
	}
}

func (h *Habit) validate() error {
	errs := fields.ValidationError{}
	if n := utf8.RuneCountInString(h.Name); n == 0 {
		errs["name"] = "is required"
	} else if n > 100 {
		errs["name"] = "must be at most 100 characters"
	}
	if h.HealthMetric != nil {
		switch {
		case !fitness.HabitMetric(*h.HealthMetric):
			errs["health_metric"] = "must be one of: steps, distance_km, active_kcal, exercise_min, stand_hours, flights, sleep_hours"
		case h.HealthTarget == nil || *h.HealthTarget <= 0 || *h.HealthTarget > 200_000:
			errs["health_target"] = "must be a positive number"
		}
	}
	if !validColors[h.Color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
	switch h.Schedule {
	case ScheduleDaily:
		h.Weekdays, h.TargetPerWeek = fields.Ints{}, nil
	case ScheduleWeekdays:
		h.TargetPerWeek = nil
		if len(h.Weekdays) == 0 {
			errs["weekdays"] = "choose at least one day"
		}
		for _, d := range h.Weekdays {
			if d < 0 || d > 6 {
				errs["weekdays"] = "days are 0 (Sunday) to 6 (Saturday)"
			}
		}
	case ScheduleWeekly:
		h.Weekdays = fields.Ints{}
		if h.TargetPerWeek == nil || *h.TargetPerWeek < 1 || *h.TargetPerWeek > 7 {
			errs["target_per_week"] = "must be between 1 and 7"
		}
	default:
		errs["schedule"] = "must be one of: daily, weekdays, weekly"
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (h *Habit) schedule(loc *time.Location) schedule {
	s := schedule{kind: h.Schedule, weekdays: map[time.Weekday]bool{}, created: localDay(h.CreatedAt, loc)}
	for _, d := range h.Weekdays {
		s.weekdays[time.Weekday(d)] = true
	}
	if h.TargetPerWeek != nil {
		s.targetPerWeek = *h.TargetPerWeek
	}
	return s
}

func localDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// --- service + data access ---

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) timezone(ctx context.Context, userID uuid.UUID) *time.Location {
	var tz string
	s.db.WithContext(ctx).Raw("SELECT timezone FROM user_profiles WHERE user_id = ?", userID).Scan(&tz)
	if loc, err := time.LoadLocation(tz); err == nil && tz != "" {
		return loc
	}
	return time.UTC
}

// Today returns the user's current local date.
func (s *Service) Today(ctx context.Context, userID uuid.UUID) time.Time {
	return localDay(time.Now(), s.timezone(ctx, userID))
}

// List returns habits with stats computed for the user's local today.
func (s *Service) List(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Habit, error) {
	q := s.db.WithContext(ctx).Where("user_id = ?", userID)
	if !includeArchived {
		q = q.Where("archived_at IS NULL")
	}
	var habits []Habit
	if err := q.Order("created_at").Find(&habits).Error; err != nil {
		return nil, err
	}
	if len(habits) == 0 {
		return []Habit{}, nil
	}
	loc := s.timezone(ctx, userID)
	today := localDay(time.Now(), loc)
	var logs []Log
	if err := s.db.WithContext(ctx).Where("user_id = ? AND day >= ?", userID, today.AddDate(0, 0, -logWindow)).
		Find(&logs).Error; err != nil {
		return nil, err
	}
	byHabit := map[uuid.UUID]map[string]bool{}
	for _, l := range logs {
		if byHabit[l.HabitID] == nil {
			byHabit[l.HabitID] = map[string]bool{}
		}
		byHabit[l.HabitID][l.Day.String()] = true
	}
	for i := range habits {
		h := &habits[i]
		st := computeStats(h.schedule(loc), byHabit[h.ID], today)
		h.Stats = &st
		h.Recent = []string{}
		for d := today.AddDate(0, 0, -13); !d.After(today); d = d.AddDate(0, 0, 1) {
			if key := d.Format(time.DateOnly); byHabit[h.ID][key] {
				h.Recent = append(h.Recent, key)
			}
		}
	}
	return habits, nil
}

func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*Habit, error) {
	list, err := s.List(ctx, userID, true)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (*Habit, error) {
	h := &Habit{UserID: userID, Color: "blue", Schedule: ScheduleDaily, Weekdays: fields.Ints{}}
	in.apply(h)
	if err := s.check(ctx, userID, h); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Create(h).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, h.ID)
}

func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (*Habit, error) {
	var h Habit
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&h).Error; err != nil {
		return nil, notFound(err)
	}
	in.apply(&h)
	if err := s.check(ctx, userID, &h); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Omit("Stats", "Recent").Save(&h).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func (s *Service) check(ctx context.Context, userID uuid.UUID, h *Habit) error {
	err := h.validate()
	errs := fields.ValidationError{}
	if ve, ok := err.(fields.ValidationError); ok {
		errs = ve
	} else if err != nil {
		return err
	}
	if h.GoalID != nil {
		var n int64
		if err := s.db.WithContext(ctx).Table("goals").Where("id = ? AND user_id = ?", *h.GoalID, userID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			errs["goal_id"] = "not found"
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Habit{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// SetLog marks the habit done (or not) on a local date. It is idempotent.
func (s *Service) SetLog(ctx context.Context, userID, habitID uuid.UUID, d fields.Date, done bool, note *string) (*Habit, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&Habit{}).Where("id = ? AND user_id = ?", habitID, userID).Count(&n).Error; err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	today := s.Today(ctx, userID)
	if d.After(today) {
		return nil, fields.ValidationError{"day": "cannot be in the future"}
	}
	if d.Before(today.AddDate(0, 0, -logWindow)) {
		return nil, fields.ValidationError{"day": "is too far in the past"}
	}
	db := s.db.WithContext(ctx)
	if done {
		log := Log{HabitID: habitID, UserID: userID, Day: d, Note: note}
		err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "habit_id"}, {Name: "day"}},
			DoUpdates: clause.AssignmentColumns([]string{"note"}),
		}).Create(&log).Error
		if err != nil {
			return nil, err
		}
	} else if err := db.Where("habit_id = ? AND day = ?", habitID, d).Delete(&Log{}).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, habitID)
}

// History returns the logged days for a habit since `days` ago.
func (s *Service) History(ctx context.Context, userID, habitID uuid.UUID, days int) ([]Log, error) {
	if _, err := s.Get(ctx, userID, habitID); err != nil {
		return nil, err
	}
	var logs []Log
	err := s.db.WithContext(ctx).Where("habit_id = ? AND user_id = ? AND day >= ?", habitID, userID,
		s.Today(ctx, userID).AddDate(0, 0, -days)).Order("day").Find(&logs).Error
	return logs, err
}

// Summary is the "today" view used by the dashboard.
type Summary struct {
	DueToday  int `json:"due_today"`
	DoneToday int `json:"done_today"`
	Habits    int `json:"habits"`
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID) (*Summary, error) {
	list, err := s.List(ctx, userID, false)
	if err != nil {
		return nil, err
	}
	sum := &Summary{Habits: len(list)}
	for _, h := range list {
		if h.Stats.ScheduledToday {
			sum.DueToday++
			if h.Stats.DoneToday {
				sum.DoneToday++
			}
		}
	}
	return sum, nil
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
