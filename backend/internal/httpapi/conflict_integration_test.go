package httpapi

import (
	"net/http"
	"testing"
)

func TestOptimisticConcurrency(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("twodevices@example.com")
	task := api.do("POST", "/api/v1/tasks", map[string]any{"title": "Plan trip"}).data()
	id, v1 := task["id"].(string), task["updated_at"].(string)

	// Laptop edits first (with the version it loaded): fine.
	r := api.doWith("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "Plan trip to Goa"}, map[string]string{"If-Match": `"` + v1 + `"`})
	if r.status != 200 {
		t.Fatalf("first edit: %d %v", r.status, r.body)
	}
	// Phone edits based on the old version: refused with the current copy, nothing overwritten.
	r = api.doWith("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "Plan trip to Kerala"}, map[string]string{"If-Match": `"` + v1 + `"`})
	if r.status != http.StatusPreconditionFailed || r.errorCode() != "conflict" {
		t.Fatalf("stale edit: %d %v", r.status, r.body)
	}
	current := r.body["error"].(map[string]any)["details"].(map[string]any)["current"].(map[string]any)
	if current["title"] != "Plan trip to Goa" {
		t.Errorf("conflict should carry the current version: %v", current)
	}
	if got := api.do("GET", "/api/v1/tasks/"+id, nil).data()["title"]; got != "Plan trip to Goa" {
		t.Errorf("stale edit overwrote: %v", got)
	}
	// Deleting a version that changed is refused too; without If-Match it works as before.
	if r := api.doWith("DELETE", "/api/v1/tasks/"+id, nil, map[string]string{"If-Match": `"` + v1 + `"`}); r.status != http.StatusPreconditionFailed {
		t.Errorf("stale delete: %d", r.status)
	}
	if r := api.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "Plan trip (final)"}); r.status != 200 {
		t.Errorf("unversioned edit: %d", r.status)
	}
	// Another user's record is never checked (or leaked) through If-Match.
	other := api.as()
	other.register("stranger@example.com")
	if r := other.doWith("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "x"}, map[string]string{"If-Match": `"` + v1 + `"`}); r.status != http.StatusNotFound {
		t.Errorf("other user: %d %v", r.status, r.body)
	}
	if r := api.doWith("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "x"}, map[string]string{"If-Match": "yesterday"}); r.status != http.StatusBadRequest {
		t.Errorf("malformed If-Match: %d", r.status)
	}
}
