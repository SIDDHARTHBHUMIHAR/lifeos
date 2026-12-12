package finance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

type Service struct {
	db       *gorm.DB
	notifier notify.Notifier // optional: budget alerts
}

func NewService(db *gorm.DB, notifier notify.Notifier) *Service {
	return &Service{db: db, notifier: notifier}
}

// profile returns the user's timezone and currency.
func (s *Service) profile(ctx context.Context, userID uuid.UUID) (*time.Location, string) {
	var p struct{ Timezone, Currency string }
	s.db.WithContext(ctx).Raw("SELECT timezone, currency FROM user_profiles WHERE user_id = ?", userID).Scan(&p)
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil || p.Timezone == "" {
		loc = time.UTC
	}
	if p.Currency == "" {
		p.Currency = "INR"
	}
	return loc, p.Currency
}

// monthBounds returns the first and last day of the month containing d.
func monthBounds(d time.Time) (time.Time, time.Time) {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first, first.AddDate(0, 1, -1)
}

func (s *Service) localToday(ctx context.Context, userID uuid.UUID) time.Time {
	loc, _ := s.profile(ctx, userID)
	y, m, d := time.Now().In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// --- categories ---

// Categories lists the user's categories, creating the defaults on first use.
func (s *Service) Categories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	if err := s.ensureDefaults(ctx, userID); err != nil {
		return nil, err
	}
	var out []Category
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("kind DESC, archived_at NULLS FIRST, lower(name)").Find(&out).Error
	return out, err
}

func (s *Service) ensureDefaults(ctx context.Context, userID uuid.UUID) error {
	var n int64
	if err := s.db.WithContext(ctx).Model(&Category{}).Where("user_id = ?", userID).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	rows := make([]Category, len(defaultCategories))
	for i, c := range defaultCategories {
		rows[i] = Category{UserID: userID, Kind: c.kind, Name: c.name, Color: c.color}
	}
	// Concurrent first requests may race; the unique index makes the loser a no-op.
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

type CategoryInput struct {
	Kind     fields.Optional[string] `json:"kind"`
	Name     fields.Optional[string] `json:"name"`
	Color    fields.Optional[string] `json:"color"`
	Archived fields.Optional[bool]   `json:"archived"`
}

func (s *Service) SaveCategory(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in CategoryInput) (*Category, error) {
	c := &Category{UserID: userID, Color: "blue", Kind: KindExpense}
	if id != nil {
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *id, userID).First(c).Error; err != nil {
			return nil, notFound(err)
		}
		in.Kind = fields.Optional[string]{} // kind is fixed once created
	}
	if in.Kind.Set && in.Kind.Value != nil {
		c.Kind = *in.Kind.Value
	}
	if in.Name.Set && in.Name.Value != nil {
		c.Name = strings.TrimSpace(*in.Name.Value)
	}
	if in.Color.Set && in.Color.Value != nil {
		c.Color = *in.Color.Value
	}
	if in.Archived.Set && in.Archived.Value != nil {
		if *in.Archived.Value && c.ArchivedAt == nil {
			now := time.Now().UTC()
			c.ArchivedAt = &now
		} else if !*in.Archived.Value {
			c.ArchivedAt = nil
		}
	}
	errs := fields.ValidationError{}
	if c.Kind != KindIncome && c.Kind != KindExpense {
		errs["kind"] = "must be income or expense"
	}
	if n := utf8.RuneCountInString(c.Name); n == 0 || n > 50 {
		errs["name"] = "is required (at most 50 characters)"
	}
	if !validColors[c.Color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if err := duplicate(s.db.WithContext(ctx).Save(c).Error); err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteCategory removes it; its transactions become uncategorised.
func (s *Service) DeleteCategory(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Category{}))
}

// --- transactions ---

type TransactionFilter struct {
	Kind       string
	CategoryID *uuid.UUID
	From, To   *fields.Date
	Search     string
	Tag        string
	Page       int
	PageSize   int
}

