package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// fakeLLM is a scripted OpenAI-compatible chat-completions server. Each request pops the next
// step; a step sees the request (to assert on it) and returns the assistant message.
type fakeLLM struct {
	mu       sync.Mutex
	steps    []func(req chatRequest) llm.Message
	requests []chatRequest
	status   int // non-zero: reply with this HTTP status instead
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []llm.Message `json:"messages"`
	Tools    []llm.Tool    `json:"tools"`
}

func (r chatRequest) toolNames() []string {
	var out []string
	for _, t := range r.Tools {
		out = append(out, t.Function.Name)
	}
	return out
}

func (f *fakeLLM) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		w.Header().Set("Retry-After", "30") // longer than the client will wait
		w.WriteHeader(f.status)
		return
	}
	var req chatRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.requests = append(f.requests, req)
	msg := llm.Message{Role: "assistant", Content: "(script exhausted)"}
	if len(f.steps) > 0 {
		msg = f.steps[0](req)
		f.steps = f.steps[1:]
	}
	finish := "stop"
	if len(msg.ToolCalls) > 0 {
		finish = "tool_calls"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []map[string]any{{"message": msg, "finish_reason": finish}},
		"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5},
	})
}

func (f *fakeLLM) script(steps ...func(req chatRequest) llm.Message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, steps...)
}

func toolCall(id, name string, args any) llm.Message {
	b, _ := json.Marshal(args)
	tc := llm.ToolCall{ID: id, Type: "function"}
	tc.Function.Name, tc.Function.Arguments = name, string(b)
	return llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{tc}}
}

func say(text string) func(chatRequest) llm.Message {
	return func(chatRequest) llm.Message { return llm.Message{Role: "assistant", Content: text} }
}

func newAssistantTest(t *testing.T, perDay int) (*testAPI, *fakeLLM) {
	fake := &fakeLLM{}
	srv := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(srv.Close)
	api := newIntegrationAPIWith(t, func(cfg *config.Config, _ *gorm.DB, _ notify.Notifier) []integrations.Provider {
		cfg.AI = config.AIConfig{BaseURL: srv.URL + "/v1", APIKey: "test-key", Model: "test-model", MessagesPerMin: 100, MessagesPerDay: perDay}
		return nil
	})
	return api, fake
}

func (a *testAPI) newConversation() string {
	a.t.Helper()
	r := a.do("POST", "/api/v1/ai/conversations", nil)
	if r.status != http.StatusCreated {
		a.t.Fatalf("create conversation: %d %v", r.status, r.body)
	}
	return r.data()["id"].(string)
}

func TestAssistantReadsDataThroughTools(t *testing.T) {
	api, fake := newAssistantTest(t, 100)
	api.register("ai@example.com")
	today := time.Now().UTC().Format(time.DateOnly)
	api.do("POST", "/api/v1/tasks", map[string]any{"title": "Renew passport", "due_date": today, "priority": 3})
	conv := api.newConversation()

	var toolResult string
	fake.script(
		func(req chatRequest) llm.Message {
			sys := req.Messages[0]
			if sys.Role != "system" || !strings.Contains(sys.Content, time.Now().UTC().Format("2 January 2006")) || req.Model != "test-model" {
				t.Errorf("system prompt / model: %+v", req)
			}
			return toolCall("call_1", "get_today_overview", map[string]any{})
		},
		func(req chatRequest) llm.Message {
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || last.ToolCallID != "call_1" {
				t.Errorf("tool result not sent back: %+v", last)
			}
			toolResult = last.Content
			return llm.Message{Role: "assistant", Content: "Today: renew your passport."}
		},
	)
	r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "What's on today?"})
	if r.status != 200 {
		t.Fatalf("send: %d %v", r.status, r.body)
	}
	msgs := r.data()["messages"].([]any)
	roles := []string{}
	for _, m := range msgs {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	if strings.Join(roles, ",") != "user,assistant,tool,assistant" || msgs[3].(map[string]any)["content"] != "Today: renew your passport." {
		t.Fatalf("turn: %v", roles)
	}
	if !strings.Contains(toolResult, "Renew passport") {
		t.Errorf("tool result lacks the task: %s", toolResult)
	}

	// The conversation persisted, titled from the first message, and the call was audited.
	d := api.do("GET", "/api/v1/ai/conversations/"+conv, nil).data()
	if d["title"] != "What's on today?" || len(d["messages"].([]any)) != 4 {
		raw := api.do("GET", "/api/v1/ai/conversations/"+conv, nil)
		t.Errorf("conversation: %d %v", raw.status, raw.body)
	}
	actions := api.do("GET", "/api/v1/ai/actions", nil).body["data"].([]any)
	if len(actions) != 1 || actions[0].(map[string]any)["tool"] != "get_today_overview" || actions[0].(map[string]any)["status"] != "executed" {
		t.Errorf("audit: %v", actions)
	}

	// Follow-up turns carry the history.
	fake.script(func(req chatRequest) llm.Message {
		if len(req.Messages) != 6 { // system + 4 previous + new user
			t.Errorf("history length = %d, want 6", len(req.Messages))
		}
		return llm.Message{Role: "assistant", Content: "You're welcome."}
	})
	if r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "Thanks"}); r.status != 200 {
		t.Errorf("follow-up turn: %d %v", r.status, r.body)
	}
}

