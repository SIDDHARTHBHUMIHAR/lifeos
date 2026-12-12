package integrations

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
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
	g := rg.Group("/integrations", requireAuth)
	g.GET("", h.List)
	g.GET("/:provider", h.Get)
	g.GET("/:provider/history", h.History)
	g.POST("/:provider/sync", h.Sync)
	g.DELETE("/:provider", h.Disconnect)
}

func (h *Handler) List(c *gin.Context) {
	out, err := h.svc.List(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) Get(c *gin.Context) {
	integ, err := h.svc.Get(c.Request.Context(), authctx.UserID(c), c.Param("provider"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, integ)
}

func (h *Handler) History(c *gin.Context) {
	runs, err := h.svc.History(c.Request.Context(), authctx.UserID(c), c.Param("provider"), 20)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, runs)
}

func (h *Handler) Sync(c *gin.Context) {
	userID := authctx.UserID(c)
	key := "integration-sync:" + userID.String() + ":" + c.Param("provider")
	if ok, retry := h.limiter.Allow(c.Request.Context(), key, 1, time.Minute); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	if err := h.svc.RequestSync(c.Request.Context(), userID, c.Param("provider")); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"data": gin.H{"status": "queued"}})
}

func (h *Handler) Disconnect(c *gin.Context) {
	if err := h.svc.Disconnect(c.Request.Context(), authctx.UserID(c), c.Param("provider")); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrUnknownProvider):
		response.NotFound(c, "unknown integration provider")
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "integration not connected")
	case errors.Is(err, ErrReauthRequired):
		response.Error(c, http.StatusConflict, "reauth_required", "reconnect this integration to resume syncing", nil)
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}
