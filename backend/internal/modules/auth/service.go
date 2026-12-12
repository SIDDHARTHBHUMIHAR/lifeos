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
