// Package tokens issues personal access tokens (decision 30) for clients that can't use a
// browser session, such as an iPhone Shortcut importing Apple Health data. A token is shown
// once; only its SHA-256 is stored. Each token carries scopes and can do nothing else.
package tokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const (
	ScopeHealthWrite = "health:write"
	ScopeDropWrite   = "drop:write"
	tokenPrefix      = "lifeos_pat_"
	maxPerUser       = 20
)

var (
	ErrNotFound = errors.New("token not found")
	validScopes = []string{ScopeHealthWrite, ScopeDropWrite}
)

type Token struct {
	ID         uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID   `gorm:"type:uuid" json:"-"`
	Name       string      `json:"name"`
	TokenHash  string      `json:"-"`
	Prefix     string      `json:"prefix"`
	Scopes     fields.Tags `gorm:"type:text[]" json:"scopes"`
	LastUsedAt *time.Time  `json:"last_used_at"`
	CreatedAt  time.Time   `json:"created_at"`
}

func (Token) TableName() string { return "api_tokens" }

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create returns the new token and its secret, which is never shown again.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, name string, scopes []string) (*Token, string, error) {
	name = strings.TrimSpace(name)
	errs := fields.ValidationError{}
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		errs["name"] = "must be 1-60 characters"
	}
	if len(scopes) == 0 {
		errs["scopes"] = "pick at least one"
	}
	for _, sc := range scopes {
		if !slices.Contains(validScopes, sc) {
			errs["scopes"] = "must be one of: " + strings.Join(validScopes, ", ")
		}
	}
	var n int64
	if err := s.db.WithContext(ctx).Model(&Token{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		return nil, "", err
	}
	if n >= maxPerUser {
		errs["name"] = "you have too many tokens; delete one first"
	}
	if len(errs) > 0 {
		return nil, "", errs
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", err
	}
	secret := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	t := &Token{UserID: userID, Name: name, TokenHash: hash(secret), Prefix: secret[:len(tokenPrefix)+4], Scopes: slices.Compact(slices.Sorted(slices.Values(scopes)))}
	if err := s.db.WithContext(ctx).Create(t).Error; err != nil {
		return nil, "", err
	}
	return t, secret, nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Token, error) {
	out := []Token{}
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&out).Error
	return out, err
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Token{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// NameKey is where Require stores the token's name in the request context (e.g. "iPhone").
const NameKey = "token_name"

// Authenticate returns the owner of a token that has the scope.
func (s *Service) Authenticate(ctx context.Context, secret, scope string) (uuid.UUID, bool) {
	t, ok := s.authenticate(ctx, secret, scope)
	if !ok {
		return uuid.Nil, false
	}
	return t.UserID, true
}

func (s *Service) authenticate(ctx context.Context, secret, scope string) (*Token, bool) {
	if !strings.HasPrefix(secret, tokenPrefix) || len(secret) > 100 {
		return nil, false
	}
	var t Token
	if err := s.db.WithContext(ctx).Where("token_hash = ?", hash(secret)).First(&t).Error; err != nil {
		return nil, false
	}
	if !slices.Contains(t.Scopes, scope) {
		return nil, false
	}
	if t.LastUsedAt == nil || time.Since(*t.LastUsedAt) > time.Minute {
		s.db.WithContext(ctx).Model(&Token{}).Where("id = ?", t.ID).Update("last_used_at", time.Now().UTC())
	}
	return &t, true
}

// Require authenticates a request by its "Authorization: Bearer <token>" header (no cookies),
// and records the user like a session would.
func (s *Service) Require(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		secret, ok := strings.CutPrefix(h, "Bearer ")
		if !ok {
			response.Error(c, http.StatusUnauthorized, "unauthorized", "send your LifeOS token as \"Authorization: Bearer <token>\"", nil)
			c.Abort()
			return
		}
		t, ok := s.authenticate(c.Request.Context(), strings.TrimSpace(secret), scope)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "unauthorized", "this token is not valid (deleted, mistyped, or not allowed to do this)", nil)
			c.Abort()
			return
		}
		authctx.Set(c, t.UserID, uuid.Nil)
		c.Set(NameKey, t.Name)
	}
}

// SessionOrToken accepts a browser session, or a bearer token with the scope when the request
// carries an Authorization header (an iPhone Shortcut).
func (s *Service) SessionOrToken(session gin.HandlerFunc, scope string) gin.HandlerFunc {
	token := s.Require(scope)
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") != "" {
			token(c)
			return
		}
		session(c)
	}
}

// --- handlers (session auth) ---

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, auth gin.HandlerFunc) {
	g := rg.Group("/tokens", auth)
	g.GET("", h.list)
	g.POST("", h.create)
	g.DELETE("/:id", h.delete)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, items)
}

func (h *Handler) create(c *gin.Context) {
	var in struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if !request.BindJSON(c, &in) {
		return
	}
	t, secret, err := h.svc.Create(c.Request.Context(), authctx.UserID(c), in.Name, in.Scopes)
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case err != nil:
		_ = c.Error(err)
		response.Internal(c)
	default:
		response.Created(c, gin.H{"token": t, "secret": secret})
	}
}

func (h *Handler) delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "token not found")
		return
	}
	switch err := h.svc.Delete(c.Request.Context(), authctx.UserID(c), id); {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "token not found")
	case err != nil:
		_ = c.Error(err)
		response.Internal(c)
	default:
		response.NoContent(c)
	}
}
