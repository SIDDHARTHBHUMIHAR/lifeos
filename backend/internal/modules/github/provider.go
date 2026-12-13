package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// Sync limits keep one run well inside GitHub's 5,000 requests/hour for user tokens.
const (
	firstSyncLookback  = 90 * 24 * time.Hour
	maxActiveRepos     = 50 // repositories whose activity is fetched per run, most recently pushed first
	maxPagesPerListing = 5  // 500 items per repository per listing
	refreshSkew        = 5 * time.Minute
)

// Provider implements integrations.Provider for GitHub.
type Provider struct {
	client   *Client
	store    *Store
	notifier notify.Notifier // optional
}

func NewProvider(client *Client, store *Store, notifier notify.Notifier) *Provider {
	return &Provider{client: client, store: store, notifier: notifier}
}

func (p *Provider) Name() string { return ProviderName }

// OnDisconnect revokes the user's authorisation of the app on GitHub.
func (p *Provider) OnDisconnect(ctx context.Context, _ *integrations.Integration, creds *integrations.Credentials) error {
	if creds == nil || creds.AccessToken == "" {
		return nil
	}
	return p.client.RevokeGrant(ctx, creds.AccessToken)
}

// syncRun carries per-run state: the current token, refreshed at most once on a 401.
type syncRun struct {
	p         *Provider
	sc        *integrations.SyncContext
	creds     *integrations.Credentials
	refreshed bool
	stats     integrations.Stats
}

func (p *Provider) Sync(ctx context.Context, sc *integrations.SyncContext) (integrations.Stats, error) {
	if sc.Credentials == nil || sc.Credentials.AccessToken == "" {
		return nil, integrations.ErrReauthRequired
	}
	r := &syncRun{p: p, sc: sc, creds: sc.Credentials, stats: integrations.Stats{}}
	if c := r.creds; c.AccessExpiresAt != nil && time.Until(*c.AccessExpiresAt) < refreshSkew {
		if err := r.refresh(ctx); err != nil {
			return nil, err
		}
	}
	if err := r.run(ctx); err != nil {
		return nil, err
	}
	return r.stats, nil
}

func (r *syncRun) run(ctx context.Context) error {
	integ := r.sc.Integration
	repos, err := r.listRepositories(ctx)
	if err != nil {
		return fmt.Errorf("list repositories: %w", err)
	}

	now := time.Now().UTC()
	rows := make([]Repository, 0, len(repos))
	keep := make([]int64, 0, len(repos))
	for _, gr := range repos {
		rows = append(rows, repositoryRow(gr, integ.ID, integ.UserID, now))
		keep = append(keep, gr.ID)
	}
	ids, err := r.p.store.UpsertRepositories(ctx, integ.ID, rows)
	if err != nil {
		return err
	}
	pruned, err := r.p.store.PruneRepositories(ctx, integ.ID, keep)
	if err != nil {
		return err
	}
	r.stats["repositories"] = len(rows)
	r.stats["repositories_removed"] = int(pruned)

	// Fetch activity only for repositories pushed since the last good sync.
	since := now.Add(-firstSyncLookback)
	if integ.LastSuccessAt != nil {
		since = integ.LastSuccessAt.Add(-24 * time.Hour) // overlap absorbs clock skew and late pushes
	}
	active := make([]ghRepo, 0)
	for _, gr := range repos {
		if gr.PushedAt != nil && gr.PushedAt.After(since) {
			active = append(active, gr)
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].PushedAt.After(*active[j].PushedAt) })
	if len(active) > maxActiveRepos {
		active = active[:maxActiveRepos]
	}

	login := ""
	if integ.ExternalAccountName != nil {
		login = *integ.ExternalAccountName
	}
	for _, gr := range active {
		if err := r.syncRepository(ctx, gr, ids[gr.ID], login, since); err != nil {
			if errors.Is(err, errNotFound) {
				continue // access removed mid-run; pruned next time
			}
			return fmt.Errorf("sync %s: %w", gr.FullName, err)
		}
	}
	r.stats["active_repositories"] = len(active)

	if err := r.syncContributions(ctx); err != nil {
		return fmt.Errorf("contributions: %w", err)
	}
	return nil
}

