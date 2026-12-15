// Package games keeps per-user records for the arcade games (decision 32). The games run in
// the browser; the server only remembers each finished run's result.
package games

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

// Known games and the most a single run can plausibly score (a sanity bound, not anti-cheat:
// these are the owner's own records).
var Games = map[string]float64{
	"ridgeline": 1_000_000, // metres driven
}

var ErrUnknownGame = errors.New("unknown game")

type Stats struct {
	Game      string     `json:"game"`
	Best      float64    `json:"best"`
	BestAt    *time.Time `json:"best_at"`
	Runs      int        `json:"runs"`
	Coins     int64      `json:"coins"`
	Total     float64    `json:"total"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type row struct {
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	Game      string    `gorm:"primaryKey"`
	Best      float64
	BestAt    *time.Time
	Runs      int
	Coins     int64
	Total     float64
	UpdatedAt time.Time
}

func (row) TableName() string { return "game_stats" }

type Run struct {
	Score float64 `json:"score"`
	Coins int64   `json:"coins"`
}

// RunResult is the updated record plus whether this run beat the previous best.
type RunResult struct {
	Stats
	NewBest bool `json:"new_best"`
}

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func toStats(game string, r *row) Stats {
	if r == nil {
		return Stats{Game: game}
	}
	u := r.UpdatedAt
	return Stats{Game: game, Best: r.Best, BestAt: r.BestAt, Runs: r.Runs, Coins: r.Coins, Total: r.Total, UpdatedAt: &u}
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID, game string) (Stats, error) {
	if _, ok := Games[game]; !ok {
		return Stats{}, ErrUnknownGame
	}
	var r row
	err := s.db.WithContext(ctx).Where("user_id = ? AND game = ?", userID, game).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return toStats(game, nil), nil
	}
	if err != nil {
		return Stats{}, err
	}
	return toStats(game, &r), nil
}

// Record adds a finished run: best is kept as the maximum, runs/coins/total accumulate.
func (s *Service) Record(ctx context.Context, userID uuid.UUID, game string, run Run, now time.Time) (*RunResult, error) {
	limit, ok := Games[game]
	if !ok {
		return nil, ErrUnknownGame
	}
	ve := fields.ValidationError{}
	if math.IsNaN(run.Score) || run.Score < 0 || run.Score > limit {
		ve["score"] = "must be between 0 and the game's maximum"
	}
	if run.Coins < 0 || run.Coins > 100_000 {
		ve["coins"] = "must be between 0 and 100000"
	}
	if len(ve) > 0 {
		return nil, ve
	}
	var out RunResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r row
		err := tx.Raw(`SELECT * FROM game_stats WHERE user_id = ? AND game = ? FOR UPDATE`, userID, game).Scan(&r).Error
		if err != nil {
			return err
		}
		if r.Game == "" {
			r = row{UserID: userID, Game: game}
		}
		out.NewBest = run.Score > r.Best
		if out.NewBest {
			r.Best, r.BestAt = run.Score, &now
		}
		r.Runs++
		r.Coins += run.Coins
		r.Total += run.Score
		r.UpdatedAt = now
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&r).Error; err != nil {
			return err
		}
		out.Stats = toStats(game, &r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
