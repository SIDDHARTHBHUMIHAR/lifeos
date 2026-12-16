package httpapi

import "testing"

func TestProgressFromRealData(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("progress@example.com")

	empty := api.do("GET", "/api/v1/progress", nil).data()
	if lvl := empty["level"].(map[string]any); lvl["level"] != float64(1) || lvl["xp"] != float64(0) {
		t.Fatalf("fresh level: %v", lvl)
	}

	task := api.do("POST", "/api/v1/tasks", map[string]any{"title": "Ship it"}).data()
	api.do("PATCH", "/api/v1/tasks/"+task["id"].(string), map[string]any{"status": "done"})
	habit := api.do("POST", "/api/v1/habits", map[string]any{"name": "Read"}).data()
	for _, d := range []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-05"} {
		api.do("PUT", "/api/v1/habits/"+habit["id"].(string)+"/logs/"+d, nil)
	}
	api.do("POST", "/api/v1/games/ridgeline/runs", map[string]any{"score": 1200, "coins": 3})

	p := api.do("GET", "/api/v1/progress", nil).data()
	c := p["counts"].(map[string]any)
	if c["tasks_done"] != float64(1) || c["habit_logs"] != float64(4) || c["longest_habit_streak"] != float64(3) || c["game_best"] != float64(1200) {
		t.Fatalf("counts: %v", c)
	}
	unlocked := map[string]bool{}
	for _, a := range p["achievements"].([]any) {
		m := a.(map[string]any)
		unlocked[m["key"].(string)] = m["unlocked"].(bool)
	}
	if !unlocked["first-op"] || !unlocked["road"] || unlocked["week-streak"] {
		t.Fatalf("achievements: %v", unlocked)
	}
}
