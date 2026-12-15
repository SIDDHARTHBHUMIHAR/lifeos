package httpapi

import (
	"net/http"
	"testing"
)

func TestGameRecords(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("games@example.com")

	if r := api.do("GET", "/api/v1/games/nope", nil); r.status != http.StatusNotFound {
		t.Fatalf("unknown game: %d", r.status)
	}
	empty := api.do("GET", "/api/v1/games/ridgeline", nil).data()
	if empty["best"] != float64(0) || empty["runs"] != float64(0) {
		t.Fatalf("fresh stats: %v", empty)
	}

	first := api.do("POST", "/api/v1/games/ridgeline/runs", map[string]any{"score": 412.5, "coins": 30}).data()
	if first["new_best"] != true || first["best"] != 412.5 || first["runs"] != float64(1) {
		t.Fatalf("first run: %v", first)
	}
	// A worse run counts but keeps the best.
	second := api.do("POST", "/api/v1/games/ridgeline/runs", map[string]any{"score": 120, "coins": 5}).data()
	if second["new_best"] != false || second["best"] != 412.5 || second["runs"] != float64(2) || second["coins"] != float64(35) {
		t.Fatalf("second run: %v", second)
	}
	if r := api.do("POST", "/api/v1/games/ridgeline/runs", map[string]any{"score": -1, "coins": 5}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("negative score: %d", r.status)
	}

	// Records are per user.
	api.register("other-gamer@example.com")
	if s := api.do("GET", "/api/v1/games/ridgeline", nil).data(); s["best"] != float64(0) {
		t.Fatalf("another user's record leaked: %v", s)
	}
}
