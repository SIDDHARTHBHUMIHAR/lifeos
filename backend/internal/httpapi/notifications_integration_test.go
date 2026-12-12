package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/notifications"
	"github.com/siddharth/lifeos/backend/internal/platform/mailer/mailertest"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

func newNotificationsTest(t *testing.T) (*testAPI, *mailertest.Server) {
	smtp := mailertest.Start(t)
	api := newIntegrationAPIWith(t, func(cfg *config.Config, _ *gorm.DB, _ notify.Notifier) []integrations.Provider {
		cfg.SMTP = config.SMTPConfig{Host: smtp.Host(), Port: smtp.Port(), From: "LifeOS <noreply@lifeos.test>", TLS: "none"}
		return nil
	})
	return api, smtp
}

// deliverEmails runs the queued email jobs the way the worker would.
func (a *testAPI) deliverEmails() {
	a.t.Helper()
	insp := asynq.NewInspector(a.redisOpt)
	defer insp.Close()
	tasks, _ := insp.ListPendingTasks("default")
	for _, ti := range tasks {
		if ti.Type != notifications.TypeEmail {
			continue
		}
		if err := a.notifications.HandleEmail(context.Background(), asynq.NewTask(ti.Type, ti.Payload)); err != nil {
			a.t.Fatalf("email job: %v", err)
		}
		_ = insp.DeleteTask("default", ti.ID)
	}
}

func (a *testAPI) notificationTitles() []string {
	a.t.Helper()
	var titles []string
	for _, n := range a.do("GET", "/api/v1/notifications", nil).body["data"].([]any) {
		titles = append(titles, n.(map[string]any)["title"].(string))
	}
	return titles
}

func TestNotificationsInboxPreferencesAndEmail(t *testing.T) {
	api, smtp := newNotificationsTest(t)
	api.register("notify@example.com")

	prefs := api.do("GET", "/api/v1/notifications/preferences", nil).data()
	ch := prefs["channels"].(map[string]any)
	if prefs["email_configured"] != true || ch["task_due"].(map[string]any)["email"] != false || ch["event_reminder"].(map[string]any)["email"] != true {
		t.Fatalf("default preferences: %v", prefs)
	}
	if r := api.do("PUT", "/api/v1/notifications/preferences", map[string]any{"channels": map[string]any{"nope": map[string]any{"in_app": true}}}); r.status != 422 {
		t.Errorf("unknown kind accepted: %d", r.status)
	}

	// Test notification: in the inbox and emailed.
	if r := api.do("POST", "/api/v1/notifications/test", nil); r.status != http.StatusAccepted {
		t.Fatalf("test notification: %d %v", r.status, r.body)
	}
	if n := api.do("GET", "/api/v1/notifications/unread-count", nil).data()["unread"]; n != float64(1) {
		t.Errorf("unread = %v", n)
	}
	api.deliverEmails()
	msgs := smtp.Messages()
	if len(msgs) != 1 || msgs[0].To != "notify@example.com" || !strings.Contains(msgs[0].Data, "Subject: LifeOS: Test notification") ||
		!strings.Contains(msgs[0].Data, "http://localhost:3000/settings/notifications") {
		t.Fatalf("email: %+v", msgs)
	}
	list := api.do("GET", "/api/v1/notifications", nil).body["data"].([]any)
	if list[0].(map[string]any)["email_status"] != "sent" {
		t.Errorf("email_status: %v", list[0])
	}

	// Read / read-all / delete, scoped to the owner.
	id := list[0].(map[string]any)["id"].(string)
	other := api.as()
	other.register("snoop@example.com")
	if r := other.do("POST", "/api/v1/notifications/"+id+"/read", nil); r.status != http.StatusNotFound {
		t.Errorf("other user marked a notification read: %d", r.status)
	}
	if got := other.do("GET", "/api/v1/notifications", nil).body["data"].([]any); len(got) != 0 {
		t.Errorf("other user sees %d notifications", len(got))
	}
	api.do("POST", "/api/v1/notifications/"+id+"/read", nil)
	if n := api.do("GET", "/api/v1/notifications/unread-count", nil).data()["unread"]; n != float64(0) {
		t.Errorf("unread after read = %v", n)
	}
	if r := api.do("DELETE", "/api/v1/notifications/"+id, nil); r.status != http.StatusNoContent {
		t.Errorf("delete: %d", r.status)
	}
	// Test sends are rate limited.
	for i := 0; i < 2; i++ {
		api.do("POST", "/api/v1/notifications/test", nil)
	}
	if r := api.do("POST", "/api/v1/notifications/test", nil); r.status != http.StatusTooManyRequests {
		t.Errorf("4th test send: %d, want 429", r.status)
	}
}

