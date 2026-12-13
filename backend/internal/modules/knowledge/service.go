package knowledge

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/modules/semantic"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

type Service struct {
	db       *gorm.DB
	store    storage.Store // nil until WithStorage
	limits   DocumentLimits
	semantic *semantic.Service // nil: keyword search only
}

// WithSemantic adds search by meaning to Search (results merged with the keyword ones).
func (s *Service) WithSemantic(sem *semantic.Service) { s.semantic = sem }

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) today(ctx context.Context, userID uuid.UUID) fields.Date {
	var tz string
	s.db.WithContext(ctx).Raw("SELECT timezone FROM user_profiles WHERE user_id = ?", userID).Scan(&tz)
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" {
		loc = time.UTC
	}
	y, m, d := time.Now().In(loc).Date()
	return fields.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// ListFilter applies to every list endpoint; unknown fields are ignored per type.
type ListFilter struct {
	Query    string
	Tag      string
	Status   string // resources: want|in_progress|done|dropped; bookmarks: read|unread
	Kind     string // resources
	Archived bool   // notes
	Page     int
	PageSize int
}

// scoped builds a user-scoped query with optional full-text and tag filters.
func (s *Service) scoped(ctx context.Context, model any, userID uuid.UUID, f ListFilter) *gorm.DB {
	q := s.db.WithContext(ctx).Model(model).Where("user_id = ?", userID)
	if tsq := tsQuery(f.Query); tsq != "" {
		q = q.Where("search @@ to_tsquery('english', ?)", tsq)
	}
	if f.Tag != "" {
		q = q.Where("? = ANY(tags)", strings.ToLower(strings.TrimPrefix(f.Tag, "#")))
	}
	return q
}

func page[T any](q *gorm.DB, f ListFilter, order string) ([]T, int64, error) {
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []T{}
	err := q.Order(order).Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out).Error
	return out, total, err
}

// --- notes ---

func (s *Service) Notes(ctx context.Context, userID uuid.UUID, f ListFilter) ([]Note, int64, error) {
	q := s.scoped(ctx, &Note{}, userID, f)
	if f.Archived {
		q = q.Where("archived_at IS NOT NULL")
	} else {
		q = q.Where("archived_at IS NULL")
	}
	return page[Note](q, f, "pinned DESC, updated_at DESC")
}

func (s *Service) Note(ctx context.Context, userID, id uuid.UUID) (*Note, error) {
	var n Note
	return &n, notFound(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&n).Error)
}

func (s *Service) SaveNote(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in NoteInput) (*Note, error) {
	n := &Note{UserID: userID, Tags: fields.Tags{}}
	if id != nil {
		var err error
		if n, err = s.Note(ctx, userID, *id); err != nil {
			return nil, err
		}
	}
	if errs := in.apply(n); len(errs) > 0 {
		return nil, errs
	}
	return n, s.db.WithContext(ctx).Save(n).Error
}

func (s *Service) DeleteNote(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Note{}))
}

// --- bookmarks ---

func (s *Service) Bookmarks(ctx context.Context, userID uuid.UUID, f ListFilter) ([]Bookmark, int64, error) {
	q := s.scoped(ctx, &Bookmark{}, userID, f)
	switch f.Status {
	case "read":
		q = q.Where("read_at IS NOT NULL")
	case "unread":
		q = q.Where("read_at IS NULL")
	}
	return page[Bookmark](q, f, "read_at IS NOT NULL, created_at DESC")
}

func (s *Service) SaveBookmark(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in BookmarkInput) (*Bookmark, error) {
	b := &Bookmark{UserID: userID, Tags: fields.Tags{}}
	if id != nil {
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *id, userID).First(b).Error; err != nil {
			return nil, notFound(err)
		}
	}
	if errs := in.apply(b); len(errs) > 0 {
		return nil, errs
	}
	if err := s.db.WithContext(ctx).Save(b).Error; err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return b, nil
}

func (s *Service) DeleteBookmark(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Bookmark{}))
}

// --- learning resources ---

func (s *Service) Resources(ctx context.Context, userID uuid.UUID, f ListFilter) ([]Resource, int64, error) {
	q := s.scoped(ctx, &Resource{}, userID, f)
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	return page[Resource](q, f, "CASE status WHEN 'in_progress' THEN 0 WHEN 'want' THEN 1 WHEN 'done' THEN 2 ELSE 3 END, updated_at DESC")
}

func (s *Service) SaveResource(ctx context.Context, userID uuid.UUID, id *uuid.UUID, in ResourceInput) (*Resource, error) {
	r := &Resource{UserID: userID, Kind: "book", Status: StatusWant, Tags: fields.Tags{}}
	if id != nil {
		if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", *id, userID).First(r).Error; err != nil {
			return nil, notFound(err)
		}
	}
	if id == nil {
		r.Status = "" // so the initial status counts as a change and stamps dates
		if !in.Status.Set {
			want := StatusWant
			in.Status = fields.Optional[string]{Set: true, Value: &want}
		}
	}
	if errs := in.apply(r, s.today(ctx, userID)); len(errs) > 0 {
		return nil, errs
	}
	return r, s.db.WithContext(ctx).Save(r).Error
}

func (s *Service) DeleteResource(ctx context.Context, userID, id uuid.UUID) error {
	return affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Resource{}))
}

// --- search ---

type SearchHit struct {
	Kind    string    `json:"kind"` // note | bookmark | resource | document
	ID      uuid.UUID `json:"id"`
	Title   string    `json:"title"`
	Snippet string    `json:"snippet"` // contains <mark>…</mark> around matches; everything else is escaped
	URL     *string   `json:"url"`
	Rank    float64   `json:"rank"`
	Match   string    `json:"match"` // words | meaning | both
}

