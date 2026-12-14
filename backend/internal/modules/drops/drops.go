// Package drops is Drop (decision 31): a shared inbox for the owner's devices. A phone or
// laptop sends a file, a text or a link; the others see it at once (and get a push), download
// or copy it. Drops expire after a few days unless kept. Only the owner's devices can reach it:
// the browser session, or a personal access token (iPhone Shortcut) with the drop:write scope.
package drops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

// TypeCleanup is the worker job that deletes expired drops and their files.
const TypeCleanup = "drops:cleanup"

var (
	ErrNotFound  = errors.New("drop not found")
	ErrTooLarge  = errors.New("file is too large")
	ErrQuota     = errors.New("Drop is full: delete or download some drops first")
	ErrEmpty     = errors.New("nothing to send")
	ErrNoStorage = errors.New("file storage is unavailable")
)

type Drop struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid" json:"-"`
	Kind        string     `json:"kind"` // file | text
	Filename    *string    `json:"filename"`
	ContentType *string    `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256      *string    `gorm:"column:sha256" json:"-"`
	StorageKey  *string    `json:"-"`
	Text        *string    `json:"text"`
	Device      string     `json:"device"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Limits struct {
	MaxBytes   int64         // per file
	QuotaBytes int64         // all of a user's drops
	TTL        time.Duration // until a drop expires
}

// LimitsFrom reads the Drop settings from the storage configuration.
func LimitsFrom(c config.StorageConfig) Limits {
	return Limits{MaxBytes: int64(c.DropMaxFileMB) << 20, QuotaBytes: int64(c.DropQuotaMB) << 20, TTL: time.Duration(c.DropTTLDays) * 24 * time.Hour}
}

// HandleCleanup is the worker job.
func (s *Service) HandleCleanup(ctx context.Context, _ *asynq.Task) error {
	n, err := s.Cleanup(ctx)
	if n > 0 {
		s.log.Info("expired drops deleted", "count", n)
	}
	return err
}

type Service struct {
	db     *gorm.DB
	store  storage.Store
	notify notify.Notifier
	limits Limits
	log    *slog.Logger
}

func NewService(db *gorm.DB, store storage.Store, n notify.Notifier, limits Limits, log *slog.Logger) *Service {
	return &Service{db: db, store: store, notify: n, limits: limits, log: log}
}

func (s *Service) Limits() Limits { return s.limits }

// Usage is how much of the quota drops use.
func (s *Service) Usage(ctx context.Context, userID uuid.UUID) (int64, error) {
	var used int64
	err := s.db.WithContext(ctx).Raw(`SELECT coalesce(sum(size_bytes), 0) FROM drops WHERE user_id = ?`, userID).Scan(&used).Error
	return used, err
}

// cleanName keeps a safe, readable file name: no paths, no control characters.
func cleanName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.Trim(name, "."))
	if name == "" {
		return "file"
	}
	if utf8.RuneCountInString(name) > 150 {
		ext := filepath.Ext(name)
		if len(ext) > 12 {
			ext = ""
		}
		name = string([]rune(strings.TrimSuffix(name, ext))[:150-len([]rune(ext))]) + ext
	}
	return name
}

// textLike: a small plain-text upload with no real name is shared text (an iPhone Shortcut
// sends text or a link from the share sheet as a file called "Text.txt").
func textLike(name, contentType string, b []byte) bool {
	base := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	return len(b) > 0 && len(b) <= 16<<10 && utf8.Valid(b) &&
		(base == "" || base == "text" || base == "url" || base == "file") &&
		(contentType == "" || strings.HasPrefix(contentType, "text/") || contentType == "application/octet-stream")
}

// AddFile stores an uploaded file (streamed, never buffered whole).
func (s *Service) AddFile(ctx context.Context, userID uuid.UUID, device, name, contentType string, r io.Reader) (*Drop, error) {
	if s.store == nil {
		return nil, ErrNoStorage
	}
	used, err := s.Usage(ctx, userID)
	if err != nil {
		return nil, err
	}
	room := min(s.limits.MaxBytes, s.limits.QuotaBytes-used)
	if room <= 0 {
		return nil, ErrQuota
	}
	// Peek at the start: shared text arrives as a tiny text file.
	head := make([]byte, 16<<10+1)
	n, _ := io.ReadFull(r, head)
	head = head[:n]
	if n <= 16<<10 && textLike(name, contentType, head) {
		return s.AddText(ctx, userID, device, string(head))
	}
	if contentType == "" || contentType == "application/octet-stream" {
		if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" {
			contentType = t
		}
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	key := userID.String() + "/" + uuid.NewString()
	size, sum, err := s.store.Put(ctx, key, io.MultiReader(strings.NewReader(string(head)), r), room)
	if errors.Is(err, storage.ErrTooLarge) {
		if room < s.limits.MaxBytes {
			return nil, ErrQuota
		}
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, err
	}
	if size == 0 {
		_ = s.store.Delete(ctx, key)
		return nil, ErrEmpty
	}
	clean := cleanName(name)
	d := &Drop{UserID: userID, Kind: "file", Filename: &clean, ContentType: &contentType, SizeBytes: size, SHA256: &sum, StorageKey: &key, Device: device}
	return s.create(ctx, d)
}

