package httpapi

import "testing"

func TestDashboardLayout(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("layout@example.com")
	me := api.do("GET", "/api/v1/users/me", nil).data()
	d := me["profile"].(map[string]any)["dashboard"].(map[string]any)
	if len(d["order"].([]any)) != 0 || len(d["hidden"].([]any)) != 0 {
		t.Errorf("default layout: %v", d)
	}
	layout := map[string]any{"order": []string{"today", "tasks", "github"}, "hidden": []string{"leetcode"}}
	if r := api.do("PATCH", "/api/v1/users/me", map[string]any{"dashboard": layout}); r.status != 200 {
		t.Fatalf("save layout: %d %v", r.status, r.body)
	}
	d = api.do("GET", "/api/v1/users/me", nil).data()["profile"].(map[string]any)["dashboard"].(map[string]any)
	if d["order"].([]any)[0] != "today" || d["hidden"].([]any)[0] != "leetcode" {
		t.Errorf("saved layout: %v", d)
	}
	// Other profile fields are untouched, and bad ids are refused.
	if r := api.do("PATCH", "/api/v1/users/me", map[string]any{"dashboard": map[string]any{"order": []string{"<script>"}}}); r.status != 422 {
		t.Errorf("bad widget id accepted: %d", r.status)
	}
	if r := api.do("PATCH", "/api/v1/users/me", map[string]any{"display_name": "Renamed"}); r.data()["profile"].(map[string]any)["dashboard"].(map[string]any)["hidden"].([]any)[0] != "leetcode" {
		t.Errorf("unrelated update reset the layout")
	}
}
