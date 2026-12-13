// Package fitness stores daily health totals imported from Apple Health by an iPhone Shortcut
// (decision 30): steps, activity, sleep, heart rate and weight. Imports complete habits that
// are linked to a health number, and the data feeds the Health page and Insights.
package fitness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

// Metric describes one daily number: its column, how a value is read, and sane bounds.
type Metric struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Unit  string  `json:"unit"`
	Max   float64 `json:"-"`
	Int   bool    `json:"-"`
	// Habit: a habit can complete itself when this number reaches a target.
	Habit bool `json:"habit"`
}

var Metrics = []Metric{
	{Key: "steps", Label: "Steps", Unit: "steps", Max: 200_000, Int: true, Habit: true},
	{Key: "distance_km", Label: "Distance", Unit: "km", Max: 300, Habit: true},
	{Key: "active_kcal", Label: "Active energy", Unit: "kcal", Max: 15_000, Habit: true},
	{Key: "exercise_min", Label: "Exercise", Unit: "min", Max: 1440, Habit: true},
	{Key: "stand_hours", Label: "Stand", Unit: "h", Max: 24, Habit: true},
	{Key: "flights", Label: "Flights climbed", Unit: "floors", Max: 2000, Int: true, Habit: true},
	{Key: "sleep_hours", Label: "Sleep", Unit: "h", Max: 24, Habit: true},
	{Key: "resting_hr", Label: "Resting heart rate", Unit: "bpm", Max: 250},
	{Key: "weight_kg", Label: "Weight", Unit: "kg", Max: 500},
}

func metric(key string) (Metric, bool) {
	for _, m := range Metrics {
		if m.Key == key {
			return m, true
		}
	}
	return Metric{}, false
}

// HabitMetric reports whether key can drive a habit.
func HabitMetric(key string) bool {
	m, ok := metric(key)
	return ok && m.Habit
}

