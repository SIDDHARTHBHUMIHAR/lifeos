// Package integrations is the shared lifecycle for external data sources (SOP §11): connection
// state, encrypted credentials, background sync with retries, sync history and disconnect.
// Each provider (GitHub, LeetCode, ...) plugs in through the Provider interface.
package integrations

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	StatusActive         = "active"
	StatusError          = "error"
	StatusReauthRequired = "reauth_required"

	TriggerConnect  = "connect"
	TriggerManual   = "manual"
	TriggerSchedule = "schedule"
	TriggerWebhook  = "webhook"

	SyncRunning   = "running"
	SyncSucceeded = "succeeded"
	SyncFailed    = "failed"
)

var (
	ErrNotFound        = errors.New("integration not found")
	ErrUnknownProvider = errors.New("unknown provider")
	// ErrReauthRequired means stored credentials were revoked or expired; retrying cannot help.
	ErrReauthRequired = errors.New("re-authorization required")
)

// RateLimitedError asks the worker to retry no earlier than RetryAfter.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited by provider, retry after %s", e.RetryAfter)
}

type Integration struct {
	ID                  uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID              uuid.UUID  `gorm:"type:uuid" json:"-"`
	Provider            string     `json:"provider"`
	Status              string     `json:"status"`
	ExternalAccountID   *string    `json:"external_account_id"`
	ExternalAccountName *string    `json:"external_account_name"`
	Permissions         JSONMap    `gorm:"type:jsonb" json:"permissions"`
	Settings            JSONMap    `gorm:"type:jsonb" json:"settings"`
	LastSyncStartedAt   *time.Time `json:"last_sync_started_at"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	LastError           *string    `json:"last_error"`
	CreatedAt           time.Time  `json:"connected_at"`
	UpdatedAt           time.Time  `json:"-"`
}

// Credentials is the decrypted token bundle. It is sealed as a whole before storage.
type Credentials struct {
	AccessToken      string            `json:"access_token,omitempty"`
	RefreshToken     string            `json:"refresh_token,omitempty"`
	AccessExpiresAt  *time.Time        `json:"access_expires_at,omitempty"`
	RefreshExpiresAt *time.Time        `json:"refresh_expires_at,omitempty"`
	Extra            map[string]string `json:"extra,omitempty"`
}

type credentialRow struct {
	IntegrationID uuid.UUID `gorm:"type:uuid;primaryKey"`
	KeyID         string
	Ciphertext    []byte
	ExpiresAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (credentialRow) TableName() string { return "integration_credentials" }

type SyncRun struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	IntegrationID uuid.UUID  `gorm:"type:uuid" json:"-"`
	UserID        uuid.UUID  `gorm:"type:uuid" json:"-"`
	Trigger       string     `json:"trigger"`
	Status        string     `json:"status"`
	Attempt       int        `json:"attempt"`
	Stats         JSONMap    `gorm:"type:jsonb" json:"stats"`
	Error         *string    `json:"error"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

func (SyncRun) TableName() string { return "sync_history" }

// Stats are provider-defined counters recorded on each sync run, e.g. {"repositories": 12}.
type Stats map[string]int

// JSONMap stores a JSON object in a jsonb column.
type JSONMap map[string]any

func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func (m *JSONMap) Scan(src any) error {
	var b []byte
	switch v := src.(type) {
	case nil:
		*m = JSONMap{}
		return nil
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("JSONMap: unsupported type %T", src)
	}
	return json.Unmarshal(b, m)
}
