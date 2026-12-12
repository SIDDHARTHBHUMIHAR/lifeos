package httpapi

import (
	"strings"
	"testing"
	"time"
)

func TestInsights(t *testing.T) {
	api := newIntegrationAPI(t)
	uid := api.register("insights@example.com")
	db := api.db
	today := time.Now().UTC()
	day := func(i int) string { return today.AddDate(0, 0, -i).Format(time.DateOnly) }

	// 30 days: on even days the user codes, completes 3 tasks and keeps their habit; on odd
	// days nothing, except spending every day.
	var integ string
	db.Raw(`INSERT INTO integrations (user_id, provider, status, external_account_id, external_account_name)
		VALUES (?, 'leetcode', 'active', 'me', 'me') RETURNING id`, uid).Scan(&integ)
	var habit string
	db.Raw(`INSERT INTO habits (user_id, name, schedule, created_at) VALUES (?, 'Stretch', 'daily', now() - interval '40 days') RETURNING id`, uid).Scan(&habit)
	for i := 0; i < 30; i++ {
		db.Exec(`INSERT INTO transactions (user_id, kind, amount_minor, occurred_on, description) VALUES (?, 'expense', 50000, ?, 'Lunch')`, uid, day(i))
		if i%2 == 0 {
			db.Exec(`INSERT INTO leetcode_calendar_days (integration_id, user_id, day, count) VALUES (?, ?, ?, 4)`, integ, uid, day(i))
			db.Exec(`INSERT INTO habit_logs (habit_id, user_id, day) VALUES (?, ?, ?)`, habit, uid, day(i))
			for k := 0; k < 3; k++ {
				db.Exec(`INSERT INTO tasks (user_id, title, status, completed_at) VALUES (?, 'Done', 'done', ?::date + time '12:00')`, uid, day(i))
			}
		}
	}
	// A goal 60 days in with 30 left, only 2 of 12 done: behind.
	db.Exec(`INSERT INTO goals (user_id, title, kind, target_value, current_value, unit, target_date, created_at)
		VALUES (?, 'Read 12 books', 'numeric', 12, 2, 'books', ?, now() - interval '60 days')`, uid, today.AddDate(0, 0, 30).Format(time.DateOnly))

	r := api.do("GET", "/api/v1/insights?days=30", nil)
	if r.status != 200 {
		t.Fatalf("insights: %d %v", r.status, r.body)
	}
	d := r.data()
	if len(d["days"].([]any)) != 30 || d["enough_data"] != true || d["active_days"] != float64(30) {
		t.Fatalf("range: days=%d enough=%v active=%v", len(d["days"].([]any)), d["enough_data"], d["active_days"])
	}
	totals := map[string]float64{}
	for _, s := range d["series"].([]any) {
		m := s.(map[string]any)
		totals[m["key"].(string)] = m["total"].(float64)
	}
	if totals["tasks_done"] != 45 || totals["coding"] != 60 || totals["spending"] != 15000 {
		t.Errorf("totals: %v", totals)
	}

	// Coding, tasks and habits move together; the summary says so with numbers.
	var found string
	for _, c := range d["correlations"].([]any) {
		m := c.(map[string]any)
		p := m["pair"].([]any)
		if p[0] == "coding" && p[1] == "tasks_done" {
			found = m["summary"].(string)
			if m["r"].(float64) < 0.9 || m["with_a"] != float64(3) || m["without_a"] != float64(0) {
				t.Errorf("coding~tasks: %v", m)
			}
		}
		if p[0] == "spending" || p[1] == "spending" {
			t.Errorf("constant spending can't correlate: %v", m)
		}
	}
	if !strings.Contains(found, "On days you code, you complete more tasks: 3 on average, vs 0 on other days") {
		t.Errorf("summary: %q", found)
	}

	if months := d["months"].([]any); len(months) != 12 || months[11].(map[string]any)["tasks_done"].(float64) == 0 {
		t.Errorf("months: %v", months[11])
	}
	goals := d["goals"].([]any)
	if len(goals) != 1 {
		t.Fatalf("goals: %v", goals)
	}
	g := goals[0].(map[string]any)
	if g["status"] != "behind" || g["needed_per_week"].(float64) < 2 || !strings.Contains(g["summary"].(string), "books a week") {
		t.Errorf("goal forecast: %v", g)
	}

	// Another user sees nothing of this.
	other := api.as()
	other.register("insights-other@example.com")
	od := other.do("GET", "/api/v1/insights?days=30", nil).data()
	if od["active_days"] != float64(0) || od["enough_data"] != false || len(od["goals"].([]any)) != 0 {
		t.Errorf("isolation: %v", od["active_days"])
	}
}
