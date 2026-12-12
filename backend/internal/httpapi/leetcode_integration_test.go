package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/leetcode"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// fakeLeetCode answers the GraphQL queries LifeOS sends, keyed by which root field they ask for.
type fakeLeetCode struct {
	mu          sync.Mutex
	users       map[string]bool
	down        bool
	rateLimited bool
	lookups     int
}

func newFakeLeetCode(t *testing.T) (*fakeLeetCode, string) {
	f := &fakeLeetCode{users: map[string]bool{"neetcode": true}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeLeetCode) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		w.WriteHeader(http.StatusForbidden) // what a Cloudflare block looks like
		return
	}
	if f.rateLimited {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	w.Header().Set("Content-Type", "application/json")
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }

	switch {
	case strings.Contains(req.Query, "question(titleSlug"):
		f.lookups++
		diff := map[string]string{"two-sum": "Easy", "lru-cache": "Medium"}[req.Variables["slug"].(string)]
		write(map[string]any{"data": map[string]any{"question": map[string]any{"difficulty": diff}}})
	case strings.Contains(req.Query, "recentAcSubmissionList"):
		today := time.Now().UTC().Truncate(24 * time.Hour)
		cal := map[string]int{
			fmt.Sprint(today.Unix()):                   2,
			fmt.Sprint(today.AddDate(0, 0, -1).Unix()): 1,
			fmt.Sprint(today.AddDate(0, 0, -5).Unix()): 4,
		}
		calJSON, _ := json.Marshal(cal)
		write(map[string]any{"data": map[string]any{
			"allQuestionsCount": []map[string]any{{"difficulty": "All", "count": 3000}, {"difficulty": "Easy", "count": 800}, {"difficulty": "Medium", "count": 1600}, {"difficulty": "Hard", "count": 600}},
			"matchedUser": map[string]any{
				"username": "NeetCode",
				"profile":  map[string]any{"ranking": 1234},
				"submitStatsGlobal": map[string]any{
					"acSubmissionNum":    []map[string]any{{"difficulty": "All", "count": 60, "submissions": 80}, {"difficulty": "Easy", "count": 30, "submissions": 35}, {"difficulty": "Medium", "count": 25, "submissions": 35}, {"difficulty": "Hard", "count": 5, "submissions": 10}},
					"totalSubmissionNum": []map[string]any{{"difficulty": "All", "count": 70, "submissions": 100}},
				},
				"userCalendar": map[string]any{"totalActiveDays": 3, "submissionCalendar": string(calJSON)},
			},
			"recentAcSubmissionList": []map[string]any{
				{"id": "9001", "title": "Two Sum", "titleSlug": "two-sum", "timestamp": fmt.Sprint(time.Now().Add(-time.Hour).Unix()), "lang": "golang"},
				{"id": "9002", "title": "LRU Cache", "titleSlug": "lru-cache", "timestamp": fmt.Sprint(time.Now().Add(-25 * time.Hour).Unix()), "lang": "python3"},
			},
			"userContestRanking": map[string]any{"attendedContestsCount": 7, "rating": 1850.5, "globalRanking": 20000, "topPercentage": 8.2},
		}})
	case strings.Contains(req.Query, "matchedUser"):
		name, _ := req.Variables["username"].(string)
		if !f.users[strings.ToLower(name)] {
			write(map[string]any{"data": map[string]any{"matchedUser": nil}, "errors": []map[string]any{{"message": "That user does not exist."}}})
			return
		}
		write(map[string]any{"data": map[string]any{"matchedUser": map[string]any{"username": "NeetCode"}}})
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func newLeetCodeTest(t *testing.T) (*testAPI, *fakeLeetCode, *integrations.Service) {
	fake, url := newFakeLeetCode(t)
	var provider *leetcode.Provider
	api := newIntegrationAPIWith(t, func(cfg *config.Config, db *gorm.DB, n notify.Notifier) []integrations.Provider {
		cfg.LeetCode = config.LeetCodeConfig{SyncEnabled: true, GraphQLURL: url}
		provider = leetcode.NewProvider(leetcode.NewClient(url), leetcode.NewStore(db))
		return []integrations.Provider{provider}
	})
	svc := integrations.NewService(integrations.NewRepository(api.db), integrations.NewRegistry(provider), api.keyring,
		api.queue, api.rdb, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)
	return api, fake, svc
}

func TestLeetCodeConnectSyncAndDisconnect(t *testing.T) {
	api, fake, svc := newLeetCodeTest(t)
	ctx := context.Background()
	api.register("coder@example.com")

	// Validation and unknown users are rejected before anything is stored.
	if r := api.do("POST", "/api/v1/integrations/leetcode/connect", map[string]string{"username": "bad name!"}); r.status != 422 {
		t.Errorf("invalid username: %d %v", r.status, r.body)
	}
	if r := api.do("POST", "/api/v1/integrations/leetcode/connect", map[string]string{"username": "ghost"}); r.status != 422 || r.errorCode() != "leetcode_user_not_found" {
		t.Errorf("unknown user: %d %v", r.status, r.body)
	}
	fake.mu.Lock()
	fake.down = true
	fake.mu.Unlock()
	if r := api.do("POST", "/api/v1/integrations/leetcode/connect", map[string]string{"username": "neetcode"}); r.status != http.StatusBadGateway || r.errorCode() != "leetcode_unavailable" {
		t.Errorf("leetcode down: %d %v", r.status, r.body)
	}
	fake.mu.Lock()
	fake.down = false
	fake.mu.Unlock()

	// Connect stores the canonical username and queues a sync.
	r := api.do("POST", "/api/v1/integrations/leetcode/connect", map[string]string{"username": "neetcode"})
	if r.status != http.StatusCreated || r.data()["external_account_name"] != "NeetCode" {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	integID := mustUUID(t, r.data()["id"])
	if api.pendingSyncTasks() != 1 {
		t.Error("connect should queue a sync")
	}

	if err := svc.RunSync(ctx, integID, integrations.TriggerConnect, 1); err != nil {
		t.Fatalf("sync: %v", err)
	}
	o := api.do("GET", "/api/v1/leetcode/overview", nil).data()
	solved := o["solved"].(map[string]any)
	if o["connected"] != true || solved["total"] != float64(60) || solved["hard"] != float64(5) {
		t.Errorf("overview solved: %v", o)
	}
	if rate, _ := o["acceptance_rate"].(float64); rate != 80 {
		t.Errorf("acceptance rate = %v, want 80", o["acceptance_rate"])
	}
	if o["current_streak"] != float64(2) || o["active_days_365"] != float64(3) {
		t.Errorf("streaks: current=%v active=%v", o["current_streak"], o["active_days_365"])
	}
	profile := o["profile"].(map[string]any)
	if profile["contests_attended"] != float64(7) || profile["ranking"] != float64(1234) || profile["questions_medium"] != float64(1600) {
		t.Errorf("profile: %v", profile)
	}

	subs := api.do("GET", "/api/v1/leetcode/submissions", nil).body["data"].([]any)
	if len(subs) != 2 {
		t.Fatalf("submissions: %v", subs)
	}
	first := subs[0].(map[string]any)
	if first["title"] != "Two Sum" || first["difficulty"] != "Easy" || first["source"] != "sync" || first["language"] != "golang" {
		t.Errorf("latest submission: %v", first)
	}

	// Resync: idempotent, and difficulties are not looked up again.
	lookupsBefore := fake.lookups
	if err := svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1); err != nil {
		t.Fatal(err)
	}
	var n int64
	api.db.Raw("SELECT count(*) FROM leetcode_submissions").Scan(&n)
	if n != 2 || fake.lookups != lookupsBefore {
		t.Errorf("after resync: %d submissions, %d new lookups", n, fake.lookups-lookupsBefore)
	}

	// Rate limiting becomes a retry delay.
	fake.mu.Lock()
	fake.rateLimited = true
	fake.mu.Unlock()
	var rl *integrations.RateLimitedError
	if err := svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1); !errors.As(err, &rl) || rl.RetryAfter != 2*time.Minute {
		t.Errorf("rate-limited sync: %v", err)
	}
	fake.mu.Lock()
	fake.rateLimited = false
	fake.mu.Unlock()

	// A manual entry survives disconnect; synced data does not.
	if r := api.do("POST", "/api/v1/leetcode/submissions", map[string]any{"title": "Valid Parentheses", "difficulty": "Easy"}); r.status != http.StatusCreated {
		t.Fatalf("manual add: %d %v", r.status, r.body)
	}
	if r := api.do("DELETE", "/api/v1/integrations/leetcode", nil); r.status != http.StatusNoContent {
		t.Fatalf("disconnect: %d", r.status)
	}
	api.db.Raw(`SELECT (SELECT count(*) FROM leetcode_profiles) + (SELECT count(*) FROM leetcode_calendar_days)
	            + (SELECT count(*) FROM leetcode_submissions WHERE source = 'sync')`).Scan(&n)
	if n != 0 {
		t.Errorf("%d synced LeetCode rows left after disconnect", n)
	}
	o = api.do("GET", "/api/v1/leetcode/overview", nil).data()
	if o["connected"] != false || o["solved"].(map[string]any)["total"] != float64(1) {
		t.Errorf("overview after disconnect: %v", o)
	}
}