func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f TransactionFilter) ([]Transaction, int64, error) {
	q := s.db.WithContext(ctx).Model(&Transaction{}).Where("user_id = ?", userID)
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.CategoryID != nil {
		q = q.Where("category_id = ?", *f.CategoryID)
	}
	if f.From != nil {
		q = q.Where("occurred_on >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("occurred_on <= ?", *f.To)
	}
	if f.Search != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Search) + "%"
		q = q.Where("(description ILIKE ? OR notes ILIKE ?)", pattern, pattern)
	}
	if f.Tag != "" {
		q = q.Where("? = ANY(tags)", strings.ToLower(f.Tag))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []Transaction
	err := q.Order("occurred_on DESC, created_at DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out).Error
	return out, total, err
}

func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID) (*Transaction, error) {
	var t Transaction
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&t).Error
	return &t, notFound(err)
}

func (s *Service) SaveTransaction(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in TransactionInput) (*Transaction, error) {
	t := &Transaction{UserID: userID, Kind: KindExpense, Tags: fields.Tags{}}
	if id != nil {
		existing, err := s.Transaction(ctx, userID, *id)
		if err != nil {
			return nil, err
		}
		t = existing
	} else {
		t.OccurredOn = fields.Date{Time: s.localToday(ctx, userID)}
		if err := s.ensureDefaults(ctx, userID); err != nil {
			return nil, err
		}
	}
	in.apply(t)
	errs := t.validate()
	if t.CategoryID != nil {
		var c Category
		err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *t.CategoryID, userID).First(&c).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			errs["category_id"] = "not found"
		case err != nil:
			return nil, err
		case c.Kind != t.Kind:
			errs["category_id"] = "is a " + c.Kind + " category"
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if err := s.db.WithContext(ctx).Save(t).Error; err != nil {
		return nil, err
	}
	if t.Kind == KindExpense {
		s.checkBudgets(ctx, userID, t.OccurredOn.Time)
	}
	return t, nil
}

func (s *Service) DeleteTransaction(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Transaction{}))
}

// --- budgets ---

// Budgets returns every budget with this month's spending.
func (s *Service) Budgets(ctx context.Context, userID uuid.UUID, month time.Time) ([]Budget, error) {
	var out []Budget
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("category_id NULLS FIRST").Find(&out).Error; err != nil {
		return nil, err
	}
	first, last := monthBounds(month)
	var spent []struct {
		CategoryID *uuid.UUID
		Total      int64
	}
	if err := s.db.WithContext(ctx).Raw(`
		SELECT category_id, sum(amount_minor) AS total FROM transactions
		WHERE user_id = ? AND kind = 'expense' AND occurred_on BETWEEN ? AND ?
		GROUP BY category_id`, userID, first, last).Scan(&spent).Error; err != nil {
		return nil, err
	}
	var all int64
	byCategory := map[uuid.UUID]int64{}
	for _, row := range spent {
		all += row.Total
		if row.CategoryID != nil {
			byCategory[*row.CategoryID] = row.Total
		}
	}
	for i := range out {
		b := &out[i]
		if b.CategoryID == nil {
			b.SpentMinor = all
		} else {
			b.SpentMinor = byCategory[*b.CategoryID]
		}
		b.Ratio = float64(b.SpentMinor) / float64(b.AmountMinor)
	}
	if out == nil {
		out = []Budget{}
	}
	return out, nil
}

type BudgetInput struct {
	CategoryID  *uuid.UUID `json:"category_id"`
	AmountMinor int64      `json:"amount_minor"`
}

// SetBudget creates or replaces the budget for a category (or the overall budget).
func (s *Service) SetBudget(ctx context.Context, userID uuid.UUID, in BudgetInput) (*Budget, error) {
	errs := fields.ValidationError{}
	if in.AmountMinor <= 0 || in.AmountMinor > maxAmountMinor {
		errs["amount_minor"] = "must be greater than 0"
	}
	if in.CategoryID != nil {
		var c Category
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *in.CategoryID, userID).First(&c).Error; err != nil {
			errs["category_id"] = "not found"
		} else if c.Kind != KindExpense {
			errs["category_id"] = "budgets apply to expense categories"
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	b := &Budget{UserID: userID, CategoryID: in.CategoryID, AmountMinor: in.AmountMinor}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "category_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"amount_minor"}),
	}).Create(b).Error
	if err != nil {
		return nil, err
	}
	s.checkBudgets(ctx, userID, s.localToday(ctx, userID))
	return b, nil
}

func (s *Service) DeleteBudget(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Budget{}))
}

