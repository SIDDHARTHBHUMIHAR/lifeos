package semantic

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

type Handler struct {
	svc     *Service
	ai      *llm.Client
	limiter *ratelimit.Limiter
}

func NewHandler(svc *Service, ai *llm.Client, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, ai: ai, limiter: limiter}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, auth gin.HandlerFunc) {
	g := rg.Group("/knowledge", auth)
	g.GET("/semantic", h.Status)
	g.POST("/documents/:id/summary", h.perUser("doc-summary", 6, time.Minute), h.Summarize)
}

func (h *Handler) perUser(name string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retry := h.limiter.Allow(c.Request.Context(), name+":user:"+authctx.UserID(c).String(), limit, window); !ok {
			ratelimit.TooManyRequests(c, retry)
			c.Abort()
		}
	}
}

func (h *Handler) Status(c *gin.Context) {
	st, err := h.svc.Status(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, st)
}

func (h *Handler) Summarize(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusNotFound, "not_found", "document not found", nil)
		return
	}
	sum, err := h.svc.Summarize(c.Request.Context(), h.ai, authctx.UserID(c), id)
	var rl *llm.RateLimitedError
	switch {
	case err == nil:
		response.OK(c, sum)
	case errors.Is(err, ErrNotFound):
		response.Error(c, http.StatusNotFound, "not_found", err.Error(), nil)
	case errors.Is(err, ErrNoText):
		response.Error(c, http.StatusUnprocessableEntity, "no_text", err.Error(), nil)
	case errors.Is(err, ErrNoAI):
		response.Error(c, http.StatusServiceUnavailable, "ai_disabled", err.Error(), nil)
	case errors.As(err, &rl):
		response.Error(c, http.StatusTooManyRequests, "ai_rate_limited", "the AI provider is busy; try again in a minute", nil)
	default:
		_ = c.Error(err)
		response.Error(c, http.StatusBadGateway, "ai_failed", "the summary couldn't be written; try again", nil)
	}
}
