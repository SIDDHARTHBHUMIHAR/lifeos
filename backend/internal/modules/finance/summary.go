package finance

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type CategoryTotal struct {
	CategoryID *uuid.UUID `json:"category_id"`
	Name       string     `json:"name"`
	Color      string     `json:"color"`
	TotalMinor int64      `json:"total_minor"`
}

type MonthTotal struct {
	Month        string `json:"month"` // YYYY-MM
	IncomeMinor  int64  `json:"income_minor"`
	ExpenseMinor int64  `json:"expense_minor"`
}

type DayTotal struct {
	Day          string `json:"day"`
	ExpenseMinor int64  `json:"expense_minor"`
}

// Summary is the Finance dashboard for one month.
type Summary struct {
	Month          string          `json:"month"`
	Currency       string          `json:"currency"`
	IncomeMinor    int64           `json:"income_minor"`
	ExpenseMinor   int64           `json:"expense_minor"`
	NetMinor       int64           `json:"net_minor"`
	SavingsRate    *float64        `json:"savings_rate"` // net / income, when income > 0
	ByCategory     []CategoryTotal `json:"expense_by_category"`
	Daily          []DayTotal      `json:"daily_expenses"` // every day of the month
	Last12Months   []MonthTotal    `json:"last_12_months"` // oldest first, zero-filled
	Budgets        []Budget        `json:"budgets"`
	SavedMinor     int64           `json:"savings_saved_minor"`
	SavingsTarget  int64           `json:"savings_target_minor"`
	TopDescription []CategoryTotal `json:"top_payees"` // Name = description
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID, month time.Time) (*Summary, error) {
	_, currency := s.profile(ctx, userID)
	first, last := monthBounds(month)
	db := s.db.WithContext(ctx)
	sum := &Summary{Month: first.Format("2006-01"), Currency: currency, ByCategory: []CategoryTotal{}, TopDescription: []CategoryTotal{}}

	var totals struct{ Income, Expense int64 }
	if err := db.Raw(`
		SELECT coalesce(sum(amount_minor) FILTER (WHERE kind = 'income'), 0) AS income,
		       coalesce(sum(amount_minor) FILTER (WHERE kind = 'expense'), 0) AS expense
		FROM transactions WHERE user_id = ? AND occurred_on BETWEEN ? AND ?`, userID, first, last).Scan(&totals).Error; err != nil {
		return nil, err
	}
	sum.IncomeMinor, sum.ExpenseMinor, sum.NetMinor = totals.Income, totals.Expense, totals.Income-totals.Expense
	if totals.Income > 0 {
		rate := float64(sum.NetMinor) / float64(totals.Income)
		sum.SavingsRate = &rate
	}

	if err := db.Raw(`
		SELECT t.category_id, coalesce(c.name, 'Uncategorised') AS name, coalesce(c.color, 'yellow') AS color, sum(t.amount_minor) AS total_minor
		FROM transactions t LEFT JOIN finance_categories c ON c.id = t.category_id
		WHERE t.user_id = ? AND t.kind = 'expense' AND t.occurred_on BETWEEN ? AND ?
		GROUP BY t.category_id, c.name, c.color ORDER BY total_minor DESC`, userID, first, last).Scan(&sum.ByCategory).Error; err != nil {
		return nil, err
	}
	if err := db.Raw(`
		SELECT description AS name, sum(amount_minor) AS total_minor
		FROM transactions WHERE user_id = ? AND kind = 'expense' AND occurred_on BETWEEN ? AND ?
		GROUP BY description ORDER BY total_minor DESC LIMIT 5`, userID, first, last).Scan(&sum.TopDescription).Error; err != nil {
		return nil, err
	}

	var daily []DayTotal
	if err := db.Raw(`
		SELECT to_char(occurred_on, 'YYYY-MM-DD') AS day, sum(amount_minor) AS expense_minor
		FROM transactions WHERE user_id = ? AND kind = 'expense' AND occurred_on BETWEEN ? AND ?
		GROUP BY occurred_on`, userID, first, last).Scan(&daily).Error; err != nil {
		return nil, err
	}
	byDay := map[string]int64{}
	for _, d := range daily {
		byDay[d.Day] = d.ExpenseMinor
	}
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		sum.Daily = append(sum.Daily, DayTotal{Day: key, ExpenseMinor: byDay[key]})
	}

	start := first.AddDate(0, -11, 0)
	var months []MonthTotal
	if err := db.Raw(`
		SELECT to_char(occurred_on, 'YYYY-MM') AS month,
		       coalesce(sum(amount_minor) FILTER (WHERE kind = 'income'), 0) AS income_minor,
		       coalesce(sum(amount_minor) FILTER (WHERE kind = 'expense'), 0) AS expense_minor
		FROM transactions WHERE user_id = ? AND occurred_on BETWEEN ? AND ?
		GROUP BY 1`, userID, start, last).Scan(&months).Error; err != nil {
		return nil, err
	}
	byMonth := map[string]MonthTotal{}
	for _, m := range months {
		byMonth[m.Month] = m
	}
	for m := start; !m.After(first); m = m.AddDate(0, 1, 0) {
		key := m.Format("2006-01")
		mt, ok := byMonth[key]
		if !ok {
			mt = MonthTotal{Month: key}
		}
		sum.Last12Months = append(sum.Last12Months, mt)
	}

	budgets, err := s.Budgets(ctx, userID, first)
	if err != nil {
		return nil, err
	}
	sum.Budgets = budgets
	var savings struct{ Saved, Target int64 }
	if err := db.Raw(`SELECT coalesce(sum(saved_minor), 0) AS saved, coalesce(sum(target_minor), 0) AS target
		FROM savings_goals WHERE user_id = ?`, userID).Scan(&savings).Error; err != nil {
		return nil, err
	}
	sum.SavedMinor, sum.SavingsTarget = savings.Saved, savings.Target
	return sum, nil
}
