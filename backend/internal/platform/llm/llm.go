// Package llm talks to any chat-completions API that follows the OpenAI wire format (Groq,
// Gemini's OpenAI endpoint, OpenRouter, Ollama, ...). LifeOS uses only plain HTTP, so changing
// provider is a configuration change (decision 23).
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotConfigured = errors.New("llm: no AI provider is configured")
	ErrUnavailable   = errors.New("llm: provider unavailable")
	// ErrIncomplete means the model hit the token limit before writing an answer (reasoning
	// models can spend the whole budget thinking).
	ErrIncomplete = errors.New("llm: the model ran out of tokens before answering")
)

// RateLimitedError is returned on HTTP 429; RetryAfter is 0 when the provider didn't say.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "llm: provider rate limit reached" }

type Config struct {
	BaseURL     string // e.g. https://api.groq.com/openai/v1
	APIKey      string
	Model       string
	Timeout     time.Duration
	MaxTokens   int
	Temperature float64
	// MaxRateWait is how long Chat may wait out a 429 before giving up. Free tiers limit tokens
	// per minute and usually ask for a pause of a few seconds.
	MaxRateWait time.Duration
	// ReasoningEffort ("low", "medium", "high") is sent to reasoning models such as gpt-oss;
	// empty leaves it out for providers/models that don't accept it.
	ReasoningEffort string
}

func (c Config) Enabled() bool { return c.BaseURL != "" && c.Model != "" }

type Message struct {
	Role       string     `json:"role"` // system | user | assistant | tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"` // "function"
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"` // JSON text, as produced by the model
	} `json:"function"`
}

type Tool struct {
	Type     string       `json:"type"` // "function"
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type Response struct {
	Message      Message
	FinishReason string
	Usage        Usage
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = 700 // free tiers count the reserve against tokens-per-minute; replies use ~50-500
	}
	if cfg.MaxRateWait == 0 {
		cfg.MaxRateWait = 20 * time.Second
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout, Transport: metrics.Transport("ai", nil)}}
}

func (c *Client) Enabled() bool { return c != nil && c.cfg.Enabled() }
func (c *Client) Model() string {
	if c == nil {
		return ""
	}
	return c.cfg.Model
}

// Chat sends one chat-completions request. A transient failure (network, 5xx) is retried once.
func (c *Client) Chat(ctx context.Context, messages []Message, tools []Tool) (*Response, error) {
	if !c.Enabled() {
		return nil, ErrNotConfigured
	}
	body := map[string]any{
		"model":       c.cfg.Model,
		"messages":    messages,
		"max_tokens":  c.cfg.MaxTokens,
		"temperature": c.cfg.Temperature,
	}
	if c.cfg.ReasoningEffort != "" {
		body["reasoning_effort"] = c.cfg.ReasoningEffort
	}
	if len(tools) > 0 {
		body["tools"] = tools
		body["tool_choice"] = "auto"
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var resp *Response
	unavailable, waited := 0, time.Duration(0)
	for {
		resp, err = c.do(ctx, payload)
		var rl *RateLimitedError
		var pause time.Duration
		switch {
		case err == nil:
			return resp, nil
		case errors.As(err, &rl):
			pause = rl.RetryAfter
			if pause <= 0 {
				pause = 5 * time.Second
			}
			if waited+pause > c.cfg.MaxRateWait {
				return nil, err
			}
			waited += pause
		case errors.Is(err, ErrUnavailable) && unavailable == 0:
			unavailable++
			pause = time.Second
		default:
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(pause):
		}
	}
}

func (c *Client) do(ctx context.Context, payload []byte) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))

	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		secs, _ := strconv.ParseFloat(res.Header.Get("Retry-After"), 64)
		return nil, &RateLimitedError{RetryAfter: time.Duration(secs * float64(time.Second))}
	case res.StatusCode >= 500:
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	case res.StatusCode >= 400:
		// Never log or return the request body (it holds user data); the provider's message is enough.
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return nil, fmt.Errorf("llm: provider rejected the request (status %d): %s", res.StatusCode, truncate(e.Error.Message, 300))
	}

	var out struct {
		Choices []struct {
			Message      Message `json:"message"`
			FinishReason string  `json:"finish_reason"`
		} `json:"choices"`
		Usage Usage `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return nil, fmt.Errorf("%w: malformed response", ErrUnavailable)
	}
	choice := out.Choices[0]
	if choice.FinishReason == "length" && strings.TrimSpace(choice.Message.Content) == "" && len(choice.Message.ToolCalls) == 0 {
		return nil, ErrIncomplete
	}
	return &Response{Message: choice.Message, FinishReason: choice.FinishReason, Usage: out.Usage}, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
