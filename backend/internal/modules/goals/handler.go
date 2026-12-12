package goals

import (
	"errors"
	"net/http"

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
	g := rg.Group("/goals", requireAuth)
	g.GET("", h.List)
	g.POST("", h.Create)
	g.GET("/:id", h.Get)
	g.PATCH("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
	g.POST("/:id/milestones", h.AddMilestone)

	m := rg.Group("/milestones", requireAuth)
	m.PATCH("/:id", h.UpdateMilestone)
	m.DELETE("/:id", h.DeleteMilestone)
}

// List: ?status=active|achieved|abandoned (default all).
func (h *Handler) List(c *gin.Context) {
	status := c.Query("status")
	if status != "" && status != StatusActive && status != StatusAchieved && status != StatusAbandoned {
		h.fail(c, fields.ValidationError{"status": "must be one of: active, achieved, abandoned"})
		return
	}
	list, err := h.svc.List(c.Request.Context(), authctx.UserID(c), status)
	if list == nil {
		list = []Goal{}
	}
	h.reply(c, list, err)
}

func (h *Handler) Get(c *gin.Context) {
	if id, ok := pathID(c); ok {
		g, err := h.svc.Get(c.Request.Context(), authctx.UserID(c), id)
		h.reply(c, g, err)
	}
}

func (h *Handler) Create(c *gin.Context) {
	var in Input
	if !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.Create(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, g)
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
	g, err := h.svc.Update(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, g, err)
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

func (h *Handler) AddMilestone(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in MilestoneInput
	if !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.AddMilestone(c.Request.Context(), authctx.UserID(c), id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, g)
}

func (h *Handler) UpdateMilestone(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in MilestoneInput
	if !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.UpdateMilestone(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, g, err)
}

func (h *Handler) DeleteMilestone(c *gin.Context) {
	if id, ok := pathID(c); ok {
		g, err := h.svc.DeleteMilestone(c.Request.Context(), authctx.UserID(c), id)
		h.reply(c, g, err)
	}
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
		response.NotFound(c, "not found")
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
