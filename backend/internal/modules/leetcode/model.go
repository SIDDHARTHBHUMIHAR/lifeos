// Package leetcode tracks LeetCode progress: public profile sync by username (no credentials)
// plus manual entry, which works with or without a connected username.
package leetcode

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	ProviderName = "leetcode"

	SourceSync   = "sync"
	SourceManual = "manual"
)

var (
	ErrUserNotFound       = errors.New("leetcode user not found")
	ErrSubmissionNotFound = errors.New("submission not found")
)

type Profile struct {
	IntegrationID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"-"`
	UserID               uuid.UUID `gorm:"type:uuid" json:"-"`
	Username             string    `json:"username"`
	Ranking              *int      `json:"ranking"`
	SolvedEasy           int       `json:"solved_easy"`
	SolvedMedium         int       `json:"solved_medium"`
	SolvedHard           int       `json:"solved_hard"`
	QuestionsEasy        int       `json:"questions_easy"`
	QuestionsMedium      int       `json:"questions_medium"`
	QuestionsHard        int       `json:"questions_hard"`
	AcceptedSubmissions  int       `json:"accepted_submissions"`
	TotalSubmissions     int       `json:"total_submissions"`
	TotalActiveDays      int       `json:"total_active_days"`
	ContestsAttended     int       `json:"contests_attended"`
	ContestRating        *float64  `json:"contest_rating"`
	ContestGlobalRanking *int      `json:"contest_global_ranking"`
	ContestTopPercentage *float64  `json:"contest_top_percentage"`
	SyncedAt             time.Time `json:"synced_at"`
}

func (Profile) TableName() string { return "leetcode_profiles" }

type Submission struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID        uuid.UUID  `gorm:"type:uuid" json:"-"`
	IntegrationID *uuid.UUID `gorm:"type:uuid" json:"-"`
	Source        string     `json:"source"`
	ExternalID    *string    `json:"-"`
	Title         string     `json:"title"`
	TitleSlug     *string    `json:"title_slug"`
	Difficulty    *string    `json:"difficulty"`
	Language      *string    `json:"language"`
	Notes         *string    `json:"notes"`
	SubmittedAt   time.Time  `json:"submitted_at"`
	CreatedAt     time.Time  `json:"-"`
}

func (Submission) TableName() string { return "leetcode_submissions" }

type CalendarDay struct {
	IntegrationID uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID        uuid.UUID `gorm:"type:uuid"`
	Day           time.Time `gorm:"type:date;primaryKey"`
	Count         int
}

func (CalendarDay) TableName() string { return "leetcode_calendar_days" }

type ConnectInput struct {
	Username string `json:"username" binding:"required,min=1,max=40,leetcode_username"`
}

// ManualSubmissionInput records a solved problem by hand.
type ManualSubmissionInput struct {
	Title       string     `json:"title" binding:"required,min=1,max=200"`
	TitleSlug   string     `json:"title_slug" binding:"omitempty,max=200"`
	Difficulty  string     `json:"difficulty" binding:"omitempty,oneof=Easy Medium Hard"`
	Language    string     `json:"language" binding:"omitempty,max=40"`
	Notes       string     `json:"notes" binding:"omitempty,max=2000"`
	SubmittedAt *time.Time `json:"submitted_at"` // defaults to now
}
