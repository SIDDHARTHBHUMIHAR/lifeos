package games

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, auth gin.HandlerFunc) {
	g := rg.Group("/games", auth)
	g.GET("/:game", h.get)
	g.POST("/:game/runs", h.record)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var ve fields.ValidationError
	switch {
	case errors.Is(err, ErrUnknownGame):
		response.NotFound(c, err.Error())
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

func (h *Handler) get(c *gin.Context) {
	s, err := h.svc.Get(c.Request.Context(), authctx.UserID(c), c.Param("game"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, s)
}

func (h *Handler) record(c *gin.Context) {
	var in Run
	if !request.BindJSON(c, &in) {
		return
	}
	res, err := h.svc.Record(c.Request.Context(), authctx.UserID(c), c.Param("game"), in, time.Now())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, res)
}
