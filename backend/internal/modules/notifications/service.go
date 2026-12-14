// Package notifications stores in-app notifications, applies each user's channel preferences,
// delivers email through the worker, and produces scheduled reminders and digests (SOP §6.7).
package notifications

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/mailer"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

var ErrNotFound = errors.New("notification not found")

// Kind describes a configurable notification type and its default channels.
type Kind struct {
	Kind         string `json:"kind"`
	Label        string `json:"label"`
	DefaultInApp bool   `json:"default_in_app"`
	DefaultEmail bool   `json:"default_email"`
	// DefaultPush applies once the user turns on push for a device.
	DefaultPush bool `json:"default_push"`
}

var kinds = []Kind{
	{notify.KindEventReminder, "Event reminders", true, true, true},
	{notify.KindTaskDue, "Tasks due", true, false, true},
	{notify.KindCIFailure, "Failed GitHub Actions runs", true, true, true},
	{notify.KindIntegrationError, "Integrations that need attention", true, true, false},
	{notify.KindBudgetAlert, "Budget at 80% / exceeded", true, false, true},
	{notify.KindSubscriptionRenewal, "Upcoming subscription renewals", true, true, false},
	{notify.KindWeeklyReport, "Weekly AI report", true, true, true},
	{notify.KindSystemAlert, "System alerts (server owner)", true, true, true},
	{notify.KindDrop, "Files and text sent to Drop", false, false, true},
}

type Notification struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid" json:"-"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	Body        *string    `json:"body"`
	Link        *string    `json:"link"`
	DedupeKey   *string    `json:"-"`
	InApp       bool       `json:"-"`
	ReadAt      *time.Time `json:"read_at"`
	EmailStatus *string    `json:"email_status"`
	EmailedAt   *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Channel struct {
	InApp bool `json:"in_app"`
	Email bool `json:"email"`
	// Push is nil in preferences saved before push existed; channel() fills in the default.
	Push *bool `json:"push,omitempty"`
}

func (c Channel) push() bool { return c.Push != nil && *c.Push }

type Channels map[string]Channel

func (c Channels) Value() (driver.Value, error) {
	b, err := json.Marshal(c)
	return string(b), err
}

func (c *Channels) Scan(src any) error {
	b, ok := src.([]byte)
	if !ok {
		s, isStr := src.(string)
		if !isStr {
			return fmt.Errorf("Channels: unsupported type %T", src)
		}
		b = []byte(s)
	}
	return json.Unmarshal(b, c)
}

type Preferences struct {
	UserID         uuid.UUID `gorm:"type:uuid;primaryKey" json:"-"`
	Channels       Channels  `gorm:"type:jsonb" json:"channels"`
	DigestEnabled  bool      `json:"digest_enabled"`
	DigestHour     int       `json:"digest_hour"`
	LastDigestDate *string   `gorm:"type:date" json:"-"`
	UpdatedAt      time.Time `json:"-"`
}

func (Preferences) TableName() string { return "notification_preferences" }

// channel returns the user's choice for a kind, falling back to defaults. Test notifications
// always use both channels so SMTP can be verified.
func (p *Preferences) channel(kind string) Channel {
	yes := true
	if kind == notify.KindTest {
		return Channel{InApp: true, Email: true, Push: &yes}
	}
	def := Channel{InApp: true, Push: new(bool)}
	for _, k := range kinds {
		if k.Kind == kind {
			dp := k.DefaultPush
			def = Channel{InApp: k.DefaultInApp, Email: k.DefaultEmail, Push: &dp}
		}
	}
	if c, ok := p.Channels[kind]; ok {
		if c.Push == nil {
			c.Push = def.Push
		}
		return c
	}
	return def
}

// Enqueuer is satisfied by *asynq.Client.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

type Service struct {
	db          *gorm.DB
	queue       Enqueuer
	mailer      *mailer.Mailer
	frontendURL string
	log         *slog.Logger
	push        *PushOptions
}

func NewService(db *gorm.DB, queue Enqueuer, m *mailer.Mailer, frontendURL string, log *slog.Logger) *Service {
	return &Service{db: db, queue: queue, mailer: m, frontendURL: frontendURL, log: log}
}

var _ notify.Notifier = (*Service)(nil)