// listRepositories returns every repository the user has granted the app access to, across installations.
func (r *syncRun) listRepositories(ctx context.Context) ([]ghRepo, error) {
	var inst ghInstallations
	if err := r.get(ctx, "/user/installations?per_page=100", &inst); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var out []ghRepo
	for _, in := range inst.Installations {
		next := fmt.Sprintf("/user/installations/%d/repositories?per_page=100", in.ID)
		for page := 0; next != "" && page < 20; page++ {
			var res ghInstallationRepos
			var err error
			next, err = r.getPage(ctx, next, &res)
			if err != nil {
				return nil, err
			}
			for _, repo := range res.Repositories {
				if !seen[repo.ID] {
					seen[repo.ID] = true
					out = append(out, repo)
				}
			}
		}
	}
	return out, nil
}

func (r *syncRun) syncRepository(ctx context.Context, gr ghRepo, repoID uuid.UUID, login string, since time.Time) error {
	integ := r.sc.Integration
	base := "/repos/" + gr.FullName
	sinceParam := url.QueryEscape(since.Format(time.RFC3339))

	var languages map[string]any
	if err := r.optional(ctx, "languages", "Metadata", r.get(ctx, base+"/languages", &languages)); err != nil {
		return err
	}
	if err := r.p.store.SetLanguages(ctx, repoID, languages); err != nil {
		return err
	}

	// Commits authored by the user. An empty repository answers 409, which is not an error here.
	var commits []Commit
	err := r.pages(ctx, base+"/commits?per_page=100&author="+url.QueryEscape(login)+"&since="+sinceParam, func(next string) (string, error) {
		var page []ghCommit
		n, err := r.getPage(ctx, next, &page)
		for _, c := range page {
			commits = append(commits, Commit{
				RepositoryID: repoID, UserID: integ.UserID, SHA: c.SHA, HTMLURL: c.HTMLURL,
				Message: firstLine(c.Commit.Message, 500), AuthoredAt: c.Commit.Author.Date,
			})
		}
		return n, err
	})
	if err != nil && !isStatus(err, 409) {
		if err := r.optional(ctx, "commits", "Contents", err); err != nil {
			return err
		}
	}
	if err := r.p.store.UpsertCommits(ctx, commits); err != nil {
		return err
	}
	r.stats["commits"] += len(commits)

	// Pull requests, newest update first; stop once past the window.
	var prs []PullRequest
	err = r.pages(ctx, base+"/pulls?state=all&sort=updated&direction=desc&per_page=100", func(next string) (string, error) {
		var page []ghIssue
		n, err := r.getPage(ctx, next, &page)
		for _, pr := range page {
			if pr.UpdatedAt.Before(since) {
				return "", err
			}
			prs = append(prs, PullRequest{
				RepositoryID: repoID, UserID: integ.UserID, GitHubID: pr.ID, Number: pr.Number,
				Title: truncate(pr.Title, 500), State: pr.State, Draft: pr.Draft, AuthorLogin: pr.User.Login,
				HTMLURL: pr.HTMLURL, GitHubCreatedAt: pr.CreatedAt, GitHubUpdatedAt: pr.UpdatedAt,
				ClosedAt: pr.ClosedAt, MergedAt: pr.MergedAt,
			})
		}
		return n, err
	})
	if err := r.optional(ctx, "pull requests", "Pull requests", err); err != nil {
		return err
	}
	if err := r.p.store.UpsertPullRequests(ctx, prs); err != nil {
		return err
	}
	r.stats["pull_requests"] += len(prs)

	// Issues updated in the window. The issues API also returns PRs; skip those.
	var issues []Issue
	err = r.pages(ctx, base+"/issues?state=all&per_page=100&since="+sinceParam, func(next string) (string, error) {
		var page []ghIssue
		n, err := r.getPage(ctx, next, &page)
		for _, is := range page {
			if is.PullRequest != nil {
				continue
			}
			issues = append(issues, Issue{
				RepositoryID: repoID, UserID: integ.UserID, GitHubID: is.ID, Number: is.Number,
				Title: truncate(is.Title, 500), State: is.State, AuthorLogin: is.User.Login, HTMLURL: is.HTMLURL,
				GitHubCreatedAt: is.CreatedAt, GitHubUpdatedAt: is.UpdatedAt, ClosedAt: is.ClosedAt,
			})
		}
		return n, err
	})
	if err := r.optional(ctx, "issues", "Issues", err); err != nil {
		return err
	}
	if err := r.p.store.UpsertIssues(ctx, issues); err != nil {
		return err
	}
	r.stats["issues"] += len(issues)

	// Latest workflow runs (enough to show status and flag failures).
	var runs ghWorkflowRuns
	if err := r.get(ctx, base+"/actions/runs?per_page=20", &runs); err != nil && !errors.Is(err, errNotFound) {
		if err := r.optional(ctx, "workflow runs", "Actions", err); err != nil {
			return err
		}
	}
	rows := make([]WorkflowRun, 0, len(runs.WorkflowRuns))
	for _, w := range runs.WorkflowRuns {
		rows = append(rows, WorkflowRun{
			RepositoryID: repoID, UserID: integ.UserID, GitHubID: w.ID, Name: truncate(w.Name, 200), Event: w.Event,
			Status: w.Status, Conclusion: w.Conclusion, HeadBranch: optional(w.HeadBranch), HTMLURL: w.HTMLURL,
			RunStartedAt: w.RunStartedAt, GitHubUpdatedAt: w.UpdatedAt,
		})
	}
	if err := r.p.store.UpsertWorkflowRuns(ctx, rows); err != nil {
		return err
	}
	r.stats["workflow_runs"] += len(rows)
	r.notifyFailures(ctx, gr, rows)

	// Latest releases (release tracking); drafts are only visible with push access.
	var releases []ghRelease
	if err := r.get(ctx, base+"/releases?per_page=10", &releases); err != nil && !errors.Is(err, errNotFound) {
		if err := r.optional(ctx, "releases", "Contents", err); err != nil {
			return err
		}
	}
	rels := make([]Release, 0, len(releases))
	for _, rl := range releases {
		rels = append(rels, Release{RepositoryID: repoID, UserID: integ.UserID, GitHubID: rl.ID, TagName: truncate(rl.TagName, 200),
			Name: optional(truncate(rl.Name, 200)), Draft: rl.Draft, Prerelease: rl.Prerelease, HTMLURL: rl.HTMLURL, PublishedAt: rl.PublishedAt})
	}
	if err := r.p.store.UpsertReleases(ctx, rels); err != nil {
		return err
	}
	r.stats["releases"] += len(rels)
	return nil
}

