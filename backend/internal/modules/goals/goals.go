// Package goals tracks personal goals with milestones, numeric targets or coding targets that
// are measured automatically from developer activity (SOP §6.4, §6.2 "personal coding goals").
package goals

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	KindMilestone = "milestone"
	KindNumeric   = "numeric"
	KindCoding    = "coding"

	StatusActive    = "active"
	StatusAchieved  = "achieved"
	StatusAbandoned = "abandoned"
)

var (
	ErrNotFound = errors.New("not found")

	validColors  = map[string]bool{"blue": true, "orange": true, "aqua": true, "yellow": true, "magenta": true, "green": true, "violet": true, "red": true}
	validMetrics = map[string]bool{"commits": true, "problems_solved": true, "active_days": true, "github_contributions": true}
	validPeriods = map[string]bool{"week": true, "month": true, "custom": true}
)

type Goal struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID       uuid.UUID    `gorm:"type:uuid" json:"-"`
	Title        string       `json:"title"`
	Description  *string      `json:"description"`
	Kind         string       `json:"kind"`
	Color        string       `json:"color"`
	TargetValue  *float64     `json:"target_value"`
	CurrentValue float64      `json:"current_value"`
	Unit         *string      `json:"unit"`
	Metric       *string      `json:"metric"`
	Period       *string      `json:"period"`
	StartDate    *fields.Date `gorm:"type:date" json:"start_date"`
	TargetDate   *fields.Date `gorm:"type:date" json:"target_date"`
	Status       string       `json:"status"`
	AchievedAt   *time.Time   `json:"achieved_at"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`

	Milestones []Milestone `gorm:"foreignKey:GoalID" json:"milestones"`
	Progress   *Progress   `gorm:"-" json:"progress"`
}

type Milestone struct {
	ID          uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	GoalID      uuid.UUID    `gorm:"type:uuid" json:"goal_id"`
	UserID      uuid.UUID    `gorm:"type:uuid" json:"-"`
	Title       string       `json:"title"`
	DueDate     *fields.Date `gorm:"type:date" json:"due_date"`
	Position    int          `json:"position"`
	CompletedAt *time.Time   `json:"completed_at"`
	CreatedAt   time.Time    `json:"created_at"`
}

// Progress is computed on read; coding goals are measured from developer_daily_stats.
type Progress struct {
	Value    float64 `json:"value"`
	Target   float64 `json:"target"`
	Ratio    float64 `json:"ratio"` // 0..1
	From     string  `json:"from,omitempty"`
	To       string  `json:"to,omitempty"`
	DaysLeft *int    `json:"days_left,omitempty"`
}

type Input struct {
	Title        fields.Optional[string]      `json:"title"`
	Description  fields.Optional[string]      `json:"description"`
	Kind         fields.Optional[string]      `json:"kind"`
	Color        fields.Optional[string]      `json:"color"`
	TargetValue  fields.Optional[float64]     `json:"target_value"`
	CurrentValue fields.Optional[float64]     `json:"current_value"`
	Unit         fields.Optional[string]      `json:"unit"`
	Metric       fields.Optional[string]      `json:"metric"`
	Period       fields.Optional[string]      `json:"period"`
	StartDate    fields.Optional[fields.Date] `json:"start_date"`
	TargetDate   fields.Optional[fields.Date] `json:"target_date"`
	Status       fields.Optional[string]      `json:"status"`
}

func (in Input) apply(g *Goal) {
	str := func(o fields.Optional[string], dst **string) {
		if o.Set {
			*dst = nil
			if o.Value != nil && strings.TrimSpace(*o.Value) != "" {
				v := strings.TrimSpace(*o.Value)
				*dst = &v
			}
		}
	}
	if in.Title.Set {
		g.Title = ""
		if in.Title.Value != nil {
			g.Title = strings.TrimSpace(*in.Title.Value)
		}
	}
	str(in.Description, &g.Description)
	str(in.Unit, &g.Unit)
	str(in.Metric, &g.Metric)
	str(in.Period, &g.Period)
	if in.Kind.Set && in.Kind.Value != nil {
		g.Kind = *in.Kind.Value
	}
	if in.Color.Set && in.Color.Value != nil {
		g.Color = *in.Color.Value
	}
	if in.TargetValue.Set {
		g.TargetValue = in.TargetValue.Value
	}
	if in.CurrentValue.Set && in.CurrentValue.Value != nil {
		g.CurrentValue = *in.CurrentValue.Value
	}
	if in.StartDate.Set {
		g.StartDate = in.StartDate.Value
	}
	if in.TargetDate.Set {
		g.TargetDate = in.TargetDate.Value
	}
	if in.Status.Set && in.Status.Value != nil {
		g.Status = *in.Status.Value
	}
}

