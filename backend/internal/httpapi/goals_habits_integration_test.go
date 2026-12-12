package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestGoals(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("goals@example.com")

	// Milestone goal: progress follows completed milestones.
	r := api.do("POST", "/api/v1/goals", map[string]any{"title": "Launch LifeOS", "kind": "milestone", "color": "violet", "target_date": "2027-03-01"})
	if r.status != http.StatusCreated {
		t.Fatalf("create milestone goal: %d %v", r.status, r.body)
	}
	goalID := r.data()["id"].(string)
	for _, title := range []string{"Phase 3", "Phase 4", "Phase 5", "Phase 6"} {
		api.do("POST", "/api/v1/goals/"+goalID+"/milestones", map[string]any{"title": title})
	}
	g := api.do("GET", "/api/v1/goals/"+goalID, nil).data()
	ms := g["milestones"].([]any)
	if len(ms) != 4 || ms[0].(map[string]any)["title"] != "Phase 3" {
		t.Fatalf("milestones: %v", ms)
	}
	g = api.do("PATCH", "/api/v1/milestones/"+ms[0].(map[string]any)["id"].(string), map[string]any{"completed": true}).data()
	if p := g["progress"].(map[string]any); p["value"] != float64(1) || p["ratio"] != 0.25 || p["days_left"] == nil {
		t.Errorf("milestone progress: %v", p)
	}

	// Numeric goal.
	r = api.do("POST", "/api/v1/goals", map[string]any{"title": "Read books", "kind": "numeric", "target_value": 20, "unit": "books"})
	numID := r.data()["id"].(string)
	g = api.do("PATCH", "/api/v1/goals/"+numID, map[string]any{"current_value": 25}).data()
	if p := g["progress"].(map[string]any); p["ratio"] != float64(1) || p["value"] != float64(25) {
		t.Errorf("numeric progress should cap at 1: %v", p)
	}
	g = api.do("PATCH", "/api/v1/goals/"+numID, map[string]any{"status": "achieved"}).data()
	if g["achieved_at"] == nil {
		t.Errorf("achieved goal needs achieved_at: %v", g)
	}

	// Coding goal: measured from developer activity (manual LeetCode entries this week).
	r = api.do("POST", "/api/v1/goals", map[string]any{"title": "Solve problems", "kind": "coding", "metric": "problems_solved", "period": "week", "target_value": 4})
	if r.status != http.StatusCreated {
		t.Fatalf("create coding goal: %d %v", r.status, r.body)
	}
	codingID := r.data()["id"].(string)
	for i := 0; i < 2; i++ {
		api.do("POST", "/api/v1/leetcode/submissions", map[string]any{"title": "Two Sum", "difficulty": "Easy"})
	}
	g = api.do("GET", "/api/v1/goals/"+codingID, nil).data()
	p := g["progress"].(map[string]any)
	from, _ := time.Parse(time.DateOnly, p["from"].(string))
	if p["value"] != float64(2) || p["ratio"] != 0.5 || from.Weekday() != time.Monday {
		t.Errorf("coding progress: %v", p)
	}

	// Validation.
	for _, bad := range []map[string]any{
		{"title": "x", "kind": "numeric"},
		{"title": "x", "kind": "coding", "metric": "lines", "period": "week", "target_value": 1},
		{"title": "x", "kind": "coding", "metric": "commits", "period": "custom", "target_value": 1},
		{"title": "", "kind": "dream"},
	} {
		if r := api.do("POST", "/api/v1/goals", bad); r.status != 422 {
			t.Errorf("invalid goal %v accepted: %d", bad, r.status)
		}
	}

	if list := api.do("GET", "/api/v1/goals?status=active", nil).body["data"].([]any); len(list) != 2 {
		t.Errorf("active goals: %d", len(list))
	}
	other := api.as()
	other.register("goal-thief@example.com")
	if r := other.do("GET", "/api/v1/goals/"+goalID, nil); r.status != http.StatusNotFound {
		t.Errorf("other user read a goal: %d", r.status)
	}
	if r := other.do("PATCH", "/api/v1/milestones/"+ms[1].(map[string]any)["id"].(string), map[string]any{"completed": true}); r.status != http.StatusNotFound {
		t.Errorf("other user completed a milestone: %d", r.status)
	}
	if r := api.do("DELETE", "/api/v1/goals/"+goalID, nil); r.status != http.StatusNoContent {
		t.Errorf("delete goal: %d", r.status)
	}
}

