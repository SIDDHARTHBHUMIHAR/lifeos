package finance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

const (
	CycleWeekly    = "weekly"
	CycleMonthly   = "monthly"
	CycleQuarterly = "quarterly"
	CycleYearly    = "yearly"

	TypeRenewals = "finance:renewals"

	// maxCatchUp bounds how many missed periods one run logs (e.g. after a long outage).
	maxCatchUp = 24
)

type Subscription struct {
	ID               uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID           uuid.UUID   `gorm:"type:uuid" json:"-"`
	Name             string      `json:"name"`
	AmountMinor      int64       `json:"amount_minor"`
	Cycle            string      `json:"cycle"`
	StartedOn        fields.Date `gorm:"type:date" json:"started_on"`
	NextRenewal      fields.Date `gorm:"type:date" json:"next_renewal"`
	CategoryID       *uuid.UUID  `gorm:"type:uuid" json:"category_id"`
	AutoLog          bool        `json:"auto_log"`
	RemindDaysBefore *int        `json:"remind_days_before"`
	Status           string      `json:"status"`
	URL              *string     `gorm:"column:url" json:"url"`
	Notes            *string     `json:"notes"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"-"`

	MonthlyMinor int64 `gorm:"-" json:"monthly_equivalent_minor"`
}

// occurrence returns the n-th billing date (n = 0 is started_on), always measured from the
// start so month-end dates don't drift.
func occurrence(start time.Time, cycle string, n int) time.Time {
	months := map[string]int{CycleMonthly: 1, CycleQuarterly: 3, CycleYearly: 12}[cycle]
	if cycle == CycleWeekly {
		return start.AddDate(0, 0, 7*n)
	}
	y, m, d := start.Date()
	target := time.Date(y, m+time.Month(months*n), 1, 0, 0, 0, 0, time.UTC)
	last := target.AddDate(0, 1, -1).Day()
	return time.Date(target.Year(), target.Month(), min(d, last), 0, 0, 0, 0, time.UTC)
}

// nextOnOrAfter returns the first billing date on or after `from`.
func nextOnOrAfter(start time.Time, cycle string, from time.Time) time.Time {
	if !start.Before(from) {
		return start
	}
	// Jump close to `from`, then step: avoids iterating years of weekly periods.
	n := 0
	switch cycle {
	case CycleWeekly:
		n = int(from.Sub(start).Hours()/24) / 7
	case CycleMonthly:
		n = (from.Year()-start.Year())*12 + int(from.Month()-start.Month()) - 1
	case CycleQuarterly:
		n = ((from.Year()-start.Year())*12+int(from.Month()-start.Month()))/3 - 1
	case CycleYearly:
		n = from.Year() - start.Year() - 1
	}
	n = max(n, 0)
	for occurrence(start, cycle, n).Before(from) {
		n++
	}
	return occurrence(start, cycle, n)
}

// monthlyEquivalent normalises a price to a per-month figure for totals.
func monthlyEquivalent(amount int64, cycle string) int64 {
	switch cycle {
	case CycleWeekly:
		return amount * 52 / 12
	case CycleQuarterly:
		return amount / 3
	case CycleYearly:
		return amount / 12
	default:
		return amount
	}
}

type SubscriptionInput struct {
	Name             fields.Optional[string]      `json:"name"`
	AmountMinor      fields.Optional[int64]       `json:"amount_minor"`
	Cycle            fields.Optional[string]      `json:"cycle"`
	StartedOn        fields.Optional[fields.Date] `json:"started_on"`
	CategoryID       fields.Optional[uuid.UUID]   `json:"category_id"`
	AutoLog          fields.Optional[bool]        `json:"auto_log"`
	RemindDaysBefore fields.Optional[int]         `json:"remind_days_before"`
	Status           fields.Optional[string]      `json:"status"`
	URL              fields.Optional[string]      `json:"url"`
	Notes            fields.Optional[string]      `json:"notes"`
}

type SubscriptionList struct {
	Subscriptions []Subscription `json:"subscriptions"`
	MonthlyMinor  int64          `json:"monthly_total_minor"` // active only
	YearlyMinor   int64          `json:"yearly_total_minor"`
}

func (s *Service) Subscriptions(ctx context.Context, userID uuid.UUID) (*SubscriptionList, error) {
	var subs []Subscription
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("status = 'active' DESC, next_renewal, lower(name)").Find(&subs).Error; err != nil {
		return nil, err
	}
	out := &SubscriptionList{Subscriptions: subs}
	if out.Subscriptions == nil {
		out.Subscriptions = []Subscription{}
	}
	for i := range out.Subscriptions {
		sub := &out.Subscriptions[i]
		sub.MonthlyMinor = monthlyEquivalent(sub.AmountMinor, sub.Cycle)
		if sub.Status == "active" {
			out.MonthlyMinor += sub.MonthlyMinor
		}
	}
	out.YearlyMinor = out.MonthlyMinor * 12
	return out, nil
}

