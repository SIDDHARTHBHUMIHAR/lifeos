package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestProjectsAndCategories(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("planner@example.com")

	r := api.do("POST", "/api/v1/projects", map[string]any{"name": "LifeOS", "color": "violet", "description": "Personal OS"})
	if r.status != http.StatusCreated || r.data()["color"] != "violet" || r.data()["open_tasks"] != float64(0) {
		t.Fatalf("create project: %d %v", r.status, r.body)
	}
	projectID := r.data()["id"].(string)
	if r := api.do("POST", "/api/v1/projects", map[string]any{"name": "lifeos"}); r.status != http.StatusConflict {
		t.Errorf("duplicate name (case-insensitive): %d", r.status)
	}
	if r := api.do("POST", "/api/v1/projects", map[string]any{"name": "", "color": "pink"}); r.status != 422 {
		t.Errorf("invalid project: %d %v", r.status, r.body)
	}

	cat := api.do("POST", "/api/v1/task-categories", map[string]any{"name": "Work", "color": "orange"})
	if cat.status != http.StatusCreated {
		t.Fatalf("create category: %d %v", cat.status, cat.body)
	}

	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Ship 3a", "project_id": projectID})
	if p := api.do("GET", "/api/v1/projects/"+projectID, nil).data(); p["open_tasks"] != float64(1) {
		t.Errorf("project counts: %v", p)
	}

	// Archive hides it from the default list.
	api.do("PATCH", "/api/v1/projects/"+projectID, map[string]any{"archived": true})
	if list := api.do("GET", "/api/v1/projects", nil).body["data"].([]any); len(list) != 0 {
		t.Errorf("archived project listed: %v", list)
	}
	if list := api.do("GET", "/api/v1/projects?include_archived=true", nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("include_archived: %v", list)
	}

	// Deleting a project keeps its tasks (moved to the inbox).
	if r := api.do("DELETE", "/api/v1/projects/"+projectID, nil); r.status != http.StatusNoContent {
		t.Fatalf("delete project: %d", r.status)
	}
	inbox := api.do("GET", "/api/v1/tasks?project_id=none", nil).body["data"].([]any)
	if len(inbox) != 1 || inbox[0].(map[string]any)["project_id"] != nil {
		t.Errorf("task should survive in the inbox: %v", inbox)
	}

	// Another user can't see or use them.
	other := api.as()
	other.register("other@example.com")
	if r := other.do("PATCH", "/api/v1/task-categories/"+cat.data()["id"].(string), map[string]any{"name": "Mine"}); r.status != http.StatusNotFound {
		t.Errorf("other user edited a category: %d", r.status)
	}
	if r := other.do("POST", "/api/v1/tasks", map[string]any{"title": "x", "category_id": cat.data()["id"]}); r.status != 422 {
		t.Errorf("other user used someone else's category: %d %v", r.status, r.body)
	}
}

