package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/siddharth/lifeos/backend/internal/modules/calendar"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

const (
	TypeEmail  = "notifications:email"
	TypeScan   = "notifications:scan"
	TypeDigest = "notifications:digest"

	// lateTolerance: a reminder whose time passed less than this long ago is still sent (covers
	// a worker restart); older ones are dropped rather than arriving uselessly late.
	lateTolerance = 10 * time.Minute
	// lookahead must exceed the largest reminder offset (4 weeks).
	lookahead = 29 * 24 * time.Hour
	// Tasks without a due time are reminded at this local time on the due date.
	defaultTaskReminderHour = 9
)

type emailPayload struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

func (s *Service) enqueueEmail(ctx context.Context, id uuid.UUID) error {
	b, _ := json.Marshal(emailPayload{NotificationID: id})
	_, err := s.queue.EnqueueContext(ctx, asynq.NewTask(TypeEmail, b), asynq.MaxRetry(8), asynq.Timeout(time.Minute))
	return err
}

// HandleEmail sends one notification email. Retries use asynq's backoff; the last failure is
// recorded on the notification.
func (s *Service) HandleEmail(ctx context.Context, t *asynq.Task) error {
	var p emailPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}
	var row struct {
		Notification
		Email string
	}
	err := s.db.WithContext(ctx).Table("notifications n").Select("n.*, u.email").
		Joins("JOIN users u ON u.id = n.user_id").Where("n.id = ?", p.NotificationID).Scan(&row).Error
	if err != nil {
		return err
	}
	if row.ID == uuid.Nil || row.EmailStatus == nil || *row.EmailStatus != "pending" {
		return nil // deleted or already handled
	}
	body := row.Title + "\n"
	if row.Body != nil {
		body += "\n" + *row.Body + "\n"
	}
	if row.Link != nil {
		body += "\nOpen in LifeOS: " + s.frontendURL + *row.Link + "\n"
	}
	body += "\n--\nYou can change which emails LifeOS sends under Settings → Notifications.\n"

	err = s.mailer.Send(ctx, row.Email, "LifeOS: "+row.Title, body)
	metrics.Delivered("email", err)
	if err != nil {
		retried, _ := asynq.GetRetryCount(ctx)
		maxRetry, _ := asynq.GetMaxRetry(ctx)
		if retried >= maxRetry {
			s.db.WithContext(ctx).Model(&Notification{}).Where("id = ?", row.ID).Update("email_status", "failed")
		}
		return err
	}
	return s.db.WithContext(ctx).Model(&Notification{}).Where("id = ?", row.ID).
		Updates(map[string]any{"email_status": "sent", "emailed_at": time.Now().UTC()}).Error
}

// HandleScan runs every minute: it raises event and task reminders that are due.
func (s *Service) HandleScan(ctx context.Context, _ *asynq.Task) error {
	now := time.Now().UTC()
	if err := s.scanEventReminders(ctx, now); err != nil {
		return fmt.Errorf("event reminders: %w", err)
	}
	if err := s.scanTaskReminders(ctx, now); err != nil {
		return fmt.Errorf("task reminders: %w", err)
	}
	return nil
}

