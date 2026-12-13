package github

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store is the data-access layer for synced GitHub data. (It is not called Repository, which
// here means a GitHub repository.) Every read is scoped by user_id.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func upsert[T any](ctx context.Context, db *gorm.DB, rows []T, conflict []string, update []string) error {
	if len(rows) == 0 {
		return nil
	}
	cols := make([]clause.Column, len(conflict))
	for i, c := range conflict {
		cols[i] = clause.Column{Name: c}
	}
	return db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: cols, DoUpdates: clause.AssignmentColumns(update)}).
		CreateInBatches(rows, 200).Error
}

// UpsertRepositories stores the repositories and returns their LifeOS IDs keyed by GitHub ID.
func (s *Store) UpsertRepositories(ctx context.Context, integrationID uuid.UUID, repos []Repository) (map[int64]uuid.UUID, error) {
	err := upsert(ctx, s.db, repos, []string{"integration_id", "github_id"}, []string{
		"full_name", "name", "owner_login", "private", "fork", "archived", "description", "html_url",
		"default_branch", "language", "stargazers", "forks", "open_issues", "pushed_at",
		"github_updated_at", "synced_at",
	})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID       uuid.UUID
		GitHubID int64 `gorm:"column:github_id"`
	}
	if err := s.db.WithContext(ctx).Model(&Repository{}).Select("id, github_id").
		Where("integration_id = ?", integrationID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	ids := make(map[int64]uuid.UUID, len(rows))
	for _, r := range rows {
		ids[r.GitHubID] = r.ID
	}
	return ids, nil
}

// PruneRepositories deletes repositories the user no longer grants access to (with their activity).
func (s *Store) PruneRepositories(ctx context.Context, integrationID uuid.UUID, keep []int64) (int64, error) {
	q := s.db.WithContext(ctx).Where("integration_id = ?", integrationID)
	if len(keep) > 0 {
		q = q.Where("github_id NOT IN ?", keep)
	}
	res := q.Delete(&Repository{})
	return res.RowsAffected, res.Error
}

func (s *Store) SetLanguages(ctx context.Context, repoID uuid.UUID, languages map[string]any) error {
	return s.db.WithContext(ctx).Model(&Repository{}).Where("id = ?", repoID).Update("languages", languages).Error
}

func (s *Store) UpsertCommits(ctx context.Context, rows []Commit) error {
	return upsert(ctx, s.db, rows, []string{"repository_id", "sha"}, []string{"message", "html_url", "authored_at"})
}

func (s *Store) UpsertPullRequests(ctx context.Context, rows []PullRequest) error {
	return upsert(ctx, s.db, rows, []string{"repository_id", "github_id"}, []string{
		"title", "state", "draft", "html_url", "github_updated_at", "closed_at", "merged_at",
	})
}

func (s *Store) UpsertIssues(ctx context.Context, rows []Issue) error {
	return upsert(ctx, s.db, rows, []string{"repository_id", "github_id"}, []string{
		"title", "state", "html_url", "github_updated_at", "closed_at",
	})
}

func (s *Store) UpsertWorkflowRuns(ctx context.Context, rows []WorkflowRun) error {
	return upsert(ctx, s.db, rows, []string{"repository_id", "github_id"}, []string{
		"status", "conclusion", "github_updated_at",
	})
}

func (s *Store) UpsertReleases(ctx context.Context, rows []Release) error {
	return upsert(ctx, s.db, rows, []string{"repository_id", "github_id"}, []string{
		"tag_name", "name", "draft", "prerelease", "published_at",
	})
}

func (s *Store) UpsertContributionDays(ctx context.Context, rows []ContributionDay) error {
	return upsert(ctx, s.db, rows, []string{"integration_id", "day"}, []string{"count"})
}

// --- reads (all scoped by user) ---

type Overview struct {
	Repositories     int64            `json:"repositories"`
	Stars            int64            `json:"stars"`
	Forks            int64            `json:"forks"`
	OpenPullRequests int64            `json:"open_pull_requests"`
	OpenIssues       int64            `json:"open_issues"`
	Commits30d       int64            `json:"commits_30d"`
	Contributions30d int64            `json:"contributions_30d"`
	FailedRuns7d     int64            `json:"failed_runs_7d"`
	InactiveRepos    int64            `json:"inactive_repos"`
	Languages        map[string]int64 `json:"languages"`
}

// inactiveAfter is how long without a push before a repository counts as inactive.
const inactiveAfter = 90 * 24 * time.Hour

