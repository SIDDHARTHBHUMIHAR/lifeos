package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const (
	TypeSync       = "integration:sync"
	TypeEnqueueDue = "integration:enqueue-due"
)

// syncTaskOptions: 5 retries with backoff (see RetryDelay), then the task is archived for
// inspection (the dead-letter queue). Deduplication is done by Service.enqueueSync.
var syncTaskOptions = []asynq.Option{
	asynq.MaxRetry(5),
	asynq.Timeout(10 * time.Minute),
}

// queuedLockTTL caps how long a lost task can block new syncs for an integration.
const queuedLockTTL = 15 * time.Minute

func queuedLockKey(integrationID uuid.UUID) string {
	return "integration:sync-queued:" + integrationID.String()
}

type syncPayload struct {
	IntegrationID uuid.UUID `json:"integration_id"`
	Trigger       string    `json:"trigger"`
}

func NewSyncTask(integrationID uuid.UUID, trigger string) (*asynq.Task, error) {
	b, err := json.Marshal(syncPayload{IntegrationID: integrationID, Trigger: trigger})
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeSync, b), nil
}

// HandleSyncTask is the worker entry point for TypeSync.
func (s *Service) HandleSyncTask(ctx context.Context, t *asynq.Task) error {
	var p syncPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("%w: bad payload: %v", asynq.SkipRetry, err)
	}
	// Release the queued marker as the run starts, so a request made during the run queues a
	// follow-up sync instead of being dropped.
	if err := s.rdb.Del(ctx, queuedLockKey(p.IntegrationID)).Err(); err != nil {
		s.log.Warn("sync queued-lock release failed", "integration_id", p.IntegrationID, "error", err)
	}
	retried, _ := asynq.GetRetryCount(ctx)
	err := s.RunSync(ctx, p.IntegrationID, p.Trigger, retried+1)
	if errors.Is(err, ErrReauthRequired) || errors.Is(err, ErrUnknownProvider) {
		// The user has to act; retrying would only hammer the provider.
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}
	return err
}

// HandleEnqueueDue is the worker entry point for the periodic TypeEnqueueDue task.
func (s *Service) HandleEnqueueDue(ctx context.Context, _ *asynq.Task) error {
	n, err := s.EnqueueDue(ctx)
	if n > 0 {
		s.log.Info("scheduled syncs enqueued", "count", n)
	}
	return err
}

// RetryDelay honours provider rate limits and otherwise uses asynq's exponential backoff.
func RetryDelay(n int, err error, t *asynq.Task) time.Duration {
	var rl *RateLimitedError
	if errors.As(err, &rl) && rl.RetryAfter > 0 {
		return rl.RetryAfter
	}
	return asynq.DefaultRetryDelayFunc(n, err, t)
}