var reToken = regexp.MustCompile(`[\p{L}\p{N}]+`)

// tsQuery turns free text into a safe prefix query: "go conc" -> "go:* & conc:*".
func tsQuery(q string) string {
	tokens := reToken.FindAllString(strings.ToLower(q), 8)
	for i, t := range tokens {
		tokens[i] = t + ":*"
	}
	return strings.Join(tokens, " & ")
}

// headline options: the source text is HTML-escaped first, so only our <mark> tags are markup.
const headline = `ts_headline('english', %s, to_tsquery('english', @q), 'StartSel=<mark>, StopSel=</mark>, MaxWords=30, MinWords=12, MaxFragments=2')`

// Search finds knowledge by words (full-text) and, when semantic search is on, by meaning;
// the two rankings are merged with reciprocal rank fusion.
func (s *Service) Search(ctx context.Context, userID uuid.UUID, query string, limit int) ([]SearchHit, error) {
	words, err := s.searchWords(ctx, userID, query, limit*2)
	if err != nil {
		return nil, err
	}
	for i := range words {
		words[i].Match = "words"
	}
	if s.semantic == nil || !s.semantic.Enabled() || len(strings.TrimSpace(query)) < 3 {
		return words[:min(len(words), limit)], nil
	}
	meaning, err := s.semantic.Search(ctx, userID, query, limit*2)
	if err != nil {
		// The model being down must not break search: fall back to words.
		return words[:min(len(words), limit)], nil //nolint:nilerr
	}
	const k = 60.0
	score := map[string]float64{}
	byKey := map[string]SearchHit{}
	for i, h := range words {
		key := h.Kind + h.ID.String()
		score[key] += 1 / (k + float64(i+1))
		byKey[key] = h
	}
	var missing []semantic.Hit
	for i, h := range meaning {
		key := h.Kind + h.ID.String()
		score[key] += 1 / (k + float64(i+1))
		if hit, ok := byKey[key]; ok {
			hit.Match = "both"
			byKey[key] = hit
		} else {
			missing = append(missing, h)
		}
	}
	if err := s.titles(ctx, userID, missing, byKey); err != nil {
		return nil, err
	}
	out := make([]SearchHit, 0, len(byKey))
	for key, h := range byKey {
		h.Rank = score[key]
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b SearchHit) int {
		switch {
		case a.Rank > b.Rank:
			return -1
		case a.Rank < b.Rank:
			return 1
		}
		return 0
	})
	return out[:min(len(out), limit)], nil
}

// titles fills in title and link for results found only by meaning (still scoped to the user).
func (s *Service) titles(ctx context.Context, userID uuid.UUID, hits []semantic.Hit, into map[string]SearchHit) error {
	for _, h := range hits {
		var row struct {
			Title string
			URL   *string
		}
		var q string
		switch h.Kind {
		case "note":
			q = `SELECT title, NULL AS url FROM notes WHERE id = ? AND user_id = ?`
		case "bookmark":
			q = `SELECT title, url FROM bookmarks WHERE id = ? AND user_id = ?`
		case "resource":
			q = `SELECT title, url FROM learning_resources WHERE id = ? AND user_id = ?`
		case "document":
			q = `SELECT filename AS title, NULL AS url FROM documents WHERE id = ? AND user_id = ?`
		default:
			continue
		}
		res := s.db.WithContext(ctx).Raw(q, h.ID, userID).Scan(&row)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			continue // deleted since it was indexed
		}
		into[h.Kind+h.ID.String()] = SearchHit{Kind: h.Kind, ID: h.ID, Title: row.Title, URL: row.URL, Snippet: h.Snippet, Match: "meaning"}
	}
	return nil
}

func (s *Service) searchWords(ctx context.Context, userID uuid.UUID, query string, limit int) ([]SearchHit, error) {
	tsq := tsQuery(query)
	hits := []SearchHit{}
	if tsq == "" {
		return hits, nil
	}
	esc := func(col string) string {
		return "replace(replace(replace(" + col + ", '&', '&amp;'), '<', '&lt;'), '>', '&gt;')"
	}
	h := func(col string) string { return strings.Replace(headline, "%s", esc(col), 1) }
	sql := `
		SELECT * FROM (
		  SELECT 'note' AS kind, id, title, ` + h("body") + ` AS snippet, NULL AS url, ts_rank(search, to_tsquery('english', @q)) AS rank
		    FROM notes WHERE user_id = @user AND archived_at IS NULL AND search @@ to_tsquery('english', @q)
		  UNION ALL
		  SELECT 'bookmark', id, title, ` + h("coalesce(description, url)") + `, url, ts_rank(search, to_tsquery('english', @q))
		    FROM bookmarks WHERE user_id = @user AND search @@ to_tsquery('english', @q)
		  UNION ALL
		  SELECT 'resource', id, title, ` + h("coalesce(creator, '') || ' ' || coalesce(notes, '')") + `, url, ts_rank(search, to_tsquery('english', @q))
		    FROM learning_resources WHERE user_id = @user AND search @@ to_tsquery('english', @q)
		  UNION ALL
		  SELECT 'document', id, filename, '', NULL, ts_rank(search, to_tsquery('simple', @q))
		    FROM documents WHERE user_id = @user AND search @@ to_tsquery('simple', @q)
		) hits ORDER BY rank DESC LIMIT @limit`
	err := s.db.WithContext(ctx).Raw(sql, map[string]any{"q": tsq, "user": userID, "limit": limit}).Scan(&hits).Error
	return hits, err
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func affected(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
