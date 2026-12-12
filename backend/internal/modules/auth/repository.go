package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateSession(ctx context.Context, s *Session) error {
	return r.db.WithContext(ctx).Create(s).Error
}

// FindActiveSession returns the unrevoked, unexpired session for a token hash.
func (r *Repository) FindActiveSession(ctx context.Context, tokenHash []byte) (*Session, error) {
	var s Session
	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND revoked_at IS NULL AND expires_at > now()", tokenHash).
		First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidSession
	}
	return &s, err
}

func (r *Repository) TouchSession(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&Session{}).Where("id = ?", id).Update("last_seen_at", time.Now().UTC()).Error
}

func (r *Repository) RevokeSession(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&Session{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Update("revoked_at", time.Now().UTC()).Error
}

func (r *Repository) FindOAuthAccount(ctx context.Context, provider, providerUserID string) (*OAuthAccount, error) {
	var a OAuthAccount
	err := r.db.WithContext(ctx).Where("provider = ? AND provider_user_id = ?", provider, providerUserID).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &a, err
}

func (r *Repository) FindOAuthAccountForUser(ctx context.Context, userID uuid.UUID, provider string) (*OAuthAccount, error) {
	var a OAuthAccount
	err := r.db.WithContext(ctx).Where("user_id = ? AND provider = ?", userID, provider).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &a, err
}

func (r *Repository) CreateOAuthAccount(ctx context.Context, a *OAuthAccount) error {
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *Repository) UpdateOAuthLogin(ctx context.Context, id uuid.UUID, login string) error {
	return r.db.WithContext(ctx).Model(&OAuthAccount{}).Where("id = ?", id).Update("provider_login", login).Error
}

// Transaction runs fn with repositories bound to one database transaction.
func (r *Repository) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

func (r *Repository) WithTx(tx *gorm.DB) *Repository { return &Repository{db: tx} }
