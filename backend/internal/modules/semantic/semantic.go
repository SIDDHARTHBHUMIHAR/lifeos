// Package semantic finds knowledge by meaning (SOP §6.6, decision 29): notes, bookmarks,
// learning resources and documents are split into chunks, embedded by a local model, and
// searched by cosine similarity. It also extracts document text for search and summaries.
package semantic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/ledongthuc/pdf"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/platform/embed"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

// TypeIndex is the worker job that keeps the index current.
const TypeIndex = "semantic:index"

const (
	chunkChars   = 900 // ~200 tokens: well inside the model's 512-token window
	chunkOverlap = 150 // so a sentence cut at a boundary is still found
	maxChunks    = 60  // per source (~50 kB of text)
	maxDocBytes  = 20 << 20
	maxDocText   = 200_000 // characters kept from a document
	minScore     = 0.6     // bge-small scores unrelated text up to ~0.59 (measured on real notes)
)

type Service struct {
	db    *gorm.DB
	embed *embed.Client
	store storage.Store
	log   *slog.Logger
}

func NewService(db *gorm.DB, e *embed.Client, store storage.Store, log *slog.Logger) *Service {
	return &Service{db: db, embed: e, store: store, log: log}
}

func (s *Service) Enabled() bool { return s != nil && s.embed.Enabled() }

type source struct {
	Type, Text string
	Version    string // what decides re-indexing; for documents their checksum, so files aren't re-read
	ID, UserID uuid.UUID
	StorageKey *string
	MIME       *string
}

// --- indexing ---

func (s *Service) HandleIndex(ctx context.Context, _ *asynq.Task) error {
	if !s.Enabled() {
		return nil
	}
	n, err := s.Index(ctx)
	if n > 0 {
		s.log.Info("semantic index updated", "sources", n)
	}
	return err
}

