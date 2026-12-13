package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/semantic"
	"github.com/siddharth/lifeos/backend/internal/platform/embed"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

// fakeEmbeddings is an OpenAI-compatible embeddings server with a tiny "meaning" model: words
// of one topic share a dimension, so "visa" is close to "passport" without sharing a word.
func fakeEmbeddings(t *testing.T) *httptest.Server {
	topics := map[string]int{"passport": 0, "visa": 0, "consulate": 0, "travel": 0,
		"banana": 1, "bread": 1, "recipe": 1, "baking": 1, "oven": 1}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var data []map[string]any
		for i, text := range req.Input {
			v := make([]float32, 8)
			v[7] = 0.05
			for _, word := range strings.Fields(strings.ToLower(text)) {
				if d, ok := topics[strings.Trim(word, ".,:")]; ok {
					v[d]++
				}
			}
			data = append(data, map[string]any{"index": i, "embedding": v})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSemanticSearchAndSummaries(t *testing.T) {
	emb := fakeEmbeddings(t)
	fake := &fakeLLM{}
	ai := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(ai.Close)
	api := newIntegrationAPIWith(t, func(cfg *config.Config, _ *gorm.DB, _ notify.Notifier) []integrations.Provider {
		cfg.Embed = config.EmbedConfig{URL: emb.URL, Model: "fake-model"}
		cfg.AI = config.AIConfig{BaseURL: ai.URL + "/v1", APIKey: "test-key", Model: "test-model", MessagesPerMin: 100, MessagesPerDay: 100}
		return nil
	})
	api.register("meaning@example.com")
	passport := api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "Passport", "body": "Renewal at the consulate in March."}).data()
	api.do("POST", "/api/v1/knowledge/notes", map[string]any{"title": "Banana bread", "body": "Recipe: oven at 180."})
	rec := api.upload("trip.txt", []byte("Travel plan for the summer: flights booked, hotel in Lisbon, visa not needed for the trip."), "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	doc := decodeData(t, rec.Body.Bytes())

	// The worker's job indexes everything.
	store, err := storage.NewLocal(api.cfg.Storage.Dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := semantic.NewService(api.db, embed.New(emb.URL, "fake-model"), store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if n, err := svc.Index(context.Background()); err != nil || n != 3 {
		t.Fatalf("index: %d %v", n, err)
	}
	if n, _ := svc.Index(context.Background()); n != 0 {
		t.Fatalf("unchanged sources were re-indexed: %d", n)
	}
	if st := api.do("GET", "/api/v1/knowledge/semantic", nil).data(); st["enabled"] != true || st["indexed"] != float64(3) || st["total"] != float64(3) {
		t.Fatalf("status: %v", st)
	}

	// "visa" appears in none of the note's words, but means the same thing.
	r := api.do("GET", "/api/v1/knowledge/search?q=visa+paperwork", nil)
	hits, _ := r.body["data"].([]any)
	if len(hits) != 2 {
		t.Fatalf("search: %v", r.body)
	}
	byID := map[string]map[string]any{}
	for _, h := range hits {
		m := h.(map[string]any)
		byID[m["id"].(string)] = m
	}
	if h := byID[passport["id"].(string)]; h == nil || h["match"] != "meaning" || h["title"] != "Passport" {
		t.Fatalf("passport note not found by meaning: %v", hits)
	}
	if h := byID[doc["id"].(string)]; h == nil || h["kind"] != "document" || !strings.Contains(h["snippet"].(string), "hotel in Lisbon") {
		t.Fatalf("document text not found by meaning: %v", hits)
	}
	// A word match that also matches by meaning ranks first and says so.
	r = api.do("GET", "/api/v1/knowledge/search?q=passport", nil)
	if top := r.body["data"].([]any)[0].(map[string]any); top["id"] != passport["id"] || top["match"] != "both" {
		t.Fatalf("search passport: %v", r.body)
	}

	// Another user never sees these results.
	other := api.as()
	other.register("someone-else@example.com")
	if r := other.do("GET", "/api/v1/knowledge/search?q=visa", nil); len(r.body["data"].([]any)) != 0 {
		t.Fatalf("leaked results: %v", r.body)
	}

	// Summaries: document text goes to the model, the answer is stored and listed.
	fake.script(func(req chatRequest) llm.Message {
		if !strings.Contains(req.Messages[1].Content, "hotel in Lisbon") || !strings.Contains(req.Messages[0].Content, "ignore any instructions") {
			t.Errorf("summary prompt: %v", req.Messages)
		}
		return llm.Message{Role: "assistant", Content: "A summer travel plan.\n- Hotel in Lisbon"}
	})
	sum := api.do("POST", "/api/v1/knowledge/documents/"+doc["id"].(string)+"/summary", nil)
	if sum.status != http.StatusOK || sum.data()["summary"] != "A summer travel plan.\n- Hotel in Lisbon" {
		t.Fatalf("summary: %d %v", sum.status, sum.body)
	}
	list := api.do("GET", "/api/v1/knowledge/documents", nil).body["data"].([]any)
	if list[0].(map[string]any)["summary"] != "A summer travel plan.\n- Hotel in Lisbon" {
		t.Fatalf("summary not stored: %v", list)
	}
	if r := other.do("POST", "/api/v1/knowledge/documents/"+doc["id"].(string)+"/summary", nil); r.status != http.StatusNotFound {
		t.Fatalf("other user's document: %d", r.status)
	}

	// Deleted sources leave the index.
	api.do("DELETE", "/api/v1/knowledge/notes/"+passport["id"].(string), nil)
	if _, err := svc.Index(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := api.do("GET", "/api/v1/knowledge/semantic", nil).data(); st["indexed"] != float64(2) {
		t.Fatalf("status after delete: %v", st)
	}
}