// Day is one day's totals; nil fields weren't sent.
type Day struct {
	Day         fields.Date `gorm:"type:date;primaryKey" json:"day"`
	UserID      uuid.UUID   `gorm:"type:uuid;primaryKey" json:"-"`
	Steps       *float64    `json:"steps"`
	DistanceKm  *float64    `gorm:"column:distance_km" json:"distance_km"`
	ActiveKcal  *float64    `json:"active_kcal"`
	ExerciseMin *float64    `json:"exercise_min"`
	StandHours  *float64    `json:"stand_hours"`
	Flights     *float64    `json:"flights"`
	SleepHours  *float64    `json:"sleep_hours"`
	RestingHr   *float64    `gorm:"column:resting_hr" json:"resting_hr"`
	WeightKg    *float64    `gorm:"column:weight_kg" json:"weight_kg"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

func (Day) TableName() string { return "health_daily" }

func (d *Day) get(key string) *float64 {
	switch key {
	case "steps":
		return d.Steps
	case "distance_km":
		return d.DistanceKm
	case "active_kcal":
		return d.ActiveKcal
	case "exercise_min":
		return d.ExerciseMin
	case "stand_hours":
		return d.StandHours
	case "flights":
		return d.Flights
	case "sleep_hours":
		return d.SleepHours
	case "resting_hr":
		return d.RestingHr
	case "weight_kg":
		return d.WeightKg
	}
	return nil
}

// Goals are the daily targets on the Health page.
type Goals struct {
	Steps       float64 `json:"steps"`
	ActiveKcal  float64 `json:"active_kcal"`
	ExerciseMin float64 `json:"exercise_min"`
	StandHours  float64 `json:"stand_hours"`
	SleepHours  float64 `json:"sleep_hours"`
}

var DefaultGoals = Goals{Steps: 8000, ActiveKcal: 500, ExerciseMin: 30, StandHours: 12, SleepHours: 8}

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func (s *Service) location(ctx context.Context, userID uuid.UUID) *time.Location {
	var tz string
	s.db.WithContext(ctx).Raw(`SELECT timezone FROM user_profiles WHERE user_id = ?`, userID).Scan(&tz)
	if loc, err := time.LoadLocation(tz); err == nil && tz != "" {
		return loc
	}
	return time.UTC
}

// --- import ---

// ImportResult tells the Shortcut what was saved, so problems are visible while setting up.
type ImportResult struct {
	Days           []string          `json:"days"`
	Saved          map[string]int    `json:"saved"`            // metric → days with a value
	Ignored        []string          `json:"ignored"`          // unknown fields
	Problems       map[string]string `json:"problems"`         // field → why it wasn't saved
	HabitsComplete []string          `json:"habits_completed"` // habits ticked off by this import
}

var (
	reNumber = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)
	errEmpty = errors.New("empty")
)

// number reads what a Shortcut sends: 8123, "8123", "8,123", "8 123 steps", "5.2 km",
// "3.1 mi", "71 kg", "154 lb", "7.5" (hours). Empty values and nulls mean "not sent".
func number(raw json.RawMessage, key string) (float64, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, err
	}
	switch t := v.(type) {
	case nil:
		return 0, errEmpty
	case float64:
		return t, nil
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		if s == "" {
			return 0, errEmpty
		}
		// Thousands separators: "8,123" / "8 123" / "8.123" (when 3 digits follow and there's
		// no other decimal part) all mean 8123 for whole-number metrics.
		compact := strings.NewReplacer(" ", "", " ", "", " ", "").Replace(s)
		if m, ok := metric(key); ok && m.Int {
			compact = strings.NewReplacer(",", "", ".", "").Replace(compact)
		} else if strings.Count(compact, ",") == 1 && !strings.Contains(compact, ".") {
			compact = strings.Replace(compact, ",", ".", 1) // decimal comma
		} else {
			compact = strings.ReplaceAll(compact, ",", "")
		}
		n := reNumber.FindString(compact)
		if n == "" {
			return 0, fmt.Errorf("%q isn't a number", t)
		}
		f, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return 0, fmt.Errorf("%q isn't a number", t)
		}
		switch {
		case key == "distance_km" && (strings.Contains(s, "mi") && !strings.Contains(s, "min")):
			f *= 1.609344
		case key == "distance_km" && strings.HasSuffix(s, "m") && !strings.HasSuffix(s, "km"):
			f /= 1000
		case key == "weight_kg" && (strings.Contains(s, "lb") || strings.Contains(s, "pound")):
			f *= 0.45359237
		case key == "active_kcal" && strings.Contains(s, "kj"):
			f /= 4.184
		case key == "sleep_hours" && strings.Contains(s, "min") && !strings.Contains(s, "h"):
			f /= 60
		}
		return f, nil
	}
	return 0, fmt.Errorf("must be a number")
}

// parseDay accepts "today", "yesterday", 2026-12-14, or an ISO date-time; empty means today.
func parseDay(raw string, loc *time.Location, now time.Time) (time.Time, error) {
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	switch s := strings.ToLower(strings.TrimSpace(raw)); s {
	case "", "today":
		return today, nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	default:
		if d, err := time.Parse(time.DateOnly, s); err == nil {
			return d, nil
		}
		if t, err := time.Parse(time.RFC3339, strings.ToUpper(s)); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
		}
		return time.Time{}, fmt.Errorf("%q isn't a date: use YYYY-MM-DD, \"today\" or \"yesterday\"", raw)
	}
}

const maxImportDays = 400

// Import saves one day ({"date": …, "steps": …}) or several ({"days": [ … ]}). Fields not sent
// keep their saved value, so a Shortcut can send different numbers at different times.
func (s *Service) Import(ctx context.Context, userID uuid.UUID, body []byte, now time.Time) (*ImportResult, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, fields.ValidationError{"body": "must be a JSON object"}
	}
	entries := []map[string]json.RawMessage{top}
	if raw, ok := top["days"]; ok {
		entries = nil
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fields.ValidationError{"days": "must be a list of objects"}
		}
	}
	if len(entries) == 0 || len(entries) > maxImportDays {
		return nil, fields.ValidationError{"days": fmt.Sprintf("send 1-%d days", maxImportDays)}
	}
	loc := s.location(ctx, userID)
	local := now.In(loc)
	tomorrow := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, time.UTC)
	res := &ImportResult{Days: []string{}, Saved: map[string]int{}, Ignored: []string{}, Problems: map[string]string{}, HabitsComplete: []string{}}
	ignored := map[string]bool{}

	type row struct {
		day    time.Time
		values map[string]float64
	}
	var rows []row
	for _, e := range entries {
		var dateRaw string
		if raw, ok := e["date"]; ok {
			if err := json.Unmarshal(raw, &dateRaw); err != nil {
				res.Problems["date"] = "must be text like 2026-12-14, \"today\" or \"yesterday\""
				continue
			}
		}
		day, err := parseDay(dateRaw, loc, now)
		if err != nil {
			res.Problems["date"] = err.Error()
			continue
		}
		if day.After(tomorrow) || day.Before(tomorrow.AddDate(0, 0, -maxImportDays)) {
			res.Problems["date"] = "must be within the last year"
			continue
		}
		r := row{day: day, values: map[string]float64{}}
		for k, raw := range e {
			if k == "date" {
				continue
			}
			m, ok := metric(k)
			if !ok {
				if !ignored[k] {
					ignored[k] = true
					res.Ignored = append(res.Ignored, k)
				}
				continue
			}
			v, err := number(raw, k)
			if errors.Is(err, errEmpty) {
				continue
			}
			if err != nil {
				res.Problems[k] = err.Error()
				continue
			}
			if v < 0 || v > m.Max || math.IsNaN(v) {
				res.Problems[k] = fmt.Sprintf("%g is out of range (0-%g %s)", v, m.Max, m.Unit)
				continue
			}
			if m.Int {
				v = math.Round(v)
			}
			r.values[k] = v
		}
		if len(r.values) > 0 {
			rows = append(rows, r)
		}
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, r := range rows {
			assign := map[string]any{"updated_at": gorm.Expr("now()")}
			record := map[string]any{"user_id": userID, "day": r.day.Format(time.DateOnly), "updated_at": gorm.Expr("now()")}
			for k, v := range r.values {
				record[k] = v
				assign[k] = v
				res.Saved[k]++
			}
			if err := tx.Table("health_daily").Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}, {Name: "day"}},
				DoUpdates: clause.Assignments(assign),
			}).Create(record).Error; err != nil {
				return err
			}
			res.Days = append(res.Days, r.day.Format(time.DateOnly))
		}
		done, err := completeHabits(ctx, tx, userID, res.Days)
		res.HabitsComplete = done
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// completeHabits logs linked habits whose health number reached the target on those days. It
// never removes a log: a day the user marked by hand stays marked.
func completeHabits(ctx context.Context, tx *gorm.DB, userID uuid.UUID, days []string) ([]string, error) {
	done := []string{}
	if len(days) == 0 {
		return done, nil
	}
	var habits []struct {
		ID           uuid.UUID
		Name         string
		HealthMetric string
		HealthTarget float64
		CreatedAt    time.Time
	}
	if err := tx.WithContext(ctx).Raw(`SELECT id, name, health_metric, health_target, created_at FROM habits
		WHERE user_id = ? AND health_metric IS NOT NULL AND archived_at IS NULL`, userID).Scan(&habits).Error; err != nil {
		return nil, err
	}
	if len(habits) == 0 {
		return done, nil
	}
	var rows []Day
	if err := tx.WithContext(ctx).Where("user_id = ? AND day IN ?", userID, days).Find(&rows).Error; err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, h := range habits {
		for i := range rows {
			v := rows[i].get(h.HealthMetric)
			if v == nil || *v < h.HealthTarget {
				continue
			}
			res := tx.WithContext(ctx).Exec(`INSERT INTO habit_logs (habit_id, user_id, day, note) VALUES (?, ?, ?, 'From Apple Health')
				ON CONFLICT DO NOTHING`, h.ID, userID, rows[i].Day.Format(time.DateOnly))
			if res.Error != nil {
				return nil, res.Error
			}
			if res.RowsAffected > 0 && !seen[h.Name] {
				seen[h.Name] = true
				done = append(done, h.Name)
			}
		}
	}
	return done, nil
}

// --- reading ---

type Summary struct {
	Goals      Goals      `json:"goals"`
	Metrics    []Metric   `json:"metrics"`
	Today      *Day       `json:"today"`
	Days       []Day      `json:"days"` // oldest first, one per day (empty days have no values)
	Averages   Day        `json:"averages"`
	StepStreak int        `json:"step_streak"` // days in a row (to yesterday or today) at the step goal
	LastImport *time.Time `json:"last_import"`
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID, days int, now time.Time) (*Summary, error) {
	loc := s.location(ctx, userID)
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -(days - 1))
	goals, err := s.Goals(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &Summary{Goals: goals, Metrics: Metrics, Days: []Day{}}
	var rows []Day
	if err := s.db.WithContext(ctx).Where("user_id = ? AND day BETWEEN ? AND ?", userID, start.Format(time.DateOnly), today.Format(time.DateOnly)).
		Order("day").Find(&rows).Error; err != nil {
		return nil, err
	}
	byDay := map[string]Day{}
	for _, r := range rows {
		byDay[r.Day.Format(time.DateOnly)] = r
	}
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		r, ok := byDay[d.Format(time.DateOnly)]
		if !ok {
			r = Day{Day: fields.Date{Time: d}}
		}
		out.Days = append(out.Days, r)
	}
	if t, ok := byDay[today.Format(time.DateOnly)]; ok {
		out.Today = &t
	}
	// Averages over days with a value (last 7 days).
	avg := Day{}
	for _, m := range Metrics {
		var sum float64
		var n int
		for i := max(0, len(out.Days)-7); i < len(out.Days); i++ {
			if v := out.Days[i].get(m.Key); v != nil {
				sum += *v
				n++
			}
		}
		if n > 0 {
			v := math.Round(sum/float64(n)*10) / 10
			*avg.ptr(m.Key) = &v
		}
	}
	out.Averages = avg
	// Streak: today counts if already reached; otherwise it starts from yesterday.
	var stepsByDay []struct {
		Day   time.Time
		Steps float64
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT day, steps FROM health_daily WHERE user_id = ? AND steps IS NOT NULL AND day <= ? ORDER BY day DESC LIMIT 400`,
		userID, today.Format(time.DateOnly)).Scan(&stepsByDay).Error; err != nil {
		return nil, err
	}
	expect := today
	for i, r := range stepsByDay {
		d := time.Date(r.Day.Year(), r.Day.Month(), r.Day.Day(), 0, 0, 0, 0, time.UTC)
		if i == 0 && d.Equal(today) && r.Steps < goals.Steps {
			expect = today.AddDate(0, 0, -1)
			continue
		}
		if !d.Equal(expect) || r.Steps < goals.Steps {
			break
		}
		out.StepStreak++
		expect = expect.AddDate(0, 0, -1)
	}
	var last *time.Time
	s.db.WithContext(ctx).Raw(`SELECT max(updated_at) FROM health_daily WHERE user_id = ?`, userID).Scan(&last)
	out.LastImport = last
	return out, nil
}

