package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

// fakeProvider stands in for GitHub/LeetCode so the shared lifecycle can be tested on its own.
type fakeProvider struct {
	mu           sync.Mutex
	syncErr      error
	gotCreds     *integrations.Credentials
	disconnected *integrations.Credentials
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) Sync(_ context.Context, sc *integrations.SyncContext) (integrations.Stats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotCreds = sc.Credentials
	if f.syncErr != nil {
		return nil, f.syncErr
	}
	return integrations.Stats{"items": 3}, nil
}

func (f *fakeProvider) OnDisconnect(_ context.Context, _ *integrations.Integration, c *integrations.Credentials) error {
	f.disconnected = c
	return errors.New("remote revoke failed") // must not block the local disconnect
}

func (a *testAPI) integrationsService(p integrations.Provider) *integrations.Service {
	svc := integrations.NewService(integrations.NewRepository(a.db), integrations.NewRegistry(p), a.keyring, a.queue, a.rdb,
		slog.New(slog.NewTextHandler(io.Discard, nil)), a.cfg.SyncInterval)
	svc.SetNotifier(a.notifications)
	return svc
}

func (a *testAPI) pendingSyncTasks() int {
	a.t.Helper()
	insp := asynq.NewInspector(a.redisOpt)
	defer insp.Close()
	tasks, err := insp.ListPendingTasks("default")
	if err != nil && !errors.Is(err, asynq.ErrQueueNotFound) {
		a.t.Fatal(err)
	}
	return len(tasks)
}

// resetQueueState drops pending tasks, sync locks and rate-limit counters. (FlushDB would also
// drop asynq's queue registry, which the client caches and will not re-create.)
func (a *testAPI) resetQueueState() {
	a.t.Helper()
	ctx := context.Background()
	insp := asynq.NewInspector(a.redisOpt)
	defer insp.Close()
	if _, err := insp.DeleteAllPendingTasks("default"); err != nil && !errors.Is(err, asynq.ErrQueueNotFound) {
		a.t.Fatal(err)
	}
	for _, pattern := range []string{"ratelimit:*", "integration:sync-queued:*"} {
		keys, _ := a.rdb.Keys(ctx, pattern).Result()
		if len(keys) > 0 {
			a.rdb.Del(ctx, keys...)
		}
	}
}

func (a *testAPI) register(email string) uuid.UUID {
	a.t.Helper()
	r := a.do("POST", "/api/v1/auth/register", map[string]string{"email": email, "password": "a-long-password", "display_name": "T"})
	if r.status != http.StatusCreated {
		a.t.Fatalf("register %s: %d %v", email, r.status, r.body)
	}
	return uuid.MustParse(r.data()["id"].(string))
}

