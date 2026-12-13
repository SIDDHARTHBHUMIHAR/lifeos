package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/siddharth/lifeos/backend/internal/modules/assistant"
	"github.com/siddharth/lifeos/backend/internal/modules/knowledge"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
)

// seedWeek creates this week's activity: a completed task, a habit done today, an expense.
func (a *testAPI) seedWeek() {
	a.t.Helper()
	today := time.Now().UTC().Format(time.DateOnly)
	task := a.do("POST", "/api/v1/tasks", map[string]any{"title": "Ship weekly report"}).data()
	a.do("PATCH", "/api/v1/tasks/"+task["id"].(string), map[string]any{"status": "done"})
	a.do("POST", "/api/v1/tasks", map[string]any{"title": "Old overdue chore", "due_date": time.Now().UTC().AddDate(0, 0, -10).Format(time.DateOnly)})
	habit := a.do("POST", "/api/v1/habits", map[string]any{"name": "Stretch", "schedule": "daily"}).data()
	a.do("PUT", "/api/v1/habits/"+habit["id"].(string)+"/logs/"+today, nil)
	a.do("POST", "/api/v1/finance/transactions", map[string]any{"kind": "expense", "amount_minor": 123_450, "description": "Weekly groceries", "occurred_on": today})
}

func TestWeeklyReportOnDemand(t *testing.T) {
	api, fake := newAssistantTest(t, 100)
	api.register("report@example.com")
	api.seedWeek()

	var sent string
	fake.script(func(req chatRequest) llm.Message {
		if len(req.Tools) != 0 || req.Messages[0].Role != "system" {
			t.Errorf("report call should be a plain completion: %+v", req)
		}
		sent = req.Messages[1].Content
		return llm.Message{Role: "assistant", Content: "**Highlights**\n- You shipped the weekly report."}
	})
	r := api.do("POST", "/api/v1/ai/reports/weekly", nil)
	if r.status != 200 {
		t.Fatalf("generate: %d %v", r.status, r.body)
	}
	rep := r.data()
	if rep["ai_summary"] != true || rep["complete"] != false || rep["note_id"] == nil {
		t.Errorf("report: %v", rep)
	}
	var stats map[string]any
	if err := json.Unmarshal([]byte(sent), &stats); err != nil {
		t.Fatalf("stats sent to the model aren't JSON: %v", err)
	}
	planning := stats["planning"].(map[string]any)
	if planning["tasks_completed"] != float64(1) || planning["overdue_now"] != float64(1) || stats["finance"].(map[string]any)["spent"] != 1234.5 {
		t.Errorf("stats: %s", sent)
	}

	noteID := rep["note_id"].(string)
	note := api.do("GET", "/api/v1/knowledge/notes/"+noteID, nil).data()
	body := note["body"].(string)
	for _, want := range []string{"You shipped the weekly report.", "Tasks completed: **1**", "✓ Ship weekly report", "Old overdue chore", "Habit Stretch: 1/", "Spent: **INR 1,234.50**", "Weekly groceries"} {
		if !strings.Contains(body, want) {
			t.Errorf("report note lacks %q:\n%s", want, body)
		}
	}
	if !strings.HasPrefix(note["title"].(string), "Weekly report: ") || note["tags"].([]any)[0] != "weekly-report" {
		t.Errorf("note: %v", note)
	}

	// Regenerating rewrites the same report and note; finance is left out once it's not allowed.
	api.do("PUT", "/api/v1/ai/settings", map[string]any{"allowed_modules": []string{"planning", "developer", "knowledge"}})
	fake.script(func(req chatRequest) llm.Message {
		sent = req.Messages[1].Content
		return llm.Message{Role: "assistant", Content: "Updated."}
	})
	again := api.do("POST", "/api/v1/ai/reports/weekly", nil).data()
	if again["id"] != rep["id"] || again["note_id"] != noteID {
		t.Errorf("regenerate made a new report: %v vs %v", again, rep)
	}
	body = api.do("GET", "/api/v1/knowledge/notes/"+noteID, nil).data()["body"].(string)
	if strings.Contains(sent, "groceries") || strings.Contains(sent, "finance") || strings.Contains(body, "### Finance") {
		t.Errorf("finance data used after being disallowed:\n%s\n%s", sent, body)
	}
	if list := api.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("reports: %v", list)
	}
	var notes int64
	api.db.Raw(`SELECT count(*) FROM notes WHERE 'weekly-report' = ANY (tags)`).Scan(&notes)
	if notes != 1 {
		t.Errorf("weekly-report notes = %d", notes)
	}

	// Other users can't see it.
	other := api.as()
	other.register("snoop@example.com")
	if list := other.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any); len(list) != 0 {
		t.Errorf("other user sees reports: %v", list)
	}
}

func TestWeeklyReportJob(t *testing.T) {
	api, fake := newAssistantTest(t, 100)
	uid := api.register("job@example.com")
	api.seedWeek()
	late := api.as()
	lateID := late.register("newcomer@example.com")
	// The newcomer joined after the due week ended. "Now" isn't enough: on Sunday evenings the
	// current week is the due one, and someone who joined that day did join during it.
	api.db.Exec(`UPDATE users SET created_at = now() + interval '1 day' WHERE id = ?`, lateID)

	// Pretend the first user joined long ago, so last week's report is due now.
	api.db.Exec(`UPDATE users SET created_at = now() - interval '60 days' WHERE id = ?`, uid)
	reporter := assistant.NewReporter(api.db, llm.New(llm.Config{BaseURL: api.cfg.AI.BaseURL, APIKey: "test-key", Model: "test-model", MaxRateWait: time.Millisecond}),
		knowledge.NewService(api.db), api.notifications, slog.Default())

	// The provider is down: the report still goes out, with numbers only.
	fake.mu.Lock()
	fake.status = http.StatusServiceUnavailable
	fake.mu.Unlock()
	if err := reporter.HandleWeeklyReports(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	reports := api.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any)
	if len(reports) != 1 {
		t.Fatalf("reports after job: %v", reports)
	}
	rep := reports[0].(map[string]any)
	if rep["complete"] != true || rep["ai_summary"] != false {
		t.Errorf("job report: %v", rep)
	}
	body := api.do("GET", "/api/v1/knowledge/notes/"+rep["note_id"].(string), nil).data()["body"].(string)
	if !strings.Contains(body, "summary wasn't available") || !strings.Contains(body, "## The numbers") {
		t.Errorf("fallback body:\n%s", body)
	}
	titles := api.notificationTitles()
	if len(titles) != 1 || !strings.HasPrefix(titles[0], "Your weekly report is ready") {
		t.Errorf("notifications: %v", titles)
	}
	if got := late.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any); len(got) != 0 {
		t.Errorf("report written for a user who joined after the week: %v", got)
	}

	// Running again (next hour) does nothing new.
	fake.mu.Lock()
	fake.status = 0
	fake.mu.Unlock()
	if err := reporter.HandleWeeklyReports(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := len(api.notificationTitles()); n != 1 {
		t.Errorf("notifications after rerun = %d", n)
	}
	if n := len(api.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any)); n != 1 {
		t.Errorf("reports after rerun = %d", n)
	}

	// Turning reports off stops the job for that user.
	api.db.Exec(`DELETE FROM ai_reports`)
	api.do("PUT", "/api/v1/ai/settings", map[string]any{"weekly_report": false})
	if err := reporter.HandleWeeklyReports(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := len(api.do("GET", "/api/v1/ai/reports", nil).body["data"].([]any)); n != 0 {
		t.Errorf("report written with weekly_report off")
	}
}
