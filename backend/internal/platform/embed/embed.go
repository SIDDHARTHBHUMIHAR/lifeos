// Package embed turns text into vectors through any OpenAI-compatible embeddings endpoint
// (decision 29: by default a small local model, BAAI/bge-small-en-v1.5, served by HuggingFace
// text-embeddings-inference next to LifeOS, so text never leaves the machine).
package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
)

var ErrNotConfigured = errors.New("embed: no embeddings endpoint is configured")

type Client struct {
	baseURL, model string
	http           *http.Client
}

// New returns nil when baseURL is empty (semantic search off).
func New(baseURL, model string) *Client {
	if baseURL == "" {
		return nil
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), model: model,
		http: &http.Client{Timeout: 60 * time.Second, Transport: metrics.Transport("embeddings", nil)}}
}

func (c *Client) Enabled() bool { return c != nil }

// Model identifies the vectors; switching models means re-indexing.
func (c *Client) Model() string {
	if c == nil {
		return ""
	}
	return c.model
}

const batch = 16 // matches the server's --max-client-batch-size

// Embed returns one unit-length vector per input text, in order.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if c == nil {
		return nil, ErrNotConfigured
	}
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += batch {
		part := texts[i:min(i+batch, len(texts))]
		vecs, err := c.embed(ctx, part)
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

func (c *Client) embed(ctx context.Context, texts []string) ([][]float32, error) {
	payload, _ := json.Marshal(map[string]any{"input": texts, "model": c.model})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embed: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("embed: status %d", res.StatusCode)
	}
	var body struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || len(body.Data) != len(texts) {
		return nil, fmt.Errorf("embed: malformed response")
	}
	out := make([][]float32, len(texts))
	for _, d := range body.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("embed: malformed response")
		}
		out[d.Index] = normalize(d.Embedding)
	}
	return out, nil
}

func normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	n := float32(math.Sqrt(sum))
	if n == 0 {
		return v
	}
	for i := range v {
		v[i] /= n
	}
	return v
}

// Dot is the cosine similarity of two unit vectors.
func Dot(a, b []float32) float32 {
	var s float32
	for i := range min(len(a), len(b)) {
		s += a[i] * b[i]
	}
	return s
}
