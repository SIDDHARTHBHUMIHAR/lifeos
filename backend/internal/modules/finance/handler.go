package finance

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	g := rg.Group("/finance", requireAuth)
	g.GET("/summary", h.GetSummary)

	g.GET("/categories", h.ListCategories)
	g.POST("/categories", h.CreateCategory)
	g.PATCH("/categories/:id", h.UpdateCategory)
	g.DELETE("/categories/:id", h.DeleteCategory)

	g.GET("/transactions", h.ListTransactions)
	g.POST("/transactions", h.CreateTransaction)
	g.GET("/transactions/:id", h.GetTransaction)
	g.PATCH("/transactions/:id", h.UpdateTransaction)
	g.DELETE("/transactions/:id", h.DeleteTransaction)

	g.GET("/budgets", h.ListBudgets)
	g.PUT("/budgets", h.SetBudget)
	g.DELETE("/budgets/:id", h.DeleteBudget)

	g.GET("/subscriptions", h.ListSubscriptions)
	g.POST("/subscriptions", h.CreateSubscription)
	g.PATCH("/subscriptions/:id", h.UpdateSubscription)
	g.DELETE("/subscriptions/:id", h.DeleteSubscription)

	g.POST("/import/preview", h.PreviewImport)
	g.POST("/import", h.Import)
	g.GET("/imports", h.ListImports)
	g.DELETE("/imports/:id", h.UndoImport)

	g.GET("/savings-goals", h.ListSavingsGoals)
	g.POST("/savings-goals", h.CreateSavingsGoal)
	g.PATCH("/savings-goals/:id", h.UpdateSavingsGoal)
	g.POST("/savings-goals/:id/contribute", h.Contribute)
	g.DELETE("/savings-goals/:id", h.DeleteSavingsGoal)
}

// month parses ?month=YYYY-MM, defaulting to the user's current month.
func (h *Handler) month(c *gin.Context) (time.Time, bool) {
	if v := c.Query("month"); v != "" {
		m, err := time.Parse("2006-01", v)
		if err != nil {
			h.fail(c, fields.ValidationError{"month": "must look like 2026-12"})
			return time.Time{}, false
		}
		return m, true
	}
	return h.svc.localToday(c.Request.Context(), authctx.UserID(c)), true
}

func (h *Handler) GetSummary(c *gin.Context) {
	if m, ok := h.month(c); ok {
		s, err := h.svc.Summary(c.Request.Context(), authctx.UserID(c), m)
		h.reply(c, s, err)
	}
}

func (h *Handler) ListCategories(c *gin.Context) {
	list, err := h.svc.Categories(c.Request.Context(), authctx.UserID(c))
	h.reply(c, list, err)
}

func (h *Handler) CreateCategory(c *gin.Context) {
	var in CategoryInput
	if !request.BindJSON(c, &in) {
		return
	}
	cat, err := h.svc.SaveCategory(c.Request.Context(), authctx.UserID(c), nil, in)
	h.created(c, cat, err)
}

func (h *Handler) UpdateCategory(c *gin.Context) {
	id, ok := pathID(c)
	var in CategoryInput
	if !ok || !request.BindJSON(c, &in) {
		return
	}
	cat, err := h.svc.SaveCategory(c.Request.Context(), authctx.UserID(c), &id, in)
	h.reply(c, cat, err)
}

func (h *Handler) DeleteCategory(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.DeleteCategory(c.Request.Context(), authctx.UserID(c), id))
	}
}

// ListTransactions: ?kind=&category_id=&from=&to=&q=&tag=&page=&page_size=
func (h *Handler) ListTransactions(c *gin.Context) {
	f := TransactionFilter{Kind: c.Query("kind"), Search: strings.TrimSpace(c.Query("q")), Tag: c.Query("tag"),
		Page: intQuery(c, "page", 1, 1, 1_000_000), PageSize: intQuery(c, "page_size", 50, 1, 500)}
	errs := fields.ValidationError{}
	if f.Kind != "" && f.Kind != KindIncome && f.Kind != KindExpense {
		errs["kind"] = "must be income or expense"
	}
	if v := c.Query("category_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			f.CategoryID = &id
		} else {
			errs["category_id"] = "must be a UUID"
		}
	}
	for key, dst := range map[string]**fields.Date{"from": &f.From, "to": &f.To} {
		if v := c.Query(key); v != "" {
			d, err := fields.ParseDate(v)
			if err != nil {
				errs[key] = "must be a date like 2026-12-31"
				continue
			}
			*dst = &d
		}
	}
	if len(errs) > 0 {
		h.fail(c, errs)
		return
	}
	list, total, err := h.svc.Transactions(c.Request.Context(), authctx.UserID(c), f)
	if err != nil {
		h.fail(c, err)
		return
	}
	if list == nil {
		list = []Transaction{}
	}
	response.List(c, list, response.Meta{Page: f.Page, PageSize: f.PageSize, TotalCount: total})
}

func (h *Handler) GetTransaction(c *gin.Context) {
	if id, ok := pathID(c); ok {
		t, err := h.svc.Transaction(c.Request.Context(), authctx.UserID(c), id)
		h.reply(c, t, err)
	}
}

