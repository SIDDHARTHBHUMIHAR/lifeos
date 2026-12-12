package knowledge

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
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	g := rg.Group("/knowledge", requireAuth)
	g.GET("/search", h.Search)

	g.GET("/notes", h.ListNotes)
	g.POST("/notes", h.CreateNote)
	g.GET("/notes/:id", h.GetNote)
	g.PATCH("/notes/:id", h.UpdateNote)
	g.DELETE("/notes/:id", h.DeleteNote)

	g.GET("/bookmarks", h.ListBookmarks)
	g.POST("/bookmarks", h.CreateBookmark)
	g.PATCH("/bookmarks/:id", h.UpdateBookmark)
	g.DELETE("/bookmarks/:id", h.DeleteBookmark)

	g.GET("/resources", h.ListResources)
	g.POST("/resources", h.CreateResource)
	g.PATCH("/resources/:id", h.UpdateResource)
	g.DELETE("/resources/:id", h.DeleteResource)
}

func filter(c *gin.Context) ListFilter {
	return ListFilter{
		Query: strings.TrimSpace(c.Query("q")), Tag: c.Query("tag"), Status: c.Query("status"), Kind: c.Query("kind"),
		Archived: c.Query("archived") == "true",
		Page:     intQuery(c, "page", 1, 1, 1_000_000), PageSize: intQuery(c, "page_size", 50, 1, 200),
	}
}

func list[T any](c *gin.Context, items []T, total int64, f ListFilter, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.List(c, items, response.Meta{Page: f.Page, PageSize: f.PageSize, TotalCount: total})
}

func (h *Handler) Search(c *gin.Context) {
	hits, err := h.svc.Search(c.Request.Context(), authctx.UserID(c), c.Query("q"), intQuery(c, "limit", 20, 1, 50))
	reply(c, hits, err)
}

func (h *Handler) ListNotes(c *gin.Context) {
	f := filter(c)
	items, total, err := h.svc.Notes(c.Request.Context(), authctx.UserID(c), f)
	list(c, items, total, f, err)
}

func (h *Handler) GetNote(c *gin.Context) {
	if id, ok := pathID(c); ok {
		n, err := h.svc.Note(c.Request.Context(), authctx.UserID(c), id)
		reply(c, n, err)
	}
}

func (h *Handler) CreateNote(c *gin.Context) {
	var in NoteInput
	if request.BindJSON(c, &in) {
		n, err := h.svc.SaveNote(c.Request.Context(), authctx.UserID(c), nil, in)
		created(c, n, err)
	}
}

func (h *Handler) UpdateNote(c *gin.Context) {
	id, ok := pathID(c)
	var in NoteInput
	if ok && request.BindJSON(c, &in) {
		n, err := h.svc.SaveNote(c.Request.Context(), authctx.UserID(c), &id, in)
		reply(c, n, err)
	}
}

func (h *Handler) DeleteNote(c *gin.Context) {
	if id, ok := pathID(c); ok {
		noContent(c, h.svc.DeleteNote(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) ListBookmarks(c *gin.Context) {
	f := filter(c)
	items, total, err := h.svc.Bookmarks(c.Request.Context(), authctx.UserID(c), f)
	list(c, items, total, f, err)
}

func (h *Handler) CreateBookmark(c *gin.Context) {
	var in BookmarkInput
	if request.BindJSON(c, &in) {
		b, err := h.svc.SaveBookmark(c.Request.Context(), authctx.UserID(c), nil, in)
		created(c, b, err)
	}
}

func (h *Handler) UpdateBookmark(c *gin.Context) {
	id, ok := pathID(c)
	var in BookmarkInput
	if ok && request.BindJSON(c, &in) {
		b, err := h.svc.SaveBookmark(c.Request.Context(), authctx.UserID(c), &id, in)
		reply(c, b, err)
	}
}

func (h *Handler) DeleteBookmark(c *gin.Context) {
	if id, ok := pathID(c); ok {
		noContent(c, h.svc.DeleteBookmark(c.Request.Context(), authctx.UserID(c), id))
	}
}

func (h *Handler) ListResources(c *gin.Context) {
	f := filter(c)
	items, total, err := h.svc.Resources(c.Request.Context(), authctx.UserID(c), f)
	list(c, items, total, f, err)
}

func (h *Handler) CreateResource(c *gin.Context) {
	var in ResourceInput
	if request.BindJSON(c, &in) {
		r, err := h.svc.SaveResource(c.Request.Context(), authctx.UserID(c), nil, in)
		created(c, r, err)
	}
}

func (h *Handler) UpdateResource(c *gin.Context) {
	id, ok := pathID(c)
	var in ResourceInput
	if ok && request.BindJSON(c, &in) {
		r, err := h.svc.SaveResource(c.Request.Context(), authctx.UserID(c), &id, in)
		reply(c, r, err)
	}
}

func (h *Handler) DeleteResource(c *gin.Context) {
	if id, ok := pathID(c); ok {
		noContent(c, h.svc.DeleteResource(c.Request.Context(), authctx.UserID(c), id))
	}
}

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, data)
}

func created(c *gin.Context, data any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, data)
}

func noContent(c *gin.Context, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.NoContent(c)
}

func fail(c *gin.Context, err error) {
	var ve fields.ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string(ve))
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, "not found")
	case errors.Is(err, ErrDuplicate):
		response.Error(c, http.StatusConflict, "duplicate", "you've already saved this URL", nil)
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
