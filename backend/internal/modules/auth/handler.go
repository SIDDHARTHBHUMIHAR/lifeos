package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/users"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

// Per-email cap on login attempts, on top of the per-IP limit on the route.
const (
	loginAttemptsPerEmail = 10
	loginEmailWindow      = 15 * time.Minute
)

type Handler struct {
	svc     *Service
	cfg     config.AuthConfig
	limiter *ratelimit.Limiter
}

func NewHandler(svc *Service, cfg config.AuthConfig, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, cfg: cfg, limiter: limiter}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/auth")
	g.POST("/register", h.limiter.ByIP("auth-register", 5, time.Minute), h.Register)
	g.POST("/login", h.limiter.ByIP("auth-login", 20, time.Minute), h.Login)
	g.POST("/logout", h.Logout)
}

// RequireAuth rejects requests without a valid session and records the identity in the context.
func (h *Handler) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(h.cfg.CookieName)
		userID, sessionID, err := h.svc.Authenticate(c.Request.Context(), token)
		if err != nil {
			if !errors.Is(err, ErrInvalidSession) {
				_ = c.Error(err)
				response.Internal(c)
				return
			}
			h.clearCookie(c)
			response.Unauthorized(c)
			return
		}
		authctx.Set(c, userID, sessionID)
		// No c.Next(): Gin continues the chain on return, and checks composed after this one
		// (e.g. If-Match in the router) must run before the handler, not after it.
	}
}

func (h *Handler) Register(c *gin.Context) {
	var in RegisterInput
	if !request.BindJSON(c, &in) {
		return
	}
	u, token, err := h.svc.Register(c.Request.Context(), in, clientInfo(c))
	if errors.Is(err, users.ErrEmailTaken) {
		response.Error(c, http.StatusConflict, "email_taken", "an account with this email already exists", nil)
		return
	}
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	h.setCookie(c, token)
	response.Created(c, u)
}

func (h *Handler) Login(c *gin.Context) {
	var in LoginInput
	if !request.BindJSON(c, &in) {
		return
	}
	if ok, retry := h.limiter.Allow(c.Request.Context(), "auth-login:email:"+normalizeEmail(in.Email), loginAttemptsPerEmail, loginEmailWindow); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}

	u, token, err := h.svc.Login(c.Request.Context(), in, clientInfo(c))
	if errors.Is(err, ErrInvalidCredentials) {
		response.Error(c, http.StatusUnauthorized, "invalid_credentials", ErrInvalidCredentials.Error(), nil)
		return
	}
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	h.setCookie(c, token)
	response.OK(c, u)
}

func (h *Handler) Logout(c *gin.Context) {
	if token, err := c.Cookie(h.cfg.CookieName); err == nil && token != "" {
		if err := h.svc.Logout(c.Request.Context(), token); err != nil {
			_ = c.Error(err)
			response.Internal(c)
			return
		}
	}
	h.clearCookie(c)
	response.NoContent(c)
}

// SetSessionCookie is used by other sign-in flows (e.g. GitHub) after StartSession.
func (h *Handler) SetSessionCookie(c *gin.Context, token string) { h.setCookie(c, token) }

// CurrentUser returns the signed-in user for routes that do not require auth, if any.
func (h *Handler) CurrentUser(c *gin.Context) (uuid.UUID, bool) {
	token, _ := c.Cookie(h.cfg.CookieName)
	userID, _, err := h.svc.Authenticate(c.Request.Context(), token)
	return userID, err == nil
}

func (h *Handler) setCookie(c *gin.Context, token string) {
	// #nosec G124 -- Secure comes from SESSION_COOKIE_SECURE, which production refuses to run without
	// (config.validateProduction); only local development runs over plain http.
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    token,
		Path:     "/",
		Domain:   h.cfg.CookieDomain,
		MaxAge:   int(h.cfg.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearCookie(c *gin.Context) {
	// #nosec G124 -- Secure comes from SESSION_COOKIE_SECURE, which production refuses to run without
	// (config.validateProduction); only local development runs over plain http.
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.cfg.CookieName,
		Value:    "",
		Path:     "/",
		Domain:   h.cfg.CookieDomain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clientInfo(c *gin.Context) ClientInfo {
	return ClientInfo{UserAgent: c.Request.UserAgent(), IP: c.ClientIP()}
}
