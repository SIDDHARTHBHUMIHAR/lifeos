// Package insights connects the modules (SOP Phase 8, advanced analytics): daily series of
// tasks, habits, coding, spending and notes in the user's timezone, from which it derives
// weekday patterns, correlations between areas, a 12-month timeline and goal forecasts.
// Everything is computed from the user's own data; no AI is involved.
package insights

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/modules/finance"
	"github.com/siddharth/lifeos/backend/internal/modules/goals"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	minDays       = 14  // fewer days of data: no correlations
	minActiveDays = 5   // a series needs this many non-zero days to be compared
	minCorrelate  = 0.3 // |r| below this isn't worth showing
)

type Service struct {
	db    *gorm.DB
	goals *goals.Service
}

func NewService(db *gorm.DB, g *goals.Service) *Service { return &Service{db: db, goals: g} }

// Metric keys; also the order the UI shows them in.
const (
	Tasks    = "tasks_done"
	Habits   = "habit_rate"
	Coding   = "coding"
	Spending = "spending"
	Notes    = "notes"
	Steps    = "steps"
)

type Series struct {
	Key    string     `json:"key"`
	Label  string     `json:"label"`
	Unit   string     `json:"unit"`
	Values []*float64 `json:"values"` // one per day; null when the metric doesn't apply that day
	Total  float64    `json:"total"`
	Mean   float64    `json:"mean"`
}

type Correlation struct {
	A, B      string    `json:"-"`
	Pair      [2]string `json:"pair"`
	R         float64   `json:"r"`
	Days      int       `json:"days"`
	Strength  string    `json:"strength"` // moderate | strong
	Direction string    `json:"direction"`
	// Comparison makes r concrete: mean of B on A's active days vs its other days.
	WithA    float64 `json:"with_a"`
	WithoutA float64 `json:"without_a"`
	Summary  string  `json:"summary"`
}

type Month struct {
	Month        string   `json:"month"` // YYYY-MM
	TasksDone    int      `json:"tasks_done"`
	HabitRate    *float64 `json:"habit_rate"`
	CodingDays   int      `json:"coding_days"`
	Spent        float64  `json:"spent"`
	Income       float64  `json:"income"`
	NotesWritten int      `json:"notes"`
}

type GoalForecast struct {
	ID            uuid.UUID `json:"id"`
	Title         string    `json:"title"`
	Ratio         float64   `json:"ratio"`
	ExpectedRatio *float64  `json:"expected_ratio,omitempty"` // where you'd be on a straight line to the deadline
	TargetDate    *string   `json:"target_date,omitempty"`
	ProjectedDate *string   `json:"projected_date,omitempty"` // at your pace so far
	NeededPerWeek *float64  `json:"needed_per_week,omitempty"`
	Unit          string    `json:"unit,omitempty"`
	Status        string    `json:"status"` // done | on_track | at_risk | behind | no_deadline | not_started
	Summary       string    `json:"summary"`
}

type Report struct {
	From         string                 `json:"from"`
	To           string                 `json:"to"`
	Days         []string               `json:"days"`
	ActiveDays   int                    `json:"active_days"` // days with any recorded activity
	EnoughData   bool                   `json:"enough_data"`
	Currency     string                 `json:"currency"`
	Series       []Series               `json:"series"`
	Weekdays     map[string][7]*float64 `json:"weekdays"` // Monday-first means per metric
	Correlations []Correlation          `json:"correlations"`
	Months       []Month                `json:"months"`
	Goals        []GoalForecast         `json:"goals"`
}

type profile struct {
	Timezone, Currency string
	CreatedAt          time.Time
}

