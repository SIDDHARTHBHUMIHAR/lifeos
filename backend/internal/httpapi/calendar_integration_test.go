package httpapi

import (
	"net/http"
	"testing"
)

func TestCalendar(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("cal@example.com")
	api.do("PATCH", "/api/v1/users/me", map[string]any{"timezone": "Asia/Kolkata"})

	// Timed event; the default timezone comes from the profile.
	r := api.do("POST", "/api/v1/events", map[string]any{
		"title": "Standup", "starts_at": "2026-12-14T04:00:00Z", "ends_at": "2026-12-14T04:15:00Z",
		"recurrence": map[string]any{"freq": "weekly", "weekdays": []int{1, 2, 3, 4, 5}}, "reminder_minutes": []int{10, 10, 0},
	})
	if r.status != http.StatusCreated || r.data()["timezone"] != "Asia/Kolkata" {
		t.Fatalf("create event: %d %v", r.status, r.body)
	}
	if rm := r.data()["reminder_minutes"].([]any); len(rm) != 2 || rm[0] != float64(0) {
		t.Errorf("reminders should be sorted and deduplicated: %v", rm)
	}
	standupID := r.data()["id"].(string)

	// All-day, multi-day event: stored as local midnights.
	r = api.do("POST", "/api/v1/events", map[string]any{"title": "Conference", "all_day": true, "start_date": "2026-12-16", "end_date": "2026-12-17", "color": "violet"})
	if r.status != http.StatusCreated || r.data()["starts_at"] != "2026-12-15T18:30:00Z" || r.data()["ends_at"] != "2026-12-17T18:30:00Z" {
		t.Fatalf("all-day event: %d %v", r.status, r.body)
	}

	// A task due in the week shows up too.
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Submit report", "due_date": "2026-12-15"})

	v := api.do("GET", "/api/v1/calendar?from=2026-12-14&to=2026-12-20", nil).data()
	events := v["events"].([]any)
	standups, conf := 0, 0
	for _, e := range events {
		switch e.(map[string]any)["title"] {
		case "Standup":
			standups++
		case "Conference":
			conf++
		}
	}
	if standups != 5 || conf != 1 || len(v["tasks"].([]any)) != 1 || v["timezone"] != "Asia/Kolkata" {
		t.Errorf("week view: %d standups, %d conference, %d tasks: %v", standups, conf, len(v["tasks"].([]any)), v)
	}

	// Moving the start keeps the duration; ending the series trims later occurrences.
	r = api.do("PATCH", "/api/v1/events/"+standupID, map[string]any{"starts_at": "2026-12-14T05:00:00Z",
		"recurrence": map[string]any{"freq": "weekly", "weekdays": []int{1, 2, 3, 4, 5}, "until": "2026-12-16"}})
	if r.data()["ends_at"] != "2026-12-14T05:15:00Z" {
		t.Errorf("duration not kept: %v", r.data())
	}
	v = api.do("GET", "/api/v1/calendar?from=2026-12-14&to=2026-12-20", nil).data()
	standups = 0
	for _, e := range v["events"].([]any) {
		if e.(map[string]any)["title"] == "Standup" {
			standups++
		}
	}
	if standups != 3 {
		t.Errorf("standups after until = %d, want 3", standups)
	}

	// Validation.
	for _, bad := range []map[string]any{
		{"title": "", "starts_at": "2026-12-14T05:00:00Z"},
		{"title": "x"},
		{"title": "x", "starts_at": "2026-12-14T05:00:00Z", "ends_at": "2026-12-14T04:00:00Z"},
		{"title": "x", "all_day": true, "start_date": "2026-12-16", "end_date": "2026-12-15"},
		{"title": "x", "starts_at": "2026-12-14T05:00:00Z", "timezone": "Mars/Olympus"},
		{"title": "x", "starts_at": "2026-12-14T05:00:00Z", "reminder_minutes": []int{-5}},
	} {
		if r := api.do("POST", "/api/v1/events", bad); r.status != 422 {
			t.Errorf("invalid event %v accepted: %d", bad, r.status)
		}
	}
	for _, q := range []string{"from=2026-12-20&to=2026-12-14", "from=2026-01-01&to=2026-12-31", "from=nope&to=2026-12-31"} {
		if r := api.do("GET", "/api/v1/calendar?"+q, nil); r.status != 422 {
			t.Errorf("calendar %s: %d", q, r.status)
		}
	}

	other := api.as()
	other.register("cal-thief@example.com")
	if r := other.do("PATCH", "/api/v1/events/"+standupID, map[string]any{"title": "hacked"}); r.status != http.StatusNotFound {
		t.Errorf("other user edited an event: %d", r.status)
	}
	if v := other.do("GET", "/api/v1/calendar?from=2026-12-14&to=2026-12-20", nil).data(); len(v["events"].([]any)) != 0 {
		t.Errorf("other user sees events")
	}
	if r := api.do("DELETE", "/api/v1/events/"+standupID, nil); r.status != http.StatusNoContent {
		t.Errorf("delete: %d", r.status)
	}
}
