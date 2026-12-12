// Package finance tracks income and expenses, monthly budgets, savings goals and spending
// analytics (SOP §6.5). Money is int64 minor units in the user's single currency.
package finance

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	KindIncome  = "income"
	KindExpense = "expense"

	// maxAmountMinor caps a single amount (10^13 minor units = 100 billion INR) to keep sums
	// far from int64 overflow.
	maxAmountMinor = int64(1e13)
)

var (
	ErrNotFound      = errors.New("not found")
	ErrDuplicateName = errors.New("name already in use")
	validColors      = map[string]bool{"blue": true, "orange": true, "aqua": true, "yellow": true, "magenta": true, "green": true, "violet": true, "red": true}
)

// defaultCategories are created the first time a user opens Finance.
var defaultCategories = []struct{ kind, name, color string }{
	{KindExpense, "Food & dining", "orange"},
	{KindExpense, "Groceries", "green"},
	{KindExpense, "Transport", "blue"},
	{KindExpense, "Rent & housing", "violet"},
	{KindExpense, "Utilities", "aqua"},
	{KindExpense, "Shopping", "magenta"},
	{KindExpense, "Entertainment", "yellow"},
	{KindExpense, "Health", "red"},
	{KindExpense, "Education", "blue"},
	{KindExpense, "Travel", "aqua"},
	{KindExpense, "Subscriptions", "violet"},
	{KindExpense, "Other", "yellow"},
	{KindIncome, "Salary", "green"},
	{KindIncome, "Freelance", "blue"},
	{KindIncome, "Interest & dividends", "aqua"},
	{KindIncome, "Gifts", "magenta"},
	{KindIncome, "Other income", "yellow"},
}

type Category struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID  `gorm:"type:uuid" json:"-"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	Color      string     `json:"color"`
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (Category) TableName() string { return "finance_categories" }

type Transaction struct {
	ID          uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID   `gorm:"type:uuid" json:"-"`
	Kind        string      `json:"kind"`
	AmountMinor int64       `json:"amount_minor"`
	OccurredOn  fields.Date `gorm:"type:date" json:"occurred_on"`
	CategoryID  *uuid.UUID  `gorm:"type:uuid" json:"category_id"`
	Description string      `json:"description"`
	Notes       *string     `json:"notes"`
	Tags        fields.Tags `gorm:"type:text[]" json:"tags"`
	// SubscriptionID is set on payments logged automatically for a subscription.
	SubscriptionID *uuid.UUID `gorm:"type:uuid" json:"subscription_id"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type TransactionInput struct {
	Kind        fields.Optional[string]      `json:"kind"`
	AmountMinor fields.Optional[int64]       `json:"amount_minor"`
	OccurredOn  fields.Optional[fields.Date] `json:"occurred_on"`
	CategoryID  fields.Optional[uuid.UUID]   `json:"category_id"`
	Description fields.Optional[string]      `json:"description"`
	Notes       fields.Optional[string]      `json:"notes"`
	Tags        fields.Optional[[]string]    `json:"tags"`
}

func (in TransactionInput) apply(t *Transaction) {
	if in.Kind.Set && in.Kind.Value != nil {
		t.Kind = *in.Kind.Value
	}
	if in.AmountMinor.Set && in.AmountMinor.Value != nil {
		t.AmountMinor = *in.AmountMinor.Value
	}
	if in.OccurredOn.Set && in.OccurredOn.Value != nil {
		t.OccurredOn = *in.OccurredOn.Value
	}
	if in.CategoryID.Set {
		t.CategoryID = in.CategoryID.Value
	}
	if in.Description.Set {
		t.Description = ""
		if in.Description.Value != nil {
			t.Description = strings.TrimSpace(*in.Description.Value)
		}
	}
	if in.Notes.Set {
		t.Notes = nil
		if v := in.Notes.Value; v != nil && strings.TrimSpace(*v) != "" {
			n := strings.TrimSpace(*v)
			t.Notes = &n
		}
	}
	if in.Tags.Set {
		t.Tags = fields.Tags{}
		if in.Tags.Value != nil {
			seen := map[string]bool{}
			for _, tag := range *in.Tags.Value {
				tag = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(tag, "#")))
				if tag != "" && !seen[tag] {
					seen[tag] = true
					t.Tags = append(t.Tags, tag)
				}
			}
		}
	}
}

func (t *Transaction) validate() fields.ValidationError {
	errs := fields.ValidationError{}
	if t.Kind != KindIncome && t.Kind != KindExpense {
		errs["kind"] = "must be income or expense"
	}
	if t.AmountMinor <= 0 {
		errs["amount_minor"] = "must be greater than 0"
	} else if t.AmountMinor > maxAmountMinor {
		errs["amount_minor"] = "is too large"
	}
	if t.OccurredOn.IsZero() {
		errs["occurred_on"] = "is required"
	} else if t.OccurredOn.After(time.Now().AddDate(1, 0, 0)) {
		errs["occurred_on"] = "is too far in the future"
	}
	if n := utf8.RuneCountInString(t.Description); n == 0 {
		errs["description"] = "is required"
	} else if n > 200 {
		errs["description"] = "must be at most 200 characters"
	}
	if len(t.Tags) > 10 {
		errs["tags"] = "at most 10 tags"
	}
	return errs
}

type Budget struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid" json:"-"`
	CategoryID  *uuid.UUID `gorm:"type:uuid" json:"category_id"` // nil = overall monthly budget
	AmountMinor int64      `json:"amount_minor"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`

	SpentMinor int64   `gorm:"-" json:"spent_minor"` // this month
	Ratio      float64 `gorm:"-" json:"ratio"`
}

type SavingsGoal struct {
	ID          uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID    `gorm:"type:uuid" json:"-"`
	Name        string       `json:"name"`
	TargetMinor int64        `json:"target_minor"`
	SavedMinor  int64        `json:"saved_minor"`
	TargetDate  *fields.Date `gorm:"type:date" json:"target_date"`
	Color       string       `json:"color"`
	AchievedAt  *time.Time   `json:"achieved_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"-"`
}

type SavingsGoalInput struct {
	Name        fields.Optional[string]      `json:"name"`
	TargetMinor fields.Optional[int64]       `json:"target_minor"`
	SavedMinor  fields.Optional[int64]       `json:"saved_minor"`
	TargetDate  fields.Optional[fields.Date] `json:"target_date"`
	Color       fields.Optional[string]      `json:"color"`
}