// notifyFailures alerts about failed runs from the last day. It skips the first sync, which
// would otherwise replay months of old failures; dedupe keys make repeats harmless.
func (r *syncRun) notifyFailures(ctx context.Context, gr ghRepo, runs []WorkflowRun) {
	if r.p.notifier == nil || r.sc.Integration.LastSuccessAt == nil {
		return
	}
	for _, w := range runs {
		if w.Conclusion == nil || *w.Conclusion != "failure" || time.Since(w.GitHubUpdatedAt) > 24*time.Hour {
			continue
		}
		branch := ""
		if w.HeadBranch != nil {
			branch = " on " + *w.HeadBranch
		}
		err := r.p.notifier.Notify(ctx, notify.Notification{
			UserID: r.sc.Integration.UserID, Kind: notify.KindCIFailure,
			Title:     fmt.Sprintf("CI failed: %s · %s", gr.FullName, w.Name),
			Body:      fmt.Sprintf("Workflow %q failed%s.\n%s", w.Name, branch, w.HTMLURL),
			Link:      "/developer",
			DedupeKey: fmt.Sprintf("ci:%d", w.GitHubID),
		})
		if err != nil {
			r.sc.Log.Warn("ci failure notification failed", "error", err)
		}
	}
}

func (r *syncRun) syncContributions(ctx context.Context) error {
	var res ghContributions
	if err := r.withRefresh(ctx, func(token string) error {
		return r.p.client.graphql(ctx, token, contributionsQuery, nil, &res)
	}); err != nil {
		return err
	}
	integ := r.sc.Integration
	var days []ContributionDay
	for _, w := range res.Viewer.ContributionsCollection.ContributionCalendar.Weeks {
		for _, d := range w.ContributionDays {
			day, err := time.Parse("2006-01-02", d.Date)
			if err != nil {
				continue
			}
			days = append(days, ContributionDay{IntegrationID: integ.ID, UserID: integ.UserID, Day: day, Count: d.ContributionCount})
		}
	}
	r.stats["contribution_days"] = len(days)
	return r.p.store.UpsertContributionDays(ctx, days)
}

