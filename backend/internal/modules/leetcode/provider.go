package leetcode

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

// maxDifficultyLookups caps per-problem requests per sync (recent list is 20 long).
const maxDifficultyLookups = 20

type Provider struct {
	client *Client
	store  *Store
}

func NewProvider(client *Client, store *Store) *Provider {
	return &Provider{client: client, store: store}
}

func (p *Provider) Name() string { return ProviderName }

func (p *Provider) Sync(ctx context.Context, sc *integrations.SyncContext) (integrations.Stats, error) {
	integ := sc.Integration
	if integ.ExternalAccountName == nil {
		return nil, fmt.Errorf("%w: no username", integrations.ErrReauthRequired)
	}
	username := *integ.ExternalAccountName

	d, err := p.client.Profile(ctx, username)
	if err != nil {
		return nil, err
	}
	if d.MatchedUser == nil {
		return nil, fmt.Errorf("%w: LeetCode user %q no longer exists", integrations.ErrReauthRequired, username)
	}
	mu := d.MatchedUser
	stats := integrations.Stats{}

	profile := &Profile{
		IntegrationID: integ.ID, UserID: integ.UserID, Username: mu.Username, SyncedAt: time.Now().UTC(),
	}
	if mu.Profile.Ranking > 0 {
		profile.Ranking = &mu.Profile.Ranking
	}
	for _, c := range mu.SubmitStats.AcSubmissionNum {
		switch c.Difficulty {
		case "Easy":
			profile.SolvedEasy = c.Count
		case "Medium":
			profile.SolvedMedium = c.Count
		case "Hard":
			profile.SolvedHard = c.Count
		case "All":
			profile.AcceptedSubmissions = c.Submissions
		}
	}
	for _, c := range mu.SubmitStats.TotalSubmissionNum {
		if c.Difficulty == "All" {
			profile.TotalSubmissions = c.Submissions
		}
	}
	for _, c := range d.AllQuestionsCount {
		switch c.Difficulty {
		case "Easy":
			profile.QuestionsEasy = c.Count
		case "Medium":
			profile.QuestionsMedium = c.Count
		case "Hard":
			profile.QuestionsHard = c.Count
		}
	}
	if cr := d.UserContestRanking; cr != nil && cr.AttendedContestsCount > 0 {
		profile.ContestsAttended = cr.AttendedContestsCount
		profile.ContestRating = &cr.Rating
		profile.ContestGlobalRanking = &cr.GlobalRanking
		profile.ContestTopPercentage = &cr.TopPercentage
	}

	// Calendar: {"1733961600": 3, ...} keyed by UTC-midnight unix seconds.
	var days []CalendarDay
	if mu.UserCalendar != nil {
		profile.TotalActiveDays = mu.UserCalendar.TotalActiveDays
		var cal map[string]int
		if err := json.Unmarshal([]byte(mu.UserCalendar.SubmissionCalendar), &cal); err == nil {
			for ts, n := range cal {
				secs, err := strconv.ParseInt(ts, 10, 64)
				if err != nil || n <= 0 {
					continue
				}
				day := time.Unix(secs, 0).UTC().Truncate(24 * time.Hour)
				days = append(days, CalendarDay{IntegrationID: integ.ID, UserID: integ.UserID, Day: day, Count: n})
			}
		}
	}

	// Recent accepted submissions, with difficulty looked up once per new problem.
	slugs := make([]string, 0, len(d.RecentAcSubmissionList))
	for _, s := range d.RecentAcSubmissionList {
		slugs = append(slugs, s.TitleSlug)
	}
	known, err := p.store.KnownDifficulties(ctx, integ.UserID, slugs)
	if err != nil {
		return nil, err
	}
	lookups := 0
	subs := make([]Submission, 0, len(d.RecentAcSubmissionList))
	for _, s := range d.RecentAcSubmissionList {
		secs, err := strconv.ParseInt(s.Timestamp, 10, 64)
		if err != nil {
			continue
		}
		diff, ok := known[s.TitleSlug]
		if !ok && lookups < maxDifficultyLookups {
			lookups++
			if diff, err = p.client.Difficulty(ctx, s.TitleSlug); err == nil && diff != "" {
				known[s.TitleSlug] = diff
			}
		}
		id, slug, lang := s.ID, s.TitleSlug, s.Lang
		subs = append(subs, Submission{
			UserID: integ.UserID, IntegrationID: &integ.ID, Source: SourceSync, ExternalID: &id,
			Title: s.Title, TitleSlug: &slug, Difficulty: nonEmpty(diff), Language: nonEmpty(lang),
			SubmittedAt: time.Unix(secs, 0).UTC(),
		})
	}

	if err := p.store.SaveProfile(ctx, profile); err != nil {
		return nil, err
	}
	if err := p.store.UpsertCalendar(ctx, days); err != nil {
		return nil, err
	}
	if err := p.store.UpsertSyncedSubmissions(ctx, subs); err != nil {
		return nil, err
	}

	stats["solved"] = profile.SolvedEasy + profile.SolvedMedium + profile.SolvedHard
	stats["calendar_days"] = len(days)
	stats["recent_submissions"] = len(subs)
	stats["difficulty_lookups"] = lookups
	return stats, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