// Build computes the report for the `days` days ending today in the user's timezone.
func (s *Service) Build(ctx context.Context, userID uuid.UUID, days int, now time.Time) (*Report, error) {
	var p profile
	if err := s.db.WithContext(ctx).Raw(`SELECT coalesce(pr.timezone, 'UTC') AS timezone, coalesce(pr.currency, 'INR') AS currency, u.created_at
		FROM users u LEFT JOIN user_profiles pr ON pr.user_id = u.id WHERE u.id = ?`, userID).Scan(&p).Error; err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -(days - 1))
	rep := &Report{From: start.Format(time.DateOnly), To: today.Format(time.DateOnly), Currency: p.Currency,
		Weekdays: map[string][7]*float64{}, Correlations: []Correlation{}}
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		rep.Days = append(rep.Days, d.Format(time.DateOnly))
	}
	idx := func(day time.Time) int { return int(day.Sub(start).Hours() / 24) }

	q := s.db.WithContext(ctx)
	from, to, tz := rep.From, rep.To, loc.String()
	type dayCount struct {
		Day   time.Time
		Value float64
	}
	fill := func(rows []dayCount) []*float64 {
		out := make([]*float64, days)
		for i := range out {
			out[i] = new(float64)
		}
		for _, r := range rows {
			if i := idx(r.Day); i >= 0 && i < days {
				*out[i] += r.Value
			}
		}
		return out
	}
	var rows []dayCount
	if err := q.Raw(`SELECT (completed_at AT TIME ZONE ?)::date AS day, count(*) AS value FROM tasks
		WHERE user_id = ? AND completed_at IS NOT NULL AND (completed_at AT TIME ZONE ?)::date BETWEEN ? AND ? GROUP BY 1`,
		tz, userID, tz, from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}
	tasks := fill(rows)
	rows = nil
	// Coding: GitHub's contribution calendar plus LeetCode submissions (UTC days, like the
	// developer dashboard).
	if err := q.Raw(`SELECT day, sum(github_contributions + leetcode_submissions) AS value FROM developer_daily_stats
		WHERE user_id = ? AND day BETWEEN ? AND ? GROUP BY 1`, userID, from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}
	coding := fill(rows)
	rows = nil
	var spentRows []struct {
		Day   time.Time
		Minor int64
	}
	if err := q.Raw(`SELECT occurred_on AS day, sum(amount_minor) AS minor FROM transactions
		WHERE user_id = ? AND kind = 'expense' AND occurred_on BETWEEN ? AND ? GROUP BY 1`, userID, from, to).Scan(&spentRows).Error; err != nil {
		return nil, err
	}
	for _, r := range spentRows {
		rows = append(rows, dayCount{r.Day, finance.FromMinor(r.Minor, p.Currency)})
	}
	spending := fill(rows)
	rows = nil
	if err := q.Raw(`SELECT (created_at AT TIME ZONE ?)::date AS day, count(*) AS value FROM notes
		WHERE user_id = ? AND NOT ('weekly-report' = ANY (tags)) AND (created_at AT TIME ZONE ?)::date BETWEEN ? AND ? GROUP BY 1`,
		tz, userID, tz, from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}
	notes := fill(rows)
	// Steps from Apple Health: only days that were imported have a value.
	var stepRows []dayCount
	if err := q.Raw(`SELECT day, steps AS value FROM health_daily WHERE user_id = ? AND steps IS NOT NULL AND day BETWEEN ? AND ?`,
		userID, from, to).Scan(&stepRows).Error; err != nil {
		return nil, err
	}
	steps := make([]*float64, days)
	for _, r := range stepRows {
		if i := idx(r.Day); i >= 0 && i < days {
			v := r.Value
			steps[i] = &v
		}
	}
	habits, err := s.habitRates(ctx, userID, start, today, loc)
	if err != nil {
		return nil, err
	}

	rep.Series = []Series{
		series(Tasks, "Tasks completed", "count", tasks),
		series(Habits, "Habit completion", "ratio", habits),
		series(Coding, "Coding activity", "count", coding),
		series(Spending, "Spending", "money", spending),
		series(Notes, "Notes written", "count", notes),
	}
	if len(stepRows) > 0 {
		rep.Series = append(rep.Series, series(Steps, "Steps", "count", steps))
	}
	byKey := map[string][]*float64{}
	for _, s := range rep.Series {
		byKey[s.Key] = s.Values
	}

	// Active days: anything recorded at all (habit days count when something was done).
	for i := range rep.Days {
		if *tasks[i] > 0 || *coding[i] > 0 || *spending[i] > 0 || *notes[i] > 0 || (habits[i] != nil && *habits[i] > 0) {
			rep.ActiveDays++
		}
	}
	rep.EnoughData = rep.ActiveDays >= minDays

	for _, s := range rep.Series {
		rep.Weekdays[s.Key] = weekdayMeans(start, s.Values)
	}
	if rep.EnoughData {
		rep.Correlations = correlations(byKey, p.Currency)
	}
	if rep.Months, err = s.months(ctx, userID, today, loc, p.Currency); err != nil {
		return nil, err
	}
	if rep.Goals, err = s.forecasts(ctx, userID, today); err != nil {
		return nil, err
	}
	return rep, nil
}