// checkBudgets raises an alert when a budget for that month crosses 80% or 100%. Dedupe keys
// make each threshold fire once per month.
func (s *Service) checkBudgets(ctx context.Context, userID uuid.UUID, month time.Time) {
	if s.notifier == nil {
		return
	}
	budgets, err := s.Budgets(ctx, userID, month)
	if err != nil {
		return
	}
	names := map[uuid.UUID]string{}
	var cats []Category
	s.db.WithContext(ctx).Where("user_id = ?", userID).Find(&cats)
	for _, c := range cats {
		names[c.ID] = c.Name
	}
	for _, b := range budgets {
		name := "Overall budget"
		if b.CategoryID != nil {
			name = names[*b.CategoryID] + " budget"
		}
		for _, threshold := range []int{100, 80} {
			if b.Ratio*100 < float64(threshold) {
				continue
			}
			title := fmt.Sprintf("%s is at %d%% for %s", name, int(b.Ratio*100), month.Format("January"))
			if threshold == 100 {
				title = fmt.Sprintf("%s exceeded for %s", name, month.Format("January"))
			}
			_ = s.notifier.Notify(ctx, notify.Notification{
				UserID: userID, Kind: notify.KindBudgetAlert, Title: title, Link: "/finance",
				DedupeKey: fmt.Sprintf("budget:%s:%s:%d", b.ID, month.Format("2006-01"), threshold),
			})
			break // only the highest threshold crossed
		}
	}
}

// --- savings goals ---

func (s *Service) SavingsGoals(ctx context.Context, userID uuid.UUID) ([]SavingsGoal, error) {
	var out []SavingsGoal
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("achieved_at NULLS FIRST, target_date NULLS LAST, created_at").Find(&out).Error
	if out == nil {
		out = []SavingsGoal{}
	}
	return out, err
}

func (s *Service) SaveSavingsGoal(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in SavingsGoalInput) (*SavingsGoal, error) {
	g := &SavingsGoal{UserID: userID, Color: "green"}
	if id != nil {
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *id, userID).First(g).Error; err != nil {
			return nil, notFound(err)
		}
	}
	if in.Name.Set && in.Name.Value != nil {
		g.Name = strings.TrimSpace(*in.Name.Value)
	}
	if in.TargetMinor.Set && in.TargetMinor.Value != nil {
		g.TargetMinor = *in.TargetMinor.Value
	}
	if in.SavedMinor.Set && in.SavedMinor.Value != nil {
		g.SavedMinor = *in.SavedMinor.Value
	}
	if in.TargetDate.Set {
		g.TargetDate = in.TargetDate.Value
	}
	if in.Color.Set && in.Color.Value != nil {
		g.Color = *in.Color.Value
	}
	errs := fields.ValidationError{}
	if n := utf8.RuneCountInString(g.Name); n == 0 || n > 100 {
		errs["name"] = "is required (at most 100 characters)"
	}
	if g.TargetMinor <= 0 || g.TargetMinor > maxAmountMinor {
		errs["target_minor"] = "must be greater than 0"
	}
	if g.SavedMinor < 0 || g.SavedMinor > maxAmountMinor {
		errs["saved_minor"] = "cannot be negative"
	}
	if !validColors[g.Color] {
		errs["color"] = "must be one of: blue, orange, aqua, yellow, magenta, green, violet, red"
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if g.SavedMinor >= g.TargetMinor && g.AchievedAt == nil {
		now := time.Now().UTC()
		g.AchievedAt = &now
	} else if g.SavedMinor < g.TargetMinor {
		g.AchievedAt = nil
	}
	return g, s.db.WithContext(ctx).Save(g).Error
}

// Contribute adds (or with a negative amount, withdraws) money from a savings goal.
func (s *Service) Contribute(ctx context.Context, userID, id uuid.UUID, amountMinor int64) (*SavingsGoal, error) {
	var g SavingsGoal
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&g).Error; err != nil {
		return nil, notFound(err)
	}
	saved := max(g.SavedMinor+amountMinor, 0)
	return s.SaveSavingsGoal(ctx, userID, &id, SavingsGoalInput{SavedMinor: fields.Optional[int64]{Set: true, Value: &saved}})
}

func (s *Service) DeleteSavingsGoal(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&SavingsGoal{}))
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func affected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func duplicate(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateName
	}
	return err
}
