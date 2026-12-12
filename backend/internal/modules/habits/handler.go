package habits

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	g := rg.Group("/habits", requireAuth)
	g.GET("", h.List)
	g.POST("", h.Create)
	g.GET("/summary", h.Summary)
	g.GET("/:id", h.Get)
	g.PATCH("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
	g.GET("/:id/history", h.History)
	g.PUT("/:id/logs/:day", h.MarkDone)
	g.DELETE("/:id/logs/:day", h.Unmark)
}

func (h *Handler) List(c *gin.Context) {
	list, err := h.svc.List(c.Request.Context(), authctx.UserID(c), c.Query("include_archived") == "true")
	h.reply(c, list, err)
}

func (h *Handler) Summary(c *gin.Context) {
	sum, err := h.svc.Summary(c.Request.Context(), authctx.UserID(c))
	h.reply(c, sum, err)
}

func (h *Handler) Get(c *gin.Context) {
	if id, ok := pathID(c); ok {
		habit, err := h.svc.Get(c.Request.Context(), authctx.UserID(c), id)
		h.reply(c, habit, err)
	}
}

func (h *Handler) Create(c *gin.Context) {
	var in Input
	if !request.BindJSON(c, &in) {
		return
	}
	habit, err := h.svc.Create(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, habit)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in Input
	if !request.BindJSON(c, &in) {
		return
	}
	habit, err := h.svc.Update(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, habit, err)
}

func (h *Handler) Delete(c *gin.Context) {
	if id, ok := pathID(c); ok {
		if err := h.svc.Delete(c.Request.Context(), authctx.UserID(c), id); err != nil {
			h.fail(c, err)
			return
		}
		response.NoContent(c)
	}
}

func (h *Handler) History(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	days := 90
	if v, err := strconv.Atoi(c.Query("days")); err == nil {
		days = min(max(v, 1), logWindow)
	}
	logs, err := h.svc.History(c.Request.Context(), authctx.UserID(c), id, days)
	if logs == nil {
		logs = []Log{}
	}
	h.reply(c, logs, err)
}

// MarkDone: PUT /habits/:id/logs/2026-12-12 with optional {"note": "..."}.
func (h *Handler) MarkDone(c *gin.Context) {
	h.setLog(c, true)
}

func (h *Handler) Unmark(c *gin.Context) {
	h.setLog(c, false)
}

func (h *Handler) setLog(c *gin.Context, done bool) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	d, err := fields.ParseDate(c.Param("day"))
	if err != nil {
		h.fail(c, fields.ValidationError{"day": "must be a date like 2026-12-31"})
		return
	}
	var body struct {
		Note *string `json:"note" binding:"omitempty,max=500"`
	}
	if done && c.Request.ContentLength > 0 && !request.BindJSON(c, &body) {
		return
	}
	habit, err := h.svc.SetLog(c.Request.Context(), authctx.UserID(c), id, d, done, body.Note)
	h.reply(c, habit, err)
}

func (h *Handler) reply(c *gin.Context, data any, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, data)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "habit not found")
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "habit not found")
		return uuid.Nil, false
	}
	return id, true
}
