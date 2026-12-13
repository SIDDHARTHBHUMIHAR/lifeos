package github

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound: the repository doesn't exist or isn't the user's.
var ErrNotFound = errors.New("repository not found")

// Repository health (SOP §6.2 advanced features): a 0–100 score built from signals that each
// explain themselves, so the score is never a mystery number.

type Signal struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"` // good | warn | bad | neutral
	Detail string `json:"detail"`
	Points int    `json:"points"`
	Max    int    `json:"max"`
}

type RepoHealth struct {
	RepositoryID  uuid.UUID `json:"repository_id"`
	FullName      string    `json:"full_name"`
	HTMLURL       string    `json:"html_url"`
	Archived      bool      `json:"archived"`
	Score         int       `json:"score"`
	Grade         string    `json:"grade"`
	Signals       []Signal  `json:"signals"`
	LastRelease   *Release  `json:"last_release"`
	DaysSincePush *int      `json:"days_since_push"`
}

// Explicit column names: GORM would map StalePRs to "stale_p_rs" and silently scan zeros.
type healthRow struct {
	ID          uuid.UUID  `gorm:"column:id"`
	FullName    string     `gorm:"column:full_name"`
	HTMLURL     string     `gorm:"column:html_url"`
	Archived    bool       `gorm:"column:archived"`
	Fork        bool       `gorm:"column:fork"`
	OpenIssues  int        `gorm:"column:open_issues"`
	PushedAt    *time.Time `gorm:"column:pushed_at"`
	RunsDone    int        `gorm:"column:runs_done"`
	RunsOK      int        `gorm:"column:runs_ok"`
	StalePRs    int        `gorm:"column:stale_prs"`
	OpenPRs     int        `gorm:"column:open_prs"`
	ReleasedAt  *time.Time `gorm:"column:released_at"`
	ReleaseTag  *string    `gorm:"column:release_tag"`
	ReleaseURL  *string    `gorm:"column:release_url"`
	ReleaseName *string    `gorm:"column:release_name"`
}

// Health scores every repository of the user, weakest first (archived repositories last).
func (s *Store) Health(ctx context.Context, userID uuid.UUID, now time.Time) ([]RepoHealth, error) {
	var rows []healthRow
	err := s.db.WithContext(ctx).Raw(`
		SELECT r.id, r.full_name, r.html_url, r.archived, r.fork, r.open_issues, r.pushed_at,
		  (SELECT count(*) FROM (SELECT conclusion FROM github_workflow_runs w WHERE w.repository_id = r.id AND w.status = 'completed'
		     ORDER BY github_updated_at DESC LIMIT 20) x) AS runs_done,
		  (SELECT count(*) FROM (SELECT conclusion FROM github_workflow_runs w WHERE w.repository_id = r.id AND w.status = 'completed'
		     ORDER BY github_updated_at DESC LIMIT 20) x WHERE x.conclusion = 'success') AS runs_ok,
		  (SELECT count(*) FROM github_pull_requests p WHERE p.repository_id = r.id AND p.state = 'open'
		     AND p.github_created_at < ? ) AS stale_prs,
		  (SELECT count(*) FROM github_pull_requests p WHERE p.repository_id = r.id AND p.state = 'open') AS open_prs,
		  rel.published_at AS released_at, rel.tag_name AS release_tag, rel.html_url AS release_url, rel.name AS release_name
		FROM github_repositories r
		LEFT JOIN LATERAL (SELECT published_at, tag_name, html_url, name FROM github_releases g
		  WHERE g.repository_id = r.id AND NOT g.draft AND g.published_at IS NOT NULL ORDER BY published_at DESC LIMIT 1) rel ON true
		WHERE r.user_id = ?`, now.AddDate(0, 0, -14), userID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]RepoHealth, 0, len(rows))
	for _, r := range rows {
		out = append(out, score(r, now))
	}
	slices.SortStableFunc(out, func(a, b RepoHealth) int {
		if a.Archived != b.Archived {
			if a.Archived {
				return 1
			}
			return -1
		}
		return a.Score - b.Score
	})
	return out, nil
}

