package tasks

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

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

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	t := rg.Group("/tasks", requireAuth)
	t.GET("", h.ListTasks)
	t.POST("", h.CreateTask)
	t.GET("/stats", h.GetStats)
	t.GET("/:id", h.GetTask)
	t.PATCH("/:id", h.UpdateTask)
	t.POST("/:id/complete", h.CompleteTask)
	t.DELETE("/:id", h.DeleteTask)

	p := rg.Group("/projects", requireAuth)
	p.GET("", h.ListProjects)
	p.POST("", h.CreateProject)
	p.GET("/:id", h.GetProject)
	p.PATCH("/:id", h.UpdateProject)
	p.DELETE("/:id", h.DeleteProject)

	c := rg.Group("/task-categories", requireAuth)
	c.GET("", h.ListCategories)
	c.POST("", h.CreateCategory)
	c.PATCH("/:id", h.UpdateCategory)
	c.DELETE("/:id", h.DeleteCategory)
}

// ListTasks filters: status (comma list), project_id (uuid or "none"), category_id, tag, q,
// due_from, due_to (YYYY-MM-DD), include_done, series_id, sort (due|board|completed), page, page_size.
func (h *Handler) ListTasks(c *gin.Context) {
	f := TaskFilter{
		Tag:         c.Query("tag"),
		Search:      strings.TrimSpace(c.Query("q")),
		IncludeDone: c.Query("include_done") == "true",
		Sort:        c.Query("sort"),
		Page:        intQuery(c, "page", 1, 1, 100000),
		PageSize:    intQuery(c, "page_size", 100, 1, 500),
	}
	errs := ValidationError{}
	if s := c.Query("status"); s != "" {
		for _, st := range strings.Split(s, ",") {
			if !validStatuses[st] {
				errs["status"] = "must be a comma-separated list of: todo, in_progress, blocked, done"
			}
			f.Statuses = append(f.Statuses, st)
		}
	}
	if v := c.Query("project_id"); v == "none" {
		f.InboxOnly = true
	} else if v != "" {
		f.ProjectID = parseUUID(v, "project_id", errs)
	}
	if v := c.Query("category_id"); v != "" {
		f.CategoryID = parseUUID(v, "category_id", errs)
	}
	if v := c.Query("series_id"); v != "" {
		f.SeriesID = parseUUID(v, "series_id", errs)
	}
	for key, dst := range map[string]**Date{"due_from": &f.DueFrom, "due_to": &f.DueTo} {
		if v := c.Query(key); v != "" {
			d, err := ParseDate(v)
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
	list, total, err := h.svc.ListTasks(c.Request.Context(), authctx.UserID(c), f)
	if err != nil {
		h.fail(c, err)
		return
	}
	if list == nil {
		list = []Task{}
	}
	response.List(c, list, response.Meta{Page: f.Page, PageSize: f.PageSize, TotalCount: total})
}

func (h *Handler) CreateTask(c *gin.Context) {
	var p TaskPatch
	if !request.BindJSON(c, &p) {
		return
	}
	t, err := h.svc.CreateTask(c.Request.Context(), authctx.UserID(c), p)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, t)
}

func (h *Handler) GetTask(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	t, err := h.svc.GetTask(c.Request.Context(), authctx.UserID(c), id)
	h.reply(c, t, err)
}

func (h *Handler) UpdateTask(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var p TaskPatch
	if !request.BindJSON(c, &p) {
		return
	}
	res, err := h.svc.UpdateTask(c.Request.Context(), authctx.UserID(c), id, p)
	h.reply(c, res, err)
}

// CompleteTask is shorthand for PATCH {"status": "done"}; the response includes the next
// occurrence of a recurring task.
func (h *Handler) CompleteTask(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	done := StatusDone
	res, err := h.svc.UpdateTask(c.Request.Context(), authctx.UserID(c), id, TaskPatch{Status: Optional[string]{Set: true, Value: &done}})
	h.reply(c, res, err)
}

func (h *Handler) DeleteTask(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	h.noContent(c, h.svc.DeleteTask(c.Request.Context(), authctx.UserID(c), id))
}

func (h *Handler) GetStats(c *gin.Context) {
	st, err := h.svc.Stats(c.Request.Context(), authctx.UserID(c))
	h.reply(c, st, err)
}

func (h *Handler) ListProjects(c *gin.Context) {
	list, err := h.svc.ListProjects(c.Request.Context(), authctx.UserID(c), c.Query("include_archived") == "true")
	if list == nil {
		list = []Project{}
	}
	h.reply(c, list, err)
}

func (h *Handler) GetProject(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	p, err := h.svc.GetProject(c.Request.Context(), authctx.UserID(c), id)
	h.reply(c, p, err)
}

func (h *Handler) CreateProject(c *gin.Context) {
	var in ProjectInput
	if !request.BindJSON(c, &in) {
		return
	}
	p, err := h.svc.CreateProject(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, p)
}

func (h *Handler) UpdateProject(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in ProjectInput
	if !request.BindJSON(c, &in) {
		return
	}
	p, err := h.svc.UpdateProject(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, p, err)
}

func (h *Handler) DeleteProject(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	h.noContent(c, h.svc.DeleteProject(c.Request.Context(), authctx.UserID(c), id))
}

func (h *Handler) ListCategories(c *gin.Context) {
	list, err := h.svc.ListCategories(c.Request.Context(), authctx.UserID(c))
	if list == nil {
		list = []Category{}
	}
	h.reply(c, list, err)
}

func (h *Handler) CreateCategory(c *gin.Context) {
	var in CategoryInput
	if !request.BindJSON(c, &in) {
		return
	}
	cat, err := h.svc.CreateCategory(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, cat)
}

func (h *Handler) UpdateCategory(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in CategoryInput
	if !request.BindJSON(c, &in) {
		return
	}
	cat, err := h.svc.UpdateCategory(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, cat, err)
}

func (h *Handler) DeleteCategory(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	h.noContent(c, h.svc.DeleteCategory(c.Request.Context(), authctx.UserID(c), id))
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
	var ve ValidationError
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

func parseUUID(v, field string, errs ValidationError) *uuid.UUID {
	id, err := uuid.Parse(v)
	if err != nil {
		errs[field] = "must be a UUID"
		return nil
	}
	return &id
}

func intQuery(c *gin.Context, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}