func TestAssistantChangesNeedApproval(t *testing.T) {
	api, fake := newAssistantTest(t, 100)
	api.register("approve@example.com")
	conv := api.newConversation()
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)

	fake.script(
		func(chatRequest) llm.Message {
			return toolCall("c1", "create_task", map[string]any{"title": "Call the bank", "due_date": tomorrow, "priority": 2})
		},
		func(req chatRequest) llm.Message {
			if last := req.Messages[len(req.Messages)-1]; !strings.Contains(last.Content, "waiting_for_user_approval") {
				t.Errorf("model should be told the action awaits approval: %s", last.Content)
			}
			return llm.Message{Role: "assistant", Content: "I've prepared that task for you to approve."}
		},
	)
	r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "Remind me to call the bank tomorrow"})
	pending := r.data()["pending_actions"].([]any)
	if len(pending) != 1 {
		t.Fatalf("pending: %v", r.body)
	}
	action := pending[0].(map[string]any)
	if action["summary"] != "Create task “Call the bank” due "+tomorrow || action["status"] != "pending_approval" {
		t.Errorf("action: %v", action)
	}
	if n := api.do("GET", "/api/v1/tasks", nil).body["meta"].(map[string]any)["total_count"]; n != float64(0) {
		t.Fatalf("task created before approval: %v", api.do("GET", "/api/v1/tasks", nil).body)
	}

	// Another user can't approve it.
	other := api.as()
	other.register("hijack@example.com")
	if r := other.do("POST", "/api/v1/ai/actions/"+action["id"].(string)+"/approve", nil); r.status != http.StatusNotFound {
		t.Errorf("other user approved: %d", r.status)
	}

	r = api.do("POST", "/api/v1/ai/actions/"+action["id"].(string)+"/approve", nil)
	if r.status != 200 || r.data()["action"].(map[string]any)["status"] != "approved" || !strings.HasPrefix(r.data()["message"].(map[string]any)["content"].(string), "✓ Done") {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	tasks := api.do("GET", "/api/v1/tasks", nil).body["data"].([]any)
	if len(tasks) != 1 || tasks[0].(map[string]any)["title"] != "Call the bank" || tasks[0].(map[string]any)["due_date"] != tomorrow {
		t.Fatalf("task after approval: %v", tasks)
	}
	if r := api.do("POST", "/api/v1/ai/actions/"+action["id"].(string)+"/approve", nil); r.status != http.StatusConflict {
		t.Errorf("double approval: %d", r.status)
	}
	var audits int64
	api.db.Raw("SELECT count(*) FROM audit_logs WHERE actor = 'ai' AND action = 'ai.create_task'").Scan(&audits)
	if audits != 1 {
		t.Errorf("audit log rows = %d", audits)
	}

	// Rejecting leaves data untouched.
	fake.script(func(chatRequest) llm.Message {
		return toolCall("c2", "add_transaction", map[string]any{"kind": "expense", "amount": 450.5, "description": "Swiggy"})
	}, say("Prepared."))
	r = api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "I spent 450.50 on Swiggy"})
	id := r.data()["pending_actions"].([]any)[0].(map[string]any)["id"].(string)
	api.do("POST", "/api/v1/ai/actions/"+id+"/reject", nil)
	if n := api.do("GET", "/api/v1/finance/transactions", nil).body["meta"].(map[string]any)["total_count"]; n != float64(0) {
		t.Errorf("rejected transaction was saved")
	}
	// The conversation now shows nothing pending.
	if p := api.do("GET", "/api/v1/ai/conversations/"+conv, nil).data()["pending_actions"].([]any); len(p) != 0 {
		t.Errorf("still pending: %v", p)
	}
}

