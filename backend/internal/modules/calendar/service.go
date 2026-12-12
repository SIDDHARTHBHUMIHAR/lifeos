package calendar

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/httpapi/authctx"
	"github.com/siddharth/lifeos/backend/internal/httpapi/request"
	"github.com/siddharth/lifeos/backend/internal/httpapi/response"
	"github.com/siddharth/lifeos/backend/internal/modules/tasks"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

const maxRangeDays = 100

type Service struct {
	db    *gorm.DB
	tasks *tasks.Service
}

func NewService(db *gorm.DB, tasksSvc *tasks.Service) *Service {
	return &Service{db: db, tasks: tasksSvc}
}

func (s *Service) timezone(ctx context.Context, userID uuid.UUID) string {
	var tz string
	s.db.WithContext(ctx).Raw("SELECT timezone FROM user_profiles WHERE user_id = ?", userID).Scan(&tz)
	if _, err := time.LoadLocation(tz); err != nil || tz == "" {
		return "UTC"
	}
	return tz
}

func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*Event, error) {
	var e Event
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &e, err
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (*Event, error) {
	e := &Event{UserID: userID, Color: "blue", ReminderMinutes: fields.Ints{}}
	if errs := in.apply(e, s.timezone(ctx, userID)); len(errs) > 0 {
		return nil, errs
	}
	if err := s.db.WithContext(ctx).Create(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

// Update edits the event; for a recurring event this changes the whole series.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (*Event, error) {
	e, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if errs := in.apply(e, s.timezone(ctx, userID)); len(errs) > 0 {
		return nil, errs
	}
	return e, s.db.WithContext(ctx).Save(e).Error
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Event{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// View is the calendar for an inclusive range of the user's local dates.
type View struct {
	From     string       `json:"from"`
	To       string       `json:"to"`
	Timezone string       `json:"timezone"`
	Events   []Occurrence `json:"events"`
	Tasks    []tasks.Task `json:"tasks"`
}

func (s *Service) View(ctx context.Context, userID uuid.UUID, from, to fields.Date) (*View, error) {
	tz := s.timezone(ctx, userID)
	loc, _ := time.LoadLocation(tz)
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, loc)
	end := time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, loc)

	var events []Event
	err := s.db.WithContext(ctx).Where("user_id = ? AND starts_at < ? AND (recurrence IS NOT NULL OR ends_at > ? OR ends_at = starts_at)",
		userID, end, start).Find(&events).Error
	if err != nil {
		return nil, err
	}
	occ := Expand(events, start, end)
	if occ == nil {
		occ = []Occurrence{}
	}
	due, _, err := s.tasks.ListTasks(ctx, userID, tasks.TaskFilter{
		DueFrom: &from, DueTo: &to, IncludeDone: true, Page: 1, PageSize: 1000,
	})
	if err != nil {
		return nil, err
	}
	if due == nil {
		due = []tasks.Task{}
	}
	return &View{From: from.String(), To: to.String(), Timezone: tz, Events: occ, Tasks: due}, nil
}

// --- HTTP ---

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	rg.GET("/calendar", requireAuth, h.GetView)
	g := rg.Group("/events", requireAuth)
	g.POST("", h.Create)
	g.GET("/:id", h.Get)
	g.PATCH("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
}

// GetView: /calendar?from=2026-12-01&to=2026-12-31 (inclusive, at most 100 days).
func (h *Handler) GetView(c *gin.Context) {
	from, errF := fields.ParseDate(c.Query("from"))
	to, errT := fields.ParseDate(c.Query("to"))
	errs := fields.ValidationError{}
	if errF != nil {
		errs["from"] = "must be a date like 2026-12-01"
	}
	if errT != nil {
		errs["to"] = "must be a date like 2026-12-31"
	}
	if len(errs) == 0 && to.Before(from.Time) {
		errs["to"] = "must be on or after from"
	}
	if len(errs) == 0 && to.Sub(from.Time) > maxRangeDays*24*time.Hour {
		errs["to"] = "range can be at most 100 days"
	}
	if len(errs) > 0 {
		h.fail(c, errs)
		return
	}
	v, err := h.svc.View(c.Request.Context(), authctx.UserID(c), from, to)
	h.reply(c, v, err)
}

func (h *Handler) Get(c *gin.Context) {
	if id, ok := pathID(c); ok {
		e, err := h.svc.Get(c.Request.Context(), authctx.UserID(c), id)
		h.reply(c, e, err)
	}
}

func (h *Handler) Create(c *gin.Context) {
	var in Input
	if !request.BindJSON(c, &in) {
		return
	}
	e, err := h.svc.Create(c.Request.Context(), authctx.UserID(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, e)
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
	e, err := h.svc.Update(c.Request.Context(), authctx.UserID(c), id, in)
	h.reply(c, e, err)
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
		response.NotFound(c, "event not found")
	default:
		_ = c.Error(err)
		response.Internal(c)
	}
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.NotFound(c, "event not found")
		return uuid.Nil, false
	}
	return id, true
}
