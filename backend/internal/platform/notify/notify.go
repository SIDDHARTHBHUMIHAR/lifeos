// Package notify is the interface modules use to raise user notifications without depending on
// the notifications module (which decides channels, stores and emails them).
package notify

import (
	"context"

	"github.com/google/uuid"
)

// Kinds a user can configure in their notification preferences.
const (
	KindEventReminder       = "event_reminder"
	KindTaskDue             = "task_due"
	KindCIFailure           = "ci_failure"
	KindIntegrationError    = "integration_error"
	KindBudgetAlert         = "budget_alert"
	KindSubscriptionRenewal = "subscription_renewal"
	KindWeeklyReport        = "weekly_report"
	KindSystemAlert         = "system_alert" // owners only: monitoring alerts
	KindTest                = "test"
	KindDrop                = "drop" // a file or text sent to Drop from another device
)

type Notification struct {
	UserID uuid.UUID
	Kind   string
	Title  string
	Body   string
	Link   string // frontend path, e.g. "/calendar"
	// DedupeKey makes Notify idempotent: a second call with the same key is a no-op.
	DedupeKey string
}

type Notifier interface {
	Notify(ctx context.Context, n Notification) error
}
