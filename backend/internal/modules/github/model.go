// Package github is the GitHub App integration: connect and sign-in flows, background sync of
// repositories and activity, and read APIs for the dashboard.
package github

import (
	"time"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

const ProviderName = "github"

type Repository struct {
	ID              uuid.UUID            `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	IntegrationID   uuid.UUID            `gorm:"type:uuid" json:"-"`
	UserID          uuid.UUID            `gorm:"type:uuid" json:"-"`
	GitHubID        int64                `gorm:"column:github_id" json:"github_id"`
	FullName        string               `json:"full_name"`
	Name            string               `json:"name"`
	OwnerLogin      string               `json:"owner_login"`
	Private         bool                 `json:"private"`
	Fork            bool                 `json:"fork"`
	Archived        bool                 `json:"archived"`
	Description     *string              `json:"description"`
	HTMLURL         string               `gorm:"column:html_url" json:"html_url"`
	DefaultBranch   *string              `json:"default_branch"`
	Language        *string              `json:"language"`
	Languages       integrations.JSONMap `gorm:"type:jsonb" json:"languages"`
	Stargazers      int                  `json:"stargazers"`
	Forks           int                  `json:"forks"`
	OpenIssues      int                  `json:"open_issues"`
	PushedAt        *time.Time           `json:"pushed_at"`
	GitHubCreatedAt time.Time            `gorm:"column:github_created_at" json:"github_created_at"`
	GitHubUpdatedAt time.Time            `gorm:"column:github_updated_at" json:"github_updated_at"`
	SyncedAt        time.Time            `json:"synced_at"`
}

func (Repository) TableName() string { return "github_repositories" }

type Commit struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RepositoryID uuid.UUID `gorm:"type:uuid" json:"repository_id"`
	UserID       uuid.UUID `gorm:"type:uuid" json:"-"`
	SHA          string    `gorm:"column:sha" json:"sha"`
	Message      string    `json:"message"`
	HTMLURL      string    `gorm:"column:html_url" json:"html_url"`
	AuthoredAt   time.Time `json:"authored_at"`
}

func (Commit) TableName() string { return "github_commits" }

type PullRequest struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RepositoryID    uuid.UUID  `gorm:"type:uuid" json:"repository_id"`
	UserID          uuid.UUID  `gorm:"type:uuid" json:"-"`
	GitHubID        int64      `gorm:"column:github_id" json:"-"`
	Number          int        `json:"number"`
	Title           string     `json:"title"`
	State           string     `json:"state"`
	Draft           bool       `json:"draft"`
	AuthorLogin     string     `json:"author_login"`
	HTMLURL         string     `gorm:"column:html_url" json:"html_url"`
	GitHubCreatedAt time.Time  `gorm:"column:github_created_at" json:"created_at"`
	GitHubUpdatedAt time.Time  `gorm:"column:github_updated_at" json:"updated_at"`
	ClosedAt        *time.Time `json:"closed_at"`
	MergedAt        *time.Time `json:"merged_at"`
}

func (PullRequest) TableName() string { return "github_pull_requests" }

type Issue struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RepositoryID    uuid.UUID  `gorm:"type:uuid" json:"repository_id"`
	UserID          uuid.UUID  `gorm:"type:uuid" json:"-"`
	GitHubID        int64      `gorm:"column:github_id" json:"-"`
	Number          int        `json:"number"`
	Title           string     `json:"title"`
	State           string     `json:"state"`
	AuthorLogin     string     `json:"author_login"`
	HTMLURL         string     `gorm:"column:html_url" json:"html_url"`
	GitHubCreatedAt time.Time  `gorm:"column:github_created_at" json:"created_at"`
	GitHubUpdatedAt time.Time  `gorm:"column:github_updated_at" json:"updated_at"`
	ClosedAt        *time.Time `json:"closed_at"`
}

func (Issue) TableName() string { return "github_issues" }

type WorkflowRun struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RepositoryID    uuid.UUID  `gorm:"type:uuid" json:"repository_id"`
	UserID          uuid.UUID  `gorm:"type:uuid" json:"-"`
	GitHubID        int64      `gorm:"column:github_id" json:"-"`
	Name            string     `json:"name"`
	Event           string     `json:"event"`
	Status          string     `json:"status"`
	Conclusion      *string    `json:"conclusion"`
	HeadBranch      *string    `json:"head_branch"`
	HTMLURL         string     `gorm:"column:html_url" json:"html_url"`
	RunStartedAt    *time.Time `json:"run_started_at"`
	GitHubUpdatedAt time.Time  `gorm:"column:github_updated_at" json:"updated_at"`
}

func (WorkflowRun) TableName() string { return "github_workflow_runs" }

type ContributionDay struct {
	IntegrationID uuid.UUID `gorm:"type:uuid;primaryKey" json:"-"`
	UserID        uuid.UUID `gorm:"type:uuid" json:"-"`
	Day           time.Time `gorm:"type:date;primaryKey" json:"-"`
	Count         int       `json:"count"`
}

func (ContributionDay) TableName() string { return "github_contribution_days" }

type Release struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	RepositoryID uuid.UUID  `gorm:"type:uuid" json:"repository_id"`
	UserID       uuid.UUID  `gorm:"type:uuid" json:"-"`
	GitHubID     int64      `gorm:"column:github_id" json:"-"`
	TagName      string     `json:"tag_name"`
	Name         *string    `json:"name"`
	Draft        bool       `json:"draft"`
	Prerelease   bool       `json:"prerelease"`
	HTMLURL      string     `json:"html_url"`
	PublishedAt  *time.Time `json:"published_at"`
}

func (Release) TableName() string { return "github_releases" }
