package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/github"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// fakeGitHub implements the slice of github.com + api.github.com that LifeOS uses.
type fakeGitHub struct {
	mu            sync.Mutex
	srv           *httptest.Server
	challenge     string            // PKCE challenge seen at /login/oauth/authorize
	validTokens   map[string]bool   // access tokens the API accepts
	refreshTokens map[string]string // refresh token -> next generation suffix
	revoked       []string
	rateLimited   bool
	denied        map[string]bool // API paths answered 403 "Resource not accessible by integration"
	tokenGen      int
	userID        int64
	email         string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{validTokens: map[string]bool{}, refreshTokens: map[string]string{}, userID: 1001, email: "mona@example.com"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) issueTokens() map[string]any {
	f.tokenGen++
	access, refresh := fmt.Sprintf("tok-%d", f.tokenGen), fmt.Sprintf("ref-%d", f.tokenGen)
	f.validTokens[access] = true
	f.refreshTokens[refresh] = access
	return map[string]any{"access_token": access, "refresh_token": refresh, "expires_in": 28800, "refresh_token_expires_in": 15897600, "token_type": "bearer"}
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if f.denied[r.URL.Path] {
		w.WriteHeader(http.StatusForbidden)
		write(map[string]string{"message": "Resource not accessible by integration"})
		return
	}

	if r.URL.Path == "/login/oauth/access_token" {
		_ = r.ParseForm()
		if r.Form.Get("client_secret") != "secret" {
			write(map[string]string{"error": "incorrect_client_credentials"})
			return
		}
		if r.Form.Get("grant_type") == "refresh_token" {
			if _, ok := f.refreshTokens[r.Form.Get("refresh_token")]; !ok {
				write(map[string]string{"error": "bad_refresh_token"})
				return
			}
			delete(f.refreshTokens, r.Form.Get("refresh_token")) // refresh tokens are single-use
			write(f.issueTokens())
			return
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if r.Form.Get("code") != "good-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
			write(map[string]string{"error": "bad_verification_code"})
			return
		}
		write(f.issueTokens())
		return
	}
	if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/applications/") {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.revoked = append(f.revoked, body["access_token"])
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if !f.validTokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.rateLimited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(10*time.Minute).Unix()))
		w.WriteHeader(http.StatusForbidden)
		return
	}

	now := time.Now().UTC()
	switch r.URL.Path {
	case "/user":
		write(map[string]any{"id": f.userID, "login": "octocat", "name": "Mona Lisa"})
	case "/user/emails":
		write([]map[string]any{{"email": "old@example.com", "primary": false, "verified": true}, {"email": f.email, "primary": true, "verified": true}})
	case "/user/installations":
		write(map[string]any{"installations": []map[string]any{{"id": 7}}})
	case "/user/installations/7/repositories":
		if r.URL.Query().Get("page") == "2" {
			write(map[string]any{"repositories": []any{repoJSON(2, "stale", now.AddDate(0, 0, -200), 1)}})
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/installations/7/repositories?per_page=100&page=2>; rel="next"`, f.srv.URL))
		write(map[string]any{"repositories": []any{repoJSON(1, "active", now.Add(-time.Hour), 10)}})
	case "/repos/octocat/active/languages":
		write(map[string]int{"Go": 9000, "TypeScript": 1000})
	case "/repos/octocat/active/commits":
		write([]map[string]any{
			{"sha": "aaa", "html_url": "https://github.com/c/aaa", "commit": map[string]any{"message": "Add auth\n\nlong body", "author": map[string]any{"date": now.Add(-2 * time.Hour)}}},
			{"sha": "bbb", "html_url": "https://github.com/c/bbb", "commit": map[string]any{"message": "Fix bug", "author": map[string]any{"date": now.AddDate(0, 0, -3)}}},
		})
	case "/repos/octocat/active/pulls":
		write([]map[string]any{
			issueJSON(11, 1, "Open PR", "open", now.Add(-time.Hour), nil),
			issueJSON(12, 2, "Merged PR", "closed", now.Add(-2*time.Hour), &now),
		})
	case "/repos/octocat/active/issues":
		pr := issueJSON(11, 1, "Open PR", "open", now, nil)
		pr["pull_request"] = map[string]any{}
		write([]map[string]any{issueJSON(21, 3, "A bug", "open", now.Add(-time.Hour), nil), pr})
	case "/repos/octocat/active/actions/runs":
		write(map[string]any{"workflow_runs": []map[string]any{{
			"id": 31, "name": "CI", "event": "push", "status": "completed", "conclusion": "failure",
			"head_branch": "main", "html_url": "https://github.com/r/31", "updated_at": now.Add(-time.Hour),
		}}})
	case "/repos/octocat/active/releases":
		write([]map[string]any{
			{"id": 41, "tag_name": "v1.2.0", "name": "Spring", "draft": false, "prerelease": false, "html_url": "https://github.com/rel/41", "published_at": now.AddDate(0, 0, -10)},
			{"id": 42, "tag_name": "v1.3.0-draft", "name": "", "draft": true, "html_url": "https://github.com/rel/42"},
		})
	case "/graphql":
		days := []map[string]any{}
		for i := 2; i >= 0; i-- {
			days = append(days, map[string]any{"date": now.AddDate(0, 0, -i).Format("2006-01-02"), "contributionCount": i + 1})
		}
		write(map[string]any{"data": map[string]any{"viewer": map[string]any{"contributionsCollection": map[string]any{
			"contributionCalendar": map[string]any{"weeks": []any{map[string]any{"contributionDays": days}}}}}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func repoJSON(id int64, name string, pushed time.Time, stars int) map[string]any {
	return map[string]any{
		"id": id, "name": name, "full_name": "octocat/" + name, "owner": map[string]any{"login": "octocat"},
		"private": id == 1, "html_url": "https://github.com/octocat/" + name, "default_branch": "main",
		"language": "Go", "stargazers_count": stars, "forks_count": 1, "open_issues_count": 1,
		"pushed_at": pushed, "created_at": pushed.AddDate(-1, 0, 0), "updated_at": pushed,
	}
}

func issueJSON(id int64, number int, title, state string, updated time.Time, merged *time.Time) map[string]any {
	return map[string]any{
		"id": id, "number": number, "title": title, "state": state, "html_url": fmt.Sprintf("https://github.com/i/%d", id),
		"user": map[string]any{"login": "octocat"}, "created_at": updated.Add(-time.Hour), "updated_at": updated, "merged_at": merged,
	}
}

type githubTest struct {
	*testAPI
	gh       *fakeGitHub
	provider *github.Provider
	svc      *integrations.Service
}

func newGitHubTest(t *testing.T) *githubTest {
	gh := newFakeGitHub(t)
	var provider *github.Provider
	api := newIntegrationAPIWith(t, func(cfg *config.Config, db *gorm.DB, n notify.Notifier) []integrations.Provider {
		cfg.GitHub = config.GitHubConfig{
			ClientID: "Iv1.test", ClientSecret: "secret", AppSlug: "lifeos-test",
			CallbackURL: "http://localhost:8000/api/v1/auth/github/callback",
			APIBaseURL:  gh.srv.URL, OAuthBaseURL: gh.srv.URL,
		}
		provider = github.NewProvider(github.NewClient(cfg.GitHub), github.NewStore(db), n)
		return []integrations.Provider{provider}
	})
	svc := integrations.NewService(integrations.NewRepository(api.db), integrations.NewRegistry(provider), api.keyring,
		api.queue, api.rdb, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)
	svc.SetNotifier(api.notifications)
	return &githubTest{testAPI: api, gh: gh, provider: provider, svc: svc}
}

// oauthRoundTrip starts a GitHub flow at startPath, then plays the browser returning from GitHub.
// It returns the final redirect Location.
func (g *githubTest) oauthRoundTrip(startPath, code string, tamper func(state string) (string, string)) string {
	g.t.Helper()
	start := g.rawRequest("GET", startPath, nil)
	if start.Code != http.StatusFound {
		g.t.Fatalf("start %s: status %d %s", startPath, start.Code, start.Body.String())
	}
	authURL, _ := url.Parse(start.Header().Get("Location"))
	q := authURL.Query()
	if authURL.Path != "/login/oauth/authorize" || q.Get("client_id") != "Iv1.test" || q.Get("code_challenge_method") != "S256" {
		g.t.Fatalf("unexpected authorize URL %s", authURL)
	}
	g.gh.mu.Lock()
	g.gh.challenge = q.Get("code_challenge")
	g.gh.mu.Unlock()

	var stateCookie *http.Cookie
	for _, c := range start.Result().Cookies() {
		if c.Name == "lifeos_github_state" {
			stateCookie = c
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly {
		g.t.Fatal("start must pin the state to the browser with an HttpOnly cookie")
	}
	state, cookieValue := q.Get("state"), stateCookie.Value
	if tamper != nil {
		state, cookieValue = tamper(state)
	}
	cb := g.rawRequest("GET", "/api/v1/auth/github/callback?code="+code+"&state="+url.QueryEscape(state),
		&http.Cookie{Name: "lifeos_github_state", Value: cookieValue})
	if cb.Code != http.StatusFound {
		g.t.Fatalf("callback: status %d %s", cb.Code, cb.Body.String())
	}
	return cb.Header().Get("Location")
}

// rawRequest sends a browser-style request with the session cookie (and any extra cookie),
// capturing a new session cookie if one is set.
func (g *githubTest) rawRequest(method, path string, extra *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if g.cookie != nil {
		req.AddCookie(g.cookie)
	}
	if extra != nil {
		req.AddCookie(extra)
	}
	w := httptest.NewRecorder()
	g.router.ServeHTTP(w, req)
	for _, c := range w.Result().Cookies() {
		if c.Name == "lifeos_session" && c.MaxAge > 0 {
			g.cookie = c
		}
	}
	return w
}

func (g *githubTest) integrationID(email string) uuid.UUID {
	var id uuid.UUID
	if err := g.db.Raw(`SELECT i.id FROM integrations i JOIN users u ON u.id = i.user_id
	                    WHERE u.email = ? AND i.provider = 'github'`, email).Row().Scan(&id); err != nil {
		g.t.Fatalf("github integration for %s: %v", email, err)
	}
	return id
}

func TestGitHubSignInSyncAndDisconnect(t *testing.T) {
	g := newGitHubTest(t)
	ctx := context.Background()

	if r := g.do("GET", "/api/v1/auth/providers", nil); r.data()["github"] != true {
		t.Fatalf("providers: %v", r.body)
	}

	// Sign in with GitHub creates a password-less account and signs the browser in.
	if loc := g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil); loc != testOrigin+"/dashboard" {
		t.Fatalf("login redirect = %s", loc)
	}
	r := g.do("GET", "/api/v1/users/me", nil)
	if r.status != 200 || r.data()["email"] != "mona@example.com" || r.data()["display_name"] != "Mona Lisa" {
		t.Fatalf("me after github sign-in: %d %v", r.status, r.body)
	}
	if r := g.do("POST", "/api/v1/auth/login", map[string]string{"email": "mona@example.com", "password": "anything-at-all"}); r.status != 401 {
		t.Errorf("password login on a GitHub-only account must fail, got %d", r.status)
	}

	// GitHub is connected as a data source and its first sync is queued.
	r = g.do("GET", "/api/v1/integrations/github", nil)
	if r.status != 200 || r.data()["external_account_name"] != "octocat" {
		t.Fatalf("github integration: %d %v", r.status, r.body)
	}
	if n := g.pendingSyncTasks(); n != 1 {
		t.Errorf("pending syncs = %d, want 1", n)
	}

	// The worker syncs.
	integID := g.integrationID("mona@example.com")
	if err := g.svc.RunSync(ctx, integID, integrations.TriggerConnect, 1); err != nil {
		t.Fatalf("sync: %v", err)
	}
	r = g.do("GET", "/api/v1/integrations/github/history", nil)
	run := r.body["data"].([]any)[0].(map[string]any)
	stats := run["stats"].(map[string]any)
	if run["status"] != "succeeded" || stats["repositories"] != float64(2) || stats["commits"] != float64(2) ||
		stats["pull_requests"] != float64(2) || stats["issues"] != float64(1) || stats["contribution_days"] != float64(3) {
		t.Fatalf("sync run: %v", run)
	}

	o := g.do("GET", "/api/v1/github/overview", nil).data()
	want := map[string]float64{"repositories": 2, "stars": 11, "open_pull_requests": 1, "open_issues": 1,
		"commits_30d": 2, "failed_runs_7d": 1, "inactive_repos": 1, "contributions_30d": 6}
	for k, v := range want {
		if o[k] != v {
			t.Errorf("overview %s = %v, want %v", k, o[k], v)
		}
	}
	if langs := o["languages"].(map[string]any); langs["Go"] != float64(9000) {
		t.Errorf("languages: %v", langs)
	}
	repos := g.do("GET", "/api/v1/github/repositories", nil).body["data"].([]any)
	if first := repos[0].(map[string]any); first["full_name"] != "octocat/active" || first["latest_run_conclusion"] != "failure" || first["inactive"] != false {
		t.Errorf("repositories[0]: %v", first)
	}
	activity := g.do("GET", "/api/v1/github/activity?limit=10", nil).body["data"].([]any)
	if len(activity) != 5 { // 2 commits + 2 PRs + 1 issue
		t.Errorf("activity has %d items, want 5", len(activity))
	}
	trimmed := false
	for _, a := range activity {
		trimmed = trimmed || a.(map[string]any)["title"] == "Add auth"
	}
	if !trimmed {
		t.Error("commit message should be trimmed to its first line")
	}
	if runs := g.do("GET", "/api/v1/github/workflow-runs?failed=true", nil).body["data"].([]any); len(runs) != 1 {
		t.Errorf("failed runs: %v", runs)
	}
	if days := g.do("GET", "/api/v1/github/contributions?days=30", nil).body["data"].([]any); len(days) != 3 {
		t.Errorf("contributions: %v", days)
	}

	// Developer analytics combine it: only PRs/issues authored by the user count.
	totals := sumDays(g.testAPI, 30)
	if totals["commits"] != 2 || totals["pull_requests_opened"] != 2 || totals["pull_requests_merged"] != 1 ||
		totals["issues_opened"] != 1 || totals["github_contributions"] != 6 {
		t.Errorf("analytics totals: %v", totals)
	}

	// A second sync is idempotent.
	if err := g.svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1); err != nil {
		t.Fatal(err)
	}
	var commits int64
	g.db.Raw("SELECT count(*) FROM github_commits").Scan(&commits)
	if commits != 2 {
		t.Errorf("commits after resync = %d, want 2", commits)
	}
	// The first sync stays quiet; later syncs alert on fresh CI failures, once per run.
	_ = g.svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1)
	ci := 0
	for _, title := range g.notificationTitles() {
		if title == "CI failed: octocat/active · CI" {
			ci++
		}
	}
	if ci != 1 {
		t.Errorf("CI failure notifications = %d, want 1: %v", ci, g.notificationTitles())
	}

	// Signing in again recognises the linked GitHub identity.
	g.do("POST", "/api/v1/auth/logout", nil)
	g.cookie = nil
	if loc := g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil); loc != testOrigin+"/dashboard" {
		t.Fatalf("second login redirect = %s", loc)
	}
	var users int64
	g.db.Raw("SELECT count(*) FROM users").Scan(&users)
	if users != 1 {
		t.Errorf("returning GitHub user created a duplicate account (%d users)", users)
	}

	// Disconnect revokes the grant on GitHub with the current token and removes all synced data.
	creds, _ := g.svc.LoadCredentials(ctx, integID)
	if r := g.do("DELETE", "/api/v1/integrations/github", nil); r.status != http.StatusNoContent {
		t.Fatalf("disconnect: %d", r.status)
	}
	if len(g.gh.revoked) != 1 || g.gh.revoked[0] != creds.AccessToken {
		t.Errorf("revoked tokens = %v, want [%s]", g.gh.revoked, creds.AccessToken)
	}
	var left int64
	g.db.Raw(`SELECT (SELECT count(*) FROM github_repositories) + (SELECT count(*) FROM github_commits)
	          + (SELECT count(*) FROM github_contribution_days)`).Scan(&left)
	if left != 0 {
		t.Errorf("%d GitHub rows left after disconnect", left)
	}
	// Signing in still works (identity kept) but does not silently reconnect the data source.
	g.cookie = nil
	g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil)
	if r := g.do("GET", "/api/v1/integrations/github", nil); r.status != http.StatusNotFound {
		t.Errorf("sign-in after disconnect re-created the integration (status %d)", r.status)
	}
}

func TestGitHubCallbackRejectsForgedOrReplayedState(t *testing.T) {
	g := newGitHubTest(t)
	cases := map[string]func(state string) (string, string){
		"cookie mismatch": func(s string) (string, string) { return s, "someone-elses-state" },
		"unknown state":   func(string) (string, string) { return "forged", "forged" },
	}
	for name, tamper := range cases {
		if loc := g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", tamper); !strings.Contains(loc, "github_error=state_invalid") {
			t.Errorf("%s: redirect = %s", name, loc)
		}
	}
	if g.cookie != nil {
		t.Error("a rejected callback must not sign anyone in")
	}
	if loc := g.oauthRoundTrip("/api/v1/auth/github/login", "bad-code", nil); !strings.Contains(loc, "github_error=exchange_failed") {
		t.Errorf("bad code: redirect = %s", loc)
	}
}

func TestGitHubSignInRefusesEmailOfExistingAccount(t *testing.T) {
	g := newGitHubTest(t)
	g.register("mona@example.com") // someone registered this email with a password
	g.cookie = nil

	if loc := g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil); loc != testOrigin+"/login?github_error=email_in_use" {
		t.Fatalf("redirect = %s", loc)
	}
	if g.cookie != nil {
		t.Error("must not sign in to the existing account")
	}
	var links int64
	g.db.Raw("SELECT count(*) FROM oauth_accounts").Scan(&links)
	if links != 0 {
		t.Error("must not link GitHub to an account by email")
	}
}

func TestGitHubConnectFromSettingsLinksIdentity(t *testing.T) {
	g := newGitHubTest(t)
	userID := g.register("dev@example.com")

	if loc := g.oauthRoundTrip("/api/v1/integrations/github/connect", "good-code", nil); loc != testOrigin+"/settings/integrations?connected=github" {
		t.Fatalf("connect redirect = %s", loc)
	}
	var linked uuid.UUID
	g.db.Raw("SELECT user_id FROM oauth_accounts WHERE provider = 'github' AND provider_user_id = '1001'").Row().Scan(&linked)
	if linked != userID {
		t.Fatalf("identity linked to %s, want %s", linked, userID)
	}

	// The linked GitHub account can now sign in to this same user.
	g.cookie = nil
	g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil)
	if r := g.do("GET", "/api/v1/users/me", nil); r.data()["email"] != "dev@example.com" {
		t.Errorf("GitHub sign-in landed on %v", r.data()["email"])
	}

	// A different LifeOS user cannot claim the same GitHub account.
	other := &githubTest{testAPI: g.as(), gh: g.gh, provider: g.provider, svc: g.svc}
	other.register("other@example.com")
	if loc := other.oauthRoundTrip("/api/v1/integrations/github/connect", "good-code", nil); !strings.Contains(loc, "github_error=linked_to_another_user") {
		t.Errorf("second user connect redirect = %s", loc)
	}
}

func TestGitHubSyncRefreshesExpiredTokenAndDetectsRevocation(t *testing.T) {
	g := newGitHubTest(t)
	ctx := context.Background()
	g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil)
	integID := g.integrationID("mona@example.com")

	// GitHub stops accepting the access token: sync refreshes and stores the rotated pair.
	g.gh.mu.Lock()
	g.gh.validTokens = map[string]bool{}
	g.gh.mu.Unlock()
	if err := g.svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1); err != nil {
		t.Fatalf("sync with expired token: %v", err)
	}
	creds, _ := g.svc.LoadCredentials(ctx, integID)
	if creds.AccessToken != "tok-2" || creds.RefreshToken != "ref-2" {
		t.Fatalf("stored credentials after refresh: %s / %s", creds.AccessToken, creds.RefreshToken)
	}

	// Rate limited: the error tells the worker when to retry.
	g.gh.mu.Lock()
	g.gh.rateLimited = true
	g.gh.mu.Unlock()
	err := g.svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1)
	var rl *integrations.RateLimitedError
	if !errors.As(err, &rl) || rl.RetryAfter < 9*time.Minute {
		t.Fatalf("rate-limited sync error = %v", err)
	}
	g.gh.mu.Lock()
	g.gh.rateLimited = false

	// The user revoked the app on GitHub: tokens and refresh tokens are dead.
	g.gh.validTokens = map[string]bool{}
	g.gh.refreshTokens = map[string]string{}
	g.gh.mu.Unlock()
	if err := g.svc.RunSync(ctx, integID, integrations.TriggerSchedule, 1); !errors.Is(err, integrations.ErrReauthRequired) {
		t.Fatalf("sync after revocation: %v", err)
	}
	if r := g.do("GET", "/api/v1/integrations/github", nil); r.data()["status"] != "reauth_required" {
		t.Errorf("status after revocation: %v", r.data()["status"])
	}
}

// sumDays totals each numeric field of /analytics/developer over the last n days.
func sumDays(api *testAPI, n int) map[string]float64 {
	api.t.Helper()
	r := api.do("GET", fmt.Sprintf("/api/v1/analytics/developer?days=%d", n), nil)
	days, _ := r.data()["days"].([]any)
	if r.status != 200 || len(days) != n {
		api.t.Fatalf("analytics: %d, %d days", r.status, len(days))
	}
	out := map[string]float64{}
	for _, d := range days {
		for k, v := range d.(map[string]any) {
			if f, ok := v.(float64); ok {
				out[k] += f
			}
		}
	}
	return out
}

func TestGitHubSyncSkipsDataWithoutPermission(t *testing.T) {
	g := newGitHubTest(t)
	// The app was installed without the Issues and Actions permissions.
	g.gh.mu.Lock()
	g.gh.denied = map[string]bool{"/repos/octocat/active/issues": true, "/repos/octocat/active/actions/runs": true}
	g.gh.mu.Unlock()
	g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil)
	integID := g.integrationID("mona@example.com")
	if err := g.svc.RunSync(context.Background(), integID, integrations.TriggerConnect, 1); err != nil {
		t.Fatalf("sync failed instead of skipping: %v", err)
	}
	run := g.do("GET", "/api/v1/integrations/github/history", nil).body["data"].([]any)[0].(map[string]any)
	stats := run["stats"].(map[string]any)
	if run["status"] != "succeeded" || stats["commits"] != float64(2) || stats["pull_requests"] != float64(2) ||
		stats["skipped_issues"] != float64(1) || stats["skipped_workflow runs"] != float64(1) {
		t.Fatalf("sync run: %v", run)
	}
	// The user is told exactly which permissions to grant.
	titles := strings.Join(g.notificationTitles(), " | ")
	if !strings.Contains(titles, "GitHub: LifeOS can't read issues") || !strings.Contains(titles, "GitHub: LifeOS can't read workflow runs") {
		t.Errorf("notifications: %s", titles)
	}
	var body string
	g.db.Raw(`SELECT body FROM notifications WHERE title = 'GitHub: LifeOS can''t read workflow runs'`).Scan(&body)
	if !strings.Contains(body, `"Actions"`) || !strings.Contains(body, "on /repos/octocat/active/actions/runs: Resource not accessible by integration") {
		t.Errorf("notification body: %s", body)
	}
}

func TestGitHubHealthAndReports(t *testing.T) {
	g := newGitHubTest(t)
	g.oauthRoundTrip("/api/v1/auth/github/login", "good-code", nil)
	if err := g.svc.RunSync(context.Background(), g.integrationID("mona@example.com"), integrations.TriggerConnect, 1); err != nil {
		t.Fatalf("sync: %v", err)
	}
	health := g.do("GET", "/api/v1/github/health", nil)
	if health.status != 200 {
		t.Fatalf("health: %d %v", health.status, health.body)
	}
	var active map[string]any
	for _, h := range health.body["data"].([]any) {
		if m := h.(map[string]any); m["full_name"] == "octocat/active" {
			active = m
		}
	}
	if active == nil {
		t.Fatalf("no health for octocat/active: %v", health.body)
	}
	signals := map[string]map[string]any{}
	for _, s := range active["signals"].([]any) {
		m := s.(map[string]any)
		signals[m["key"].(string)] = m
	}
	// Pushed an hour ago, its only CI run failed, the open PR is new, a release 10 days ago.
	if signals["activity"]["status"] != "good" || signals["ci"]["status"] != "bad" || signals["pull_requests"]["status"] != "good" || signals["releases"]["status"] != "good" {
		t.Errorf("signals: %v", signals)
	}
	if !strings.Contains(signals["pull_requests"]["detail"].(string), "(1 open)") { // counts actually scanned
		t.Errorf("pull request detail: %v", signals["pull_requests"]["detail"])
	}
	if !strings.Contains(signals["ci"]["detail"].(string), "0% of the last 1 runs") {
		t.Errorf("ci detail: %v", signals["ci"]["detail"])
	}
	if lr := active["last_release"].(map[string]any); lr["tag_name"] != "v1.2.0" { // the draft is ignored
		t.Errorf("last release: %v", lr)
	}
	if active["score"] != float64(25+5+20+15+15) || active["grade"] != "B" { // 80: grade B (70–84)
		t.Errorf("score %v grade %v", active["score"], active["grade"])
	}

	// Project activity report: weekly buckets plus releases.
	rep := g.do("GET", "/api/v1/github/repositories/"+active["repository_id"].(string)+"/report?weeks=4", nil)
	if rep.status != 200 {
		t.Fatalf("report: %d %v", rep.status, rep.body)
	}
	weeks := rep.data()["weeks"].([]any)
	tot := map[string]float64{}
	for _, w := range weeks {
		for k, v := range w.(map[string]any) {
			if f, ok := v.(float64); ok {
				tot[k] += f
			}
		}
	}
	if len(weeks) != 4 || tot["commits"] != 2 || tot["pull_requests_opened"] != 2 || tot["pull_requests_merged"] != 1 || tot["releases"] != 1 {
		t.Errorf("weeks: %d totals %v", len(weeks), tot)
	}
	if rels := rep.data()["releases"].([]any); len(rels) != 2 {
		t.Errorf("releases: %v", rels)
	}
	// Another user can't read it.
	other := g.as()
	other.register("nosy@example.com")
	if r := other.do("GET", "/api/v1/github/repositories/"+active["repository_id"].(string)+"/report", nil); r.status != 404 {
		t.Errorf("other user report: %d", r.status)
	}
}