func (s *Service) AddText(ctx context.Context, userID uuid.UUID, device, text string) (*Drop, error) {
	text = strings.TrimSpace(strings.ToValidUTF8(text, ""))
	if text == "" {
		return nil, ErrEmpty
	}
	if len(text) > 100_000 {
		return nil, ErrTooLarge
	}
	return s.create(ctx, &Drop{UserID: userID, Kind: "text", Text: &text, SizeBytes: int64(len(text)), Device: device})
}

func (s *Service) create(ctx context.Context, d *Drop) (*Drop, error) {
	exp := time.Now().Add(s.limits.TTL).UTC()
	d.ExpiresAt = &exp
	if err := s.db.WithContext(ctx).Create(d).Error; err != nil {
		if d.StorageKey != nil {
			_ = s.store.Delete(ctx, *d.StorageKey)
		}
		return nil, err
	}
	if s.notify != nil {
		title, body := "New drop", ""
		if d.Kind == "file" {
			title, body = "New file: "+*d.Filename, fmt.Sprintf("%s · from %s", humanSize(d.SizeBytes), d.Device)
		} else {
			body = "From " + d.Device + ": " + truncate(*d.Text, 120)
		}
		if err := s.notify.Notify(ctx, notify.Notification{UserID: d.UserID, Kind: notify.KindDrop, Title: title, Body: body, Link: "/drop"}); err != nil {
			s.log.Warn("drop notification failed", "error", err)
		}
	}
	return d, nil
}

// List returns the user's drops, newest first (expired ones are gone or about to be).
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Drop, error) {
	out := []Drop{}
	err := s.db.WithContext(ctx).Where("user_id = ? AND (expires_at IS NULL OR expires_at > now())", userID).
		Order("created_at DESC").Limit(500).Find(&out).Error
	return out, err
}

func (s *Service) get(ctx context.Context, userID, id uuid.UUID) (*Drop, error) {
	var d Drop
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ? AND (expires_at IS NULL OR expires_at > now())", id, userID).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &d, err
}

// Open returns a file drop and its content.
func (s *Service) Open(ctx context.Context, userID, id uuid.UUID) (*Drop, io.ReadSeekCloser, error) {
	d, err := s.get(ctx, userID, id)
	if err != nil {
		return nil, nil, err
	}
	if d.Kind != "file" || s.store == nil {
		return nil, nil, ErrNotFound
	}
	f, err := s.store.Open(ctx, *d.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return d, f, nil
}

// Keep stops a drop from expiring (keep = true) or lets it expire again after the usual time.
func (s *Service) Keep(ctx context.Context, userID, id uuid.UUID, keep bool) (*Drop, error) {
	d, err := s.get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	d.ExpiresAt = nil
	if !keep {
		exp := time.Now().Add(s.limits.TTL).UTC()
		d.ExpiresAt = &exp
	}
	if err := s.db.WithContext(ctx).Model(&Drop{}).Where("id = ?", d.ID).Update("expires_at", d.ExpiresAt).Error; err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	d, err := s.get(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, d)
}

func (s *Service) remove(ctx context.Context, d *Drop) error {
	if err := s.db.WithContext(ctx).Delete(&Drop{}, "id = ?", d.ID).Error; err != nil {
		return err
	}
	if d.StorageKey != nil && s.store != nil {
		if err := s.store.Delete(ctx, *d.StorageKey); err != nil && !errors.Is(err, storage.ErrNotFound) {
			s.log.Warn("drop file not deleted", "drop_id", d.ID, "error", err)
		}
	}
	return nil
}

// Cleanup deletes expired drops and their files; it returns how many.
func (s *Service) Cleanup(ctx context.Context) (int, error) {
	var expired []Drop
	if err := s.db.WithContext(ctx).Where("expires_at <= now()").Limit(1000).Find(&expired).Error; err != nil {
		return 0, err
	}
	for i := range expired {
		if err := s.remove(ctx, &expired[i]); err != nil {
			return i, err
		}
	}
	return len(expired), nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
