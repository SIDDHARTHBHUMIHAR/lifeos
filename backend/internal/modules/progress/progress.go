// Package progress turns what the owner has already done in LifeOS into a game-style
// progression: experience points, a level, one skill per life area and achievements. It only
// reads existing tables; nothing here is stored.
package progress

import (
	"context"
	"math"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Counts are the raw numbers progression is computed from.
type Counts struct {
	TasksDone          int64   `json:"tasks_done"`
	MilestonesDone     int64   `json:"milestones_done"`
	GoalsAchieved      int64   `json:"goals_achieved"`
	HabitLogs          int64   `json:"habit_logs"`
	LongestHabitStreak int64   `json:"longest_habit_streak"`
	StepGoalDays       int64   `json:"step_goal_days"`
	MaxSteps           float64 `json:"max_steps"`
	Transactions       int64   `json:"transactions"`
	Notes              int64   `json:"notes"`
	Documents          int64   `json:"documents"`
	LearningDone       int64   `json:"learning_done"`
	Commits            int64   `json:"commits"`
	SolvedEasy         int64   `json:"solved_easy"`
	SolvedMedium       int64   `json:"solved_medium"`
	SolvedHard         int64   `json:"solved_hard"`
	GameBest           float64 `json:"game_best"`
	GameRuns           int64   `json:"game_runs"`
}

type Skill struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Zone     string `json:"zone"` // the page it comes from
	XP       int64  `json:"xp"`
	Level    int    `json:"level"`
	Progress Level  `json:"progress"`
}

// Level is a position on the XP curve: the current level, the XP it started at and the XP
// the next one needs.
type Level struct {
	Level int   `json:"level"`
	XP    int64 `json:"xp"`
	From  int64 `json:"from"`
	To    int64 `json:"to"`
}

