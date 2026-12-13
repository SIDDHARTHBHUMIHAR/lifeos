// Package system is LifeOS's own operations surface: error tracking (grouped server, worker
// and browser errors), the owner(s) who receive system alerts, and the Alertmanager webhook
// that turns alerts into notifications (push, email, in-app).
package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

type Service struct {
	db       *gorm.DB
	owners   []string // emails; empty: the earliest account
	notifier notify.Notifier
	log      *slog.Logger
}

func NewService(db *gorm.DB, ownerEmails []string, n notify.Notifier, log *slog.Logger) *Service {
	return &Service{db: db, owners: ownerEmails, notifier: n, log: log}
}

var (
	reUUID   = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	reEmail  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	reNumber = regexp.MustCompile(`\b\d+\b`)
)

// clean removes identifiers and personal data from an error message: the stored text is for
// grouping and diagnosis, never a copy of user data.
func clean(msg string) string {
	msg = reEmail.ReplaceAllString(msg, "<email>")
	msg = reUUID.ReplaceAllString(msg, "<id>")
	if len(msg) > 500 {
		msg = strings.ToValidUTF8(msg[:500], "")
	}
	return msg
}

// Record stores one occurrence of an error. It never fails the caller.
func (s *Service) Record(ctx context.Context, source, route, message, requestID string) {
	message = clean(message)
	sum := sha256.Sum256([]byte(source + "|" + route + "|" + reNumber.ReplaceAllString(message, "N")))
	fp := hex.EncodeToString(sum[:16])
	var rid *string
	if requestID != "" {
		rid = &requestID
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	err := s.db.WithContext(ctx).Exec(`INSERT INTO error_events (fingerprint, source, route, message, last_request_id)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (fingerprint) DO UPDATE SET count = error_events.count + 1, last_seen = now(),
			message = EXCLUDED.message, last_request_id = EXCLUDED.last_request_id`,
		fp, source, truncate(route, 200), message, rid).Error
	if err != nil {
		s.log.Warn("error tracking write failed", "error", err)
	}
}

type ErrorEvent struct {
	ID            uuid.UUID `json:"id"`
	Source        string    `json:"source"`
	Route         string    `json:"route"`
	Message       string    `json:"message"`
	Count         int64     `json:"count"`
	FirstSeen     time.Time `json:"first_seen"`
	LastSeen      time.Time `json:"last_seen"`
	LastRequestID *string   `json:"last_request_id"`
}

func (s *Service) Errors(ctx context.Context, limit int) ([]ErrorEvent, error) {
	out := []ErrorEvent{}
	err := s.db.WithContext(ctx).Raw(`SELECT id, source, route, message, count, first_seen, last_seen, last_request_id
		FROM error_events ORDER BY last_seen DESC LIMIT ?`, limit).Scan(&out).Error
	return out, err
}

func (s *Service) ClearErrors(ctx context.Context) error {
	return s.db.WithContext(ctx).Exec(`DELETE FROM error_events`).Error
}

// Owners are the accounts that run this installation: OWNER_EMAILS, or else the earliest account.
func (s *Service) Owners(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	q := s.db.WithContext(ctx)
	var err error
	if len(s.owners) > 0 {
		lower := make([]string, len(s.owners))
		for i, e := range s.owners {
			lower[i] = strings.ToLower(strings.TrimSpace(e))
		}
		err = q.Raw(`SELECT id FROM users WHERE lower(email) IN ?`, lower).Scan(&ids).Error
	} else {
		err = q.Raw(`SELECT id FROM users ORDER BY created_at LIMIT 1`).Scan(&ids).Error
	}
	return ids, err
}

func (s *Service) IsOwner(ctx context.Context, userID uuid.UUID) bool {
	ids, err := s.Owners(ctx)
	if err != nil {
		return false
	}
	for _, id := range ids {
		if id == userID {
			return true
		}
	}
	return false
}

// AlertWebhook receives Alertmanager notifications (on the internal listener only) and sends
// each alert to the owners as a system_alert notification.
func (s *Service) AlertWebhook(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || token == "" || r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var payload struct {
			Alerts []struct {
				Status      string            `json:"status"`
				Labels      map[string]string `json:"labels"`
				Annotations map[string]string `json:"annotations"`
				StartsAt    time.Time         `json:"startsAt"`
				Fingerprint string            `json:"fingerprint"`
			} `json:"alerts"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&payload); err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		owners, err := s.Owners(r.Context())
		if err != nil {
			http.Error(w, "owners unavailable", http.StatusServiceUnavailable)
			return
		}
		for _, a := range payload.Alerts {
			title := "Alert: " + firstNonEmpty(a.Annotations["summary"], a.Labels["alertname"])
			if a.Status == "resolved" {
				title = "Resolved: " + firstNonEmpty(a.Annotations["summary"], a.Labels["alertname"])
			}
			for _, uid := range owners {
				if err := s.notifier.Notify(r.Context(), notify.Notification{
					UserID: uid, Kind: notify.KindSystemAlert, Title: truncate(title, 200),
					Body: a.Annotations["description"], Link: "/settings/system",
					DedupeKey: "alert:" + a.Fingerprint + ":" + a.Status + ":" + a.StartsAt.UTC().Format(time.RFC3339),
				}); err != nil {
					s.log.Warn("alert notification failed", "error", err)
				}
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return "LifeOS"
}

func truncate(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "")
	}
	return s
}
