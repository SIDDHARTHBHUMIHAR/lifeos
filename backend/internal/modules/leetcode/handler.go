package leetcode

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

var usernameRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		_ = v.RegisterValidation("leetcode_username", func(fl validator.FieldLevel) bool {
			return usernameRE.MatchString(fl.Field().String())
		})
	}
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.POST("/integrations/leetcode/connect", requireAuth, h.Connect)

	g := rg.Group("/leetcode", requireAuth)
	g.GET("/overview", h.GetOverview)
	g.GET("/calendar", h.GetCalendar)
	g.GET("/submissions", h.ListSubmissions)
	g.POST("/submissions", h.AddSubmission)
	g.DELETE("/submissions/:id", h.DeleteSubmission)
}

func (h *Handler) Connect(c *gin.Context) {
	var in ConnectInput
	if !request.BindJSON(c, &in) {
		return
	}
	integ, err := h.svc.Connect(c.Request.Context(), authctx.UserID(c), in.Username)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, integ)
}

func (h *Handler) GetOverview(c *gin.Context) {
	o, err := h.svc.Overview(c.Request.Context(), authctx.UserID(c))
	h.reply(c, o, err)
}

func (h *Handler) GetCalendar(c *gin.Context) {
	days, err := h.svc.Calendar(c.Request.Context(), authctx.UserID(c), intQuery(c, "days", 365, 1, 366))
	h.reply(c, days, err)
}

func (h *Handler) ListSubmissions(c *gin.Context) {
	subs, err := h.svc.Submissions(c.Request.Context(), authctx.UserID(c), intQuery(c, "limit", 50, 1, 200))
	h.reply(c, subs, err)
}

func (h *Handler) AddSubmission(c *gin.Context) {
	var in ManualSubmissionInput
	if !request.BindJSON(c, &in) {
		return
	}
	if in.SubmittedAt != nil && in.SubmittedAt.After(time.Now().Add(time.Hour)) {
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed",
			map[string]string{"submitted_at": "cannot be in the future"})
		return
	}
	sub, err := h.svc.AddManual(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, sub)
}

func (h *Handler) DeleteSubmission(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "submission not found")
		return
	}
	if err := h.svc.DeleteManual(c.Request.Context(), authctx.UserID(c), id); err != nil {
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

func (h *Handler) fail(c *gin.Context, err error) {
	var rl *integrations.RateLimitedError
	switch {
	case errors.Is(err, ErrUserNotFound):
		response.Error(c, http.StatusUnprocessableEntity, "leetcode_user_not_found", "no LeetCode user with that username", nil)
	case errors.Is(err, integrations.ErrUnknownProvider):
		response.Error(c, http.StatusServiceUnavailable, "leetcode_sync_disabled",
			"LeetCode sync is disabled on this server. You can still log problems manually.", nil)
	case errors.Is(err, ErrSubmissionNotFound):
		response.NotFound(c, "submission not found")
	case errors.Is(err, ErrUnavailable), errors.As(err, &rl):
		response.Error(c, http.StatusBadGateway, "leetcode_unavailable",
			"LeetCode could not be reached. Try again later, or log problems manually.", nil)
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

func intQuery(c *gin.Context, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}