func (s *Service) scanEventReminders(ctx context.Context, now time.Time) error {
	var events []calendar.Event
	if err := s.db.WithContext(ctx).
		Where("cardinality(reminder_minutes) > 0 AND starts_at < ? AND (recurrence IS NOT NULL OR ends_at > ?)", now.Add(lookahead), now.Add(-lateTolerance)).
		Find(&events).Error; err != nil {
		return err
	}
	for _, o := range calendar.Expand(events, now.Add(-lateTolerance), now.Add(lookahead)) {
		for _, m := range o.ReminderMinutes {
			fireAt := o.OccurrenceStart.Add(-time.Duration(m) * time.Minute)
			if fireAt.After(now) || !fireAt.After(now.Add(-lateTolerance)) {
				continue
			}
			err := s.Notify(ctx, notify.Notification{
				UserID: o.UserID, Kind: notify.KindEventReminder,
				Title:     eventReminderTitle(o, m),
				Body:      eventReminderBody(o),
				Link:      "/calendar",
				DedupeKey: fmt.Sprintf("event:%s:%d:%d", o.ID, o.OccurrenceStart.Unix(), m),
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func eventReminderTitle(o calendar.Occurrence, minutes int) string {
	switch {
	case minutes == 0:
		return o.Title + " is starting"
	case minutes < 60:
		return fmt.Sprintf("%s in %d minutes", o.Title, minutes)
	case minutes < 1440:
		return fmt.Sprintf("%s in %d hour%s", o.Title, minutes/60, plural(minutes/60))
	default:
		return fmt.Sprintf("%s in %d day%s", o.Title, minutes/1440, plural(minutes/1440))
	}
}

func eventReminderBody(o calendar.Occurrence) string {
	loc, err := time.LoadLocation(o.Timezone)
	if err != nil {
		loc = time.UTC
	}
	start := o.OccurrenceStart.In(loc)
	parts := []string{}
	if o.AllDay {
		parts = append(parts, start.Format("Mon 2 Jan")+" (all day)")
	} else {
		parts = append(parts, start.Format("Mon 2 Jan, 15:04 MST"))
	}
	if o.Location != nil {
		parts = append(parts, *o.Location)
	}
	return strings.Join(parts, " · ")
}

type dueTask struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Title    string
	DueDate  time.Time
	DueTime  *string
	Timezone string
}

func (s *Service) scanTaskReminders(ctx context.Context, now time.Time) error {
	var due []dueTask
	// Candidate window: due yesterday..tomorrow in UTC terms covers every timezone.
	err := s.db.WithContext(ctx).Raw(`
		SELECT t.id, t.user_id, t.title, t.due_date, to_char(t.due_time, 'HH24:MI') AS due_time,
		       coalesce(p.timezone, 'UTC') AS timezone
		FROM tasks t LEFT JOIN user_profiles p ON p.user_id = t.user_id
		WHERE t.status <> 'done' AND t.due_date BETWEEN ?::date - 1 AND ?::date + 1`,
		now.Format(time.DateOnly), now.Format(time.DateOnly)).Scan(&due).Error
	if err != nil {
		return err
	}
	for _, t := range due {
		loc, err := time.LoadLocation(t.Timezone)
		if err != nil {
			loc = time.UTC
		}
		h, m := defaultTaskReminderHour, 0
		if t.DueTime != nil {
			if _, err := fmt.Sscanf(*t.DueTime, "%d:%d", &h, &m); err != nil {
				h, m = defaultTaskReminderHour, 0 // unreadable time: remind at the default hour
			}
		}
		fireAt := time.Date(t.DueDate.Year(), t.DueDate.Month(), t.DueDate.Day(), h, m, 0, 0, loc)
		if fireAt.After(now) || !fireAt.After(now.Add(-lateTolerance)) {
			continue
		}
		title := t.Title + " is due today"
		if t.DueTime != nil {
			title = t.Title + " is due now"
		}
		if err := s.Notify(ctx, notify.Notification{
			UserID: t.UserID, Kind: notify.KindTaskDue, Title: title, Link: "/tasks",
			DedupeKey: fmt.Sprintf("task:%s:%s", t.ID, t.DueDate.Format(time.DateOnly)),
		}); err != nil {
			return err
		}
	}
	return nil
}

// HandleDigest runs hourly and emails each opted-in user a summary at their chosen local hour.
func (s *Service) HandleDigest(ctx context.Context, _ *asynq.Task) error {
	if !s.mailer.Enabled() {
		return nil
	}
	var users []struct {
		UserID     uuid.UUID
		Email      string
		Timezone   string
		DigestHour int
		LastDigest *time.Time
	}
	err := s.db.WithContext(ctx).Raw(`
		SELECT np.user_id, u.email, coalesce(p.timezone, 'UTC') AS timezone, np.digest_hour, np.last_digest_date AS last_digest
		FROM notification_preferences np
		JOIN users u ON u.id = np.user_id
		LEFT JOIN user_profiles p ON p.user_id = np.user_id
		WHERE np.digest_enabled`).Scan(&users).Error
	if err != nil {
		return err
	}
	for _, u := range users {
		loc, err := time.LoadLocation(u.Timezone)
		if err != nil {
			loc = time.UTC
		}
		local := time.Now().In(loc)
		today := local.Format(time.DateOnly)
		if local.Hour() != u.DigestHour || (u.LastDigest != nil && u.LastDigest.Format(time.DateOnly) == today) {
			continue
		}
		body, err := s.digestBody(ctx, u.UserID, today, loc)
		if err != nil {
			return err
		}
		if err := s.mailer.Send(ctx, u.Email, "LifeOS: your day, "+local.Format("Mon 2 Jan"), body); err != nil {
			s.log.Warn("digest email failed", "user_id", u.UserID, "error", err)
			continue // today's digest is skipped: next hour no longer matches digest_hour
		}
		s.db.WithContext(ctx).Model(&Preferences{}).Where("user_id = ?", u.UserID).Update("last_digest_date", today)
	}
	return nil
}

func (s *Service) digestBody(ctx context.Context, userID uuid.UUID, today string, loc *time.Location) (string, error) {
	var tasks []struct {
		Title   string
		DueDate time.Time
		DueTime *string
	}
	if err := s.db.WithContext(ctx).Raw(`
		SELECT title, due_date, to_char(due_time, 'HH24:MI') AS due_time FROM tasks
		WHERE user_id = ? AND status <> 'done' AND due_date <= ?::date
		ORDER BY due_date, due_time NULLS LAST, priority DESC LIMIT 20`, userID, today).Scan(&tasks).Error; err != nil {
		return "", err
	}
	start, _ := time.ParseInLocation(time.DateOnly, today, loc)
	var events []calendar.Event
	if err := s.db.WithContext(ctx).Where("user_id = ? AND starts_at < ? AND (recurrence IS NOT NULL OR ends_at > ?)",
		userID, start.AddDate(0, 0, 1), start).Find(&events).Error; err != nil {
		return "", err
	}
	occ := calendar.Expand(events, start, start.AddDate(0, 0, 1))

	var b strings.Builder
	b.WriteString("Good morning! Here's your day.\n\n")
	b.WriteString("EVENTS\n")
	if len(occ) == 0 {
		b.WriteString("  Nothing scheduled.\n")
	}
	for _, o := range occ {
		when := "all day"
		if !o.AllDay {
			when = o.OccurrenceStart.In(loc).Format("15:04")
		}
		fmt.Fprintf(&b, "  %s  %s\n", when, o.Title)
	}
	b.WriteString("\nTASKS DUE\n")
	if len(tasks) == 0 {
		b.WriteString("  Nothing due. Enjoy!\n")
	}
	for _, t := range tasks {
		label := ""
		if t.DueDate.Format(time.DateOnly) < today {
			label = " (overdue)"
		} else if t.DueTime != nil {
			label = " (" + *t.DueTime + ")"
		}
		fmt.Fprintf(&b, "  [ ] %s%s\n", t.Title, label)
	}
	fmt.Fprintf(&b, "\nOpen LifeOS: %s/dashboard\n\n--\nTurn this digest off under Settings → Notifications.\n", s.frontendURL)
	return b.String(), nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