func TestAssistantRespectsModulePermissions(t *testing.T) {
	api, fake := newAssistantTest(t, 100)
	api.register("private@example.com")
	api.do("POST", "/api/v1/finance/transactions", map[string]any{"kind": "expense", "amount_minor": 99_900, "description": "Secret purchase"})
	if r := api.do("PUT", "/api/v1/ai/settings", map[string]any{"allowed_modules": []string{"planning", "nope"}}); r.status != 422 {
		t.Errorf("unknown module accepted: %d", r.status)
	}
	api.do("PUT", "/api/v1/ai/settings", map[string]any{"allowed_modules": []string{"planning"}})
	conv := api.newConversation()

	var offered []string
	var toolOutput string
	fake.script(func(req chatRequest) llm.Message {
		offered = req.toolNames()
		// A misbehaving model calls a tool it wasn't offered.
		return toolCall("x", "list_transactions", map[string]any{"query": "secret"})
	}, func(req chatRequest) llm.Message {
		toolOutput = req.Messages[len(req.Messages)-1].Content
		return say("I can't see your finances.")(req)
	})
	api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "What did I buy?"})
	for _, name := range offered {
		if strings.Contains(name, "transaction") || strings.Contains(name, "finance") || name == "search_knowledge" {
			t.Errorf("disallowed tool offered: %s", name)
		}
	}
	if strings.Contains(toolOutput, "Secret purchase") || !strings.Contains(toolOutput, "not allowed") {
		t.Errorf("denied tool leaked data: %s", toolOutput)
	}
	actions := api.do("GET", "/api/v1/ai/actions", nil).body["data"].([]any)
	if actions[0].(map[string]any)["status"] != "denied" {
		t.Errorf("denied call not audited: %v", actions)
	}

	// Turning the assistant off blocks it.
	api.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": false})
	if r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "hi"}); r.status != http.StatusForbidden {
		t.Errorf("disabled assistant answered: %d", r.status)
	}
	other := api.as()
	other.register("peeker@example.com")
	if r := other.do("GET", "/api/v1/ai/conversations/"+conv, nil); r.status != http.StatusNotFound {
		t.Errorf("other user read a conversation: %d", r.status)
	}
}

func TestAssistantLimitsAndProviderErrors(t *testing.T) {
	api, fake := newAssistantTest(t, 2)
	api.register("limits@example.com")
	conv := api.newConversation()
	send := func() apiResponse {
		return api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "hello"})
	}

	fake.mu.Lock()
	fake.status = http.StatusTooManyRequests
	fake.mu.Unlock()
	if r := send(); r.status != http.StatusTooManyRequests || r.errorCode() != "rate_limited" {
		t.Errorf("provider 429: %d %v", r.status, r.body)
	}
	fake.mu.Lock()
	fake.status = 0
	fake.mu.Unlock()
	fake.script(say("hi"))
	if r := send(); r.status != 200 {
		t.Fatalf("send: %d %v", r.status, r.body)
	}
	if r := send(); r.status != http.StatusTooManyRequests || r.errorCode() != "daily_limit" {
		t.Errorf("daily limit (2): %d %v", r.status, r.body)
	}
	if r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": strings.Repeat("x", 4001)}); r.status != 422 {
		t.Errorf("oversized message: %d", r.status)
	}
	if st := api.do("GET", "/api/v1/ai/status", nil).data(); st["configured"] != true || st["model"] != "test-model" {
		t.Errorf("status: %v", st)
	}
}

func TestAssistantNotConfigured(t *testing.T) {
	api := newIntegrationAPI(t)
	api.register("noai@example.com")
	conv := api.newConversation()
	r := api.do("POST", "/api/v1/ai/conversations/"+conv+"/messages", map[string]any{"content": "hi"})
	if r.status != http.StatusServiceUnavailable || r.errorCode() != "ai_not_configured" {
		t.Errorf("unconfigured: %d %v", r.status, r.body)
	}
}
