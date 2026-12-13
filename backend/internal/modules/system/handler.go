package system

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/buildinfo"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

type Handler struct {
	svc     *Service
	limiter *ratelimit.Limiter
}

func NewHandler(svc *Service, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	// Browser errors may happen before sign-in, so this one is open (and rate limited).
	rg.POST("/client-errors", h.ClientError)
	g := rg.Group("/system", requireAuth, h.ownerOnly)
	g.GET("", h.Status)
	g.DELETE("/errors", h.Clear)
}

func (h *Handler) ownerOnly(c *gin.Context) {
	if !h.svc.IsOwner(c.Request.Context(), authctx.UserID(c)) {
		response.NotFound(c, "not found") // don't reveal the page exists
		return
	}
	c.Next()
}

func (h *Handler) Status(c *gin.Context) {
	errs, err := h.svc.Errors(c.Request.Context(), 100)
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, gin.H{"version": buildinfo.Version, "errors": errs})
}

func (h *Handler) Clear(c *gin.Context) {
	if err := h.svc.ClearErrors(c.Request.Context()); err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.NoContent(c)
}

func (h *Handler) ClientError(c *gin.Context) {
	if ok, retry := h.limiter.Allow(c.Request.Context(), "client-errors:"+c.ClientIP(), 20, 10*time.Minute); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	var in struct {
		Message string `json:"message" binding:"required"`
		Path    string `json:"path"`
	}
	if !request.BindJSON(c, &in) {
		return
	}
	path, _, _ := strings.Cut(in.Path, "?") // query strings may carry data
	h.svc.Record(c.Request.Context(), "web", "page "+firstNonEmpty(path, "/"), in.Message, c.GetString(response.RequestIDKey))
	c.Status(http.StatusNoContent)
}

// Middleware records every server error (5xx) and recovered panic of a request. It must run
// outside Recovery so it sees the 500 Recovery writes.
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Writer.Status() < 500 {
			return
		}
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		msg := c.Errors.String()
		if msg == "" {
			msg = http.StatusText(c.Writer.Status())
		}
		s.Record(c.Request.Context(), "api", c.Request.Method+" "+route, msg, c.GetString(response.RequestIDKey))
	}
}
