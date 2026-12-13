package leetcode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
)

// ErrUnavailable means LeetCode could not be reached or refused the request (it has no official
// API, so this can happen at any time). Manual entry keeps working regardless.
var ErrUnavailable = errors.New("leetcode is unavailable")

// Client reads public profile data from LeetCode's GraphQL endpoint (the one leetcode.com uses).
// No credentials are sent or stored.
type Client struct {
	url  string
	http *http.Client
}

func NewClient(url string) *Client {
	return &Client{url: url, http: &http.Client{Timeout: 20 * time.Second, Transport: metrics.Transport("leetcode", nil)}}
}

func (c *Client) query(ctx context.Context, query string, vars map[string]any, out any) error {
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://leetcode.com")
	req.Header.Set("User-Agent", "LifeOS (personal dashboard)")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()

	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		wait := 5 * time.Minute
		if secs, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && secs > 0 {
			wait = time.Duration(secs) * time.Second
		}
		return &integrations.RateLimitedError{RetryAfter: wait}
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}

	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("%w: unexpected response: %v", ErrUnavailable, err)
	}
	// A missing user yields data with a null matchedUser plus an error; let the caller decide.
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		if len(envelope.Errors) > 0 {
			return fmt.Errorf("leetcode graphql: %s", envelope.Errors[0].Message)
		}
		return fmt.Errorf("%w: empty response", ErrUnavailable)
	}
	return json.Unmarshal(envelope.Data, out)
}

type difficultyCount struct {
	Difficulty  string `json:"difficulty"`
	Count       int    `json:"count"`
	Submissions int    `json:"submissions"`
}

type profileData struct {
	AllQuestionsCount []difficultyCount `json:"allQuestionsCount"`
	MatchedUser       *struct {
		Username string `json:"username"`
		Profile  struct {
			Ranking int `json:"ranking"`
		} `json:"profile"`
		SubmitStats struct {
			AcSubmissionNum    []difficultyCount `json:"acSubmissionNum"`
			TotalSubmissionNum []difficultyCount `json:"totalSubmissionNum"`
		} `json:"submitStatsGlobal"`
		UserCalendar *struct {
			TotalActiveDays    int    `json:"totalActiveDays"`
			SubmissionCalendar string `json:"submissionCalendar"` // JSON object: unix seconds -> count
		} `json:"userCalendar"`
	} `json:"matchedUser"`
	RecentAcSubmissionList []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		TitleSlug string `json:"titleSlug"`
		Timestamp string `json:"timestamp"`
		Lang      string `json:"lang"`
	} `json:"recentAcSubmissionList"`
	UserContestRanking *struct {
		AttendedContestsCount int     `json:"attendedContestsCount"`
		Rating                float64 `json:"rating"`
		GlobalRanking         int     `json:"globalRanking"`
		TopPercentage         float64 `json:"topPercentage"`
	} `json:"userContestRanking"`
}

const profileQuery = `query lifeosProfile($username: String!) {
  allQuestionsCount { difficulty count }
  matchedUser(username: $username) {
    username
    profile { ranking }
    submitStatsGlobal {
      acSubmissionNum { difficulty count submissions }
      totalSubmissionNum { difficulty count submissions }
    }
    userCalendar { totalActiveDays submissionCalendar }
  }
  recentAcSubmissionList(username: $username, limit: 20) { id title titleSlug timestamp lang }
  userContestRanking(username: $username) { attendedContestsCount rating globalRanking topPercentage }
}`

func (c *Client) Profile(ctx context.Context, username string) (*profileData, error) {
	var d profileData
	if err := c.query(ctx, profileQuery, map[string]any{"username": username}, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// UserExists checks a username before connecting it.
func (c *Client) UserExists(ctx context.Context, username string) (string, bool, error) {
	var d struct {
		MatchedUser *struct {
			Username string `json:"username"`
		} `json:"matchedUser"`
	}
	err := c.query(ctx, `query($username: String!) { matchedUser(username: $username) { username } }`,
		map[string]any{"username": username}, &d)
	if err != nil {
		return "", false, err
	}
	if d.MatchedUser == nil {
		return "", false, nil
	}
	return d.MatchedUser.Username, true, nil
}

// Difficulty looks up a problem's difficulty by slug.
func (c *Client) Difficulty(ctx context.Context, slug string) (string, error) {
	var d struct {
		Question *struct {
			Difficulty string `json:"difficulty"`
		} `json:"question"`
	}
	if err := c.query(ctx, `query($slug: String!) { question(titleSlug: $slug) { difficulty } }`,
		map[string]any{"slug": slug}, &d); err != nil {
		return "", err
	}
	if d.Question == nil {
		return "", nil
	}
	return d.Question.Difficulty, nil
}
