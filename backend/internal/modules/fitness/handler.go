package fitness

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

type Handler struct {
	svc     *Service
	limiter *ratelimit.Limiter
}

func NewHandler(svc *Service, limiter *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

// RegisterRoutes: reading and goals use the session; the import uses a personal access token
// (tokenAuth), because it comes from an iPhone Shortcut, not the browser.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, auth, tokenAuth gin.HandlerFunc) {
	rg.POST("/fitness/import", tokenAuth, h.importDays)
	g := rg.Group("/fitness", auth)
	g.GET("", h.summary)
	g.PUT("/goals", h.setGoals)
}

const maxImportBody = 512 << 10

func (h *Handler) importDays(c *gin.Context) {
	userID := authctx.UserID(c)
	if ok, retry := h.limiter.Allow(c.Request.Context(), "fitness-import:user:"+userID.String(), 120, time.Hour); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxImportBody+1))
	if err != nil || len(body) > maxImportBody {
		response.Error(c, http.StatusRequestEntityTooLarge, "too_large", "send at most 512 KB", nil)
		return
	}
	res, err := h.svc.Import(c.Request.Context(), userID, body, time.Now())
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case err != nil:
		_ = c.Error(err)
		response.Internal(c)
	default:
		response.OK(c, res)
	}
}

func (h *Handler) summary(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || days < 7 || days > 365 {
		response.BadRequest(c, "days must be between 7 and 365", nil)
		return
	}
	s, err := h.svc.Summary(c.Request.Context(), authctx.UserID(c), days, time.Now())
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, s)
}

func (h *Handler) setGoals(c *gin.Context) {
	var in Goals
	if !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.SetGoals(c.Request.Context(), authctx.UserID(c), in)
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case err != nil:
		_ = c.Error(err)
		response.Internal(c)
	default:
		response.OK(c, g)
	}
}
