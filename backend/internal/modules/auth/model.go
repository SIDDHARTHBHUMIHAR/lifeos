// Package auth handles registration, login, logout and session authentication.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidSession     = errors.New("invalid or expired session")
	ErrNoVerifiedEmail    = errors.New("no verified email address")
)

type Session struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID     uuid.UUID `gorm:"type:uuid"`
	TokenHash  []byte
	UserAgent  *string
	IPAddress  *string `gorm:"type:inet"`
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

type RegisterInput struct {
	Email       string `json:"email" binding:"required,email,max=254"`
	Password    string `json:"password" binding:"required,min=10,max=128"`
	DisplayName string `json:"display_name" binding:"required,min=1,max=100"`
}

type LoginInput struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,max=128"`
}

// ClientInfo is recorded on each session so users can recognise their devices.
type ClientInfo struct {
	UserAgent string
	IP        string
}

// newSessionToken returns a 256-bit random token (sent to the client) and its SHA-256 (stored).
func newSessionToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// OAuthAccount links an external identity (e.g. a GitHub user) that can sign in to a LifeOS user.
type OAuthAccount struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID         uuid.UUID `gorm:"type:uuid"`
	Provider       string
	ProviderUserID string
	ProviderLogin  *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

var (
	// ErrIdentityLinkedElsewhere: the external account already belongs to another LifeOS user.
	ErrIdentityLinkedElsewhere = errors.New("external account is linked to another user")
	// ErrDifferentIdentityLinked: this user already linked a different account of the same provider.
	ErrDifferentIdentityLinked = errors.New("a different account of this provider is already linked")
)

func (OAuthAccount) TableName() string { return "oauth_accounts" }