// Notify stores a notification according to the user's preferences and queues its email.
func (s *Service) Notify(ctx context.Context, n notify.Notification) error {
	prefs, err := s.Preferences(ctx, n.UserID)
	if err != nil {
		return err
	}
	ch := prefs.channel(n.Kind)
	if !ch.InApp && !ch.Email && !ch.push() {
		return nil
	}
	row := &Notification{
		UserID: n.UserID, Kind: n.Kind, Title: truncate(n.Title, 200), InApp: ch.InApp,
		Body: optional(truncate(n.Body, 2000)), Link: optional(n.Link), DedupeKey: optional(n.DedupeKey),
	}
	if ch.Email {
		status := "pending"
		if !s.mailer.Enabled() {
			status = "skipped"
		}
		row.EmailStatus = &status
	}
	res := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "user_id"}, {Name: "dedupe_key"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "dedupe_key IS NOT NULL"}}},
		DoNothing:   true,
	}).Create(row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil // already notified
	}
	if row.EmailStatus != nil && *row.EmailStatus == "pending" {
		if err := s.enqueueEmail(ctx, row.ID); err != nil {
			return err
		}
	}
	if ch.push() && s.PushEnabled() {
		var devices int64
		s.db.WithContext(ctx).Model(&PushSubscription{}).Where("user_id = ?", n.UserID).Count(&devices)
		if devices > 0 {
			return s.enqueuePush(ctx, row.ID)
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit int) ([]Notification, error) {
	q := s.db.WithContext(ctx).Where("user_id = ? AND in_app", userID)
	if unreadOnly {
		q = q.Where("read_at IS NULL")
	}
	var out []Notification
	err := q.Order("created_at DESC").Limit(limit).Find(&out).Error
	if out == nil {
		out = []Notification{}
	}
	return out, err
}

func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&Notification{}).Where("user_id = ? AND in_app AND read_at IS NULL", userID).Count(&n).Error
	return n, err
}

func (s *Service) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Model(&Notification{}).Where("id = ? AND user_id = ?", id, userID).
		Update("read_at", gorm.Expr("coalesce(read_at, now())"))
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	return s.db.WithContext(ctx).Model(&Notification{}).Where("user_id = ? AND read_at IS NULL", userID).
		Update("read_at", time.Now().UTC()).Error
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Notification{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

func (s *Service) Preferences(ctx context.Context, userID uuid.UUID) (*Preferences, error) {
	p := &Preferences{UserID: userID, Channels: Channels{}, DigestHour: 8}
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, nil
	}
	return p, err
}

// PreferencesView is what the settings page shows and edits.
type PreferencesView struct {
	Channels        Channels `json:"channels"`
	DigestEnabled   bool     `json:"digest_enabled"`
	DigestHour      int      `json:"digest_hour"`
	Kinds           []Kind   `json:"kinds"`
	EmailConfigured bool     `json:"email_configured"`
	PushConfigured  bool     `json:"push_configured"`
}

func (s *Service) PreferencesView(ctx context.Context, userID uuid.UUID) (*PreferencesView, error) {
	p, err := s.Preferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	resolved := Channels{}
	for _, k := range kinds {
		resolved[k.Kind] = p.channel(k.Kind)
	}
	return &PreferencesView{Channels: resolved, DigestEnabled: p.DigestEnabled, DigestHour: p.DigestHour, Kinds: kinds, EmailConfigured: s.mailer.Enabled(), PushConfigured: s.PushEnabled()}, nil
}

type PreferencesInput struct {
	Channels      Channels `json:"channels"`
	DigestEnabled *bool    `json:"digest_enabled"`
	DigestHour    *int     `json:"digest_hour" binding:"omitempty,min=0,max=23"`
}

func (s *Service) UpdatePreferences(ctx context.Context, userID uuid.UUID, in PreferencesInput) (*PreferencesView, error) {
	p, err := s.Preferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, k := range kinds {
		known[k.Kind] = true
	}
	for kind, ch := range in.Channels {
		if !known[kind] {
			return nil, fmt.Errorf("%w: unknown notification kind %q", errValidation, kind)
		}
		p.Channels[kind] = ch
	}
	if in.DigestEnabled != nil {
		p.DigestEnabled = *in.DigestEnabled
	}
	if in.DigestHour != nil {
		p.DigestHour = *in.DigestHour
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.db.WithContext(ctx).Save(p).Error; err != nil {
		return nil, err
	}
	return s.PreferencesView(ctx, userID)
}

var errValidation = errors.New("validation failed")

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "")
	}
	return s
}
