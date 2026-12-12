package integrations

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListByUser(ctx context.Context, userID uuid.UUID) ([]Integration, error) {
	var out []Integration
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("provider").Find(&out).Error
	return out, err
}

func (r *Repository) GetByUserProvider(ctx context.Context, userID uuid.UUID, provider string) (*Integration, error) {
	var in Integration
	err := r.db.WithContext(ctx).Where("user_id = ? AND provider = ?", userID, provider).First(&in).Error
	return &in, notFound(err)
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*Integration, error) {
	var in Integration
	err := r.db.WithContext(ctx).First(&in, "id = ?", id).Error
	return &in, notFound(err)
}

// Upsert creates the integration or, on reconnect, refreshes its account details and clears errors.
func (r *Repository) Upsert(ctx context.Context, in *Integration) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "provider"}},
		DoUpdates: clause.Assignments(map[string]any{
			"status":                StatusActive,
			"external_account_id":   in.ExternalAccountID,
			"external_account_name": in.ExternalAccountName,
			"permissions":           in.Permissions,
			"last_error":            nil,
		}),
	}).Create(in).Error
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&Integration{}, "id = ?", id).Error
}

func (r *Repository) SaveCredentials(ctx context.Context, row *credentialRow) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "integration_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"key_id", "ciphertext", "expires_at"}),
	}).Create(row).Error
}

func (r *Repository) GetCredentials(ctx context.Context, integrationID uuid.UUID) (*credentialRow, error) {
	var row credentialRow
	err := r.db.WithContext(ctx).First(&row, "integration_id = ?", integrationID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

func (r *Repository) StartRun(ctx context.Context, run *SyncRun) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(run).Error; err != nil {
			return err
		}
		return tx.Model(&Integration{}).Where("id = ?", run.IntegrationID).
			Update("last_sync_started_at", run.StartedAt).Error
	})
}

func (r *Repository) FinishRun(ctx context.Context, run *SyncRun, integrationStatus string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(run).Updates(map[string]any{
			"status": run.Status, "stats": run.Stats, "error": run.Error, "finished_at": run.FinishedAt,
		}).Error; err != nil {
			return err
		}
		updates := map[string]any{"status": integrationStatus}
		if run.Status == SyncSucceeded {
			updates["last_success_at"] = run.FinishedAt
			updates["last_error"] = nil
		} else {
			updates["last_failure_at"] = run.FinishedAt
			updates["last_error"] = run.Error
		}
		return tx.Model(&Integration{}).Where("id = ?", run.IntegrationID).Updates(updates).Error
	})
}

func (r *Repository) History(ctx context.Context, integrationID uuid.UUID, limit int) ([]SyncRun, error) {
	var out []SyncRun
	err := r.db.WithContext(ctx).Where("integration_id = ?", integrationID).
		Order("started_at DESC").Limit(limit).Find(&out).Error
	return out, err
}

// DueForSync returns active integrations whose last sync started before the cutoff (or never).
func (r *Repository) DueForSync(ctx context.Context, cutoff time.Time, limit int) ([]Integration, error) {
	var out []Integration
	err := r.db.WithContext(ctx).
		Where("status <> ? AND (last_sync_started_at IS NULL OR last_sync_started_at < ?)", StatusReauthRequired, cutoff).
		Order("last_sync_started_at NULLS FIRST").Limit(limit).Find(&out).Error
	return out, err
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