// pages walks a paginated listing; fetch returns the next URL ("" to stop).
func (r *syncRun) pages(_ context.Context, first string, fetch func(next string) (string, error)) error {
	next := first
	for i := 0; next != "" && i < maxPagesPerListing; i++ {
		var err error
		if next, err = fetch(next); err != nil {
			return err
		}
	}
	return nil
}

func (r *syncRun) get(ctx context.Context, path string, out any) error {
	_, err := r.getPage(ctx, path, out)
	return err
}

func (r *syncRun) getPage(ctx context.Context, path string, out any) (string, error) {
	var next string
	err := r.withRefresh(ctx, func(token string) error {
		var err error
		next, err = r.p.client.get(ctx, token, path, out)
		return err
	})
	return next, err
}

// withRefresh runs call, refreshing the token and retrying once if GitHub rejects it.
func (r *syncRun) withRefresh(ctx context.Context, call func(token string) error) error {
	err := call(r.creds.AccessToken)
	if !errors.Is(err, errUnauthorized) {
		return err
	}
	if r.refreshed || r.creds.RefreshToken == "" {
		return fmt.Errorf("%w: access token rejected", integrations.ErrReauthRequired)
	}
	if err := r.refresh(ctx); err != nil {
		return err
	}
	if err := call(r.creds.AccessToken); errors.Is(err, errUnauthorized) {
		return fmt.Errorf("%w: refreshed token rejected", integrations.ErrReauthRequired)
	} else {
		return err
	}
}

func (r *syncRun) refresh(ctx context.Context) error {
	r.refreshed = true
	if r.creds.RefreshToken == "" {
		return fmt.Errorf("%w: token expired and no refresh token", integrations.ErrReauthRequired)
	}
	creds, err := r.p.client.Refresh(ctx, r.creds.RefreshToken)
	if err != nil {
		return err
	}
	// GitHub rotates refresh tokens: persist the new pair before using it.
	if err := r.sc.SaveCredentials(ctx, creds); err != nil {
		return fmt.Errorf("save refreshed credentials: %w", err)
	}
	r.creds = creds
	r.stats["token_refreshes"]++
	return nil
}

func repositoryRow(gr ghRepo, integrationID, userID uuid.UUID, now time.Time) Repository {
	return Repository{
		IntegrationID: integrationID, UserID: userID, GitHubID: gr.ID, FullName: gr.FullName, Name: gr.Name,
		OwnerLogin: gr.Owner.Login, Private: gr.Private, Fork: gr.Fork, Archived: gr.Archived,
		Description: gr.Description, HTMLURL: gr.HTMLURL, DefaultBranch: optional(gr.DefaultBranch),
		Language: gr.Language, Languages: integrations.JSONMap{}, Stargazers: gr.Stargazers, Forks: gr.Forks,
		OpenIssues: gr.OpenIssues, PushedAt: gr.PushedAt, GitHubCreatedAt: gr.CreatedAt,
		GitHubUpdatedAt: gr.UpdatedAt, SyncedAt: now,
	}
}

// isPermissionDenied is a 403 that isn't a rate limit (those become RateLimitedError): the app
// lacks a permission, or the user didn't grant it.
func isPermissionDenied(err error) bool { return isStatus(err, 403) }

// optional lets one kind of repository data fail on a missing permission without failing the
// whole sync: it's skipped and counted in the stats, and the user is told which permission to
// grant (once a day).
func (r *syncRun) optional(ctx context.Context, resource, permission string, err error) error {
	if err == nil || !isPermissionDenied(err) {
		return err
	}
	r.stats["skipped_"+resource]++
	if r.p.notifier != nil && r.stats["skipped_"+resource] == 1 {
		_ = r.p.notifier.Notify(ctx, notify.Notification{
			UserID: r.sc.Integration.UserID, Kind: notify.KindIntegrationError,
			Title: "GitHub: LifeOS can't read " + resource,
			Body:  "Give the LifeOS GitHub App the \"" + permission + "\" (read-only) permission, then accept the new permissions on the installation. " + err.Error(),
			Link:  "/settings/integrations", DedupeKey: "github-permission:" + resource + ":" + time.Now().UTC().Format(time.DateOnly),
		})
	}
	return nil
}

func isStatus(err error, code int) bool {
	var se *statusError
	return errors.As(err, &se) && se.code == code
}

func firstLine(s string, n int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return truncate(strings.TrimSpace(s), n)
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
