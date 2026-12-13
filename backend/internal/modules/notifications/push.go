package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"gorm.io/gorm/clause"
)

// TypePush delivers one notification to every device the user enabled push on.
const TypePush = "notifications:push"

type pushPayload struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

// PushSubscription is one browser/device that accepted notifications.
type PushSubscription struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID  `gorm:"type:uuid" json:"-"`
	Endpoint   string     `json:"-"`
	P256dh     string     `gorm:"column:p256dh" json:"-"`
	Auth       string     `json:"-"`
	UserAgent  *string    `json:"user_agent"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// PushOptions configures Web Push. AllowedHosts limits where the server will send pushes:
// a subscription endpoint is a URL the server POSTs to, so accepting any URL would let a user
// make the server call internal addresses.
type PushOptions struct {
	PublicKey, PrivateKey, Subject string
	AllowedHosts                   []string // host or ".suffix"
	HTTPClient                     *http.Client
}

// DefaultPushHosts are the push services of Chrome/Edge/Android (FCM), Firefox, Safari/iOS
// and Windows.
var DefaultPushHosts = []string{"fcm.googleapis.com", "updates.push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

var ErrPushInvalid = errors.New("invalid push subscription")

// SetPush turns on Web Push delivery.
func (s *Service) SetPush(o PushOptions) {
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 15 * time.Second, Transport: metrics.Transport("push", nil)}
	}
	if len(o.AllowedHosts) == 0 {
		o.AllowedHosts = DefaultPushHosts
	}
	s.push = &o
}

func (s *Service) PushEnabled() bool {
	return s.push != nil && s.push.PublicKey != "" && s.push.PrivateKey != ""
}

type PushConfigView struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"public_key,omitempty"`
	Devices   int64  `json:"devices"`
}

func (s *Service) PushConfig(ctx context.Context, userID uuid.UUID) (*PushConfigView, error) {
	v := &PushConfigView{Enabled: s.PushEnabled()}
	if v.Enabled {
		v.PublicKey = s.push.PublicKey
	}
	err := s.db.WithContext(ctx).Model(&PushSubscription{}).Where("user_id = ?", userID).Count(&v.Devices).Error
	return v, err
}

type SubscriptionInput struct {
	Endpoint string `json:"endpoint" binding:"required"`
	Keys     struct {
		P256dh string `json:"p256dh" binding:"required"`
		Auth   string `json:"auth" binding:"required"`
	} `json:"keys"`
}

func (s *Service) allowedEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || len(raw) > 1000 {
		return false
	}
	host := u.Hostname()
	for _, h := range s.push.AllowedHosts {
		if host == h || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// Subscribe stores (or moves to this user) the device's subscription. A device used by
// someone else before keeps one subscription, owned by whoever subscribed last.
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, in SubscriptionInput, userAgent string) error {
	if !s.PushEnabled() {
		return ErrPushDisabled
	}
	if !s.allowedEndpoint(in.Endpoint) || len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		return ErrPushInvalid
	}
	sub := &PushSubscription{UserID: userID, Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth, UserAgent: optional(truncate(userAgent, 300))}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "endpoint"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "p256dh", "auth", "user_agent"}),
	}).Create(sub).Error
}

func (s *Service) Unsubscribe(ctx context.Context, userID uuid.UUID, endpoint string) error {
	return s.db.WithContext(ctx).Where("user_id = ? AND endpoint = ?", userID, endpoint).Delete(&PushSubscription{}).Error
}

var ErrPushDisabled = errors.New("push notifications are not configured on this server")

func (s *Service) enqueuePush(ctx context.Context, id uuid.UUID) error {
	payload, _ := json.Marshal(pushPayload{NotificationID: id})
	// Push is best-effort and time-sensitive: no retries (a late reminder is worse than none).
	_, err := s.queue.EnqueueContext(ctx, asynq.NewTask(TypePush, payload), asynq.MaxRetry(0), asynq.Timeout(time.Minute))
	return err
}

// HandlePush sends a notification to all of the user's devices. Subscriptions the push service
// reports as gone (404/410) are deleted.
func (s *Service) HandlePush(ctx context.Context, t *asynq.Task) error {
	if !s.PushEnabled() {
		return nil
	}
	var p pushPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}
	var n Notification
	if err := s.db.WithContext(ctx).Where("id = ?", p.NotificationID).Limit(1).Find(&n).Error; err != nil || n.ID == uuid.Nil {
		return err
	}
	var subs []PushSubscription
	if err := s.db.WithContext(ctx).Where("user_id = ?", n.UserID).Find(&subs).Error; err != nil {
		return err
	}
	msg := map[string]any{"title": n.Title, "tag": n.Kind + ":" + n.ID.String(), "url": "/dashboard"}
	if n.Body != nil {
		msg["body"] = truncate(*n.Body, 300) // payloads are limited to ~4 KB
	}
	if n.Link != nil {
		msg["url"] = *n.Link
	}
	body, _ := json.Marshal(msg)
	urgency := webpush.UrgencyNormal
	if n.Kind == "event_reminder" || n.Kind == "task_due" {
		urgency = webpush.UrgencyHigh
	}
	for _, sub := range subs {
		res, err := webpush.SendNotificationWithContext(ctx, body, &webpush.Subscription{
			Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
		}, &webpush.Options{
			HTTPClient: s.push.HTTPClient, Subscriber: s.push.Subject, TTL: 24 * 60 * 60, Urgency: urgency,
			VAPIDPublicKey: s.push.PublicKey, VAPIDPrivateKey: s.push.PrivateKey,
		})
		if err != nil {
			metrics.Delivered("push", err)
			s.log.Warn("push failed", "user_id", n.UserID, "error", err)
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		_ = res.Body.Close()
		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
			s.db.WithContext(ctx).Delete(&PushSubscription{}, "id = ?", sub.ID)
		case res.StatusCode >= 300:
			metrics.Delivered("push", fmt.Errorf("status %d", res.StatusCode))
			s.log.Warn("push rejected", "user_id", n.UserID, "status", res.StatusCode)
		default:
			metrics.Delivered("push", nil)
			s.db.WithContext(ctx).Model(&PushSubscription{}).Where("id = ?", sub.ID).Update("last_used_at", time.Now().UTC())
		}
	}
	return nil
}
