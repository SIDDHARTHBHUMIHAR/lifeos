package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// shortcut sends a request the way an iPhone Shortcut does: a bearer token, no cookie, no Origin.
func (a *testAPI) shortcut(token, body string) apiResponse {
	a.t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/fitness/import", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	var out apiResponse
	out.status = w.Code
	_ = json.Unmarshal(w.Body.Bytes(), &out.body)
	return out
}

func TestFitnessImportFromShortcut(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("fit@example.com")
	api.do("PATCH", "/api/v1/users/me", map[string]any{"timezone": "Asia/Kolkata"})
	habit := api.do("POST", "/api/v1/habits", map[string]any{"name": "Walk 8k", "health_metric": "steps", "health_target": 8000}).data()
	if habit["health_metric"] != "steps" || habit["health_target"] != float64(8000) {
		t.Fatalf("habit: %v", habit)
	}
	if r := api.do("POST", "/api/v1/habits", map[string]any{"name": "Bad", "health_metric": "heart"}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid health metric: %d", r.status)
	}

	// No token, wrong token, and a session cookie are all refused: only tokens import.
	if r := api.shortcut("", `{"steps": 100}`); r.status != http.StatusUnauthorized {
		t.Fatalf("no token: %d", r.status)
	}
	if r := api.shortcut("lifeos_pat_nope", `{"steps": 100}`); r.status != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", r.status)
	}
	if r := api.do("POST", "/api/v1/fitness/import", map[string]any{"steps": 100}); r.status != http.StatusUnauthorized {
		t.Fatalf("cookie import: %d", r.status)
	}

	created := api.do("POST", "/api/v1/tokens", map[string]any{"name": "iPhone Shortcut", "scopes": []string{"health:write"}})
	if created.status != http.StatusCreated {
		t.Fatalf("create token: %d %v", created.status, created.body)
	}
	secret := created.data()["secret"].(string)
	if !strings.HasPrefix(secret, "lifeos_pat_") {
		t.Fatalf("secret: %q", secret)
	}
	list := api.do("GET", "/api/v1/tokens", nil).body["data"].([]any)
	if len(list) != 1 || strings.Contains(string(mustJSON(list)), secret) {
		t.Fatalf("token list leaks the secret or is wrong: %v", list)
	}

	// What Shortcuts really sends: numbers as text with separators and units, empty values,
	// an unknown field, a day word.
	r := api.shortcut(secret, `{"date": "today", "steps": "9,412", "distance_km": "6.8 km", "active_kcal": 512.4,
		"exercise_min": "34", "stand_hours": "", "sleep_hours": "7.5", "weight_kg": "154 lb", "mood": "great"}`)
	if r.status != http.StatusOK {
		t.Fatalf("import: %d %v", r.status, r.body)
	}
	res := r.data()
	if res["saved"].(map[string]any)["steps"] != float64(1) || len(res["ignored"].([]any)) != 1 || len(res["problems"].(map[string]any)) != 0 {
		t.Fatalf("import result: %v", res)
	}
	if done := res["habits_completed"].([]any); len(done) != 1 || done[0] != "Walk 8k" {
		t.Fatalf("habit not completed: %v", res)
	}
	// A later run adds a field without erasing the others; out-of-range values are reported.
	r = api.shortcut(secret, `{"days": [{"date": "yesterday", "steps": 4000}, {"date": "today", "flights": 12, "resting_hr": 9999}]}`)
	if p := r.data()["problems"].(map[string]any); p["resting_hr"] == nil {
		t.Fatalf("out of range not reported: %v", r.body)
	}

	sr := api.do("GET", "/api/v1/fitness?days=7", nil)
	if sr.status != http.StatusOK {
		t.Fatalf("summary: %d %v", sr.status, sr.body)
	}
	sum := sr.data()
	if sum["today"] == nil {
		t.Fatalf("no today: %s", mustJSON(sum))
	}
	today := sum["today"].(map[string]any)
	if today["steps"] != float64(9412) || today["flights"] != float64(12) || today["distance_km"] != 6.8 {
		t.Fatalf("today: %v", today)
	}
	if w := today["weight_kg"].(float64); w < 69.8 || w > 69.9 {
		t.Fatalf("pounds not converted: %v", w)
	}
	if sum["step_streak"] != float64(1) || sum["goals"].(map[string]any)["steps"] != float64(8000) || len(sum["days"].([]any)) != 7 {
		t.Fatalf("summary: %v", sum)
	}
	// Yesterday (4,000 steps) doesn't complete the habit; today does.
	h := api.do("GET", "/api/v1/habits/"+habit["id"].(string), nil).data()
	if logs := h["recent_logs"].([]any); len(logs) != 1 {
		t.Fatalf("habit logs: %v", logs)
	}

	if g := api.do("PUT", "/api/v1/fitness/goals", map[string]any{"steps": 10000, "active_kcal": 600, "exercise_min": 30, "stand_hours": 12, "sleep_hours": 8}); g.status != http.StatusOK {
		t.Fatalf("goals: %d %v", g.status, g.body)
	}
	if s := api.do("GET", "/api/v1/fitness", nil).data(); s["step_streak"] != float64(0) {
		t.Fatalf("streak with the new goal: %v", s["step_streak"])
	}

	// Steps show up in Insights.
	ins := api.do("GET", "/api/v1/insights?days=30", nil).data()
	if !strings.Contains(string(mustJSON(ins["series"])), `"key":"steps"`) {
		t.Fatalf("insights has no steps")
	}

	// Another user's data is separate; a deleted token stops working at once.
	other := api.as()
	other.register("other-fit@example.com")
	if s := other.do("GET", "/api/v1/fitness", nil).data(); s["today"] != nil {
		t.Fatalf("leaked: %v", s["today"])
	}
	api.do("DELETE", "/api/v1/tokens/"+list[0].(map[string]any)["id"].(string), nil)
	if r := api.shortcut(secret, `{"steps": 1}`); r.status != http.StatusUnauthorized {
		t.Fatalf("deleted token still works: %d", r.status)
	}
}