type Achievement struct {
	Key         string  `json:"key"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Skill       string  `json:"skill"`
	Value       float64 `json:"value"`
	Target      float64 `json:"target"`
	Unlocked    bool    `json:"unlocked"`
}

type Progress struct {
	Level        Level         `json:"level"`
	Title        string        `json:"title"`
	Skills       []Skill       `json:"skills"`
	Achievements []Achievement `json:"achievements"`
	Counts       Counts        `json:"counts"`
}

// curve: reaching level n+1 takes base*n*(n+1)/2 XP in total, so each level asks a little
// more than the last.
func curve(xp int64, base float64) Level {
	n := int((math.Sqrt(1+8*float64(xp)/base) - 1) / 2)
	at := func(l int) int64 { return int64(base * float64(l) * float64(l+1) / 2) }
	for at(n+1) <= xp {
		n++
	}
	for n > 0 && at(n) > xp {
		n--
	}
	return Level{Level: n + 1, XP: xp, From: at(n), To: at(n + 1)}
}

var titles = []struct {
	level int
	title string
}{{1, "Recruit"}, {3, "Scout"}, {6, "Operative"}, {10, "Specialist"}, {15, "Commander"}, {22, "Vanguard"}, {30, "Legend"}}

func titleFor(level int) string {
	t := titles[0].title
	for _, x := range titles {
		if level >= x.level {
			t = x.title
		}
	}
	return t
}

// Compute is pure, so the rules are easy to test.
func Compute(c Counts) Progress {
	skills := []Skill{
		{Key: "operations", Label: "Operations", Zone: "/tasks", XP: c.TasksDone * 10},
		{Key: "discipline", Label: "Discipline", Zone: "/habits", XP: c.HabitLogs*5 + c.LongestHabitStreak*10},
		{Key: "vitality", Label: "Vitality", Zone: "/fitness", XP: c.StepGoalDays * 15},
		{Key: "ambition", Label: "Ambition", Zone: "/goals", XP: c.MilestonesDone*25 + c.GoalsAchieved*100},
		{Key: "wealth", Label: "Wealth", Zone: "/finance", XP: min(c.Transactions, 2000)},
		{Key: "wisdom", Label: "Wisdom", Zone: "/knowledge", XP: c.Notes*5 + c.Documents*5 + c.LearningDone*20},
		{Key: "craft", Label: "Craft", Zone: "/developer", XP: min(c.Commits, 2500)*2 + c.SolvedEasy*5 + c.SolvedMedium*10 + c.SolvedHard*20},
		{Key: "play", Label: "Play", Zone: "/play", XP: int64(c.GameBest/50) + c.GameRuns},
	}
	var total int64
	for i := range skills {
		skills[i].Progress = curve(skills[i].XP, 50)
		skills[i].Level = skills[i].Progress.Level
		total += skills[i].XP
	}
	lvl := curve(total, 100)
	solved := float64(c.SolvedEasy + c.SolvedMedium + c.SolvedHard)
	a := func(key, title, desc, skill string, value, target float64) Achievement {
		return Achievement{Key: key, Title: title, Description: desc, Skill: skill, Value: math.Min(value, target), Target: target, Unlocked: value >= target}
	}
	return Progress{
		Level:  lvl,
		Title:  titleFor(lvl.Level),
		Skills: skills,
		Counts: c,
		Achievements: []Achievement{
			a("first-op", "First operation", "Complete a task", "operations", float64(c.TasksDone), 1),
			a("centurion", "Centurion", "Complete 100 tasks", "operations", float64(c.TasksDone), 100),
			a("thousand", "Relentless", "Complete 1,000 tasks", "operations", float64(c.TasksDone), 1000),
			a("week-streak", "Iron will", "Keep a habit 7 days in a row", "discipline", float64(c.LongestHabitStreak), 7),
			a("month-streak", "Unbreakable", "Keep a habit 30 days in a row", "discipline", float64(c.LongestHabitStreak), 30),
			a("ten-k", "10K club", "Walk 10,000 steps in a day", "vitality", c.MaxSteps, 10000),
			a("goal-days", "In motion", "Reach your step goal on 30 days", "vitality", float64(c.StepGoalDays), 30),
			a("milestones", "Waypoints", "Complete 10 milestones", "ambition", float64(c.MilestonesDone), 10),
			a("objective", "Objective complete", "Achieve a goal", "ambition", float64(c.GoalsAchieved), 1),
			a("treasurer", "Treasurer", "Record 100 transactions", "wealth", float64(c.Transactions), 100),
			a("archivist", "Archivist", "Write 25 notes", "wisdom", float64(c.Notes), 25),
			a("scholar", "Scholar", "Finish 5 learning resources", "wisdom", float64(c.LearningDone), 5),
			a("committed", "Committed", "Push 500 commits", "craft", float64(c.Commits), 500),
			a("solver", "Problem solver", "Solve 100 LeetCode problems", "craft", solved, 100),
			a("road", "Road warrior", "Drive 1,000 m in Ridgeline", "play", c.GameBest, 1000),
		},
	}
}

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func (s *Service) Counts(ctx context.Context, userID uuid.UUID) (Counts, error) {
	var c Counts
	err := s.db.WithContext(ctx).Raw(`
SELECT
  (SELECT count(*) FROM tasks WHERE user_id = @u AND status = 'done') AS tasks_done,
  (SELECT count(*) FROM milestones WHERE user_id = @u AND completed_at IS NOT NULL) AS milestones_done,
  (SELECT count(*) FROM goals WHERE user_id = @u AND status = 'achieved') AS goals_achieved,
  (SELECT count(*) FROM habit_logs WHERE user_id = @u) AS habit_logs,
  (SELECT coalesce(max(n), 0) FROM (
     SELECT count(*) AS n FROM (
       SELECT habit_id, day - (row_number() OVER (PARTITION BY habit_id ORDER BY day))::int AS run
       FROM habit_logs WHERE user_id = @u) r
     GROUP BY habit_id, run) runs) AS longest_habit_streak,
  (SELECT count(*) FROM health_daily h WHERE h.user_id = @u AND h.steps >= coalesce(
     (SELECT (p.health_goals->>'steps')::double precision FROM user_profiles p WHERE p.user_id = @u), 8000)) AS step_goal_days,
  (SELECT coalesce(max(steps), 0) FROM health_daily WHERE user_id = @u) AS max_steps,
  (SELECT count(*) FROM transactions WHERE user_id = @u) AS transactions,
  (SELECT count(*) FROM notes WHERE user_id = @u) AS notes,
  (SELECT count(*) FROM documents WHERE user_id = @u) AS documents,
  (SELECT count(*) FROM learning_resources WHERE user_id = @u AND status = 'done') AS learning_done,
  (SELECT count(*) FROM github_commits WHERE user_id = @u) AS commits,
  (SELECT coalesce(sum(solved_easy), 0) FROM leetcode_profiles WHERE user_id = @u) AS solved_easy,
  (SELECT coalesce(sum(solved_medium), 0) FROM leetcode_profiles WHERE user_id = @u) AS solved_medium,
  (SELECT coalesce(sum(solved_hard), 0) FROM leetcode_profiles WHERE user_id = @u) AS solved_hard,
  (SELECT coalesce(max(best), 0) FROM game_stats WHERE user_id = @u) AS game_best,
  (SELECT coalesce(sum(runs), 0) FROM game_stats WHERE user_id = @u) AS game_runs
`, map[string]any{"u": userID}).Scan(&c).Error
	return c, err
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID) (Progress, error) {
	c, err := s.Counts(ctx, userID)
	if err != nil {
		return Progress{}, err
	}
	return Compute(c), nil
}
