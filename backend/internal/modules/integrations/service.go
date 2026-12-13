package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/siddharth/lifeos/backend/internal/platform/encryption"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
)

// Enqueuer is satisfied by *asynq.Client.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

type Service struct {
	repo         *Repository
	registry     *Registry
	keyring      *encryption.Keyring
	queue        Enqueuer
	rdb          *redis.Client
	log          *slog.Logger
	syncInterval time.Duration
	notifier     notify.Notifier // optional
}

// SetNotifier enables "reconnect needed" notifications.
func (s *Service) SetNotifier(n notify.Notifier) { s.notifier = n }

func NewService(repo *Repository, registry *Registry, keyring *encryption.Keyring, queue Enqueuer, rdb *redis.Client, log *slog.Logger, syncInterval time.Duration) *Service {
	return &Service{repo: repo, registry: registry, keyring: keyring, queue: queue, rdb: rdb, log: log, syncInterval: syncInterval}
}

// ProviderStatus is one entry in the user's integrations list: every registered provider,
// connected or not.
type ProviderStatus struct {
	Provider    string       `json:"provider"`
	Connected   bool         `json:"connected"`
	Integration *Integration `json:"integration"`
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]ProviderStatus, error) {
	connected, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	byProvider := map[string]*Integration{}
	for i := range connected {
		byProvider[connected[i].Provider] = &connected[i]
	}
	out := make([]ProviderStatus, 0, len(s.registry.Names()))
	for _, name := range s.registry.Names() {
		in := byProvider[name]
		out = append(out, ProviderStatus{Provider: name, Connected: in != nil, Integration: in})
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID, provider string) (*Integration, error) {
	if _, ok := s.registry.Get(provider); !ok {
		return nil, ErrUnknownProvider
	}
	return s.repo.GetByUserProvider(ctx, userID, provider)
}

// ConnectInput is what a provider's connect flow hands over once the user has authorised it.
type ConnectInput struct {
	UserID              uuid.UUID
	Provider            string
	ExternalAccountID   string
	ExternalAccountName string
	Permissions         map[string]any
	Credentials         *Credentials // nil for providers without credentials
}

// Connect stores (or refreshes) the integration and its credentials, then queues the first sync.
func (s *Service) Connect(ctx context.Context, in ConnectInput) (*Integration, error) {
	if _, ok := s.registry.Get(in.Provider); !ok {
		return nil, ErrUnknownProvider
	}
	integ := &Integration{
		UserID:              in.UserID,
		Provider:            in.Provider,
		Status:              StatusActive,
		ExternalAccountID:   optional(in.ExternalAccountID),
		ExternalAccountName: optional(in.ExternalAccountName),
		Permissions:         in.Permissions,
		Settings:            JSONMap{},
	}
	if err := s.repo.Upsert(ctx, integ); err != nil {
		return nil, err
	}
	if in.Credentials != nil {
		if err := s.saveCredentials(ctx, integ.ID, in.Credentials); err != nil {
			return nil, err
		}
	}
	if err := s.enqueueSync(ctx, integ.ID, TriggerConnect); err != nil {
		// The integration is saved; the scheduler will pick it up even if this enqueue failed.
		s.log.Warn("initial sync enqueue failed", "integration_id", integ.ID, "error", err)
	}
	return s.repo.GetByID(ctx, integ.ID)
}

// RequestSync queues a sync now. A sync already queued or running for the integration is not duplicated.
func (s *Service) RequestSync(ctx context.Context, userID uuid.UUID, provider string) error {
	integ, err := s.Get(ctx, userID, provider)
	if err != nil {
		return err
	}
	if integ.Status == StatusReauthRequired {
		return ErrReauthRequired
	}
	return s.enqueueSync(ctx, integ.ID, TriggerManual)
}

// Disconnect revokes remote access where the provider supports it, then deletes the integration.
// Credentials, history and all synced data cascade with it.
func (s *Service) Disconnect(ctx context.Context, userID uuid.UUID, provider string) error {
	integ, err := s.Get(ctx, userID, provider)
	if err != nil {
		return err
	}
	p, _ := s.registry.Get(provider)
	if d, ok := p.(Disconnecter); ok {
		creds, err := s.loadCredentials(ctx, integ.ID)
		if err != nil {
			s.log.Warn("could not load credentials for revocation", "integration_id", integ.ID, "error", err)
		}
		if err := d.OnDisconnect(ctx, integ, creds); err != nil {
			// Never block disconnect on the remote side: the user asked for their data to go.
			s.log.Warn("remote revocation failed", "integration_id", integ.ID, "provider", provider, "error", err)
		}
	}
	return s.repo.Delete(ctx, integ.ID)
}

func (s *Service) History(ctx context.Context, userID uuid.UUID, provider string, limit int) ([]SyncRun, error) {
	integ, err := s.Get(ctx, userID, provider)
	if err != nil {
		return nil, err
	}
	return s.repo.History(ctx, integ.ID, limit)
}

// LoadCredentials returns the decrypted credentials for a user's integration, for provider code
// that calls the external API outside a sync (e.g. on demand).
func (s *Service) LoadCredentials(ctx context.Context, integrationID uuid.UUID) (*Credentials, error) {
	return s.loadCredentials(ctx, integrationID)
}

// RunSync executes one sync attempt for an integration and records it in sync_history.
// The returned error drives the worker's retry policy.
func (s *Service) RunSync(ctx context.Context, integrationID uuid.UUID, trigger string, attempt int) error {
	integ, err := s.repo.GetByID(ctx, integrationID)
	if errors.Is(err, ErrNotFound) {
		return nil // disconnected while queued: nothing to do
	}
	if err != nil {
		return err
	}
	p, ok := s.registry.Get(integ.Provider)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownProvider, integ.Provider)
	}
	creds, err := s.loadCredentials(ctx, integ.ID)
	if err != nil {
		return err
	}

	run := &SyncRun{
		IntegrationID: integ.ID,
		UserID:        integ.UserID,
		Trigger:       trigger,
		Status:        SyncRunning,
		Attempt:       attempt,
		Stats:         JSONMap{},
		StartedAt:     time.Now().UTC(),
	}
	if err := s.repo.StartRun(ctx, run); err != nil {
		return err
	}

	log := s.log.With("integration_id", integ.ID, "provider", integ.Provider, "sync_id", run.ID)
	stats, syncErr := p.Sync(ctx, &SyncContext{
		Integration: integ,
		Credentials: creds,
		SaveCredentials: func(ctx context.Context, c *Credentials) error {
			return s.saveCredentials(ctx, integ.ID, c)
		},
		Log: log,
	})
	metrics.SyncRun(integ.Provider, syncErr)

	finished := time.Now().UTC()
	run.FinishedAt = &finished
	status := StatusActive
	if syncErr == nil {
		run.Status = SyncSucceeded
		for k, v := range stats {
			run.Stats[k] = v
		}
	} else {
		run.Status = SyncFailed
		msg := truncate(syncErr.Error(), 500)
		run.Error = &msg
		status = StatusError
		if errors.Is(syncErr, ErrReauthRequired) {
			status = StatusReauthRequired
		}
	}
	// Use a fresh context so the outcome is recorded even if the task context was cancelled.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.FinishRun(recordCtx, run, status); err != nil {
		log.Error("failed to record sync result", "error", err)
	}
	if status == StatusReauthRequired && integ.Status != StatusReauthRequired && s.notifier != nil {
		err := s.notifier.Notify(recordCtx, notify.Notification{
			UserID: integ.UserID, Kind: notify.KindIntegrationError,
			Title:     "Reconnect " + providerLabel(integ.Provider),
			Body:      "LifeOS can no longer sync " + providerLabel(integ.Provider) + ". Reconnect it to resume syncing.",
			Link:      "/settings/integrations",
			DedupeKey: fmt.Sprintf("integration:%s:reauth:%s", integ.ID, finished.Format(time.DateOnly)),
		})
		if err != nil {
			log.Warn("reconnect notification failed", "error", err)
		}
	}

	if syncErr != nil {
		log.Warn("sync failed", "attempt", attempt, "error", syncErr)
	} else {
		log.Info("sync succeeded", "stats", stats, "duration_ms", finished.Sub(run.StartedAt).Milliseconds())
	}
	return syncErr
}