func (s *Service) SaveSubscription(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in SubscriptionInput) (*Subscription, error) {
	today := s.localToday(ctx, userID)
	sub := &Subscription{UserID: userID, Cycle: CycleMonthly, AutoLog: true, Status: "active", StartedOn: fields.Date{Time: today}}
	if id != nil {
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *id, userID).First(sub).Error; err != nil {
			return nil, notFound(err)
		}
	} else if err := s.ensureDefaults(ctx, userID); err != nil {
		return nil, err
	}
	reschedule := id == nil
	text := func(o fields.Optional[string], dst **string) {
		if o.Set {
			*dst = nil
			if o.Value != nil && strings.TrimSpace(*o.Value) != "" {
				v := strings.TrimSpace(*o.Value)
				*dst = &v
			}
		}
	}
	if in.Name.Set && in.Name.Value != nil {
		sub.Name = strings.TrimSpace(*in.Name.Value)
	}
	if in.AmountMinor.Set && in.AmountMinor.Value != nil {
		sub.AmountMinor = *in.AmountMinor.Value
	}
	if in.Cycle.Set && in.Cycle.Value != nil && *in.Cycle.Value != sub.Cycle {
		sub.Cycle, reschedule = *in.Cycle.Value, true
	}
	if in.StartedOn.Set && in.StartedOn.Value != nil {
		sub.StartedOn, reschedule = *in.StartedOn.Value, true
	}
	if in.CategoryID.Set {
		sub.CategoryID = in.CategoryID.Value
	}
	if in.AutoLog.Set && in.AutoLog.Value != nil {
		sub.AutoLog = *in.AutoLog.Value
	}
	if in.RemindDaysBefore.Set {
		sub.RemindDaysBefore = in.RemindDaysBefore.Value
	}
	if in.Status.Set && in.Status.Value != nil {
		if *in.Status.Value == "active" && sub.Status != "active" {
			reschedule = true // resuming: don't back-fill the paused period
		}
		sub.Status = *in.Status.Value
	}
	text(in.URL, &sub.URL)
	text(in.Notes, &sub.Notes)

	errs := fields.ValidationError{}
	if n := utf8.RuneCountInString(sub.Name); n == 0 || n > 100 {
		errs["name"] = "is required (at most 100 characters)"
	}
	if sub.AmountMinor <= 0 || sub.AmountMinor > maxAmountMinor {
		errs["amount_minor"] = "must be greater than 0"
	}
	switch sub.Cycle {
	case CycleWeekly, CycleMonthly, CycleQuarterly, CycleYearly:
	default:
		errs["cycle"] = "must be one of: weekly, monthly, quarterly, yearly"
	}
	switch sub.Status {
	case "active", "paused", "cancelled":
	default:
		errs["status"] = "must be one of: active, paused, cancelled"
	}
	if sub.RemindDaysBefore != nil && (*sub.RemindDaysBefore < 0 || *sub.RemindDaysBefore > 30) {
		errs["remind_days_before"] = "must be between 0 and 30"
	}
	if sub.URL != nil && !strings.HasPrefix(*sub.URL, "https://") && !strings.HasPrefix(*sub.URL, "http://") {
		errs["url"] = "must start with http:// or https://"
	}
	if sub.CategoryID != nil {
		var c Category
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *sub.CategoryID, userID).First(&c).Error; err != nil {
			errs["category_id"] = "not found"
		} else if c.Kind != KindExpense {
			errs["category_id"] = "must be an expense category"
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if reschedule {
		// Past start dates are recorded but not back-filled: the next charge is today or later.
		sub.NextRenewal = fields.Date{Time: nextOnOrAfter(sub.StartedOn.Time, sub.Cycle, today)}
	}
	if err := s.db.WithContext(ctx).Omit("MonthlyMinor").Save(sub).Error; err != nil {
		return nil, err
	}
	sub.MonthlyMinor = monthlyEquivalent(sub.AmountMinor, sub.Cycle)
	return sub, nil
}

func (s *Service) DeleteSubscription(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Subscription{}))
}

