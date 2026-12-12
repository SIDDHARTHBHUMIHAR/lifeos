// Package users owns user accounts and profiles.
package users

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already registered")
)

type User struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Email        string    `json:"email"`
	PasswordHash *string   `json:"-"` // nil for accounts created via an OAuth provider
	DisplayName  string    `json:"display_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	Profile *Profile `gorm:"foreignKey:UserID" json:"profile,omitempty"`
}

type Profile struct {
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey" json:"-"`
	Timezone  string    `json:"timezone"`
	Currency  string    `json:"currency"`
	AvatarURL *string   `json:"avatar_url"`
	Bio       *string   `json:"bio"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

func (Profile) TableName() string { return "user_profiles" }

// UpdateInput is a partial update: nil fields are left unchanged.
type UpdateInput struct {
	DisplayName *string `json:"display_name" binding:"omitempty,min=1,max=100"`
	Timezone    *string `json:"timezone" binding:"omitempty,timezone"`
	AvatarURL   *string `json:"avatar_url" binding:"omitempty,url,max=2048"`
	Bio         *string `json:"bio" binding:"omitempty,max=500"`
	// Currency is an ISO 4217 code. Changing it does not convert existing amounts.
	Currency *string `json:"currency" binding:"omitempty,iso4217"`
}
