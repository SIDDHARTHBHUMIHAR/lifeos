package leetcode

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store is the data-access layer for LeetCode data. Every read is scoped by user_id.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) SaveProfile(ctx context.Context, p *Profile) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(p).Error
}

func (s *Store) Profile(ctx context.Context, userID uuid.UUID) (*Profile, error) {
	var p Profile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

// UpsertSyncedSubmissions stores synced accepted submissions, keeping known difficulties.
func (s *Store) UpsertSyncedSubmissions(ctx context.Context, rows []Submission) error {
	if len(rows) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "integration_id"}, {Name: "external_id"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "external_id IS NOT NULL"}}},
		DoUpdates: clause.Set{
			{Column: clause.Column{Name: "title"}, Value: clause.Column{Table: "excluded", Name: "title"}},
			{Column: clause.Column{Name: "difficulty"}, Value: gorm.Expr("coalesce(excluded.difficulty, leetcode_submissions.difficulty)")},
		},
	}).Create(&rows).Error
}

// KnownDifficulties returns difficulties already stored for these slugs (from any source).
func (s *Store) KnownDifficulties(ctx context.Context, userID uuid.UUID, slugs []string) (map[string]string, error) {
	var rows []struct {
		TitleSlug  string
		Difficulty string
	}
	err := s.db.WithContext(ctx).Model(&Submission{}).
		Select("DISTINCT title_slug, difficulty").
		Where("user_id = ? AND title_slug IN ? AND difficulty IS NOT NULL", userID, slugs).
		Scan(&rows).Error
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.TitleSlug] = r.Difficulty
	}
	return out, err
}

func (s *Store) UpsertCalendar(ctx context.Context, days []CalendarDay) error {
	if len(days) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "integration_id"}, {Name: "day"}},
		DoUpdates: clause.AssignmentColumns([]string{"count"}),
	}).CreateInBatches(days, 200).Error
}

func (s *Store) CreateManual(ctx context.Context, sub *Submission) error {
	return s.db.WithContext(ctx).Create(sub).Error
}

// DeleteManual removes a manual entry owned by the user. Synced rows are not deletable.
func (s *Store) DeleteManual(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND source = ?", id, userID, SourceManual).Delete(&Submission{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSubmissionNotFound
	}
	return nil
}

func (s *Store) Submissions(ctx context.Context, userID uuid.UUID, limit int) ([]Submission, error) {
	var out []Submission
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("submitted_at DESC").Limit(limit).Find(&out).Error
	return out, err
}

type ManualCounts struct {
	Total, Easy, Medium, Hard int
}

// ManualSolved counts distinct problems logged by hand.
func (s *Store) ManualSolved(ctx context.Context, userID uuid.UUID) (ManualCounts, error) {
	var c ManualCounts
	err := s.db.WithContext(ctx).Raw(`
		SELECT count(*) AS total,
		       count(*) FILTER (WHERE difficulty = 'Easy') AS easy,
		       count(*) FILTER (WHERE difficulty = 'Medium') AS medium,
		       count(*) FILTER (WHERE difficulty = 'Hard') AS hard
		FROM (SELECT DISTINCT ON (coalesce(title_slug, lower(title))) difficulty
		      FROM leetcode_submissions WHERE user_id = ? AND source = 'manual'
		      ORDER BY coalesce(title_slug, lower(title)), submitted_at) p`, userID).Scan(&c).Error
	return c, err
}

type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// Calendar merges LeetCode's synced calendar with manual entries, per UTC day.
func (s *Store) Calendar(ctx context.Context, userID uuid.UUID, since time.Time) ([]DayCount, error) {
	var out []DayCount
	err := s.db.WithContext(ctx).Raw(`
		SELECT to_char(day, 'YYYY-MM-DD') AS day, sum(count)::int AS count FROM (
		  SELECT day, count FROM leetcode_calendar_days WHERE user_id = ? AND day >= ?
		  UNION ALL
		  SELECT (submitted_at AT TIME ZONE 'UTC')::date, 1 FROM leetcode_submissions
		   WHERE user_id = ? AND source = 'manual' AND submitted_at >= ?
		) d GROUP BY day ORDER BY day`, userID, since, userID, since).Scan(&out).Error
	return out, err
}