func TestTaskLifecycle(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("doer@example.com")

	r := api.do("POST", "/api/v1/tasks", map[string]any{
		"title": "  Write tests  ", "priority": 3, "tags": []string{"#Go", "go", " backend "},
		"due_date": "2026-12-20", "due_time": "09:30", "description": "integration",
	})
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	task := r.data()
	id := task["id"].(string)
	if task["title"] != "Write tests" || task["status"] != "todo" || task["due_date"] != "2026-12-20" || task["due_time"] != "09:30" {
		t.Errorf("created task: %v", task)
	}
	if tags := task["tags"].([]any); len(tags) != 2 || tags[0] != "go" || tags[1] != "backend" {
		t.Errorf("tags should be normalized and deduplicated: %v", tags)
	}

	// Validation: everything wrong at once is reported per field.
	r = api.do("POST", "/api/v1/tasks", map[string]any{"title": "", "status": "later", "priority": 9, "due_time": "10:00",
		"recurrence": map[string]any{"freq": "daily"}})
	details, _ := r.body["error"].(map[string]any)["details"].(map[string]any)
	for _, f := range []string{"title", "status", "priority", "due_time", "recurrence"} {
		if _, ok := details[f]; !ok {
			t.Errorf("missing validation error for %s: %v", f, details)
		}
	}

	// PATCH: absent fields untouched, null clears.
	r = api.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"due_time": nil, "status": "in_progress"})
	upd := r.data()["task"].(map[string]any)
	if r.status != 200 || upd["due_time"] != nil || upd["due_date"] != "2026-12-20" || upd["status"] != "in_progress" || upd["priority"] != float64(3) {
		t.Fatalf("patch: %d %v", r.status, r.body)
	}

	// Complete and reopen.
	r = api.do("POST", "/api/v1/tasks/"+id+"/complete", nil)
	done := r.data()["task"].(map[string]any)
	if done["status"] != "done" || done["completed_at"] == nil || r.data()["next"] != nil {
		t.Fatalf("complete: %v", r.body)
	}
	if list := api.do("GET", "/api/v1/tasks", nil).body["data"].([]any); len(list) != 0 {
		t.Errorf("done tasks are hidden by default: %v", list)
	}
	if list := api.do("GET", "/api/v1/tasks?status=done", nil).body["data"].([]any); len(list) != 1 {
		t.Errorf("status=done: %v", list)
	}
	r = api.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"status": "todo"})
	if reopened := r.data()["task"].(map[string]any); reopened["completed_at"] != nil {
		t.Errorf("reopen should clear completed_at: %v", reopened)
	}

	// Stats count it once completed.
	api.do("POST", "/api/v1/tasks/"+id+"/complete", nil)
	st := api.do("GET", "/api/v1/tasks/stats", nil).data()
	if st["completed_7d"] != float64(1) || len(st["completion_history"].([]any)) != 1 {
		t.Errorf("stats: %v", st)
	}

	// Other users get 404s.
	other := api.as()
	other.register("intruder@example.com")
	for _, req := range []struct{ m, p string }{{"GET", "/api/v1/tasks/" + id}, {"PATCH", "/api/v1/tasks/" + id}, {"DELETE", "/api/v1/tasks/" + id}} {
		if r := other.do(req.m, req.p, map[string]any{"title": "hacked"}); r.status != http.StatusNotFound {
			t.Errorf("intruder %s: %d", req.m, r.status)
		}
	}
	if r := api.do("DELETE", "/api/v1/tasks/"+id, nil); r.status != http.StatusNoContent {
		t.Errorf("delete: %d", r.status)
	}
}

func TestRecurringTaskCreatesNextOccurrence(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("habit@example.com")

	// Mon/Wed/Fri, starting Monday 2026-12-14, ending 2026-12-18.
	r := api.do("POST", "/api/v1/tasks", map[string]any{
		"title": "Gym", "due_date": "2026-12-14", "tags": []string{"health"},
		"recurrence": map[string]any{"freq": "weekly", "weekdays": []int{5, 1, 3}, "until": "2026-12-18"},
	})
	if r.status != http.StatusCreated {
		t.Fatalf("create recurring: %d %v", r.status, r.body)
	}
	first := r.data()
	if first["series_id"] != first["id"] {
		t.Errorf("series_id should start as the first task's id: %v", first)
	}
	rec := first["recurrence"].(map[string]any)
	if rec["interval"] != float64(1) || len(rec["weekdays"].([]any)) != 3 || rec["weekdays"].([]any)[0] != float64(1) {
		t.Errorf("recurrence should be normalized: %v", rec)
	}

	wantDates := []string{"2026-12-16", "2026-12-18"}
	id := first["id"].(string)
	for _, want := range wantDates {
		r = api.do("POST", "/api/v1/tasks/"+id+"/complete", nil)
		next, _ := r.data()["next"].(map[string]any)
		if next == nil || next["due_date"] != want || next["series_id"] != first["id"] || next["status"] != "todo" || next["tags"].([]any)[0] != "health" {
			t.Fatalf("next occurrence (want %s): %v", want, r.body)
		}
		// Completing the same task again does not spawn a duplicate.
		if again := api.do("POST", "/api/v1/tasks/"+id+"/complete", nil); again.data()["next"] != nil {
			t.Errorf("double completion spawned another occurrence")
		}
		id = next["id"].(string)
	}
	// The series has ended: no further occurrence after the 18th.
	if r := api.do("POST", "/api/v1/tasks/"+id+"/complete", nil); r.data()["next"] != nil {
		t.Errorf("occurrence created past 'until': %v", r.data()["next"])
	}
	series := api.do("GET", "/api/v1/tasks?include_done=true&series_id="+first["id"].(string), nil)
	if n := series.body["meta"].(map[string]any)["total_count"]; n != float64(3) {
		t.Errorf("series history has %v tasks, want 3", n)
	}
}

