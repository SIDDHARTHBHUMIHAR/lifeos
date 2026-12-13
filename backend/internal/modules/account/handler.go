package account

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/auth"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

type Handler struct {
	svc     *Service
	cookie  config.AuthConfig
	limiter *ratelimit.Limiter
}

func NewHandler(svc *Service, cookie config.AuthConfig, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, cookie: cookie, limiter: limiter}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.GET("/users/me/export", requireAuth, h.Export)
	rg.DELETE("/users/me", requireAuth, h.Delete)
}

// Export streams a ZIP of everything LifeOS holds about the user.
func (h *Handler) Export(c *gin.Context) {
	userID := authctx.UserID(c)
	if ok, retry := h.limiter.Allow(c.Request.Context(), "export:"+userID.String(), 3, time.Hour); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="lifeos-export-%s.zip"`, time.Now().UTC().Format("2006-01-02")))
	c.Header("Cache-Control", "no-store")
	if err := h.svc.Export(c.Request.Context(), userID, c.Writer); err != nil {
		// Headers may be sent already; the client sees a truncated ZIP. Record it.
		_ = c.Error(err)
		c.Abort()
	}
}

// Delete removes the account after confirming it's the owner (password, or the email for
// accounts without one).
func (h *Handler) Delete(c *gin.Context) {
	userID := authctx.UserID(c)
	if ok, retry := h.limiter.Allow(c.Request.Context(), "delete-account:"+userID.String(), 5, 15*time.Minute); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	var in struct {
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if !request.BindJSON(c, &in) {
		return
	}
	err := h.svc.Delete(c.Request.Context(), userID, in.Password, in.Email)
	switch {
	case errors.Is(err, auth.ErrConfirmationFailed):
		response.Error(c, http.StatusForbidden, "confirmation_failed", "that password (or email) doesn't match this account", nil)
		return
	case err != nil:
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	// #nosec G124 -- Secure comes from SESSION_COOKIE_SECURE, which production refuses to run without
	// (config.validateProduction); only local development runs over plain http.
	http.SetCookie(c.Writer, &http.Cookie{Name: h.cookie.CookieName, Value: "", Path: "/", Domain: h.cookie.CookieDomain,
		MaxAge: -1, HttpOnly: true, Secure: h.cookie.CookieSecure, SameSite: http.SameSiteLaxMode})
	response.NoContent(c)
}
