package assistant

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
)

type Handler struct {
	svc      *Service
	reporter *Reporter
}

func NewHandler(svc *Service, reporter *Reporter) *Handler {
	return &Handler{svc: svc, reporter: reporter}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	g := rg.Group("/ai", requireAuth)
	g.GET("/status", func(c *gin.Context) { response.OK(c, h.svc.Status()) })
	g.GET("/settings", h.GetSettings)
	g.PUT("/settings", h.UpdateSettings)
	g.GET("/conversations", h.ListConversations)
	g.POST("/conversations", h.CreateConversation)
	g.GET("/conversations/:id", h.GetConversation)
	g.DELETE("/conversations/:id", h.DeleteConversation)
	g.POST("/conversations/:id/messages", h.Send)
	g.GET("/actions", h.ListActions)
	g.GET("/reports", h.ListReports)
	g.POST("/reports/weekly", h.GenerateReport)
	g.POST("/actions/:id/approve", func(c *gin.Context) { h.decide(c, true) })
	g.POST("/actions/:id/reject", func(c *gin.Context) { h.decide(c, false) })
}

func (h *Handler) GetSettings(c *gin.Context) {
	st, err := h.svc.Settings(c.Request.Context(), authctx.UserID(c))
	reply(c, st, err)
}

func (h *Handler) UpdateSettings(c *gin.Context) {
	var in SettingsInput
	if request.BindJSON(c, &in) {
		st, err := h.svc.UpdateSettings(c.Request.Context(), authctx.UserID(c), in)
		reply(c, st, err)
	}
}

func (h *Handler) ListConversations(c *gin.Context) {
	list, err := h.svc.Conversations(c.Request.Context(), authctx.UserID(c))
	reply(c, list, err)
}

func (h *Handler) CreateConversation(c *gin.Context) {
	conv, err := h.svc.CreateConversation(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, conv)
}

func (h *Handler) GetConversation(c *gin.Context) {
	if id, ok := pathID(c); ok {
		d, err := h.svc.Conversation(c.Request.Context(), authctx.UserID(c), id)
		reply(c, d, err)
	}
}

func (h *Handler) DeleteConversation(c *gin.Context) {
	if id, ok := pathID(c); ok {
		if err := h.svc.DeleteConversation(c.Request.Context(), authctx.UserID(c), id); err != nil {
			fail(c, err)
			return
		}
		response.NoContent(c)
	}
}

func (h *Handler) Send(c *gin.Context) {
	id, ok := pathID(c)
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if !ok || !request.BindJSON(c, &body) {
		return
	}
	// A turn can outlast the server's write timeout: several model rounds, each possibly waiting
	// out a free-tier rate limit. Extend the deadline for this route only.
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	res, err := h.svc.Send(c.Request.Context(), authctx.UserID(c), id, body.Content)
	reply(c, res, err)
}

func (h *Handler) ListActions(c *gin.Context) {
	limit := 50
	if v, err := strconv.Atoi(c.Query("limit")); err == nil {
		limit = min(max(v, 1), 200)
	}
	list, err := h.svc.Executions(c.Request.Context(), authctx.UserID(c), limit)
	reply(c, list, err)
}

func (h *Handler) ListReports(c *gin.Context) {
	list, err := h.reporter.Reports(c.Request.Context(), authctx.UserID(c))
	reply(c, list, err)
}

func (h *Handler) GenerateReport(c *gin.Context) {
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	rep, err := h.svc.GenerateReport(c.Request.Context(), h.reporter, authctx.UserID(c))
	reply(c, rep, err)
}

func (h *Handler) decide(c *gin.Context, approve bool) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	exec, msg, err := h.svc.Decide(c.Request.Context(), authctx.UserID(c), id, approve)
	reply(c, gin.H{"action": exec, "message": msg}, err)
}

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, data)
}

func fail(c *gin.Context, err error) {
	var ve fields.ValidationError
	var rl *llm.RateLimitedError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "not found")
	case errors.Is(err, ErrAlreadyDecided):
		response.Error(c, http.StatusConflict, "already_decided", err.Error(), nil)
	case errors.Is(err, ErrDisabled):
		response.Error(c, http.StatusForbidden, "assistant_disabled", err.Error(), nil)
	case errors.Is(err, ErrNotConfigured), errors.Is(err, llm.ErrNotConfigured):
		response.Error(c, http.StatusServiceUnavailable, "ai_not_configured", "the AI assistant isn't set up on this server (AI_API_KEY)", nil)
	case errors.Is(err, ErrDailyLimit):
		response.Error(c, http.StatusTooManyRequests, "daily_limit", "you've used today's assistant messages; the limit resets at midnight UTC", nil)
	case errors.As(err, &rl):
		if rl.RetryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(int(rl.RetryAfter/time.Second)+1))
		}
		response.Error(c, http.StatusTooManyRequests, "rate_limited", "the AI is busy (rate limit). Try again in a minute.", nil)
	case errors.Is(err, llm.ErrIncomplete):
		response.Error(c, http.StatusBadGateway, "ai_incomplete", "the AI ran out of room before answering. Try a shorter or more specific question.", nil)
	case errors.Is(err, llm.ErrUnavailable):
		response.Error(c, http.StatusBadGateway, "ai_unavailable", "the AI provider didn't respond. Try again shortly.", nil)
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "not found")
		return uuid.Nil, false
	}
	return id, true
}