func TestTaskBoardOrderingAndFilters(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("board@example.com")
	today := time.Now().UTC().Format(time.DateOnly)

	mk := func(body map[string]any) string {
		r := api.do("POST", "/api/v1/tasks", body)
		if r.status != http.StatusCreated {
			t.Fatalf("create %v: %d %v", body, r.status, r.body)
		}
		return r.data()["id"].(string)
	}
	a := mk(map[string]any{"title": "A", "tags": []string{"x"}})
	b := mk(map[string]any{"title": "B", "due_date": today})
	c := mk(map[string]any{"title": "C findme", "due_date": "2020-01-01"})

	// New tasks go to the bottom of their column.
	board := api.do("GET", "/api/v1/tasks?sort=board&status=todo", nil).body["data"].([]any)
	if board[0].(map[string]any)["id"] != a || board[2].(map[string]any)["id"] != c {
		t.Errorf("board order: %v", board)
	}
	// Drag C to the top by giving it a position before A's.
	posA := board[0].(map[string]any)["position"].(float64)
	api.do("PATCH", "/api/v1/tasks/"+c, map[string]any{"position": posA - 512})
	board = api.do("GET", "/api/v1/tasks?sort=board&status=todo", nil).body["data"].([]any)
	if board[0].(map[string]any)["id"] != c {
		t.Errorf("after drag, first = %v", board[0])
	}
	// Moving columns without a position appends to the new column.
	api.do("PATCH", "/api/v1/tasks/"+b, map[string]any{"status": "blocked"})
	if col := api.do("GET", "/api/v1/tasks?status=blocked", nil).body["data"].([]any); len(col) != 1 {
		t.Errorf("blocked column: %v", col)
	}

	for query, want := range map[string]int{
		"tag=X":                 1, // tags are case-insensitive
		"q=findme":              1,
		"q=%25":                 0, // a literal % does not match everything
		"due_to=" + today:       2, // B (today) and C (overdue)
		"due_from=" + today:     1,
		"status=todo,blocked":   3,
		"page_size=2":           2,
		"status=nope":           -1,
		"project_id=not-a-uuid": -1,
	} {
		r := api.do("GET", "/api/v1/tasks?"+query, nil)
		if want < 0 {
			if r.status != 422 {
				t.Errorf("%s: status %d, want 422", query, r.status)
			}
			continue
		}
		if got := len(r.body["data"].([]any)); got != want {
			t.Errorf("%s: %d tasks, want %d", query, got, want)
		}
	}
	if total := api.do("GET", "/api/v1/tasks?page_size=2", nil).body["meta"].(map[string]any)["total_count"]; total != float64(3) {
		t.Errorf("total_count with paging = %v", total)
	}
	st := api.do("GET", "/api/v1/tasks/stats", nil).data()
	if st["overdue"] != float64(1) || st["due_today"] != float64(1) || st["blocked"] != float64(1) || st["open"] != float64(3) {
		t.Errorf("stats: %v", st)
	}
}