// HandleRenewals is the worker job (hourly): it logs payments that have come due and sends
// renewal reminders. Safe to run repeatedly.
func (s *Service) HandleRenewals(ctx context.Context, _ *asynq.Task) error {
	var due []struct {
		Subscription
		Timezone string
	}
	// Candidates: active subscriptions renewing within the next 31 days (reminders) or overdue.
	err := s.db.WithContext(ctx).Table("subscriptions s").
		Select("s.*, coalesce(p.timezone, 'UTC') AS timezone").
		Joins("LEFT JOIN user_profiles p ON p.user_id = s.user_id").
		Where("s.status = 'active' AND s.next_renewal <= current_date + 32").
		Scan(&due).Error
	if err != nil {
		return err
	}
	for _, d := range due {
		loc, err := time.LoadLocation(d.Timezone)
		if err != nil {
			loc = time.UTC
		}
		y, m, dd := time.Now().In(loc).Date()
		today := time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
		if err := s.renew(ctx, &d.Subscription, today); err != nil {
			return fmt.Errorf("renew %s: %w", d.ID, err)
		}
	}
	return nil
}

func (s *Service) renew(ctx context.Context, sub *Subscription, today time.Time) error {
	// Reminder for the upcoming renewal.
	if sub.RemindDaysBefore != nil && s.notifier != nil {
		remindOn := sub.NextRenewal.AddDate(0, 0, -*sub.RemindDaysBefore)
		if !today.Before(remindOn) && !today.After(sub.NextRenewal.Time) {
			_, currency := s.profile(ctx, sub.UserID)
			when := "today"
			if days := int(sub.NextRenewal.Sub(today).Hours() / 24); days == 1 {
				when = "tomorrow"
			} else if days > 1 {
				when = fmt.Sprintf("in %d days (%s)", days, sub.NextRenewal.Format("2 Jan"))
			}
			_ = s.notifier.Notify(ctx, notify.Notification{
				UserID: sub.UserID, Kind: notify.KindSubscriptionRenewal,
				Title:     fmt.Sprintf("%s renews %s", sub.Name, when),
				Body:      formatAmount(sub.AmountMinor, currency) + " will be charged.",
				Link:      "/finance/subscriptions",
				DedupeKey: fmt.Sprintf("subscription:%s:%s", sub.ID, sub.NextRenewal.Format(time.DateOnly)),
			})
		}
	}
	if sub.NextRenewal.After(today) {
		return nil
	}
	// Log every period that has come due, then move next_renewal past today.
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		next := sub.NextRenewal.Time
		for i := 0; !next.After(today) && i < maxCatchUp; i++ {
			if sub.AutoLog {
				t := Transaction{
					UserID: sub.UserID, Kind: KindExpense, AmountMinor: sub.AmountMinor,
					OccurredOn: fields.Date{Time: next}, CategoryID: sub.CategoryID,
					Description: sub.Name, Tags: fields.Tags{"subscription"}, SubscriptionID: &sub.ID,
				}
				err := tx.Clauses(clause.OnConflict{
					Columns:     []clause.Column{{Name: "subscription_id"}, {Name: "occurred_on"}},
					TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "subscription_id IS NOT NULL"}}},
					DoNothing:   true,
				}).Create(&t).Error
				if err != nil {
					return err
				}
			}
			next = nextOnOrAfter(sub.StartedOn.Time, sub.Cycle, next.AddDate(0, 0, 1))
		}
		if next.Before(today) || next.Equal(today) {
			next = nextOnOrAfter(sub.StartedOn.Time, sub.Cycle, today.AddDate(0, 0, 1))
		}
		return tx.Model(&Subscription{}).Where("id = ?", sub.ID).Update("next_renewal", fields.Date{Time: next}).Error
	})
}

// minorExponent: digits after the decimal point (ISO 4217); 2 unless listed.
var minorExponent = map[string]int{"JPY": 0, "KRW": 0, "VND": 0, "CLP": 0, "ISK": 0, "UGX": 0, "BHD": 3, "KWD": 3, "OMR": 3, "JOD": 3, "TND": 3}

func formatAmount(minor int64, currency string) string {
	exp, ok := minorExponent[currency]
	if !ok {
		exp = 2
	}
	if exp == 0 {
		return fmt.Sprintf("%d %s", minor, currency)
	}
	div := int64(1)
	for i := 0; i < exp; i++ {
		div *= 10
	}
	return fmt.Sprintf("%d.%0*d %s", minor/div, exp, minor%div, currency)
}

// ToMinor converts an amount in major units (e.g. 450.5 rupees) to minor units for currency.
func ToMinor(amount float64, currency string) int64 {
	exp, ok := minorExponent[currency]
	if !ok {
		exp = 2
	}
	return int64(math.Round(amount * math.Pow10(exp)))
}

// FromMinor is the inverse of ToMinor, for display to the assistant.
func FromMinor(minor int64, currency string) float64 {
	exp, ok := minorExponent[currency]
	if !ok {
		exp = 2
	}
	return float64(minor) / math.Pow10(exp)
}
