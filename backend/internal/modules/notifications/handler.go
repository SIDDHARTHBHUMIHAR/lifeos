package notifications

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
	"github.com/siddharth/lifeos/backend/internal/platform/notify"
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
	g := rg.Group("/notifications", requireAuth)
	g.GET("", h.List)
	g.GET("/unread-count", h.UnreadCount)
	g.POST("/read-all", h.MarkAllRead)
	g.GET("/preferences", h.GetPreferences)
	g.PUT("/preferences", h.UpdatePreferences)
	g.POST("/test", h.SendTest)
	g.GET("/push", h.PushConfig)
	g.POST("/push/subscriptions", h.Subscribe)
	g.DELETE("/push/subscriptions", h.Unsubscribe)
	g.POST("/:id/read", h.MarkRead)
	g.DELETE("/:id", h.Delete)
}

// List: ?unread=true&limit=50
func (h *Handler) List(c *gin.Context) {
	limit := 50
	if v, err := strconv.Atoi(c.Query("limit")); err == nil {
		limit = min(max(v, 1), 200)
	}
	list, err := h.svc.List(c.Request.Context(), authctx.UserID(c), c.Query("unread") == "true", limit)
	h.reply(c, list, err)
}

func (h *Handler) UnreadCount(c *gin.Context) {
	n, err := h.svc.UnreadCount(c.Request.Context(), authctx.UserID(c))
	h.reply(c, gin.H{"unread": n}, err)
}

func (h *Handler) MarkRead(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "notification not found")
		return
	}
	h.noContent(c, h.svc.MarkRead(c.Request.Context(), authctx.UserID(c), id))
}

func (h *Handler) MarkAllRead(c *gin.Context) {
	h.noContent(c, h.svc.MarkAllRead(c.Request.Context(), authctx.UserID(c)))
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "notification not found")
		return
	}
	h.noContent(c, h.svc.Delete(c.Request.Context(), authctx.UserID(c), id))
}

func (h *Handler) GetPreferences(c *gin.Context) {
	v, err := h.svc.PreferencesView(c.Request.Context(), authctx.UserID(c))
	h.reply(c, v, err)
}

func (h *Handler) UpdatePreferences(c *gin.Context) {
	var in PreferencesInput
	if !request.BindJSON(c, &in) {
		return
	}
	v, err := h.svc.UpdatePreferences(c.Request.Context(), authctx.UserID(c), in)
	h.reply(c, v, err)
}

// SendTest raises a test notification on both channels (rate limited) to check email delivery.
func (h *Handler) SendTest(c *gin.Context) {
	userID := authctx.UserID(c)
	if ok, retry := h.limiter.Allow(c.Request.Context(), "notifications-test:"+userID.String(), 3, 10*time.Minute); !ok {
		ratelimit.TooManyRequests(c, retry)
		return
	}
	err := h.svc.Notify(c.Request.Context(), notify.Notification{
		UserID: userID, Kind: notify.KindTest, Title: "Test notification",
		Body: "If you can read this, LifeOS notifications are working.", Link: "/settings/notifications",
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"data": gin.H{"email_configured": h.svc.mailer.Enabled()}})
}

func (h *Handler) PushConfig(c *gin.Context) {
	v, err := h.svc.PushConfig(c.Request.Context(), authctx.UserID(c))
	h.reply(c, v, err)
}

func (h *Handler) Subscribe(c *gin.Context) {
	var in SubscriptionInput
	if !request.BindJSON(c, &in) {
		return
	}
	if err := h.svc.Subscribe(c.Request.Context(), authctx.UserID(c), in, c.Request.UserAgent()); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) Unsubscribe(c *gin.Context) {
	var in struct {
		Endpoint string `json:"endpoint" binding:"required"`
	}
	if !request.BindJSON(c, &in) {
		return
	}
	if err := h.svc.Unsubscribe(c.Request.Context(), authctx.UserID(c), in.Endpoint); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) reply(c *gin.Context, data any, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, data)
}

func (h *Handler) noContent(c *gin.Context, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "notification not found")
	case errors.Is(err, ErrPushInvalid):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "this browser's push subscription isn't from a supported push service", nil)
	case errors.Is(err, ErrPushDisabled):
		response.Error(c, http.StatusServiceUnavailable, "push_not_configured", err.Error(), nil)
	case errors.Is(err, errValidation):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", err.Error(), nil)
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}