func (s *Store) Overview(ctx context.Context, userID uuid.UUID) (*Overview, error) {
	db := s.db.WithContext(ctx)
	o := &Overview{Languages: map[string]int64{}}
	now := time.Now()

	var totals struct {
		Repositories, Stars, Forks, InactiveRepos int64
	}
	err := db.Raw(`
		SELECT count(*) AS repositories,
		       coalesce(sum(stargazers), 0) AS stars,
		       coalesce(sum(forks), 0) AS forks,
		       count(*) FILTER (WHERE NOT archived AND (pushed_at IS NULL OR pushed_at < ?)) AS inactive_repos
		FROM github_repositories WHERE user_id = ?`, now.Add(-inactiveAfter), userID).Scan(&totals).Error
	if err != nil {
		return nil, err
	}
	o.Repositories, o.Stars, o.Forks, o.InactiveRepos = totals.Repositories, totals.Stars, totals.Forks, totals.InactiveRepos
	counts := []struct {
		dst   *int64
		query string
		args  []any
	}{
		{&o.OpenPullRequests, "SELECT count(*) FROM github_pull_requests WHERE user_id = ? AND state = 'open'", []any{userID}},
		{&o.OpenIssues, "SELECT count(*) FROM github_issues WHERE user_id = ? AND state = 'open'", []any{userID}},
		{&o.Commits30d, "SELECT count(*) FROM github_commits WHERE user_id = ? AND authored_at >= ?", []any{userID, now.AddDate(0, 0, -30)}},
		{&o.Contributions30d, "SELECT coalesce(sum(count), 0) FROM github_contribution_days WHERE user_id = ? AND day >= ?", []any{userID, now.AddDate(0, 0, -30)}},
		{&o.FailedRuns7d, "SELECT count(*) FROM github_workflow_runs WHERE user_id = ? AND conclusion = 'failure' AND github_updated_at >= ?", []any{userID, now.AddDate(0, 0, -7)}},
	}
	for _, c := range counts {
		if err := db.Raw(c.query, c.args...).Scan(c.dst).Error; err != nil {
			return nil, err
		}
	}

	var langs []struct {
		Language string
		Bytes    int64
	}
	if err := db.Raw(`
		SELECT l.key AS language, sum(l.value::bigint) AS bytes
		FROM github_repositories r, jsonb_each_text(r.languages) l
		WHERE r.user_id = ? AND NOT r.fork
		GROUP BY l.key ORDER BY bytes DESC LIMIT 10`, userID).Scan(&langs).Error; err != nil {
		return nil, err
	}
	for _, l := range langs {
		o.Languages[l.Language] = l.Bytes
	}
	return o, nil
}

// RepositoryWithStatus adds the latest workflow conclusion to a repository row.
type RepositoryWithStatus struct {
	Repository
	LatestRunConclusion *string `json:"latest_run_conclusion"`
	Inactive            bool    `json:"inactive"`
}

func (s *Store) ListRepositories(ctx context.Context, userID uuid.UUID) ([]RepositoryWithStatus, error) {
	var out []RepositoryWithStatus
	err := s.db.WithContext(ctx).Raw(`
		SELECT r.*,
		       (SELECT w.conclusion FROM github_workflow_runs w WHERE w.repository_id = r.id
		         ORDER BY w.github_updated_at DESC LIMIT 1) AS latest_run_conclusion,
		       (NOT r.archived AND (r.pushed_at IS NULL OR r.pushed_at < ?)) AS inactive
		FROM github_repositories r WHERE r.user_id = ?
		ORDER BY r.pushed_at DESC NULLS LAST`, time.Now().Add(-inactiveAfter), userID).Scan(&out).Error
	return out, err
}

type ActivityItem struct {
	Kind       string    `json:"kind"` // commit | pull_request | issue
	Repository string    `json:"repository"`
	Title      string    `json:"title"`
	State      *string   `json:"state"`
	HTMLURL    string    `json:"html_url"`
	At         time.Time `json:"at"`
}

// RecentActivity merges the latest commits, PRs and issues into one feed.
func (s *Store) RecentActivity(ctx context.Context, userID uuid.UUID, limit int) ([]ActivityItem, error) {
	var out []ActivityItem
	err := s.db.WithContext(ctx).Raw(`
		SELECT * FROM (
		  SELECT 'commit' AS kind, r.full_name AS repository, c.message AS title, NULL AS state, c.html_url, c.authored_at AS at
		    FROM github_commits c JOIN github_repositories r ON r.id = c.repository_id WHERE c.user_id = ?
		  UNION ALL
		  SELECT 'pull_request', r.full_name, p.title, CASE WHEN p.merged_at IS NOT NULL THEN 'merged' ELSE p.state END, p.html_url, p.github_updated_at
		    FROM github_pull_requests p JOIN github_repositories r ON r.id = p.repository_id WHERE p.user_id = ?
		  UNION ALL
		  SELECT 'issue', r.full_name, i.title, i.state, i.html_url, i.github_updated_at
		    FROM github_issues i JOIN github_repositories r ON r.id = i.repository_id WHERE i.user_id = ?
		) feed ORDER BY at DESC LIMIT ?`, userID, userID, userID, limit).Scan(&out).Error
	return out, err
}

type RunWithRepo struct {
	WorkflowRun
	Repository string `json:"repository"`
}

func (s *Store) RecentWorkflowRuns(ctx context.Context, userID uuid.UUID, failedOnly bool, limit int) ([]RunWithRepo, error) {
	q := s.db.WithContext(ctx).Table("github_workflow_runs w").
		Select("w.*, r.full_name AS repository").
		Joins("JOIN github_repositories r ON r.id = w.repository_id").
		Where("w.user_id = ?", userID)
	if failedOnly {
		q = q.Where("w.conclusion = ?", "failure")
	}
	var out []RunWithRepo
	err := q.Order("w.github_updated_at DESC").Limit(limit).Scan(&out).Error
	return out, err
}

type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

func (s *Store) Contributions(ctx context.Context, userID uuid.UUID, since time.Time) ([]DayCount, error) {
	var out []DayCount
	err := s.db.WithContext(ctx).Raw(`
		SELECT to_char(day, 'YYYY-MM-DD') AS day, count FROM github_contribution_days
		WHERE user_id = ? AND day >= ? ORDER BY day`, userID, since).Scan(&out).Error
	return out, err
}
