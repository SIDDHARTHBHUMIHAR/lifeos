package knowledge

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

var (
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrTooLarge        = errors.New("file too large")
	ErrQuota           = errors.New("storage quota exceeded")
)

// allowedTypes are detected from the file's bytes, never from its name or the client's header.
var allowedTypes = map[string]string{
	"application/pdf": ".pdf",
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/webp":      ".webp",
	"text/plain":      ".txt",
}

type Document struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid" json:"-"`
	NoteID      *uuid.UUID `gorm:"type:uuid" json:"note_id"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256      string     `gorm:"column:sha256" json:"sha256"`
	StorageKey  string     `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	// AI summary (POST /knowledge/documents/:id/summary), nil until written.
	Summary      *string    `json:"summary"`
	SummarizedAt *time.Time `json:"summarized_at"`
}

type DocumentLimits struct {
	MaxBytes   int64
	QuotaBytes int64
}

// WithStorage enables document uploads.
func (s *Service) WithStorage(store storage.Store, limits DocumentLimits) *Service {
	s.store, s.limits = store, limits
	return s
}

// sanitizeFilename keeps a readable display name: no paths, no control characters.
func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || r == '/' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	return truncate(name, 200)
}

// sniff reads the first bytes to identify the type. Text must be valid UTF-8 with no NULs.
func sniff(head []byte) (string, error) {
	if bytes.HasPrefix(head, []byte("%PDF-")) {
		return "application/pdf", nil
	}
	ct, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	switch ct {
	case "image/png", "image/jpeg", "image/webp":
		return ct, nil
	case "text/plain":
		// Markup (HTML, SVG, XML) is refused even when it sniffs as text: it's never what a
		// "text file" upload should be, and it's the usual vehicle for stored XSS.
		trimmed := bytes.TrimLeft(head, " \t\r\n\ufeff")
		if !bytes.Contains(head, []byte{0}) && !bytes.HasPrefix(trimmed, []byte("<")) {
			return "text/plain", nil
		}
	}
	return "", ErrUnsupportedType
}

func (s *Service) Upload(ctx context.Context, userID uuid.UUID, filename string, r io.Reader, noteID *uuid.UUID) (*Document, error) {
	if s.store == nil {
		return nil, errors.New("document storage is not configured")
	}
	if noteID != nil {
		if _, err := s.Note(ctx, userID, *noteID); err != nil {
			return nil, fields.ValidationError{"note_id": "not found"}
		}
	}
	var used int64
	if err := s.db.WithContext(ctx).Model(&Document{}).Where("user_id = ?", userID).
		Select("coalesce(sum(size_bytes), 0)").Scan(&used).Error; err != nil {
		return nil, err
	}
	remaining := s.limits.QuotaBytes - used
	if remaining <= 0 {
		return nil, ErrQuota
	}

	br := bufio.NewReaderSize(r, 512)
	head, _ := br.Peek(512)
	if len(head) == 0 {
		return nil, fields.ValidationError{"file": "is empty"}
	}
	ct, err := sniff(head)
	if err != nil {
		return nil, err
	}
	limit := min(s.limits.MaxBytes, remaining)
	key := userID.String() + "/" + uuid.NewString()
	size, sum, err := s.store.Put(ctx, key, br, limit)
	if errors.Is(err, storage.ErrTooLarge) {
		if limit < s.limits.MaxBytes {
			return nil, ErrQuota
		}
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, err
	}
	name := sanitizeFilename(filename)
	if filepath.Ext(name) == "" {
		name += allowedTypes[ct]
	}
	doc := &Document{UserID: userID, NoteID: noteID, Filename: name, ContentType: ct, SizeBytes: size, SHA256: sum, StorageKey: key}
	if err := s.db.WithContext(ctx).Create(doc).Error; err != nil {
		_ = s.store.Delete(context.WithoutCancel(ctx), key) // don't leave an orphaned file
		return nil, err
	}
	return doc, nil
}

func (s *Service) Documents(ctx context.Context, userID uuid.UUID, f ListFilter, noteID *uuid.UUID) ([]Document, int64, error) {
	q := s.db.WithContext(ctx).Model(&Document{}).Where("user_id = ?", userID)
	if tsq := tsQuery(f.Query); tsq != "" {
		q = q.Where("search @@ to_tsquery('simple', ?)", tsq)
	}
	if noteID != nil {
		q = q.Where("note_id = ?", *noteID)
	}
	return page[Document](q, f, "created_at DESC")
}

func (s *Service) Document(ctx context.Context, userID, id uuid.UUID) (*Document, error) {
	var d Document
	return &d, notFound(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&d).Error)
}

type DocumentInput struct {
	Filename fields.Optional[string]    `json:"filename"`
	NoteID   fields.Optional[uuid.UUID] `json:"note_id"`
}

func (s *Service) UpdateDocument(ctx context.Context, userID, id uuid.UUID, in DocumentInput) (*Document, error) {
	d, err := s.Document(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if in.Filename.Set && in.Filename.Value != nil {
		d.Filename = sanitizeFilename(*in.Filename.Value)
	}
	if in.NoteID.Set {
		if in.NoteID.Value != nil {
			if _, err := s.Note(ctx, userID, *in.NoteID.Value); err != nil {
				return nil, fields.ValidationError{"note_id": "not found"}
			}
		}
		d.NoteID = in.NoteID.Value
	}
	return d, s.db.WithContext(ctx).Save(d).Error
}

// DeleteDocument removes the row first, then the bytes; a failed file delete only leaves an
// unreferenced file (logged by the caller), never a row pointing at nothing.
func (s *Service) DeleteDocument(ctx context.Context, userID, id uuid.UUID) error {
	d, err := s.Document(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := affected(s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Document{})); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, d.StorageKey); err != nil {
		return fmt.Errorf("document %s deleted but file removal failed: %w", id, err)
	}
	return nil
}

func (s *Service) OpenDocument(ctx context.Context, userID, id uuid.UUID) (*Document, io.ReadSeekCloser, error) {
	d, err := s.Document(ctx, userID, id)
	if err != nil {
		return nil, nil, err
	}
	f, err := s.store.Open(ctx, d.StorageKey)
	return d, f, err
}

type StorageUsage struct {
	UsedBytes  int64 `json:"used_bytes"`
	QuotaBytes int64 `json:"quota_bytes"`
	MaxFile    int64 `json:"max_file_bytes"`
}

func (s *Service) Usage(ctx context.Context, userID uuid.UUID) (*StorageUsage, error) {
	u := &StorageUsage{QuotaBytes: s.limits.QuotaBytes, MaxFile: s.limits.MaxBytes}
	err := s.db.WithContext(ctx).Model(&Document{}).Where("user_id = ?", userID).Select("coalesce(sum(size_bytes), 0)").Scan(&u.UsedBytes).Error
	return u, err
}