func score(r healthRow, now time.Time) RepoHealth {
	h := RepoHealth{RepositoryID: r.ID, FullName: r.FullName, HTMLURL: r.HTMLURL, Archived: r.Archived}
	add := func(s Signal) { h.Signals = append(h.Signals, s); h.Score += s.Points }

	// Activity: how recently anything was pushed.
	act := Signal{Key: "activity", Label: "Recent activity", Max: 25}
	if r.PushedAt == nil {
		act.Status, act.Detail = "bad", "Never pushed to."
	} else {
		d := int(now.Sub(*r.PushedAt).Hours() / 24)
		h.DaysSincePush = &d
		switch {
		case d <= 14:
			act.Status, act.Points, act.Detail = "good", 25, fmt.Sprintf("Last push %s.", ago(d))
		case d <= 60:
			act.Status, act.Points, act.Detail = "warn", 15, fmt.Sprintf("Last push %s.", ago(d))
		case d <= 180:
			act.Status, act.Points, act.Detail = "warn", 5, fmt.Sprintf("Quiet: last push %s.", ago(d))
		default:
			act.Status, act.Detail = "bad", fmt.Sprintf("Inactive: last push %s.", ago(d))
		}
	}
	add(act)

	// CI: success rate of the latest completed workflow runs.
	ci := Signal{Key: "ci", Label: "CI", Max: 25}
	if r.RunsDone == 0 {
		ci.Status, ci.Points, ci.Detail = "neutral", 10, "No CI runs found. Adding automated tests would help."
	} else {
		rate := float64(r.RunsOK) / float64(r.RunsDone)
		pct := int(math.Round(rate * 100))
		switch {
		case rate >= 0.9:
			ci.Status, ci.Points = "good", 25
		case rate >= 0.7:
			ci.Status, ci.Points = "warn", 15
		default:
			ci.Status, ci.Points = "bad", 5
		}
		ci.Detail = fmt.Sprintf("%d%% of the last %d runs succeeded.", pct, r.RunsDone)
	}
	add(ci)

	// Pull requests: open ones waiting more than two weeks.
	pr := Signal{Key: "pull_requests", Label: "Pull requests", Max: 20}
	switch {
	case r.StalePRs == 0:
		pr.Status, pr.Points = "good", 20
		pr.Detail = fmt.Sprintf("No pull requests waiting over 2 weeks (%d open).", r.OpenPRs)
	case r.StalePRs <= 2:
		pr.Status, pr.Points, pr.Detail = "warn", 10, fmt.Sprintf("%d open for over 2 weeks.", r.StalePRs)
	default:
		pr.Status, pr.Detail = "bad", fmt.Sprintf("%d open for over 2 weeks.", r.StalePRs)
	}
	add(pr)

	// Issues: the open backlog.
	is := Signal{Key: "issues", Label: "Open issues", Max: 15}
	switch {
	case r.OpenIssues <= 5:
		is.Status, is.Points = "good", 15
	case r.OpenIssues <= 20:
		is.Status, is.Points = "warn", 8
	default:
		is.Status, is.Points = "bad", 3
	}
	is.Detail = fmt.Sprintf("%d open (issues and pull requests).", r.OpenIssues)
	add(is)

	// Releases: is the project shipping?
	rel := Signal{Key: "releases", Label: "Releases", Max: 15}
	if r.ReleasedAt == nil {
		rel.Status, rel.Points, rel.Detail = "neutral", 5, "No releases yet."
	} else {
		h.LastRelease = &Release{TagName: deref(r.ReleaseTag), Name: r.ReleaseName, HTMLURL: deref(r.ReleaseURL), PublishedAt: r.ReleasedAt}
		d := int(now.Sub(*r.ReleasedAt).Hours() / 24)
		if d <= 90 {
			rel.Status, rel.Points = "good", 15
		} else {
			rel.Status, rel.Points = "warn", 8
		}
		rel.Detail = fmt.Sprintf("Latest %s, %s.", deref(r.ReleaseTag), ago(d))
	}
	add(rel)

	switch {
	case h.Score >= 85:
		h.Grade = "A"
	case h.Score >= 70:
		h.Grade = "B"
	case h.Score >= 55:
		h.Grade = "C"
	case h.Score >= 40:
		h.Grade = "D"
	default:
		h.Grade = "F"
	}
	return h
}