// Index embeds every source whose text changed since it was last indexed (or whose model
// differs) and removes chunks of sources that no longer exist. It returns how many sources
// were (re)indexed.
func (s *Service) Index(ctx context.Context) (int, error) {
	if err := s.db.WithContext(ctx).Exec(`DELETE FROM knowledge_chunks k WHERE NOT EXISTS (
		SELECT 1 FROM notes n WHERE k.source_type = 'note' AND n.id = k.source_id AND n.archived_at IS NULL
		UNION ALL SELECT 1 FROM bookmarks b WHERE k.source_type = 'bookmark' AND b.id = k.source_id
		UNION ALL SELECT 1 FROM learning_resources r WHERE k.source_type = 'resource' AND r.id = k.source_id
		UNION ALL SELECT 1 FROM documents d WHERE k.source_type = 'document' AND d.id = k.source_id)`).Error; err != nil {
		return 0, err
	}
	var sources []source
	if err := s.db.WithContext(ctx).Raw(`
		SELECT 'note' AS type, id, user_id, title || E'\n\n' || body AS text, NULL AS version, NULL AS storage_key, NULL AS mime FROM notes WHERE archived_at IS NULL
		UNION ALL SELECT 'bookmark', id, user_id, title || E'\n' || coalesce(description, '') || E'\n' || url, NULL, NULL, NULL FROM bookmarks
		UNION ALL SELECT 'resource', id, user_id, title || E'\n' || coalesce(creator, '') || E'\n' || coalesce(notes, ''), NULL, NULL, NULL FROM learning_resources
		UNION ALL SELECT 'document', id, user_id, filename, filename || sha256, storage_key, content_type FROM documents`).Scan(&sources).Error; err != nil {
		return 0, err
	}
	var indexed []struct {
		SourceType  string
		SourceID    uuid.UUID
		ContentHash string
		Model       string
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT DISTINCT source_type, source_id, content_hash, model FROM knowledge_chunks WHERE chunk = 0`).Scan(&indexed).Error; err != nil {
		return 0, err
	}
	have := map[string]string{}
	for _, i := range indexed {
		have[i.SourceType+i.SourceID.String()] = i.ContentHash + "|" + i.Model
	}

	done := 0
	for _, src := range sources {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		text, version := src.Text, src.Text
		if src.Version != "" {
			version = src.Version
		}
		hash := hashOf(version)
		if have[src.Type+src.ID.String()] == hash+"|"+s.embed.Model() {
			continue
		}
		if src.Type == "document" {
			body, err := s.DocumentText(ctx, deref(src.StorageKey), deref(src.MIME))
			if err != nil {
				s.log.Warn("semantic: document text unavailable", "document_id", src.ID, "error", err)
			}
			text = src.Text + "\n\n" + body // the filename alone is still worth indexing
		}
		if err := s.indexSource(ctx, src, text, hash); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

func (s *Service) indexSource(ctx context.Context, src source, text, hash string) error {
	chunks := chunk(text)
	if len(chunks) == 0 {
		return s.db.WithContext(ctx).Exec(`DELETE FROM knowledge_chunks WHERE source_type = ? AND source_id = ?`, src.Type, src.ID).Error
	}
	vecs, err := s.embed.Embed(ctx, chunks)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM knowledge_chunks WHERE source_type = ? AND source_id = ?`, src.Type, src.ID).Error; err != nil {
			return err
		}
		for i, c := range chunks {
			if err := tx.Exec(`INSERT INTO knowledge_chunks (source_type, source_id, chunk, user_id, text, vector, content_hash, model)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, src.Type, src.ID, i, src.UserID, c, Vector(vecs[i]), hash, s.embed.Model()).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// chunk splits text into overlapping pieces on whitespace.
func chunk(text string) []string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil
	}
	runes := []rune(text)
	var out []string
	for start := 0; start < len(runes) && len(out) < maxChunks; {
		end := min(start+chunkChars, len(runes))
		if end < len(runes) {
			if sp := lastSpace(runes[start:end]); sp > chunkChars/2 {
				end = start + sp
			}
		}
		out = append(out, string(runes[start:end]))
		if end == len(runes) {
			break
		}
		start = max(end-chunkOverlap, start+1)
	}
	return out
}

func lastSpace(r []rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}

// --- search ---

type Hit struct {
	Kind    string    `json:"kind"` // note | bookmark | resource | document
	ID      uuid.UUID `json:"id"`
	Score   float32   `json:"score"`
	Snippet string    `json:"snippet"` // HTML-escaped
}

// Search returns the user's sources closest in meaning to query, best chunk per source.
func (s *Service) Search(ctx context.Context, userID uuid.UUID, query string, limit int) ([]Hit, error) {
	if !s.Enabled() {
		return nil, embed.ErrNotConfigured
	}
	qv, err := s.embed.Embed(ctx, []string{"Represent this sentence for searching relevant passages: " + query})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		SourceType string
		SourceID   uuid.UUID
		Text       string
		Vector     Vector
	}
	if err := s.db.WithContext(ctx).Raw(`SELECT source_type, source_id, text, vector FROM knowledge_chunks WHERE user_id = ? AND model = ?`,
		userID, s.embed.Model()).Scan(&rows).Error; err != nil {
		return nil, err
	}
	best := map[string]Hit{}
	for _, r := range rows {
		score := embed.Dot(qv[0], r.Vector)
		if score < minScore {
			continue
		}
		key := r.SourceType + r.SourceID.String()
		if h, ok := best[key]; !ok || score > h.Score {
			best[key] = Hit{Kind: r.SourceType, ID: r.SourceID, Score: score, Snippet: html.EscapeString(truncate(r.Text, 240))}
		}
	}
	out := make([]Hit, 0, len(best))
	for _, h := range best {
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b Hit) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// --- document text ---

// DocumentText extracts readable text from a stored document (PDF or plain text). PDFs are
// untrusted input: parsing is size-capped, time-limited and protected against panics.
func (s *Service) DocumentText(ctx context.Context, key, mime string) (text string, err error) {
	if s.store == nil || key == "" {
		return "", errors.New("no document storage")
	}
	f, err := s.store.Open(ctx, key)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxDocBytes))
	if err != nil {
		return "", err
	}
	switch {
	case strings.HasPrefix(mime, "text/"):
		return truncate(strings.ToValidUTF8(string(raw), ""), maxDocText), nil
	case mime == "application/pdf":
		type result struct {
			text string
			err  error
		}
		ch := make(chan result, 1)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					ch <- result{"", fmt.Errorf("unreadable PDF: %v", r)}
				}
			}()
			r, err := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				ch <- result{"", err}
				return
			}
			var b strings.Builder
			for i := 1; i <= r.NumPage() && b.Len() < maxDocText; i++ {
				p := r.Page(i)
				if p.V.IsNull() {
					continue
				}
				t, err := p.GetPlainText(nil)
				if err == nil {
					b.WriteString(t)
					b.WriteString("\n")
				}
			}
			ch <- result{truncate(b.String(), maxDocText), nil}
		}()
		select {
		case res := <-ch:
			return res.text, res.err
		case <-time.After(30 * time.Second):
			return "", errors.New("PDF took too long to read")
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "", fmt.Errorf("no text in %s files", mime)
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
