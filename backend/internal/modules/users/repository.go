package users

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Create inserts the user and an empty profile in one transaction.
func (r *Repository) Create(ctx context.Context, u *User) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Profile").Create(u).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrEmailTaken
			}
			return err
		}
		u.Profile = &Profile{UserID: u.ID, Timezone: "UTC", Currency: "INR"}
		return tx.Create(u.Profile).Error
	})
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&u).Error
	return &u, notFound(err)
}

func (r *Repository) FindByID(ctx context.Context, id uuid.UUID) (*User, error) {
	var u User
	err := r.db.WithContext(ctx).Preload("Profile").First(&u, "id = ?", id).Error
	return &u, notFound(err)
}

// Update applies a partial update to the user and their profile.
func (r *Repository) Update(ctx context.Context, id uuid.UUID, in UpdateInput) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if in.DisplayName != nil {
			if err := tx.Model(&User{}).Where("id = ?", id).Update("display_name", *in.DisplayName).Error; err != nil {
				return err
			}
		}

		profile := map[string]any{}
		if in.Timezone != nil {
			profile["timezone"] = *in.Timezone
		}
		if in.AvatarURL != nil {
			profile["avatar_url"] = nullIfEmpty(*in.AvatarURL)
		}
		if in.Currency != nil {
			profile["currency"] = *in.Currency
		}
		if in.Bio != nil {
			profile["bio"] = nullIfEmpty(*in.Bio)
		}
		if in.Dashboard != nil {
			profile["dashboard"] = *in.Dashboard
		}
		if len(profile) == 0 {
			return nil
		}
		return tx.Model(&Profile{}).Where("user_id = ?", id).Updates(profile).Error
	})
}

func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *Repository) WithTx(tx *gorm.DB) *Repository { return &Repository{db: tx} }
