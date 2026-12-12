package knowledge

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/storage"
)

func isMaxBytes(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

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

	g.GET("/documents", h.ListDocuments)
	g.POST("/documents", h.UploadDocument)
	g.GET("/documents/usage", h.DocumentUsage)
	g.GET("/documents/:id/content", h.DocumentContent)
	g.PATCH("/documents/:id", h.UpdateDocument)
	g.DELETE("/documents/:id", h.DeleteDocument)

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

// UploadDocument takes multipart/form-data with an optional "note_id" field followed by
// "file". The file is streamed straight to storage (never buffered whole in memory).
func (h *Handler) UploadDocument(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.svc.limits.MaxBytes+1<<20)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		fail(c, fields.ValidationError{"file": "send the file as multipart/form-data"})
		return
	}
	var noteID *uuid.UUID
	for {
		part, err := mr.NextPart()
		if err != nil {
			fail(c, fields.ValidationError{"file": "is required"})
			return
		}
		switch part.FormName() {
		case "note_id":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			if v := strings.TrimSpace(string(b)); v != "" {
				id, err := uuid.Parse(v)
				if err != nil {
					fail(c, fields.ValidationError{"note_id": "must be a UUID"})
					return
				}
				noteID = &id
			}
		case "file":
			doc, err := h.svc.Upload(c.Request.Context(), authctx.UserID(c), part.FileName(), part, noteID)
			created(c, doc, err)
			return
		}
	}
}

func (h *Handler) ListDocuments(c *gin.Context) {
	f := filter(c)
	var noteID *uuid.UUID
	if v := c.Query("note_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			fail(c, fields.ValidationError{"note_id": "must be a UUID"})
			return
		}
		noteID = &id
	}
	items, total, err := h.svc.Documents(c.Request.Context(), authctx.UserID(c), f, noteID)
	list(c, items, total, f, err)
}

func (h *Handler) DocumentUsage(c *gin.Context) {
	u, err := h.svc.Usage(c.Request.Context(), authctx.UserID(c))
	reply(c, u, err)
}

// DocumentContent streams the file. User uploads are served with a sandboxing CSP and nosniff,
// so even a crafted file can't run script on the API origin. ?download=1 forces a download.
func (h *Handler) DocumentContent(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	doc, f, err := h.svc.OpenDocument(c.Request.Context(), authctx.UserID(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	defer f.Close()
	disposition := "inline"
	if c.Query("download") == "1" || doc.ContentType == "text/plain" {
		disposition = "attachment"
	}
	hdr := c.Writer.Header()
	hdr.Set("Content-Type", doc.ContentType)
	hdr.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": doc.Filename}))
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	hdr.Set("Cache-Control", "private, max-age=300")
	hdr.Set("ETag", `"`+doc.SHA256+`"`)
	http.ServeContent(c.Writer, c.Request, "", doc.CreatedAt, f)
}

func (h *Handler) UpdateDocument(c *gin.Context) {
	id, ok := pathID(c)
	var in DocumentInput
	if ok && request.BindJSON(c, &in) {
		d, err := h.svc.UpdateDocument(c.Request.Context(), authctx.UserID(c), id, in)
		reply(c, d, err)
	}
}

func (h *Handler) DeleteDocument(c *gin.Context) {
	if id, ok := pathID(c); ok {
		noContent(c, h.svc.DeleteDocument(c.Request.Context(), authctx.UserID(c), id))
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
	case errors.Is(err, ErrUnsupportedType):
		response.Error(c, http.StatusUnsupportedMediaType, "unsupported_type", "only PDF, PNG, JPEG, WebP and plain-text files can be uploaded", nil)
	case errors.Is(err, ErrTooLarge):
		response.Error(c, http.StatusRequestEntityTooLarge, "too_large", "file is larger than the upload limit", nil)
	case errors.Is(err, ErrQuota):
		response.Error(c, http.StatusInsufficientStorage, "quota_exceeded", "your storage quota is full; delete some files first", nil)
	case errors.Is(err, storage.ErrNotFound):
		response.NotFound(c, "file is missing from storage")
	case isMaxBytes(err):
		response.Error(c, http.StatusRequestEntityTooLarge, "too_large", "file is larger than the upload limit", nil)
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