func (g *Goal) validate() error {
	errs := fields.ValidationError{}
	if n := utf8.RuneCountInString(g.Title); n == 0 {
		errs["title"] = "is required"
	} else if n > 200 {
		errs["title"] = "must be at most 200 characters"
	}
	if !validColors[g.Color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
	switch g.Status {
	case StatusActive, StatusAchieved, StatusAbandoned:
	default:
		errs["status"] = "must be one of: active, achieved, abandoned"
	}
	if g.TargetValue != nil && *g.TargetValue <= 0 {
		errs["target_value"] = "must be greater than 0"
	}
	if g.CurrentValue < 0 {
		errs["current_value"] = "cannot be negative"
	}
	switch g.Kind {
	case KindMilestone:
		g.Metric, g.Period = nil, nil
	case KindNumeric:
		g.Metric, g.Period = nil, nil
		if g.TargetValue == nil {
			errs["target_value"] = "is required for numeric goals"
		}
	case KindCoding:
		if g.TargetValue == nil {
			errs["target_value"] = "is required for coding goals"
		}
		if g.Metric == nil || !validMetrics[*g.Metric] {
			errs["metric"] = "must be one of: commits, problems_solved, active_days, github_contributions"
		}
		if g.Period == nil || !validPeriods[*g.Period] {
			errs["period"] = "must be one of: week, month, custom"
		} else if *g.Period == "custom" && (g.StartDate == nil || g.TargetDate == nil) {
			errs["period"] = "custom periods need start_date and target_date"
		}
	default:
		errs["kind"] = "must be one of: milestone, numeric, coding"
	}
	if g.StartDate != nil && g.TargetDate != nil && g.TargetDate.Before(g.StartDate.Time) {
		errs["target_date"] = "must be on or after start_date"
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// codingWindow returns the inclusive date range a coding goal measures.
func codingWindow(g *Goal, today time.Time) (from, to time.Time) {
	switch *g.Period {
	case "week":
		from = today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		return from, from.AddDate(0, 0, 6)
	case "month":
		from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		return from, from.AddDate(0, 1, -1)
	default:
		return g.StartDate.Time, g.TargetDate.Time
	}
}

// --- service ---

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) today(ctx context.Context, userID uuid.UUID) time.Time {
	var tz string
	s.db.WithContext(ctx).Raw("SELECT timezone FROM user_profiles WHERE user_id = ?", userID).Scan(&tz)
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" {
		loc = time.UTC
	}
	y, m, d := time.Now().In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, status string) ([]Goal, error) {
	q := s.db.WithContext(ctx).Preload("Milestones", func(db *gorm.DB) *gorm.DB { return db.Order("position, created_at") }).
		Where("user_id = ?", userID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var out []Goal
	if err := q.Order("status = 'active' DESC, target_date NULLS LAST, created_at").Find(&out).Error; err != nil {
		return nil, err
	}
	today := s.today(ctx, userID)
	for i := range out {
		if err := s.fillProgress(ctx, &out[i], today); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*Goal, error) {
	var g Goal
	err := s.db.WithContext(ctx).Preload("Milestones", func(db *gorm.DB) *gorm.DB { return db.Order("position, created_at") }).
		Where("id = ? AND user_id = ?", id, userID).First(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, s.fillProgress(ctx, &g, s.today(ctx, userID))
}

func (s *Service) fillProgress(ctx context.Context, g *Goal, today time.Time) error {
	p := &Progress{}
	switch g.Kind {
	case KindMilestone:
		p.Target = float64(len(g.Milestones))
		for _, m := range g.Milestones {
			if m.CompletedAt != nil {
				p.Value++
			}
		}
	case KindNumeric:
		p.Value, p.Target = g.CurrentValue, *g.TargetValue
	case KindCoding:
		from, to := codingWindow(g, today)
		p.From, p.To, p.Target = from.Format(time.DateOnly), to.Format(time.DateOnly), *g.TargetValue
		expr := map[string]string{
			"commits":              "coalesce(sum(commits), 0)",
			"problems_solved":      "coalesce(sum(problems_solved), 0)",
			"github_contributions": "coalesce(sum(github_contributions), 0)",
			"active_days": "count(*) FILTER (WHERE commits + github_contributions + leetcode_submissions + " +
				"problems_solved + pull_requests_opened > 0)",
		}[*g.Metric]
		if err := s.db.WithContext(ctx).Raw("SELECT "+expr+" FROM developer_daily_stats WHERE user_id = ? AND day BETWEEN ? AND ?",
			g.UserID, from, to).Scan(&p.Value).Error; err != nil {
			return err
		}
		left := int(to.Sub(today).Hours()/24) + 1
		p.DaysLeft = &left
	}
	if g.Kind != KindCoding && g.TargetDate != nil {
		left := int(g.TargetDate.Sub(today).Hours() / 24)
		p.DaysLeft = &left
	}
	if p.Target > 0 {
		p.Ratio = min(1, p.Value/p.Target)
	}
	g.Progress = p
	return nil
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (*Goal, error) {
	g := &Goal{UserID: userID, Color: "blue", Status: StatusActive, Kind: KindMilestone}
	in.apply(g)
	if err := g.validate(); err != nil {
		return nil, err
	}
	setAchieved(g)
	if err := s.db.WithContext(ctx).Omit("Milestones", "Progress").Create(g).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, g.ID)
}

func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (*Goal, error) {
	g, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	in.apply(g)
	if err := g.validate(); err != nil {
		return nil, err
	}
	setAchieved(g)
	if err := s.db.WithContext(ctx).Omit("Milestones", "Progress").Save(g).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func setAchieved(g *Goal) {
	if g.Status == StatusAchieved && g.AchievedAt == nil {
		now := time.Now().UTC()
		g.AchievedAt = &now
	} else if g.Status != StatusAchieved {
		g.AchievedAt = nil
	}
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Goal{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// --- milestones ---

type MilestoneInput struct {
	Title     fields.Optional[string]      `json:"title"`
	DueDate   fields.Optional[fields.Date] `json:"due_date"`
	Completed fields.Optional[bool]        `json:"completed"`
	Position  fields.Optional[int]         `json:"position"`
}

func (s *Service) AddMilestone(ctx context.Context, userID, goalID uuid.UUID, in MilestoneInput) (*Goal, error) {
	g, err := s.Get(ctx, userID, goalID)
	if err != nil {
		return nil, err
	}
	m := &Milestone{GoalID: goalID, UserID: userID, Position: len(g.Milestones)}
	if err := applyMilestone(m, in); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, goalID)
}

func (s *Service) UpdateMilestone(ctx context.Context, userID, id uuid.UUID, in MilestoneInput) (*Goal, error) {
	var m Milestone
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := applyMilestone(&m, in); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Save(&m).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, m.GoalID)
}

func (s *Service) DeleteMilestone(ctx context.Context, userID, id uuid.UUID) (*Goal, error) {
	var m Milestone
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := s.db.WithContext(ctx).Delete(&m).Error; err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, m.GoalID)
}

func applyMilestone(m *Milestone, in MilestoneInput) error {
	if in.Title.Set {
		m.Title = ""
		if in.Title.Value != nil {
			m.Title = strings.TrimSpace(*in.Title.Value)
		}
	}
	if in.DueDate.Set {
		m.DueDate = in.DueDate.Value
	}
	if in.Position.Set && in.Position.Value != nil {
		m.Position = *in.Position.Value
	}
	if in.Completed.Set && in.Completed.Value != nil {
		if *in.Completed.Value && m.CompletedAt == nil {
			now := time.Now().UTC()
			m.CompletedAt = &now
		} else if !*in.Completed.Value {
			m.CompletedAt = nil
		}
	}
	if n := utf8.RuneCountInString(m.Title); n == 0 || n > 200 {
		return fields.ValidationError{"title": "is required (at most 200 characters)"}
	}
	return nil
}
