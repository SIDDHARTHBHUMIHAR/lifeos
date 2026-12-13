package users

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts the routes; requireAuth must run before every handler here.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	g := rg.Group("/users", requireAuth)
	g.GET("/me", h.GetMe)
	g.PATCH("/me", h.UpdateMe)
}

func (h *Handler) GetMe(c *gin.Context) {
	u, err := h.svc.Get(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, u)
}

func (h *Handler) UpdateMe(c *gin.Context) {
	var in UpdateInput
	if !request.BindJSON(c, &in) {
		return
	}
	if in.Dashboard != nil {
		if err := in.Dashboard.Validate(); err != nil {
			response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string{"dashboard": err.Error()})
			return
		}
	}
	u, err := h.svc.Update(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, u)
}

func (h *Handler) fail(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		response.NotFound(c, "user not found")
		return
	}
	_ = c.Error(err)
	response.Internal(c)
}
