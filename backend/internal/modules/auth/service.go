package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/modules/users"
)

// sessionCacheTTL bounds how long a revoked session could survive in another process's view.
// Logout deletes the cache entry directly, so in practice revocation is immediate.
const sessionCacheTTL = 5 * time.Minute

type Service struct {
	repo       *Repository
	users      *users.Repository
	rdb        *redis.Client
	log        *slog.Logger
	sessionTTL time.Duration
}

func NewService(repo *Repository, usersRepo *users.Repository, rdb *redis.Client, log *slog.Logger, sessionTTL time.Duration) *Service {
	return &Service{repo: repo, users: usersRepo, rdb: rdb, log: log, sessionTTL: sessionTTL}
}

// Register creates the account and signs the user in.
func (s *Service) Register(ctx context.Context, in RegisterInput, client ClientInfo) (*users.User, string, error) {
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}
	u := &users.User{
		Email:        normalizeEmail(in.Email),
		PasswordHash: &hash,
		DisplayName:  strings.TrimSpace(in.DisplayName),
	}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, "", err
	}
	token, err := s.startSession(ctx, u.ID, client)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *Service) Login(ctx context.Context, in LoginInput, client ClientInfo) (*users.User, string, error) {
	u, err := s.users.FindByEmail(ctx, normalizeEmail(in.Email))
	if errors.Is(err, users.ErrNotFound) {
		burnPasswordCheck(in.Password)
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", err
	}
	if u.PasswordHash == nil { // OAuth-only account: no password to match
		burnPasswordCheck(in.Password)
		return nil, "", ErrInvalidCredentials
	}

	ok, err := VerifyPassword(in.Password, *u.PasswordHash)
	if err != nil {
		return nil, "", fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return nil, "", ErrInvalidCredentials
	}

	token, err := s.startSession(ctx, u.ID, client)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	hash := hashToken(token)
	sess, err := s.repo.FindActiveSession(ctx, hash)
	if errors.Is(err, ErrInvalidSession) {
		return nil // already gone; logout is idempotent
	}
	if err != nil {
		return err
	}
	if err := s.repo.RevokeSession(ctx, sess.ID); err != nil {
		return err
	}
	if err := s.rdb.Del(ctx, cacheKey(hash)).Err(); err != nil {
		s.log.Warn("session cache delete failed", "error", err)
	}
	return nil
}

// Authenticate resolves a session token to (userID, sessionID). Redis caches the lookup;
// Postgres remains the source of truth.
func (s *Service) Authenticate(ctx context.Context, token string) (uuid.UUID, uuid.UUID, error) {
	if token == "" {
		return uuid.Nil, uuid.Nil, ErrInvalidSession
	}
	hash := hashToken(token)
	key := cacheKey(hash)

	if cached, err := s.rdb.HGetAll(ctx, key).Result(); err == nil && len(cached) > 0 {
		uid, uerr := uuid.Parse(cached["user_id"])
		sid, serr := uuid.Parse(cached["session_id"])
		if uerr == nil && serr == nil {
			return uid, sid, nil
		}
	}

	sess, err := s.repo.FindActiveSession(ctx, hash)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if err := s.repo.TouchSession(ctx, sess.ID); err != nil {
		s.log.Warn("session touch failed", "error", err)
	}

	ttl := min(sessionCacheTTL, time.Until(sess.ExpiresAt))
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, key, "user_id", sess.UserID.String(), "session_id", sess.ID.String())
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		s.log.Warn("session cache write failed", "error", err)
	}
	return sess.UserID, sess.ID, nil
}

func (s *Service) startSession(ctx context.Context, userID uuid.UUID, client ClientInfo) (string, error) {
	token, hash, err := newSessionToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	sess := &Session{
		UserID:     userID,
		TokenHash:  hash,
		UserAgent:  truncate(client.UserAgent, 512),
		IPAddress:  optional(client.IP),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(s.sessionTTL),
	}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return "", err
	}
	return token, nil
}

func cacheKey(tokenHash []byte) string {
	return "session:" + hex.EncodeToString(tokenHash)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) *string {
	if len(s) > n {
		s = s[:n]
	}
	// Byte truncation can split a multi-byte rune; Postgres rejects invalid UTF-8.
	return optional(strings.ToValidUTF8(s, ""))
}

// StartSession signs a user in after an external identity check (e.g. GitHub OAuth).
func (s *Service) StartSession(ctx context.Context, userID uuid.UUID, client ClientInfo) (string, error) {
	return s.startSession(ctx, userID, client)
}

