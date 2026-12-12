package tasks

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Store is the data-access layer. Every query is scoped by user_id.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Transaction(ctx context.Context, fn func(tx *Store) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(&Store{db: tx}) })
}

// Timezone returns the user's IANA timezone (falls back to UTC).
func (s *Store) Timezone(ctx context.Context, userID uuid.UUID) *time.Location {
	var tz string
	s.db.WithContext(ctx).Raw("SELECT timezone FROM user_profiles WHERE user_id = ?", userID).Scan(&tz)
	if loc, err := time.LoadLocation(tz); err == nil && tz != "" {
		return loc
	}
	return time.UTC
}

// --- projects ---

const projectCounts = `
	(SELECT count(*) FROM tasks t WHERE t.project_id = projects.id AND t.status <> 'done') AS open_tasks,
	(SELECT count(*) FROM tasks t WHERE t.project_id = projects.id AND t.status = 'done') AS done_tasks`

func (s *Store) ListProjects(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Project, error) {
	q := s.db.WithContext(ctx).Select("projects.*, "+projectCounts).Where("user_id = ?", userID)
	if !includeArchived {
		q = q.Where("archived_at IS NULL")
	}
	var out []Project
	err := q.Order("archived_at NULLS FIRST, lower(name)").Find(&out).Error
	return out, err
}

func (s *Store) GetProject(ctx context.Context, userID, id uuid.UUID) (*Project, error) {
	var p Project
	err := s.db.WithContext(ctx).Select("projects.*, "+projectCounts).
		Where("id = ? AND user_id = ?", id, userID).First(&p).Error
	return &p, notFound(err)
}

func (s *Store) SaveProject(ctx context.Context, p *Project) error {
	return duplicate(s.db.WithContext(ctx).Omit("OpenTasks", "DoneTasks").Save(p).Error)
}

func (s *Store) DeleteProject(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Project{}))
}

// --- categories ---

func (s *Store) ListCategories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	var out []Category
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("lower(name)").Find(&out).Error
	return out, err
}

func (s *Store) GetCategory(ctx context.Context, userID, id uuid.UUID) (*Category, error) {
	var c Category
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&c).Error
	return &c, notFound(err)
}

func (s *Store) SaveCategory(ctx context.Context, c *Category) error {
	return duplicate(s.db.WithContext(ctx).Save(c).Error)
}

func (s *Store) DeleteCategory(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Category{}))
}

// owns reports whether the row exists in table and belongs to the user.
func (s *Store) owns(ctx context.Context, table string, userID, id uuid.UUID) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Table(table).Where("id = ? AND user_id = ?", id, userID).Count(&n).Error
	return n == 1, err
}

// --- tasks ---

type TaskFilter struct {
	Statuses    []string
	ProjectID   *uuid.UUID
	InboxOnly   bool // tasks without a project
	CategoryID  *uuid.UUID
	Tag         string
	Search      string
	DueFrom     *Date
	DueTo       *Date
	IncludeDone bool
	SeriesID    *uuid.UUID
	Sort        string // "board" (status, position) or "due" (default)
	Page        int
	PageSize    int
}