func series(key, label, unit string, values []*float64) Series {
	s := Series{Key: key, Label: label, Unit: unit, Values: values}
	n := 0
	for _, v := range values {
		if v != nil {
			s.Total += *v
			n++
		}
	}
	if n > 0 {
		s.Mean = round(s.Total/float64(n), 3)
	}
	s.Total = round(s.Total, 2)
	return s
}

// habitRates is, per day, the share of habits scheduled that day which were done. Weekly
// habits (n times a week, any day) have no daily schedule and are left out.
func (s *Service) habitRates(ctx context.Context, userID uuid.UUID, start, end time.Time, loc *time.Location) ([]*float64, error) {
	var hs []struct {
		ID         uuid.UUID
		Schedule   string
		Weekdays   fields.Ints `gorm:"type:smallint[]"`
		CreatedAt  time.Time
		ArchivedAt *time.Time
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT id, schedule, weekdays, created_at, archived_at FROM habits
		WHERE user_id = ? AND schedule <> 'weekly'`, userID).Scan(&hs).Error; err != nil {
		return nil, err
	}
	var logs []struct {
		HabitID uuid.UUID
		Day     time.Time
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT habit_id, day FROM habit_logs WHERE user_id = ? AND day BETWEEN ? AND ?`,
		userID, start.Format(time.DateOnly), end.Format(time.DateOnly)).Scan(&logs).Error; err != nil {
		return nil, err
	}
	done := map[string]bool{}
	for _, l := range logs {
		done[l.HabitID.String()+l.Day.Format(time.DateOnly)] = true
	}
	localDay := func(t time.Time) time.Time {
		l := t.In(loc)
		return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	}
	var out []*float64
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		scheduled, completed := 0, 0
		for _, h := range hs {
			if localDay(h.CreatedAt).After(d) || (h.ArchivedAt != nil && !localDay(*h.ArchivedAt).After(d)) {
				continue
			}
			if h.Schedule == "weekdays" && !slices.Contains(h.Weekdays, int(d.Weekday())) {
				continue
			}
			scheduled++
			if done[h.ID.String()+d.Format(time.DateOnly)] {
				completed++
			}
		}
		if scheduled == 0 {
			out = append(out, nil)
			continue
		}
		v := round(float64(completed)/float64(scheduled), 3)
		out = append(out, &v)
	}
	return out, nil
}

// weekdayMeans averages a series by weekday, Monday first.
func weekdayMeans(start time.Time, values []*float64) [7]*float64 {
	var sum [7]float64
	var n [7]int
	for i, v := range values {
		if v == nil {
			continue
		}
		wd := (int(start.AddDate(0, 0, i).Weekday()) + 6) % 7
		sum[wd] += *v
		n[wd]++
	}
	var out [7]*float64
	for i := range out {
		if n[i] > 0 {
			m := round(sum[i]/float64(n[i]), 3)
			out[i] = &m
		}
	}
	return out
}