func TestReminderScan(t *testing.T) {
	api, smtp := newNotificationsTest(t)
	api.register("remind@example.com")
	ctx := context.Background()
	now := time.Now().UTC()

	// Starts in 9.5 minutes with a 10-minute reminder: due now. Another reminder isn't due yet.
	api.do("POST", "/api/v1/events", map[string]any{"title": "Interview", "location": "Zoom",
		"starts_at": now.Add(9*time.Minute + 30*time.Second).Format(time.RFC3339), "reminder_minutes": []int{10, 60 * 24}})
	api.do("POST", "/api/v1/events", map[string]any{"title": "Later meeting",
		"starts_at": now.Add(time.Hour).Format(time.RFC3339), "reminder_minutes": []int{10}})

	// Task due a minute ago (profile timezone is UTC); another due later today.
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Pay rent", "due_date": now.Format(time.DateOnly), "due_time": now.Add(-time.Minute).Format("15:04")})
	if now.Hour() < 23 {
		api.do("POST", "/api/v1/tasks", map[string]any{"title": "Not yet", "due_date": now.Format(time.DateOnly), "due_time": now.Add(30 * time.Minute).Format("15:04")})
	}

	for i := 0; i < 2; i++ { // a second scan must not duplicate anything
		if err := api.notifications.HandleScan(ctx, asynq.NewTask(notifications.TypeScan, nil)); err != nil {
			t.Fatal(err)
		}
	}
	titles := api.notificationTitles()
	joined := strings.Join(titles, " | ")
	if len(titles) != 2 || !strings.Contains(joined, "Interview in 10 minutes") || !strings.Contains(joined, "Pay rent is due now") {
		t.Fatalf("notifications after scan: %v", titles)
	}

	// Event reminders email by default; task reminders don't.
	api.deliverEmails()
	if msgs := smtp.Messages(); len(msgs) != 1 || !strings.Contains(msgs[0].Data, "Interview in 10 minutes") || !strings.Contains(msgs[0].Data, "Zoom") {
		t.Errorf("reminder emails: %+v", msgs)
	}

	// Turning a kind off entirely stops it.
	api.do("PUT", "/api/v1/notifications/preferences", map[string]any{"channels": map[string]any{"task_due": map[string]any{"in_app": false, "email": false}}})
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Muted task", "due_date": now.Format(time.DateOnly), "due_time": now.Add(-2 * time.Minute).Format("15:04")})
	_ = api.notifications.HandleScan(ctx, asynq.NewTask(notifications.TypeScan, nil))
	if strings.Contains(strings.Join(api.notificationTitles(), " | "), "Muted task") {
		t.Error("muted kind still notified")
	}
}

func TestDailyDigest(t *testing.T) {
	api, smtp := newNotificationsTest(t)
	api.register("digest@example.com")
	ctx := context.Background()
	now := time.Now().UTC()

	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Ship 3d", "due_date": now.Format(time.DateOnly)})
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Old thing", "due_date": now.AddDate(0, 0, -2).Format(time.DateOnly)})
	api.do("POST", "/api/v1/events", map[string]any{"title": "Team lunch", "all_day": true, "start_date": now.Format(time.DateOnly)})
	api.do("PUT", "/api/v1/notifications/preferences", map[string]any{"digest_enabled": true, "digest_hour": now.Hour()})

	for i := 0; i < 2; i++ { // once per day
		if err := api.notifications.HandleDigest(ctx, asynq.NewTask(notifications.TypeDigest, nil)); err != nil {
			t.Fatal(err)
		}
	}
	msgs := smtp.Messages()
	if len(msgs) != 1 {
		t.Fatalf("digest emails = %d, want 1", len(msgs))
	}
	for _, want := range []string{"Ship 3d", "Old thing (overdue)", "all day  Team lunch", "your day"} {
		if !strings.Contains(msgs[0].Data, want) {
			t.Errorf("digest missing %q:\n%s", want, msgs[0].Data)
		}
	}
}

func TestReauthRaisesNotification(t *testing.T) {
	fake := &fakeProvider{syncErr: integrations.ErrReauthRequired}
	api := newIntegrationAPI(t, fake)
	svc := api.integrationsService(fake)
	userID := api.register("reauth@example.com")
	integ, err := svc.Connect(context.Background(), integrations.ConnectInput{UserID: userID, Provider: "fake", ExternalAccountName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_ = svc.RunSync(context.Background(), integ.ID, integrations.TriggerSchedule, 1)
	}
	list := api.do("GET", "/api/v1/notifications", nil).body["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("notifications: %v", list)
	}
	n := list[0].(map[string]any)
	if n["kind"] != "integration_error" || n["link"] != "/settings/integrations" {
		b, _ := json.Marshal(n)
		t.Errorf("reauth notification: %s", b)
	}
}