func (s *Store) ListTasks(ctx context.Context, userID uuid.UUID, f TaskFilter) ([]Task, int64, error) {
	q := s.db.WithContext(ctx).Model(&Task{}).Where("user_id = ?", userID)
	switch {
	case len(f.Statuses) > 0:
		q = q.Where("status IN ?", f.Statuses)
	case !f.IncludeDone:
		q = q.Where("status <> ?", StatusDone)
	}
	if f.InboxOnly {
		q = q.Where("project_id IS NULL")
	} else if f.ProjectID != nil {
		q = q.Where("project_id = ?", *f.ProjectID)
	}
	if f.CategoryID != nil {
		q = q.Where("category_id = ?", *f.CategoryID)
	}
	if f.Tag != "" {
		q = q.Where("? = ANY(tags)", strings.ToLower(f.Tag))
	}
	if f.Search != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Search) + "%"
		q = q.Where("(title ILIKE ? OR description ILIKE ?)", pattern, pattern)
	}
	if f.DueFrom != nil {
		q = q.Where("due_date >= ?", *f.DueFrom)
	}
	if f.DueTo != nil {
		q = q.Where("due_date <= ?", *f.DueTo)
	}
	if f.SeriesID != nil {
		q = q.Where("series_id = ?", *f.SeriesID)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	switch f.Sort {
	case "board":
		q = q.Order("position, created_at")
	case "completed":
		q = q.Order("completed_at DESC NULLS LAST")
	default:
		q = q.Order("due_date NULLS LAST, due_time NULLS LAST, priority DESC, created_at")
	}
	var out []Task
	err := q.Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out).Error
	return out, total, err
}

func (s *Store) GetTask(ctx context.Context, userID, id uuid.UUID) (*Task, error) {
	var t Task
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&t).Error
	return &t, notFound(err)
}

func (s *Store) CreateTask(ctx context.Context, t *Task) error {
	return s.db.WithContext(ctx).Create(t).Error
}

func (s *Store) SaveTask(ctx context.Context, t *Task) error {
	return s.db.WithContext(ctx).Save(t).Error
}

func (s *Store) DeleteTask(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Task{}))
}

// NextPosition puts a task at the bottom of a status column.
func (s *Store) NextPosition(ctx context.Context, userID uuid.UUID, status string) (float64, error) {
	var maxPos *float64
	err := s.db.WithContext(ctx).Model(&Task{}).Select("max(position)").
		Where("user_id = ? AND status = ?", userID, status).Scan(&maxPos).Error
	if maxPos == nil {
		return 1024, err
	}
	return *maxPos + 1024, err
}

type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

type Stats struct {
	Open        int64      `json:"open"`
	InProgress  int64      `json:"in_progress"`
	Blocked     int64      `json:"blocked"`
	Overdue     int64      `json:"overdue"`
	DueToday    int64      `json:"due_today"`
	Completed7d int64      `json:"completed_7d"`
	History     []DayCount `json:"completion_history"` // last 30 days, user's timezone
}

func (s *Store) Stats(ctx context.Context, userID uuid.UUID, loc *time.Location) (*Stats, error) {
	db := s.db.WithContext(ctx)
	today := time.Now().In(loc).Format(time.DateOnly)
	var c struct{ Open, InProgress, Blocked, Overdue, DueToday, Completed7d int64 }
	err := db.Raw(`
		SELECT count(*) FILTER (WHERE status <> 'done') AS open,
		       count(*) FILTER (WHERE status = 'in_progress') AS in_progress,
		       count(*) FILTER (WHERE status = 'blocked') AS blocked,
		       count(*) FILTER (WHERE status <> 'done' AND due_date < ?::date) AS overdue,
		       count(*) FILTER (WHERE status <> 'done' AND due_date = ?::date) AS due_today,
		       count(*) FILTER (WHERE completed_at >= now() - interval '7 days') AS completed7d
		FROM tasks WHERE user_id = ?`, today, today, userID).Scan(&c).Error
	if err != nil {
		return nil, err
	}
	st := &Stats{Open: c.Open, InProgress: c.InProgress, Blocked: c.Blocked, Overdue: c.Overdue,
		DueToday: c.DueToday, Completed7d: c.Completed7d, History: []DayCount{}}
	err = db.Raw(`
		SELECT to_char((completed_at AT TIME ZONE ?)::date, 'YYYY-MM-DD') AS day, count(*)::int AS count
		FROM tasks WHERE user_id = ? AND completed_at >= now() - interval '30 days'
		GROUP BY 1 ORDER BY 1`, loc.String(), userID).Scan(&st.History).Error
	return st, err
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func affected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func duplicate(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrDuplicateName
	}
	return err
}