func TestLeetCodeManualEntryWithoutConnecting(t *testing.T) {
	api, _, _ := newLeetCodeTest(t)
	api.register("manual@example.com")

	yesterday := time.Now().UTC().Add(-24 * time.Hour)
	for _, body := range []map[string]any{
		{"title": "Two Sum", "title_slug": "two-sum", "difficulty": "Easy", "language": "go", "submitted_at": yesterday},
		{"title": "Two Sum", "title_slug": "two-sum", "difficulty": "Easy"}, // re-solve: same problem
		{"title": "Merge Intervals", "difficulty": "Medium", "notes": "sort first"},
	} {
		if r := api.do("POST", "/api/v1/leetcode/submissions", body); r.status != http.StatusCreated {
			t.Fatalf("add %v: %d %v", body["title"], r.status, r.body)
		}
	}
	for _, bad := range []map[string]any{
		{"title": ""},
		{"title": "X", "difficulty": "Impossible"},
		{"title": "X", "submitted_at": time.Now().Add(48 * time.Hour)},
	} {
		if r := api.do("POST", "/api/v1/leetcode/submissions", bad); r.status != 422 {
			t.Errorf("invalid entry %v accepted: %d", bad, r.status)
		}
	}

	o := api.do("GET", "/api/v1/leetcode/overview", nil).data()
	solved := o["solved"].(map[string]any)
	if o["connected"] != false || solved["total"] != float64(2) || solved["easy"] != float64(1) || solved["medium"] != float64(1) {
		t.Errorf("manual overview: %v", o)
	}
	if o["current_streak"] != float64(2) {
		t.Errorf("manual streak = %v, want 2", o["current_streak"])
	}
	if days := api.do("GET", "/api/v1/leetcode/calendar?days=7", nil).body["data"].([]any); len(days) != 2 {
		t.Errorf("calendar: %v", days)
	}

	if totals := sumDays(api, 7); totals["problems_solved"] != 3 || totals["leetcode_submissions"] != 3 {
		t.Errorf("analytics totals: %v", totals)
	}
	if s := api.do("GET", "/api/v1/analytics/developer?days=7", nil).data()["summary"].(map[string]any); s["current_streak"] != float64(2) {
		t.Errorf("analytics summary: %v", s)
	}

	// Entries are private and only manual ones can be deleted, by their owner.
	subs := api.do("GET", "/api/v1/leetcode/submissions", nil).body["data"].([]any)
	id := subs[0].(map[string]any)["id"].(string)
	other := api.as()
	other.register("other@example.com")
	if got := other.do("GET", "/api/v1/leetcode/submissions", nil).body["data"].([]any); len(got) != 0 {
		t.Errorf("another user sees %d submissions", len(got))
	}
	if r := other.do("DELETE", "/api/v1/leetcode/submissions/"+id, nil); r.status != http.StatusNotFound {
		t.Errorf("another user deleted a submission: %d", r.status)
	}
	if r := api.do("DELETE", "/api/v1/leetcode/submissions/"+id, nil); r.status != http.StatusNoContent {
		t.Errorf("owner delete: %d", r.status)
	}
}

func mustUUID(t *testing.T, v any) uuid.UUID {
	t.Helper()
	s, _ := v.(string)
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("not a uuid: %v", v)
	}
	return id
}
