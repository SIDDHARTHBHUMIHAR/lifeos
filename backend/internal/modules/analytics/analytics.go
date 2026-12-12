// Package analytics combines GitHub and LeetCode activity into developer analytics (SOP §6.2)
// from the developer_daily_stats view.
package analytics

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/activity"
)

const weeksShown = 12

// Day is one calendar day of activity; days with no activity are present with zeros.
type Day struct {
	Day                 string `json:"day"`
	Commits             int    `json:"commits"`
	PullRequestsOpened  int    `json:"pull_requests_opened"`
	PullRequestsMerged  int    `json:"pull_requests_merged"`
	IssuesOpened        int    `json:"issues_opened"`
	GitHubContributions int    `gorm:"column:github_contributions" json:"github_contributions"`
	LeetCodeSubmissions int    `gorm:"column:leetcode_submissions" json:"leetcode_submissions"`
	ProblemsSolved      int    `json:"problems_solved"`
}

// Active reports whether any coding happened that day.
func (d Day) Active() bool {
	return d.Commits+d.GitHubContributions+d.LeetCodeSubmissions+d.ProblemsSolved+d.PullRequestsOpened > 0
}

type Week struct {
	WeekStart           string `json:"week_start"` // Monday
	ActiveDays          int    `json:"active_days"`
	Commits             int    `json:"commits"`
	GitHubContributions int    `gorm:"column:github_contributions" json:"github_contributions"`
	ProblemsSolved      int    `json:"problems_solved"`
}

type Totals struct {
	ActiveDays     int `json:"active_days"`
	Commits        int `json:"commits"`
	ProblemsSolved int `json:"problems_solved"`
}

type Summary struct {
	CurrentStreak int `json:"current_streak"`
	LongestStreak int `json:"longest_streak"`
	ActiveDays    int `json:"active_days"`
	// AvgActiveDaysPerWeek over the last 12 weeks: the weekly consistency figure.
	AvgActiveDaysPerWeek float64 `json:"avg_active_days_per_week"`
	ThisWeek             Totals  `json:"this_week"`
	LastWeek             Totals  `json:"last_week"`
}

type Report struct {
	Days    []Day   `json:"days"`
	Weeks   []Week  `json:"weeks"`
	Summary Summary `json:"summary"`
}

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// Developer builds the report for the last `days` days (at least the 12 weeks the summary needs).
func (s *Service) Developer(ctx context.Context, userID uuid.UUID, days int, today time.Time) (*Report, error) {
	today = today.UTC().Truncate(24 * time.Hour)
	weekStart := mondayOf(today).AddDate(0, 0, -7*(weeksShown-1))
	from := today.AddDate(0, 0, -(days - 1))
	queryFrom := from
	if weekStart.Before(queryFrom) {
		queryFrom = weekStart
	}
	yearAgo := today.AddDate(0, 0, -365)
	if yearAgo.Before(queryFrom) {
		queryFrom = yearAgo // streaks look back a full year
	}

	var rows []Day
	err := s.db.WithContext(ctx).Raw(`
		SELECT to_char(day, 'YYYY-MM-DD') AS day, commits, pull_requests_opened, pull_requests_merged,
		       issues_opened, github_contributions, leetcode_submissions, problems_solved
		FROM developer_daily_stats WHERE user_id = ? AND day BETWEEN ? AND ?`, userID, queryFrom, today).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return buildReport(rows, from, weekStart, today), nil
}

func buildReport(rows []Day, from, weekStart, today time.Time) *Report {
	byDay := make(map[string]Day, len(rows))
	activeDays := map[string]bool{}
	for _, r := range rows {
		byDay[r.Day] = r
		if r.Active() {
			activeDays[r.Day] = true
		}
	}

	rep := &Report{Days: []Day{}, Weeks: make([]Week, weeksShown)}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format(activity.DayFormat)
		day, ok := byDay[key]
		if !ok {
			day = Day{Day: key}
		}
		rep.Days = append(rep.Days, day)
	}

	for i := range rep.Weeks {
		start := weekStart.AddDate(0, 0, 7*i)
		w := Week{WeekStart: start.Format(activity.DayFormat)}
		for j := 0; j < 7; j++ {
			d := start.AddDate(0, 0, j)
			if d.After(today) {
				break
			}
			day := byDay[d.Format(activity.DayFormat)]
			if day.Active() {
				w.ActiveDays++
			}
			w.Commits += day.Commits
			w.GitHubContributions += day.GitHubContributions
			w.ProblemsSolved += day.ProblemsSolved
		}
		rep.Weeks[i] = w
	}

	sum := &rep.Summary
	sum.CurrentStreak, sum.LongestStreak, sum.ActiveDays = activity.Streaks(activeDays, today)
	totalActive := 0
	for _, w := range rep.Weeks {
		totalActive += w.ActiveDays
	}
	sum.AvgActiveDaysPerWeek = float64(totalActive) / weeksShown
	this, last := rep.Weeks[weeksShown-1], rep.Weeks[weeksShown-2]
	sum.ThisWeek = Totals{ActiveDays: this.ActiveDays, Commits: this.Commits, ProblemsSolved: this.ProblemsSolved}
	sum.LastWeek = Totals{ActiveDays: last.ActiveDays, Commits: last.Commits, ProblemsSolved: last.ProblemsSolved}
	return rep
}

func mondayOf(t time.Time) time.Time {
	offset := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return t.AddDate(0, 0, -offset)
}

// --- HTTP ---

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.GET("/analytics/developer", requireAuth, h.GetDeveloper)
}

// GetDeveloper: ?days=N (1-371, default 365) controls how many daily rows are returned.
func (h *Handler) GetDeveloper(c *gin.Context) {
	days := 365
	if v, err := strconv.Atoi(c.Query("days")); err == nil {
		days = min(max(v, 1), 371)
	}
	rep, err := h.svc.Developer(c.Request.Context(), authctx.UserID(c), days, time.Now())
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, rep)
}
