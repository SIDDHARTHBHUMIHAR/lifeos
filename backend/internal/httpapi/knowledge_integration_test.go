package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNotesBookmarksAndSearch(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("notes@example.com")

	// Title falls back to the first line of the body.
	r := api.do("POST", "/api/v1/knowledge/notes", map[string]any{"body": "# Go concurrency\n\nChannels and goroutines; context cancellation.", "tags": []string{"#Go", "go", "learning"}})
	if r.status != http.StatusCreated || r.data()["title"] != "Go concurrency" || len(r.data()["tags"].([]any)) != 2 {
		t.Fatalf("note from body: %d %v", r.status, r.body)
	}
	noteID := r.data()["id"].(string)
	api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "Grocery ideas", "body": "Paneer, spinach, <script>alert(1)</script>"})
	api.do("PATCH", "/api/v1/knowledge/notes/"+noteID, map[string]any{"pinned": true})
	if notes := api.do("GET", "/api/v1/knowledge/notes", nil).body["data"].([]any); notes[0].(map[string]any)["id"] != noteID {
		t.Errorf("pinned note should come first")
	}
	if r := api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "", "body": ""}); r.status != 422 {
		t.Errorf("empty note accepted: %d", r.status)
	}

	// Bookmarks: title defaults to the host; duplicates rejected; non-http rejected.
	r = api.do("POST", "/api/v1/knowledge/bookmarks", map[string]any{"url": "https://go.dev/blog/pipelines", "description": "Go concurrency patterns: pipelines and cancellation"})
	if r.status != http.StatusCreated || r.data()["title"] != "go.dev" || r.data()["read_at"] != nil {
		t.Fatalf("bookmark: %d %v", r.status, r.body)
	}
	bmID := r.data()["id"].(string)
	if r := api.do("POST", "/api/v1/knowledge/bookmarks", map[string]any{"url": "https://go.dev/blog/pipelines"}); r.status != http.StatusConflict {
		t.Errorf("duplicate bookmark: %d", r.status)
	}
	for _, bad := range []string{"javascript:alert(1)", "ftp://x.y/z", "not a url"} {
		if r := api.do("POST", "/api/v1/knowledge/bookmarks", map[string]any{"url": bad}); r.status != 422 {
			t.Errorf("bookmark %q accepted: %d", bad, r.status)
		}
	}
	api.do("PATCH", "/api/v1/knowledge/bookmarks/"+bmID, map[string]any{"read": true})
	if unread := api.do("GET", "/api/v1/knowledge/bookmarks?status=unread", nil).body["data"].([]any); len(unread) != 0 {
		t.Errorf("unread filter: %v", unread)
	}

	api.do("POST", "/api/v1/knowledge/resources", map[string]any{"kind": "book", "title": "Concurrency in Go", "creator": "Katherine Cox-Buday", "progress_total": 238, "unit": "pages"})

	// Search spans all three, with prefix matching and ranking (title matches first).
	hits := api.do("GET", "/api/v1/knowledge/search?q=concurr", nil).body["data"].([]any)
	kinds := map[string]bool{}
	for _, h := range hits {
		kinds[h.(map[string]any)["kind"].(string)] = true
	}
	if len(hits) != 3 || !kinds["note"] || !kinds["bookmark"] || !kinds["resource"] {
		t.Fatalf("search hits: %v", hits)
	}
	if snip := hits[0].(map[string]any)["snippet"].(string); !strings.Contains(strings.Join([]string{snip, hits[1].(map[string]any)["snippet"].(string)}, " "), "<mark>") {
		t.Errorf("snippets should highlight matches: %v", hits)
	}
	// Stored HTML comes back escaped in snippets; only <mark> is markup.
	hits = api.do("GET", "/api/v1/knowledge/search?q=paneer", nil).body["data"].([]any)
	if len(hits) != 1 || strings.Contains(hits[0].(map[string]any)["snippet"].(string), "<script>") {
		t.Errorf("snippet must escape HTML: %v", hits)
	}
	// Operators in the query can't break the tsquery.
	if r := api.do("GET", "/api/v1/knowledge/search?q="+"%27%29%3A%2A+%26+%21", nil); r.status != 200 {
		t.Errorf("hostile query: %d", r.status)
	}
	if notes := api.do("GET", "/api/v1/knowledge/notes?q=goroutine", nil).body["data"].([]any); len(notes) != 1 {
		t.Errorf("note list search (stemmed): %v", notes)
	}
	if notes := api.do("GET", "/api/v1/knowledge/notes?tag=GO", nil).body["data"].([]any); len(notes) != 1 {
		t.Errorf("tag filter: %v", notes)
	}

	other := api.as()
	other.register("snooper@example.com")
	if hits := other.do("GET", "/api/v1/knowledge/search?q=concurr", nil).body["data"].([]any); len(hits) != 0 {
		t.Errorf("other user searched someone's notes: %v", hits)
	}
	if r := other.do("GET", "/api/v1/knowledge/notes/"+noteID, nil); r.status != http.StatusNotFound {
		t.Errorf("other user read a note: %d", r.status)
	}
}

func TestLearningResourceProgress(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("reader@example.com")
	today := time.Now().UTC().Format(time.DateOnly)

	r := api.do("POST", "/api/v1/knowledge/resources", map[string]any{"kind": "book", "title": "DDIA", "progress_total": 600, "unit": "pages"})
	if r.status != http.StatusCreated || r.data()["status"] != "want" || r.data()["started_on"] != nil {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	id := r.data()["id"].(string)

	// Logging progress starts it; reaching the total finishes it.
	r = api.do("PATCH", "/api/v1/knowledge/resources/"+id, map[string]any{"progress_current": 120})
	if r.data()["status"] != "in_progress" || r.data()["started_on"] != today {
		t.Errorf("progress should start the book: %v", r.data())
	}
	r = api.do("PATCH", "/api/v1/knowledge/resources/"+id, map[string]any{"progress_current": 600, "rating": 5})
	if r.data()["status"] != "done" || r.data()["finished_on"] != today || r.data()["rating"] != float64(5) {
		t.Errorf("finishing: %v", r.data())
	}
	// Moving back to the list clears the dates.
	r = api.do("PATCH", "/api/v1/knowledge/resources/"+id, map[string]any{"status": "want"})
	if r.data()["started_on"] != nil || r.data()["finished_on"] != nil {
		t.Errorf("back to want: %v", r.data())
	}

	for _, bad := range []map[string]any{
		{"kind": "movie", "title": "x"},
		{"kind": "book", "title": "x", "rating": 6},
		{"kind": "book", "title": "x", "url": "javascript:x"},
		{"kind": "book", "title": "x", "progress_total": 0},
	} {
		if r := api.do("POST", "/api/v1/knowledge/resources", bad); r.status != 422 {
			t.Errorf("invalid resource %v accepted: %d", bad, r.status)
		}
	}

	api.do("POST", "/api/v1/knowledge/resources", map[string]any{"kind": "course", "title": "MIT 6.824", "status": "in_progress"})
	list := api.do("GET", "/api/v1/knowledge/resources", nil).body["data"].([]any)
	if list[0].(map[string]any)["status"] != "in_progress" {
		t.Errorf("in-progress items should list first: %v", list)
	}
	if courses := api.do("GET", "/api/v1/knowledge/resources?kind=course", nil).body["data"].([]any); len(courses) != 1 {
		t.Errorf("kind filter: %v", courses)
	}
}
