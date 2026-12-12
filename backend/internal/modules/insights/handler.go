package insights

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.GET("/insights", requireAuth, h.Get)
}

// Get returns insights for the last ?days= days (30–365, default 90).
func (h *Handler) Get(c *gin.Context) {
	days := 90
	if v, err := strconv.Atoi(c.Query("days")); err == nil {
		days = min(max(v, 30), 365)
	}
	rep, err := h.svc.Build(c.Request.Context(), authctx.UserID(c), days, time.Now())
	if err != nil {
		_ = c.Error(err)
		response.Internal(c)
		return
	}
	response.OK(c, rep)
}