func (d *Day) ptr(key string) **float64 {
	switch key {
	case "steps":
		return &d.Steps
	case "distance_km":
		return &d.DistanceKm
	case "active_kcal":
		return &d.ActiveKcal
	case "exercise_min":
		return &d.ExerciseMin
	case "stand_hours":
		return &d.StandHours
	case "flights":
		return &d.Flights
	case "sleep_hours":
		return &d.SleepHours
	case "resting_hr":
		return &d.RestingHr
	default:
		return &d.WeightKg
	}
}

func (s *Service) Goals(ctx context.Context, userID uuid.UUID) (Goals, error) {
	g := DefaultGoals
	var raw string
	if err := s.db.WithContext(ctx).Raw(`SELECT health_goals::text FROM user_profiles WHERE user_id = ?`, userID).Scan(&raw).Error; err != nil {
		return g, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &g) // missing keys keep their defaults
	}
	return g, nil
}

func (s *Service) SetGoals(ctx context.Context, userID uuid.UUID, g Goals) (Goals, error) {
	errs := fields.ValidationError{}
	check := func(key string, v, lo, hi float64) {
		if v < lo || v > hi {
			errs[key] = fmt.Sprintf("must be between %g and %g", lo, hi)
		}
	}
	check("steps", g.Steps, 100, 100_000)
	check("active_kcal", g.ActiveKcal, 10, 5000)
	check("exercise_min", g.ExerciseMin, 1, 600)
	check("stand_hours", g.StandHours, 1, 24)
	check("sleep_hours", g.SleepHours, 1, 16)
	if len(errs) > 0 {
		return g, errs
	}
	raw, _ := json.Marshal(g)
	err := s.db.WithContext(ctx).Exec(`UPDATE user_profiles SET health_goals = ? WHERE user_id = ?`, string(raw), userID).Error
	return g, err
}
