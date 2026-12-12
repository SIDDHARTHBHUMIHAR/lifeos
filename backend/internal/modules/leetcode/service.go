package leetcode

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

type Service struct {
	client       *Client
	store        *Store
	integrations *integrations.Service
}

func NewService(client *Client, store *Store, integrationsSvc *integrations.Service) *Service {
	return &Service{client: client, store: store, integrations: integrationsSvc}
}

// Connect verifies the username exists on LeetCode, then connects it and queues the first sync.
func (s *Service) Connect(ctx context.Context, userID uuid.UUID, username string) (*integrations.Integration, error) {
	canonical, ok, err := s.client.UserExists(ctx, strings.TrimSpace(username))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrUserNotFound
	}
	return s.integrations.Connect(ctx, integrations.ConnectInput{
		UserID: userID, Provider: ProviderName, ExternalAccountID: canonical, ExternalAccountName: canonical,
	})
}

type Solved struct {
	Easy   int `json:"easy"`
	Medium int `json:"medium"`
	Hard   int `json:"hard"`
	Total  int `json:"total"`
}

type Overview struct {
	Connected      bool     `json:"connected"`
	Profile        *Profile `json:"profile"`
	Solved         Solved   `json:"solved"` // from LeetCode when connected, else from manual entries
	ManualSolved   int      `json:"manual_solved"`
	AcceptanceRate *float64 `json:"acceptance_rate"` // accepted / total submissions, percent
	CurrentStreak  int      `json:"current_streak"`
	LongestStreak  int      `json:"longest_streak"` // within the last year
	ActiveDays365  int      `json:"active_days_365"`
}

func (s *Service) Overview(ctx context.Context, userID uuid.UUID) (*Overview, error) {
	profile, err := s.store.Profile(ctx, userID)
	if err != nil {
		return nil, err
	}
	manual, err := s.store.ManualSolved(ctx, userID)
	if err != nil {
		return nil, err
	}
	_, err = s.integrations.Get(ctx, userID, ProviderName)
	connected := err == nil
	if err != nil && !errors.Is(err, integrations.ErrNotFound) {
		return nil, err
	}

	o := &Overview{Connected: connected, Profile: profile, ManualSolved: manual.Total}
	if profile != nil {
		o.Solved = Solved{Easy: profile.SolvedEasy, Medium: profile.SolvedMedium, Hard: profile.SolvedHard}
		if profile.TotalSubmissions > 0 {
			rate := float64(profile.AcceptedSubmissions) / float64(profile.TotalSubmissions) * 100
			o.AcceptanceRate = &rate
		}
	} else {
		o.Solved = Solved{Easy: manual.Easy, Medium: manual.Medium, Hard: manual.Hard}
	}
	o.Solved.Total = o.Solved.Easy + o.Solved.Medium + o.Solved.Hard
	if profile == nil {
		o.Solved.Total = manual.Total // manual entries may lack a difficulty
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	days, err := s.store.Calendar(ctx, userID, today.AddDate(0, 0, -365))
	if err != nil {
		return nil, err
	}
	o.CurrentStreak, o.LongestStreak, o.ActiveDays365 = Streaks(days, today)
	return o, nil
}

// Streaks computes the current streak (ending today, or yesterday if today has no activity yet),
// the longest streak and the number of active days in the given days (sorted or not).
func Streaks(days []DayCount, today time.Time) (current, longest, active int) {
	activeDays := map[string]bool{}
	for _, d := range days {
		if d.Count > 0 {
			activeDays[d.Day] = true
		}
	}
	active = len(activeDays)

	key := func(t time.Time) string { return t.Format("2006-01-02") }
	cursor := today
	if !activeDays[key(cursor)] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	for activeDays[key(cursor)] {
		current++
		cursor = cursor.AddDate(0, 0, -1)
	}

	run := 0
	for d := today.AddDate(0, 0, -365); !d.After(today); d = d.AddDate(0, 0, 1) {
		if activeDays[key(d)] {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return current, longest, active
}

func (s *Service) Calendar(ctx context.Context, userID uuid.UUID, days int) ([]DayCount, error) {
	return s.store.Calendar(ctx, userID, time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days))
}

func (s *Service) Submissions(ctx context.Context, userID uuid.UUID, limit int) ([]Submission, error) {
	return s.store.Submissions(ctx, userID, limit)
}

func (s *Service) AddManual(ctx context.Context, userID uuid.UUID, in ManualSubmissionInput) (*Submission, error) {
	at := time.Now().UTC()
	if in.SubmittedAt != nil {
		at = in.SubmittedAt.UTC()
	}
	sub := &Submission{
		UserID: userID, Source: SourceManual, Title: strings.TrimSpace(in.Title),
		TitleSlug: nonEmpty(strings.TrimSpace(in.TitleSlug)), Difficulty: nonEmpty(in.Difficulty),
		Language: nonEmpty(strings.TrimSpace(in.Language)), Notes: nonEmpty(strings.TrimSpace(in.Notes)),
		SubmittedAt: at,
	}
	if err := s.store.CreateManual(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *Service) DeleteManual(ctx context.Context, userID, id uuid.UUID) error {
	return s.store.DeleteManual(ctx, userID, id)
}