// correlations returns the noteworthy Pearson correlations between pairs of series, over the
// days where both have a value, strongest first.
func correlations(byKey map[string][]*float64, currency string) []Correlation {
	keys := []string{Coding, Steps, Habits, Tasks, Spending, Notes}
	out := []Correlation{}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			a, b := keys[i], keys[j]
			var xs, ys []float64
			for k := range min(len(byKey[a]), len(byKey[b])) {
				if byKey[a][k] != nil && byKey[b][k] != nil {
					xs = append(xs, *byKey[a][k])
					ys = append(ys, *byKey[b][k])
				}
			}
			if len(xs) < minDays || nonZero(xs) < minActiveDays || nonZero(ys) < minActiveDays {
				continue
			}
			r, ok := pearson(xs, ys)
			if !ok || math.Abs(r) < minCorrelate {
				continue
			}
			c := Correlation{A: a, B: b, Pair: [2]string{a, b}, R: round(r, 2), Days: len(xs), Strength: "moderate", Direction: "together"}
			if math.Abs(r) >= 0.5 {
				c.Strength = "strong"
			}
			if r < 0 {
				c.Direction = "opposite"
			}
			// Compare B on days A happened vs didn't (habits: days with at least half done; steps:
			// days above the user's median, since everyone walks a little every day).
			threshold := 0.0
			switch a {
			case Habits:
				threshold = 0.5
			case Steps:
				threshold = median(xs)
			}
			var with, without []float64
			for k := range xs {
				if (a == Habits && xs[k] >= threshold) || (a != Habits && xs[k] > threshold) {
					with = append(with, ys[k])
				} else {
					without = append(without, ys[k])
				}
			}
			c.WithA, c.WithoutA = round(mean(with), 2), round(mean(without), 2)
			c.Summary = summarize(a, b, currency, c)
			if a == Steps {
				c.Summary = strings.Replace(c.Summary, dayPhrase[Steps], "days you walk more than "+humanNumber(threshold)+" steps", 1)
			}
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(x, y Correlation) int {
		return int(math.Copysign(1, math.Abs(y.R)-math.Abs(x.R)))
	})
	return out
}

var dayPhrase = map[string]string{
	Coding:   "days you code",
	Habits:   "days you keep most of your habits",
	Tasks:    "days you complete tasks",
	Spending: "days you spend money",
	Notes:    "days you write notes",
	Steps:    "days you walk more",
}

// verbs say what "more" or "less" of each metric means, in the user's words.
var verbs = map[string][2]string{
	Tasks:    {"complete more tasks", "complete fewer tasks"},
	Habits:   {"keep more of your habits", "keep fewer of your habits"},
	Coding:   {"code more", "code less"},
	Spending: {"spend more", "spend less"},
	Notes:    {"write more notes", "write fewer notes"},
	Steps:    {"walk more", "walk less"},
}

func summarize(a, b, currency string, c Correlation) string {
	format := func(v float64) string {
		switch b {
		case Habits:
			return fmt.Sprintf("%.0f%% of them", v*100)
		case Spending:
			return currency + " " + humanNumber(v)
		default:
			return humanNumber(v)
		}
	}
	verb := verbs[b][0]
	if c.WithA < c.WithoutA {
		verb = verbs[b][1]
	}
	return fmt.Sprintf("On %s, you %s: %s on average, vs %s on other days (r = %.2f, %d days).",
		dayPhrase[a], verb, format(c.WithA), format(c.WithoutA), c.R, c.Days)
}

