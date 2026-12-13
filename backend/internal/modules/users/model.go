// Package users owns user accounts and profiles.
package users

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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
	Dashboard Dashboard `gorm:"type:jsonb" json:"dashboard"`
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
	// Dashboard replaces the dashboard layout (widget order and hidden widgets).
	Dashboard *Dashboard `json:"dashboard"`
}

// Dashboard is the user's dashboard layout. Widget ids are defined by the web app; the API only
// checks their shape, so new widgets need no backend change.
type Dashboard struct {
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

var widgetID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Validate keeps the stored layout small and well-formed.
func (d Dashboard) Validate() error {
	if len(d.Order) > 40 || len(d.Hidden) > 40 {
		return errors.New("too many widgets")
	}
	for _, id := range append(append([]string{}, d.Order...), d.Hidden...) {
		if !widgetID.MatchString(id) {
			return fmt.Errorf("invalid widget id %q", id)
		}
	}
	return nil
}

func (d Dashboard) Value() (driver.Value, error) {
	if d.Order == nil {
		d.Order = []string{}
	}
	if d.Hidden == nil {
		d.Hidden = []string{}
	}
	b, err := json.Marshal(d)
	return string(b), err
}

func (d *Dashboard) Scan(src any) error {
	var b []byte
	switch v := src.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	case nil:
		return nil
	default:
		return fmt.Errorf("dashboard: unsupported type %T", src)
	}
	return json.Unmarshal(b, d)
}