func TestIntegrationLifecycle(t *testing.T) {
	fake := &fakeProvider{}
	api := newIntegrationAPI(t, fake)
	svc := api.integrationsService(fake)
	ctx := context.Background()
	userID := api.register("owner@example.com")

	// Not connected yet: listed as available.
	r := api.do("GET", "/api/v1/integrations", nil)
	list, _ := r.body["data"].([]any)
	if r.status != 200 || len(list) != 1 || list[0].(map[string]any)["connected"] != false {
		t.Fatalf("list before connect: %d %v", r.status, r.body)
	}

	// Connect (what a provider's OAuth callback does).
	const secret = "gho_super_secret_token"
	integ, err := svc.Connect(ctx, integrations.ConnectInput{
		UserID: userID, Provider: "fake", ExternalAccountID: "42", ExternalAccountName: "octocat",
		Credentials: &integrations.Credentials{AccessToken: secret},
	})
	if err != nil {
		t.Fatal(err)
	}

	// The token is sealed at rest and never appears in API responses.
	var ciphertext []byte
	if err := api.db.Raw("SELECT ciphertext FROM integration_credentials WHERE integration_id = ?", integ.ID).Row().Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	if len(ciphertext) == 0 || bytes.Contains(ciphertext, []byte(secret)) {
		t.Fatal("credentials must be stored encrypted")
	}
	r = api.do("GET", "/api/v1/integrations/fake", nil)
	if r.status != 200 || r.data()["external_account_name"] != "octocat" || bytes.Contains(mustJSON(r.body), []byte(secret)) {
		t.Fatalf("get integration: %d %v", r.status, r.body)
	}

	// Connect queued the initial sync; a manual request while it is queued is not duplicated.
	if n := api.pendingSyncTasks(); n != 1 {
		t.Fatalf("pending tasks after connect = %d, want 1", n)
	}
	if r := api.do("POST", "/api/v1/integrations/fake/sync", nil); r.status != http.StatusAccepted {
		t.Fatalf("manual sync: %d %v", r.status, r.body)
	}
	if n := api.pendingSyncTasks(); n != 1 {
		t.Errorf("pending tasks after manual sync = %d, want 1 (deduplicated)", n)
	}
	if r := api.do("POST", "/api/v1/integrations/fake/sync", nil); r.status != http.StatusTooManyRequests {
		t.Errorf("second manual sync within a minute: status %d, want 429", r.status)
	}

	// Worker runs the sync: provider receives decrypted credentials, run is recorded.
	if err := svc.RunSync(ctx, integ.ID, integrations.TriggerConnect, 1); err != nil {
		t.Fatal(err)
	}
	if fake.gotCreds == nil || fake.gotCreds.AccessToken != secret {
		t.Fatalf("provider got credentials %+v", fake.gotCreds)
	}
	r = api.do("GET", "/api/v1/integrations/fake/history", nil)
	runs, _ := r.body["data"].([]any)
	if len(runs) != 1 {
		t.Fatalf("history: %v", r.body)
	}
	run := runs[0].(map[string]any)
	if run["status"] != "succeeded" || run["stats"].(map[string]any)["items"] != float64(3) {
		t.Errorf("run: %v", run)
	}
	if r := api.do("GET", "/api/v1/integrations/fake", nil); r.data()["last_success_at"] == nil || r.data()["status"] != "active" {
		t.Errorf("integration after success: %v", r.data())
	}

	// Revoked credentials: marked reauth_required, the worker does not retry, manual sync refuses.
	fake.syncErr = integrations.ErrReauthRequired
	task, _ := integrations.NewSyncTask(integ.ID, integrations.TriggerSchedule)
	if err := svc.HandleSyncTask(ctx, task); !errors.Is(err, asynq.SkipRetry) {
		t.Errorf("reauth error must skip retries, got %v", err)
	}
	r = api.do("GET", "/api/v1/integrations/fake", nil)
	if r.data()["status"] != "reauth_required" || r.data()["last_error"] == nil {
		t.Errorf("integration after revoke: %v", r.data())
	}
	api.resetQueueState()
	if r := api.do("POST", "/api/v1/integrations/fake/sync", nil); r.status != http.StatusConflict || r.errorCode() != "reauth_required" {
		t.Errorf("sync while reauth required: %d %v", r.status, r.body)
	}

	// Another user can neither see nor touch it.
	intruder := api.as()
	intruder.register("intruder@example.com")
	for _, req := range []struct{ method, path string }{
		{"GET", "/api/v1/integrations/fake"},
		{"GET", "/api/v1/integrations/fake/history"},
		{"POST", "/api/v1/integrations/fake/sync"},
		{"DELETE", "/api/v1/integrations/fake"},
	} {
		if r := intruder.do(req.method, req.path, nil); r.status != http.StatusNotFound {
			t.Errorf("intruder %s %s: status %d, want 404", req.method, req.path, r.status)
		}
	}
	if r := api.do("GET", "/api/v1/integrations/nope", nil); r.status != http.StatusNotFound {
		t.Errorf("unknown provider: %d", r.status)
	}

	// Disconnect: remote revoke attempted with the real token (its failure is tolerated), everything local is gone.
	if r := api.do("DELETE", "/api/v1/integrations/fake", nil); r.status != http.StatusNoContent {
		t.Fatalf("disconnect: %d %v", r.status, r.body)
	}
	if fake.disconnected == nil || fake.disconnected.AccessToken != secret {
		t.Error("OnDisconnect must receive the decrypted credentials")
	}
	var remaining int64
	api.db.Raw(`SELECT (SELECT count(*) FROM integrations) + (SELECT count(*) FROM integration_credentials)
	            + (SELECT count(*) FROM sync_history)`).Scan(&remaining)
	if remaining != 0 {
		t.Errorf("%d rows left after disconnect", remaining)
	}

	// A sync queued before the disconnect is a harmless no-op.
	if err := svc.RunSync(ctx, integ.ID, integrations.TriggerSchedule, 1); err != nil {
		t.Errorf("sync after disconnect: %v", err)
	}
}

func TestScheduledSyncPicksUpDueIntegrations(t *testing.T) {
	fake := &fakeProvider{}
	api := newIntegrationAPI(t, fake)
	svc := api.integrationsService(fake)
	ctx := context.Background()

	integ, err := svc.Connect(ctx, integrations.ConnectInput{UserID: api.register("due@example.com"), Provider: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RunSync(ctx, integ.ID, integrations.TriggerConnect, 1); err != nil {
		t.Fatal(err)
	}
	api.resetQueueState()

	if n, _ := svc.EnqueueDue(ctx); n != 0 {
		t.Errorf("freshly synced integration enqueued (%d)", n)
	}
	api.db.Exec("UPDATE integrations SET last_sync_started_at = now() - interval '2 hours'")
	if n, _ := svc.EnqueueDue(ctx); n != 1 || api.pendingSyncTasks() != 1 {
		t.Errorf("stale integration not enqueued: n=%d pending=%d", n, api.pendingSyncTasks())
	}
}

func TestRetryDelayHonoursRateLimits(t *testing.T) {
	task := asynq.NewTask(integrations.TypeSync, nil)
	if d := integrations.RetryDelay(1, &integrations.RateLimitedError{RetryAfter: 7 * time.Minute}, task); d != 7*time.Minute {
		t.Errorf("rate-limited delay = %s, want 7m", d)
	}
	if d := integrations.RetryDelay(1, errors.New("boom"), task); d <= 0 {
		t.Errorf("default backoff must be positive, got %s", d)
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