func TestHabits(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("habits@example.com")
	today := time.Now().UTC()
	day := func(n int) string { return today.AddDate(0, 0, -n).Format(time.DateOnly) }

	r := api.do("POST", "/api/v1/habits", map[string]any{"name": "Meditate", "color": "aqua"})
	if r.status != http.StatusCreated || r.data()["schedule"] != "daily" {
		t.Fatalf("create habit: %d %v", r.status, r.body)
	}
	if logs, ok := r.data()["recent_logs"].([]any); !ok || len(logs) != 0 {
		t.Errorf("recent_logs must always be present (empty list for a new habit): %v", r.data())
	}
	id := r.data()["id"].(string)
	// Backdate creation so past logs count (the habit "existed" then).
	api.db.Exec("UPDATE habits SET created_at = now() - interval '10 days' WHERE id = ?", id)

	for _, n := range []int{0, 1, 2} {
		if r := api.do("PUT", "/api/v1/habits/"+id+"/logs/"+day(n), nil); r.status != 200 {
			t.Fatalf("log %s: %d %v", day(n), r.status, r.body)
		}
	}
	// Idempotent: logging the same day twice changes nothing.
	r = api.do("PUT", "/api/v1/habits/"+id+"/logs/"+day(0), map[string]any{"note": "10 minutes"})
	st := r.data()["stats"].(map[string]any)
	if st["done_today"] != true || st["current_streak"] != float64(3) || st["streak_unit"] != "day" || len(r.data()["recent_logs"].([]any)) != 3 {
		t.Errorf("stats after logging: %v", r.data())
	}
	// Un-logging today keeps the streak through yesterday.
	r = api.do("DELETE", "/api/v1/habits/"+id+"/logs/"+day(0), nil)
	if st := r.data()["stats"].(map[string]any); st["done_today"] != false || st["current_streak"] != float64(2) {
		t.Errorf("after unlogging today: %v", st)
	}
	if r := api.do("PUT", "/api/v1/habits/"+id+"/logs/"+today.AddDate(0, 0, 2).Format(time.DateOnly), nil); r.status != 422 {
		t.Errorf("future log accepted: %d", r.status)
	}

	// Weekly target habit and validation.
	r = api.do("POST", "/api/v1/habits", map[string]any{"name": "Run", "schedule": "weekly", "target_per_week": 3})
	if r.status != http.StatusCreated || r.data()["stats"].(map[string]any)["streak_unit"] != "week" {
		t.Errorf("weekly habit: %d %v", r.status, r.body)
	}
	for _, bad := range []map[string]any{
		{"name": "x", "schedule": "weekdays"},
		{"name": "x", "schedule": "weekly", "target_per_week": 9},
		{"name": "", "schedule": "hourly"},
	} {
		if r := api.do("POST", "/api/v1/habits", bad); r.status != 422 {
			t.Errorf("invalid habit %v accepted: %d", bad, r.status)
		}
	}

	sum := api.do("GET", "/api/v1/habits/summary", nil).data()
	if sum["habits"] != float64(2) || sum["due_today"] != float64(2) || sum["done_today"] != float64(0) {
		t.Errorf("summary: %v", sum)
	}
	if logs := api.do("GET", "/api/v1/habits/"+id+"/history?days=30", nil).body["data"].([]any); len(logs) != 2 {
		t.Errorf("history: %v", logs)
	}

	// Archive hides it; other users can't log it.
	api.do("PATCH", "/api/v1/habits/"+id, map[string]any{"archived": true})
	if list := api.do("GET", "/api/v1/habits", nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("archived habit listed: %d", len(list))
	}
	other := api.as()
	other.register("habit-thief@example.com")
	if r := other.do("PUT", "/api/v1/habits/"+id+"/logs/"+day(0), nil); r.status != http.StatusNotFound {
		t.Errorf("other user logged a habit: %d", r.status)
	}
}