// ExternalIdentity is a verified identity from an OAuth provider.
type ExternalIdentity struct {
	Provider       string
	ProviderUserID string
	Login          string
	Email          string // verified primary email, required to create an account
	DisplayName    string
}

// FindUserByIdentity returns the LifeOS user linked to the identity, or nil if none is.
func (s *Service) FindUserByIdentity(ctx context.Context, id ExternalIdentity) (*uuid.UUID, error) {
	acct, err := s.repo.FindOAuthAccount(ctx, id.Provider, id.ProviderUserID)
	if err != nil || acct == nil {
		return nil, err
	}
	if acct.ProviderLogin == nil || *acct.ProviderLogin != id.Login {
		if err := s.repo.UpdateOAuthLogin(ctx, acct.ID, id.Login); err != nil {
			s.log.Warn("oauth login name update failed", "error", err)
		}
	}
	return &acct.UserID, nil
}

// RegisterWithIdentity creates a password-less account linked to the identity. It refuses when
// the email already belongs to an account: LifeOS does not verify emails, so linking by email
// would let whoever registered the address first take over the provider login.
func (s *Service) RegisterWithIdentity(ctx context.Context, id ExternalIdentity) (*users.User, error) {
	if id.Email == "" {
		return nil, ErrNoVerifiedEmail
	}
	displayName := strings.TrimSpace(id.DisplayName)
	if displayName == "" {
		displayName = id.Login
	}
	u := &users.User{Email: normalizeEmail(id.Email), DisplayName: displayName}
	err := s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.users.WithTx(tx).Create(ctx, u); err != nil {
			return err
		}
		return s.repo.WithTx(tx).CreateOAuthAccount(ctx, &OAuthAccount{
			UserID: u.ID, Provider: id.Provider, ProviderUserID: id.ProviderUserID, ProviderLogin: optional(id.Login),
		})
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// LinkIdentity attaches the identity to an existing, signed-in user.
func (s *Service) LinkIdentity(ctx context.Context, userID uuid.UUID, id ExternalIdentity) error {
	existing, err := s.repo.FindOAuthAccount(ctx, id.Provider, id.ProviderUserID)
	if err != nil {
		return err
	}
	if existing != nil {
		if existing.UserID != userID {
			return ErrIdentityLinkedElsewhere
		}
		return nil // already linked to this user
	}
	mine, err := s.repo.FindOAuthAccountForUser(ctx, userID, id.Provider)
	if err != nil {
		return err
	}
	if mine != nil {
		return ErrDifferentIdentityLinked
	}
	return s.repo.CreateOAuthAccount(ctx, &OAuthAccount{
		UserID: userID, Provider: id.Provider, ProviderUserID: id.ProviderUserID, ProviderLogin: optional(id.Login),
	})
}

// ErrConfirmationFailed means the password (or, for accounts without one, the typed email)
// didn't match.
var ErrConfirmationFailed = errors.New("confirmation failed")

// ConfirmOwner checks a destructive request really comes from the account owner: their
// password, or for accounts created through GitHub (no password) their email address typed out.
func (s *Service) ConfirmOwner(ctx context.Context, userID uuid.UUID, password, email string) error {
	var u struct {
		Email        string
		PasswordHash *string
	}
	if err := s.repo.db.WithContext(ctx).Raw(`SELECT email, password_hash FROM users WHERE id = ?`, userID).Scan(&u).Error; err != nil {
		return err
	}
	if u.PasswordHash != nil {
		ok, err := VerifyPassword(password, *u.PasswordHash)
		if err != nil || !ok {
			return ErrConfirmationFailed
		}
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(email), u.Email) {
		return ErrConfirmationFailed
	}
	return nil
}

// PurgeSessions ends every session of a user, including cached ones in Redis (which would
// otherwise keep authenticating until they expire).
func (s *Service) PurgeSessions(ctx context.Context, userID uuid.UUID) error {
	var hashes [][]byte
	if err := s.repo.db.WithContext(ctx).Raw(`SELECT token_hash FROM sessions WHERE user_id = ?`, userID).Scan(&hashes).Error; err != nil {
		return err
	}
	for _, h := range hashes {
		if err := s.rdb.Del(ctx, cacheKey(h)).Err(); err != nil {
			return err
		}
	}
	return s.repo.db.WithContext(ctx).Exec(`DELETE FROM sessions WHERE user_id = ?`, userID).Error
}