func (h *Handler) CreateTransaction(c *gin.Context) {
	var in TransactionInput
	if !request.BindJSON(c, &in) {
		return
	}
	t, err := h.svc.SaveTransaction(c.Request.Context(), authctx.UserID(c), nil, in)
	h.created(c, t, err)
}

func (h *Handler) UpdateTransaction(c *gin.Context) {
	id, ok := pathID(c)
	var in TransactionInput
	if !ok || !request.BindJSON(c, &in) {
		return
	}
	t, err := h.svc.SaveTransaction(c.Request.Context(), authctx.UserID(c), &id, in)
	h.reply(c, t, err)
}

func (h *Handler) DeleteTransaction(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.DeleteTransaction(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) ListBudgets(c *gin.Context) {
	if m, ok := h.month(c); ok {
		list, err := h.svc.Budgets(c.Request.Context(), authctx.UserID(c), m)
		h.reply(c, list, err)
	}
}

func (h *Handler) SetBudget(c *gin.Context) {
	var in BudgetInput
	if !request.BindJSON(c, &in) {
		return
	}
	b, err := h.svc.SetBudget(c.Request.Context(), authctx.UserID(c), in)
	h.reply(c, b, err)
}

func (h *Handler) DeleteBudget(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.DeleteBudget(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) ListSubscriptions(c *gin.Context) {
	list, err := h.svc.Subscriptions(c.Request.Context(), authctx.UserID(c))
	h.reply(c, list, err)
}

func (h *Handler) CreateSubscription(c *gin.Context) {
	var in SubscriptionInput
	if !request.BindJSON(c, &in) {
		return
	}
	sub, err := h.svc.SaveSubscription(c.Request.Context(), authctx.UserID(c), nil, in)
	h.created(c, sub, err)
}

func (h *Handler) UpdateSubscription(c *gin.Context) {
	id, ok := pathID(c)
	var in SubscriptionInput
	if !ok || !request.BindJSON(c, &in) {
		return
	}
	sub, err := h.svc.SaveSubscription(c.Request.Context(), authctx.UserID(c), &id, in)
	h.reply(c, sub, err)
}

func (h *Handler) DeleteSubscription(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.DeleteSubscription(c.Request.Context(), authctx.UserID(c), id))
	}
}

// importBodyLimit allows a 2 MB CSV plus JSON escaping overhead.
const importBodyLimit = 6 << 20

func (h *Handler) PreviewImport(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, importBodyLimit)
	var in PreviewRequest
	if !request.BindJSON(c, &in) {
		return
	}
	p, err := h.svc.PreviewCSV(in)
	h.reply(c, p, err)
}

// Import parses the CSV with the given mapping; "dry_run": true only reports what would happen.
func (h *Handler) Import(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, importBodyLimit)
	var in ImportRequest
	if !request.BindJSON(c, &in) {
		return
	}
	res, err := h.svc.ImportCSV(c.Request.Context(), authctx.UserID(c), in)
	if err == nil && res.Batch != nil {
		h.created(c, res, nil)
		return
	}
	h.reply(c, res, err)
}

func (h *Handler) ListImports(c *gin.Context) {
	list, err := h.svc.ImportBatches(c.Request.Context(), authctx.UserID(c))
	h.reply(c, list, err)
}

func (h *Handler) UndoImport(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.UndoImport(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) ListSavingsGoals(c *gin.Context) {
	list, err := h.svc.SavingsGoals(c.Request.Context(), authctx.UserID(c))
	h.reply(c, list, err)
}

func (h *Handler) CreateSavingsGoal(c *gin.Context) {
	var in SavingsGoalInput
	if !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.SaveSavingsGoal(c.Request.Context(), authctx.UserID(c), nil, in)
	h.created(c, g, err)
}

func (h *Handler) UpdateSavingsGoal(c *gin.Context) {
	id, ok := pathID(c)
	var in SavingsGoalInput
	if !ok || !request.BindJSON(c, &in) {
		return
	}
	g, err := h.svc.SaveSavingsGoal(c.Request.Context(), authctx.UserID(c), &id, in)
	h.reply(c, g, err)
}

func (h *Handler) Contribute(c *gin.Context) {
	id, ok := pathID(c)
	var body struct {
		AmountMinor int64 `json:"amount_minor" binding:"required"`
	}
	if !ok || !request.BindJSON(c, &body) {
		return
	}
	g, err := h.svc.Contribute(c.Request.Context(), authctx.UserID(c), id, body.AmountMinor)
	h.reply(c, g, err)
}

func (h *Handler) DeleteSavingsGoal(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.noContent(c, h.svc.DeleteSavingsGoal(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) reply(c *gin.Context, data any, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, data)
}

func (h *Handler) created(c *gin.Context, data any, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, data)
}

func (h *Handler) noContent(c *gin.Context, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "not found")
	case errors.Is(err, ErrDuplicateName):
		response.Error(c, http.StatusConflict, "duplicate_name", "that name is already in use", nil)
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

func intQuery(c *gin.Context, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}