// EnqueueDue queues a scheduled sync for every integration not synced within the sync interval.
func (s *Service) EnqueueDue(ctx context.Context) (int, error) {
	due, err := s.repo.DueForSync(ctx, time.Now().Add(-s.syncInterval), 500)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, integ := range due {
		if err := s.enqueueSync(ctx, integ.ID, TriggerSchedule); err != nil {
			s.log.Warn("scheduled sync enqueue failed", "integration_id", integ.ID, "error", err)
			continue
		}
		n++
	}
	return n, nil
}

// enqueueSync queues a sync unless one is already waiting for this integration.
func (s *Service) enqueueSync(ctx context.Context, integrationID uuid.UUID, trigger string) error {
	task, err := NewSyncTask(integrationID, trigger)
	if err != nil {
		return err
	}
	key := queuedLockKey(integrationID)
	acquired, err := s.rdb.SetNX(ctx, key, trigger, queuedLockTTL).Result()
	if err != nil {
		return err
	}
	if !acquired {
		return nil // already queued
	}
	if _, err := s.queue.EnqueueContext(ctx, task, syncTaskOptions...); err != nil {
		s.rdb.Del(ctx, key)
		return err
	}
	return nil
}

func (s *Service) saveCredentials(ctx context.Context, integrationID uuid.UUID, c *Credentials) error {
	plaintext, err := json.Marshal(c) // #nosec G117 -- serialised only to be sealed (AES-256-GCM) on the next line
	if err != nil {
		return err
	}
	keyID, ciphertext, err := s.keyring.Seal(plaintext, integrationID[:])
	if err != nil {
		return err
	}
	return s.repo.SaveCredentials(ctx, &credentialRow{
		IntegrationID: integrationID,
		KeyID:         keyID,
		Ciphertext:    ciphertext,
		ExpiresAt:     c.AccessExpiresAt,
	})
}

func (s *Service) loadCredentials(ctx context.Context, integrationID uuid.UUID) (*Credentials, error) {
	row, err := s.repo.GetCredentials(ctx, integrationID)
	if err != nil || row == nil {
		return nil, err
	}
	plaintext, err := s.keyring.Open(row.KeyID, row.Ciphertext, integrationID[:])
	if err != nil {
		return nil, fmt.Errorf("credentials for integration %s: %w", integrationID, err)
	}
	var c Credentials
	if err := json.Unmarshal(plaintext, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func providerLabel(p string) string {
	switch p {
	case "github":
		return "GitHub"
	case "leetcode":
		return "LeetCode"
	}
	return p
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