// humanNumber prints 8166.7 as "8,167" and 1.25 as "1.3".
func humanNumber(v float64) string {
	if math.Abs(v) >= 100 {
		s := fmt.Sprintf("%.0f", v)
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")
		var b strings.Builder
		for i, ch := range s {
			if i > 0 && (len(s)-i)%3 == 0 {
				b.WriteByte(',')
			}
			b.WriteRune(ch)
		}
		if neg {
			return "-" + b.String()
		}
		return b.String()
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}

func (s *Service) months(ctx context.Context, userID uuid.UUID, today time.Time, loc *time.Location, currency string) ([]Month, error) {
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -11, 0)
	out := make([]Month, 12)
	pos := map[string]int{}
	for i := range out {
		m := first.AddDate(0, i, 0).Format("2006-01")
		out[i].Month, pos[m] = m, i
	}
	q := s.db.WithContext(ctx)
	tz, from := loc.String(), first.Format(time.DateOnly)
	var counts []struct {
		Month string
		N     int
	}
	scan := func(sql string, args []any, apply func(i, n int)) error {
		counts = nil
		if err := q.Raw(sql, args...).Scan(&counts).Error; err != nil {
			return err
		}
		for _, c := range counts {
			if i, ok := pos[c.Month]; ok {
				apply(i, c.N)
			}
		}
		return nil
	}
	if err := scan(`SELECT to_char(completed_at AT TIME ZONE ?, 'YYYY-MM') AS month, count(*) AS n FROM tasks
		WHERE user_id = ? AND completed_at IS NOT NULL AND (completed_at AT TIME ZONE ?)::date >= ? GROUP BY 1`,
		[]any{tz, userID, tz, from}, func(i, n int) { out[i].TasksDone = n }); err != nil {
		return nil, err
	}
	if err := scan(`SELECT to_char(day, 'YYYY-MM') AS month, count(*) AS n FROM developer_daily_stats
		WHERE user_id = ? AND day >= ? AND github_contributions + leetcode_submissions > 0 GROUP BY 1`,
		[]any{userID, from}, func(i, n int) { out[i].CodingDays = n }); err != nil {
		return nil, err
	}
	if err := scan(`SELECT to_char(created_at AT TIME ZONE ?, 'YYYY-MM') AS month, count(*) AS n FROM notes
		WHERE user_id = ? AND NOT ('weekly-report' = ANY (tags)) AND (created_at AT TIME ZONE ?)::date >= ? GROUP BY 1`,
		[]any{tz, userID, tz, from}, func(i, n int) { out[i].NotesWritten = n }); err != nil {
		return nil, err
	}
	var money []struct {
		Month           string
		Spent, Received int64
	}
	if err := q.Raw(`SELECT to_char(occurred_on, 'YYYY-MM') AS month,
		coalesce(sum(amount_minor) FILTER (WHERE kind = 'expense'), 0) AS spent,
		coalesce(sum(amount_minor) FILTER (WHERE kind = 'income'), 0) AS received
		FROM transactions WHERE user_id = ? AND occurred_on >= ? GROUP BY 1`, userID, from).Scan(&money).Error; err != nil {
		return nil, err
	}
	for _, m := range money {
		if i, ok := pos[m.Month]; ok {
			out[i].Spent, out[i].Income = finance.FromMinor(m.Spent, currency), finance.FromMinor(m.Received, currency)
		}
	}
	// Habit completion per month: the daily rates averaged over days that had scheduled habits.
	rates, err := s.habitRates(ctx, userID, first, today, loc)
	if err != nil {
		return nil, err
	}
	var sum [12]float64
	var n [12]int
	for k, v := range rates {
		if v == nil {
			continue
		}
		if i, ok := pos[first.AddDate(0, 0, k).Format("2006-01")]; ok {
			sum[i] += *v
			n[i]++
		}
	}
	for i := range out {
		if n[i] > 0 {
			r := round(sum[i]/float64(n[i]), 3)
			out[i].HabitRate = &r
		}
	}
	return out, nil
}

