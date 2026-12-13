package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
)

const apiVersion = "2022-11-28"

var (
	errUnauthorized = errors.New("github: token rejected")
	errNotFound     = errors.New("github: not found")
	nextLinkRE      = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)
)

// Client is a minimal GitHub REST/GraphQL client for user-to-server tokens.
type Client struct {
	cfg  config.GitHubConfig
	http *http.Client
}

func NewClient(cfg config.GitHubConfig) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: 30 * time.Second, Transport: metrics.Transport("github", nil)}}
}

// --- OAuth (user authorization of the GitHub App) ---

type tokenResponse struct {
	AccessToken           string `json:"access_token"`
	ExpiresIn             int    `json:"expires_in"`
	RefreshToken          string `json:"refresh_token"`
	RefreshTokenExpiresIn int    `json:"refresh_token_expires_in"`
	Error                 string `json:"error"`
	ErrorDescription      string `json:"error_description"`
}

func (t tokenResponse) credentials() *integrations.Credentials {
	c := &integrations.Credentials{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken}
	now := time.Now().UTC()
	if t.ExpiresIn > 0 {
		exp := now.Add(time.Duration(t.ExpiresIn) * time.Second)
		c.AccessExpiresAt = &exp
	}
	if t.RefreshTokenExpiresIn > 0 {
		exp := now.Add(time.Duration(t.RefreshTokenExpiresIn) * time.Second)
		c.RefreshExpiresAt = &exp
	}
	return c
}

// AuthorizeURL is where the browser is sent to authorise the app.
func (c *Client) AuthorizeURL(state, codeChallenge string) string {
	q := url.Values{
		"client_id":             {c.cfg.ClientID},
		"redirect_uri":          {c.cfg.CallbackURL},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
	}
	return c.cfg.OAuthBaseURL + "/login/oauth/authorize?" + q.Encode()
}

// InstallURL lets the user install the app on more repositories.
func (c *Client) InstallURL() string {
	if c.cfg.AppSlug == "" {
		return ""
	}
	return c.cfg.OAuthBaseURL + "/apps/" + c.cfg.AppSlug + "/installations/new"
}

func (c *Client) ExchangeCode(ctx context.Context, code, verifier string) (*integrations.Credentials, error) {
	return c.tokenRequest(ctx, url.Values{
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
		"code":          {code},
		"redirect_uri":  {c.cfg.CallbackURL},
		"code_verifier": {verifier},
	})
}

// Refresh trades a refresh token for a new token pair. A rejected refresh token means the
// user must re-authorise.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (*integrations.Credentials, error) {
	creds, err := c.tokenRequest(ctx, url.Values{
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
	if err != nil && !isTransient(err) {
		return nil, fmt.Errorf("%w: %v", integrations.ErrReauthRequired, err)
	}
	return creds, err
}

func (c *Client) tokenRequest(ctx context.Context, form url.Values) (*integrations.Credentials, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.OAuthBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, transientError{err}
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return nil, transientError{fmt.Errorf("github oauth: status %d", res.StatusCode)}
	}
	var tr tokenResponse
	if err := json.NewDecoder(res.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("github oauth: decode: %w", err)
	}
	// GitHub reports OAuth errors with HTTP 200 and an "error" field.
	if tr.Error != "" || tr.AccessToken == "" {
		return nil, fmt.Errorf("github oauth: %s", tr.Error)
	}
	return tr.credentials(), nil
}

// RevokeGrant removes the user's authorisation of the app, invalidating all its tokens.
func (c *Client) RevokeGrant(ctx context.Context, accessToken string) error {
	body, _ := json.Marshal(map[string]string{"access_token": accessToken})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		c.cfg.APIBaseURL+"/applications/"+url.PathEscape(c.cfg.ClientID)+"/grant", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusUnprocessableEntity {
		return fmt.Errorf("github revoke grant: status %d", res.StatusCode)
	}
	return nil
}

// --- REST ---

// get fetches one URL (absolute, or a path under the API base) into out and returns the next page URL.
func (c *Client) get(ctx context.Context, token, pathOrURL string, out any) (next string, err error) {
	u := pathOrURL
	if !strings.HasPrefix(u, "http") {
		u = c.cfg.APIBaseURL + pathOrURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	c.authorize(req, token)
	res, err := c.http.Do(req)
	if err != nil {
		return "", transientError{err}
	}
	defer res.Body.Close()
	if err := checkResponse(res); err != nil {
		return "", err
	}
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			return "", fmt.Errorf("github: decode %s: %w", req.URL.Path, err)
		}
	}
	if m := nextLinkRE.FindStringSubmatch(res.Header.Get("Link")); m != nil {
		next = m[1]
	}
	return next, nil
}

// getPages follows pagination until done reports true or maxPages is reached.
func getPages[T any](ctx context.Context, c *Client, token, path string, maxPages int, done func(page []T) bool) error {
	next := path
	for i := 0; next != "" && i < maxPages; i++ {
		var page []T
		var err error
		next, err = c.get(ctx, token, next, &page)
		if err != nil {
			return err
		}
		if done(page) {
			return nil
		}
	}
	return nil
}

func (c *Client) graphql(ctx context.Context, token, query string, vars map[string]any, out any) error {
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.APIBaseURL+"/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.authorize(req, token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return transientError{err}
	}
	defer res.Body.Close()
	if err := checkResponse(res); err != nil {
		return err
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return err
	}
	if len(envelope.Errors) > 0 {
		return fmt.Errorf("github graphql: %s", envelope.Errors[0].Message)
	}
	return json.Unmarshal(envelope.Data, out)
}

func (c *Client) authorize(req *http.Request, token string) {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "LifeOS")
}

// checkResponse maps GitHub failures onto errors the sync engine understands.
func checkResponse(res *http.Response) error {
	if res.StatusCode < 300 {
		return nil
	}
	// GitHub explains failures in {"message": ...} (e.g. "Resource not accessible by
	// integration" for a permission the app lacks); keep it for the sync error.
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	var gh struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &gh)
	path := ""
	if res.Request != nil && res.Request.URL != nil {
		path = res.Request.URL.Path
	}

	if res.StatusCode == http.StatusUnauthorized {
		return errUnauthorized
	}
	if res.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	// Primary limit: remaining=0 with a reset time. Secondary limit: Retry-After.
	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests {
		if s := res.Header.Get("Retry-After"); s != "" {
			if secs, err := strconv.Atoi(s); err == nil {
				return &integrations.RateLimitedError{RetryAfter: time.Duration(secs) * time.Second}
			}
		}
		if res.Header.Get("X-RateLimit-Remaining") == "0" {
			if reset, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
				wait := time.Until(time.Unix(reset, 0)) + 5*time.Second
				return &integrations.RateLimitedError{RetryAfter: max(wait, time.Minute)}
			}
		}
	}
	se := &statusError{code: res.StatusCode, path: path, message: truncate(gh.Message, 200)}
	if res.StatusCode >= 500 {
		return transientError{se}
	}
	return se
}

type statusError struct {
	code          int
	path, message string
}

func (e *statusError) Error() string {
	s := fmt.Sprintf("github: status %d", e.code)
	if e.path != "" {
		s += " on " + e.path
	}
	if e.message != "" {
		s += ": " + e.message
	}
	return s
}

// transientError marks network and 5xx failures, which are retried rather than treated as revocation.
type transientError struct{ err error }

func (e transientError) Error() string { return e.err.Error() }
func (e transientError) Unwrap() error { return e.err }

func isTransient(err error) bool {
	var t transientError
	return errors.As(err, &t)
}
