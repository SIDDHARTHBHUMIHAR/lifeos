package drops

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/tokens"
)

// Big files take a while from a phone: these routes get longer limits than the server's
// default request timeouts.
const transferTimeout = 30 * time.Minute

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes: sending accepts the session or a drop:write token (sendAuth); everything
// else needs the session.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, auth, sendAuth gin.HandlerFunc) {
	rg.POST("/drops", sendAuth, h.send)
	g := rg.Group("/drops", auth)
	g.GET("", h.list)
	g.GET("/:id/content", h.content)
	g.PUT("/:id/keep", h.keep)
	g.DELETE("/:id", h.delete)
}

// device names where a drop came from: the token's name, or the browser's platform.
func device(c *gin.Context) string {
	if v, ok := c.Get(tokens.NameKey); ok {
		if s, _ := v.(string); s != "" {
			return s
		}
	}
	ua := c.Request.UserAgent()
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android"):
		return "Android phone"
	case strings.Contains(ua, "Windows"):
		return "Windows PC"
	case strings.Contains(ua, "Macintosh"):
		return "Mac"
	case strings.Contains(ua, "Linux"):
		return "Linux laptop"
	}
	return "another device"
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrTooLarge):
		response.Error(c, http.StatusRequestEntityTooLarge, "too_large", "the file is larger than "+humanSize(h.svc.limits.MaxBytes), nil)
	case errors.Is(err, ErrQuota):
		response.Error(c, http.StatusInsufficientStorage, "quota_exceeded", err.Error(), nil)
	case errors.Is(err, ErrEmpty):
		response.Error(c, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", map[string]string{"file": "send a file or some text"})
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

// send takes multipart/form-data (one or more "file" parts and/or a "text" field) or JSON
// {"text": "…"}. Several files make several drops.
func (h *Handler) send(c *gin.Context) {
	rc := http.NewResponseController(c.Writer)
	_ = rc.SetReadDeadline(time.Now().Add(transferTimeout))
	_ = rc.SetWriteDeadline(time.Now().Add(transferTimeout))
	userID, from := authctx.UserID(c), device(c)
	ctx := c.Request.Context()

	ct, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if ct == "application/json" {
		var in struct {
			Text string `json:"text"`
		}
		if !request.BindJSON(c, &in) {
			return
		}
		d, err := h.svc.AddText(ctx, userID, from, in.Text)
		if err != nil {
			h.fail(c, err)
			return
		}
		response.Created(c, []*Drop{d})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.svc.limits.MaxBytes*4+1<<20)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		h.fail(c, ErrEmpty)
		return
	}
	var out []*Drop
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				h.fail(c, ErrTooLarge)
				return
			}
			h.fail(c, ErrEmpty)
			return
		}
		var d *Drop
		switch {
		case part.FileName() != "" || part.FormName() == "file" || part.FormName() == "files":
			d, err = h.svc.AddFile(ctx, userID, from, part.FileName(), part.Header.Get("Content-Type"), part)
		case part.FormName() == "text" || part.FormName() == "url" || part.FormName() == "title":
			b, _ := io.ReadAll(io.LimitReader(part, 100_001))
			if strings.TrimSpace(string(b)) == "" {
				continue
			}
			d, err = h.svc.AddText(ctx, userID, from, string(b))
		default:
			continue
		}
		if errors.Is(err, ErrEmpty) {
			continue
		}
		if err != nil {
			h.fail(c, err)
			return
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		h.fail(c, ErrEmpty)
		return
	}
	response.Created(c, out)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	used, err := h.svc.Usage(c.Request.Context(), authctx.UserID(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"items": items, "used_bytes": used, "quota_bytes": h.svc.limits.QuotaBytes,
		"max_file_bytes": h.svc.limits.MaxBytes, "ttl_days": int(h.svc.limits.TTL.Hours() / 24)})
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}

// content downloads a file. Always as an attachment, with a sandboxing CSP and nosniff: any
// file type is allowed in Drop, so nothing may render on the API's origin.
func (h *Handler) content(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(transferTimeout))
	d, f, err := h.svc.Open(c.Request.Context(), authctx.UserID(c), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	defer f.Close()
	disposition := "attachment"
	// Photos and videos may be previewed (they can't run script): ?inline=1.
	if ct := *d.ContentType; c.Query("inline") == "1" && (strings.HasPrefix(ct, "image/") && ct != "image/svg+xml" || strings.HasPrefix(ct, "video/")) {
		disposition = "inline"
	}
	hdr := c.Writer.Header()
	hdr.Set("Content-Type", *d.ContentType)
	hdr.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": *d.Filename}))
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; sandbox")
	hdr.Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(c.Writer, c.Request, "", d.CreatedAt, f)
}

func (h *Handler) keep(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var in struct {
		Keep bool `json:"keep"`
	}
	if !request.BindJSON(c, &in) {
		return
	}
	d, err := h.svc.Keep(c.Request.Context(), authctx.UserID(c), id, in.Keep)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, d)
}

func (h *Handler) delete(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), authctx.UserID(c), id); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}