// forecasts compares each active goal's progress with a straight line from its start to its
// deadline, and projects when it would finish at the pace so far.
func (s *Service) forecasts(ctx context.Context, userID uuid.UUID, today time.Time) ([]GoalForecast, error) {
	list, err := s.goals.List(ctx, userID, goals.StatusActive)
	if err != nil {
		return nil, err
	}
	out := []GoalForecast{}
	for _, g := range list {
		if g.Progress == nil {
			continue
		}
		pr := g.Progress
		f := GoalForecast{ID: g.ID, Title: g.Title, Ratio: round(pr.Ratio, 3)}
		if g.Unit != nil {
			f.Unit = *g.Unit
		}
		start := time.Date(g.CreatedAt.Year(), g.CreatedAt.Month(), g.CreatedAt.Day(), 0, 0, 0, 0, time.UTC)
		if pr.From != "" {
			if t, err := time.Parse(time.DateOnly, pr.From); err == nil {
				start = t
			}
		} else if g.StartDate != nil {
			start = g.StartDate.Time
		}
		var deadline *time.Time
		if pr.To != "" {
			if t, err := time.Parse(time.DateOnly, pr.To); err == nil {
				deadline = &t
			}
		} else if g.TargetDate != nil {
			deadline = &g.TargetDate.Time
		}
		elapsed := today.Sub(start).Hours()/24 + 1
		switch {
		case pr.Ratio >= 1:
			f.Status, f.Summary = "done", "Target reached."
		case deadline == nil:
			f.Status, f.Summary = "no_deadline", "No deadline set, so there's nothing to forecast."
		default:
			d := deadline.Format(time.DateOnly)
			f.TargetDate = &d
			total := deadline.Sub(start).Hours()/24 + 1
			expected := math.Min(1, math.Max(0, elapsed/total))
			f.ExpectedRatio = ptr(round(expected, 3))
			if pr.Ratio > 0 && elapsed > 0 {
				finish := start.AddDate(0, 0, int(math.Ceil(elapsed/pr.Ratio))-1)
				p := finish.Format(time.DateOnly)
				f.ProjectedDate = &p
			}
			weeksLeft := (deadline.Sub(today).Hours()/24 + 1) / 7
			if weeksLeft > 0 && pr.Target > 0 {
				f.NeededPerWeek = ptr(round((pr.Target-pr.Value)/weeksLeft, 2))
			}
			switch {
			case pr.Ratio == 0 && expected < 0.1:
				f.Status = "not_started"
			case pr.Ratio >= expected-0.05:
				f.Status = "on_track"
			case pr.Ratio >= expected*0.75:
				f.Status = "at_risk"
			default:
				f.Status = "behind"
			}
			f.Summary = forecastSummary(f, today, *deadline)
		}
		out = append(out, f)
	}
	return out, nil
}

func forecastSummary(f GoalForecast, today, deadline time.Time) string {
	if deadline.Before(today) {
		return fmt.Sprintf("The deadline (%s) has passed at %.0f%%.", deadline.Format("2 Jan"), f.Ratio*100)
	}
	pace := ""
	if f.NeededPerWeek != nil && *f.NeededPerWeek > 0 {
		unit := f.Unit
		if unit == "" {
			unit = "per week"
		} else {
			unit += " a week"
		}
		pace = fmt.Sprintf(" To finish on time you need about %s %s.", humanNumber(*f.NeededPerWeek), unit)
	}
	switch f.Status {
	case "not_started":
		return "Not started yet." + pace
	case "on_track":
		return fmt.Sprintf("On track: %.0f%% done, about where you should be by now.", f.Ratio*100) + pace
	}
	when := "you haven't made progress yet"
	if f.ProjectedDate != nil {
		if p, err := time.Parse(time.DateOnly, *f.ProjectedDate); err == nil {
			when = "at this pace you'd finish around " + p.Format("2 Jan 2006")
		}
	}
	return fmt.Sprintf("%.0f%% done but %.0f%% of the time has passed; %s (deadline %s).",
		f.Ratio*100, *f.ExpectedRatio*100, when, deadline.Format("2 Jan")) + pace
}

// --- math ---

func pearson(xs, ys []float64) (float64, bool) {
	mx, my := mean(xs), mean(ys)
	var sxy, sxx, syy float64
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return 0, false
	}
	return sxy / math.Sqrt(sxx*syy), true
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func nonZero(v []float64) int {
	n := 0
	for _, x := range v {
		if x != 0 {
			n++
		}
	}
	return n
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func ptr[T any](v T) *T { return &v }

func median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	if n := len(s); n%2 == 1 {
		return s[n/2]
	} else if n > 0 {
		return (s[n/2-1] + s[n/2]) / 2
	}
	return 0
}
