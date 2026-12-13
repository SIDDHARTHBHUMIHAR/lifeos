package github

import "time"

// Shapes of the GitHub API responses LifeOS reads. Only the fields we store are declared.

type ghUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
}

type ghEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

type ghInstallations struct {
	Installations []struct {
		ID int64 `json:"id"`
	} `json:"installations"`
}

type ghInstallationRepos struct {
	Repositories []ghRepo `json:"repositories"`
}

type ghRepo struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	FullName      string     `json:"full_name"`
	Owner         ghUser     `json:"owner"`
	Private       bool       `json:"private"`
	Fork          bool       `json:"fork"`
	Archived      bool       `json:"archived"`
	Description   *string    `json:"description"`
	HTMLURL       string     `json:"html_url"`
	DefaultBranch string     `json:"default_branch"`
	Language      *string    `json:"language"`
	Stargazers    int        `json:"stargazers_count"`
	Forks         int        `json:"forks_count"`
	OpenIssues    int        `json:"open_issues_count"`
	PushedAt      *time.Time `json:"pushed_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type ghCommit struct {
	SHA     string `json:"sha"`
	HTMLURL string `json:"html_url"`
	Commit  struct {
		Message string `json:"message"`
		Author  struct {
			Date time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

type ghIssue struct {
	ID          int64      `json:"id"`
	Number      int        `json:"number"`
	Title       string     `json:"title"`
	State       string     `json:"state"`
	Draft       bool       `json:"draft"`
	HTMLURL     string     `json:"html_url"`
	User        ghUser     `json:"user"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	MergedAt    *time.Time `json:"merged_at"`
	PullRequest *struct{}  `json:"pull_request"` // set on issues that are really PRs
}

type ghRelease struct {
	ID          int64      `json:"id"`
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	HTMLURL     string     `json:"html_url"`
	PublishedAt *time.Time `json:"published_at"`
}

type ghWorkflowRuns struct {
	WorkflowRuns []struct {
		ID           int64      `json:"id"`
		Name         string     `json:"name"`
		Event        string     `json:"event"`
		Status       string     `json:"status"`
		Conclusion   *string    `json:"conclusion"`
		HeadBranch   string     `json:"head_branch"`
		HTMLURL      string     `json:"html_url"`
		RunStartedAt *time.Time `json:"run_started_at"`
		UpdatedAt    time.Time  `json:"updated_at"`
	} `json:"workflow_runs"`
}

type ghContributions struct {
	Viewer struct {
		ContributionsCollection struct {
			ContributionCalendar struct {
				Weeks []struct {
					ContributionDays []struct {
						Date              string `json:"date"`
						ContributionCount int    `json:"contributionCount"`
					} `json:"contributionDays"`
				} `json:"weeks"`
			} `json:"contributionCalendar"`
		} `json:"contributionsCollection"`
	} `json:"viewer"`
}

const contributionsQuery = `query {
  viewer {
    contributionsCollection {
      contributionCalendar {
        weeks { contributionDays { date contributionCount } }
      }
    }
  }
}`