// WeekActivity is one week of a repository's activity report.
type WeekActivity struct {
	WeekStart    string `json:"week_start"` // Monday, YYYY-MM-DD
	Commits      int    `json:"commits"`
	PRsOpened    int    `json:"pull_requests_opened"`
	PRsMerged    int    `json:"pull_requests_merged"`
	IssuesOpened int    `json:"issues_opened"`
	IssuesClosed int    `json:"issues_closed"`
	Releases     int    `json:"releases"`
}

type RepoReport struct {
	Health   RepoHealth     `json:"health"`
	Weeks    []WeekActivity `json:"weeks"`
	Releases []Release      `json:"releases"`
}

// Report is a project activity report: weekly activity of one repository plus its releases.
func (s *Store) Report(ctx context.Context, userID, repoID uuid.UUID, weeks int, now time.Time) (*RepoReport, error) {
	all, err := s.Health(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(h RepoHealth) bool { return h.RepositoryID == repoID })
	if i < 0 {
		return nil, ErrNotFound
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	start := monday.AddDate(0, 0, -7*(weeks-1))
	rep := &RepoReport{Health: all[i], Weeks: make([]WeekActivity, weeks), Releases: []Release{}}
	for w := range rep.Weeks {
		rep.Weeks[w].WeekStart = start.AddDate(0, 0, 7*w).Format(time.DateOnly)
	}
	bucket := func(t time.Time) int {
		return int(t.Sub(start).Hours() / (24 * 7))
	}
	count := func(sql string, apply func(w *WeekActivity)) error {
		var ts []time.Time
		if err := s.db.WithContext(ctx).Raw(sql, repoID, userID, start).Scan(&ts).Error; err != nil {
			return err
		}
		for _, t := range ts {
			if b := bucket(t); b >= 0 && b < weeks {
				apply(&rep.Weeks[b])
			}
		}
		return nil
	}
	for _, q := range []struct {
		sql   string
		apply func(w *WeekActivity)
	}{
		{`SELECT authored_at FROM github_commits WHERE repository_id = ? AND user_id = ? AND authored_at >= ?`, func(w *WeekActivity) { w.Commits++ }},
		{`SELECT github_created_at FROM github_pull_requests WHERE repository_id = ? AND user_id = ? AND github_created_at >= ?`, func(w *WeekActivity) { w.PRsOpened++ }},
		{`SELECT merged_at FROM github_pull_requests WHERE repository_id = ? AND user_id = ? AND merged_at >= ?`, func(w *WeekActivity) { w.PRsMerged++ }},
		{`SELECT github_created_at FROM github_issues WHERE repository_id = ? AND user_id = ? AND github_created_at >= ?`, func(w *WeekActivity) { w.IssuesOpened++ }},
		{`SELECT closed_at FROM github_issues WHERE repository_id = ? AND user_id = ? AND closed_at >= ?`, func(w *WeekActivity) { w.IssuesClosed++ }},
		{`SELECT published_at FROM github_releases WHERE repository_id = ? AND user_id = ? AND published_at >= ? AND NOT draft`, func(w *WeekActivity) { w.Releases++ }},
	} {
		if err := count(q.sql, q.apply); err != nil {
			return nil, err
		}
	}
	err = s.db.WithContext(ctx).Where("repository_id = ? AND user_id = ?", repoID, userID).
		Order("published_at DESC NULLS LAST").Limit(10).Find(&rep.Releases).Error
	return rep, err
}

func ago(days int) string {
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 60:
		return fmt.Sprintf("%d days ago", days)
	default:
		return fmt.Sprintf("%d months ago", days/30)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
