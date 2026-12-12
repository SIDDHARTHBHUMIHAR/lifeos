package tasks

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

// --- tasks ---

func (s *Service) ListTasks(ctx context.Context, userID uuid.UUID, f TaskFilter) ([]Task, int64, error) {
	return s.store.ListTasks(ctx, userID, f)
}

func (s *Service) GetTask(ctx context.Context, userID, id uuid.UUID) (*Task, error) {
	return s.store.GetTask(ctx, userID, id)
}

func (s *Service) CreateTask(ctx context.Context, userID uuid.UUID, p TaskPatch) (*Task, error) {
	t := &Task{ID: uuid.New(), UserID: userID, Status: StatusTodo, Tags: Tags{}}
	p.apply(t)
	if p.Status.Set && p.Status.Value != nil {
		t.Status = *p.Status.Value
	}
	if err := s.check(ctx, userID, t); err != nil {
		return nil, err
	}
	if t.Recurrence != nil {
		t.SeriesID = &t.ID
	}
	if t.Status == StatusDone {
		now := time.Now().UTC()
		t.CompletedAt = &now
	}
	if !p.Position.Set {
		pos, err := s.store.NextPosition(ctx, userID, t.Status)
		if err != nil {
			return nil, err
		}
		t.Position = pos
	}
	if err := s.store.CreateTask(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateResult carries the updated task and, when completing a recurring task, its next occurrence.
type UpdateResult struct {
	Task *Task `json:"task"`
	Next *Task `json:"next,omitempty"`
}

func (s *Service) UpdateTask(ctx context.Context, userID, id uuid.UUID, p TaskPatch) (*UpdateResult, error) {
	var res UpdateResult
	err := s.store.Transaction(ctx, func(tx *Store) error {
		t, err := tx.GetTask(ctx, userID, id)
		if err != nil {
			return err
		}
		oldStatus := t.Status
		p.apply(t)
		if p.Status.Set {
			t.Status = ""
			if p.Status.Value != nil {
				t.Status = *p.Status.Value
			}
		}
		if err := s.checkWith(ctx, tx, userID, t); err != nil {
			return err
		}
		if t.Recurrence != nil && t.SeriesID == nil {
			t.SeriesID = &t.ID
		}

		if t.Status != oldStatus {
			if !p.Position.Set { // moved by status change alone: drop to the bottom of the new column
				if t.Position, err = tx.NextPosition(ctx, userID, t.Status); err != nil {
					return err
				}
			}
			switch {
			case t.Status == StatusDone:
				now := time.Now().UTC()
				t.CompletedAt = &now
				if res.Next, err = s.spawnNext(ctx, tx, t); err != nil {
					return err
				}
			case oldStatus == StatusDone:
				t.CompletedAt = nil // reopened; an occurrence already spawned stays
			}
		}
		if err := tx.SaveTask(ctx, t); err != nil {
			return err
		}
		res.Task = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// spawnNext creates the next occurrence of a recurring task that was just completed.
func (s *Service) spawnNext(ctx context.Context, tx *Store, done *Task) (*Task, error) {
	if done.Recurrence == nil || done.DueDate == nil {
		return nil, nil
	}
	nextDate, err := done.Recurrence.Next(done.DueDate.Time)
	if errors.Is(err, ErrRecurrenceEnded) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pos, err := tx.NextPosition(ctx, done.UserID, StatusTodo)
	if err != nil {
		return nil, err
	}
	rec := *done.Recurrence
	next := &Task{
		ID: uuid.New(), UserID: done.UserID, ProjectID: done.ProjectID, CategoryID: done.CategoryID,
		Title: done.Title, Description: done.Description, Status: StatusTodo, Priority: done.Priority,
		Tags: append(Tags{}, done.Tags...), DueDate: &Date{Time: nextDate}, DueTime: done.DueTime,
		Recurrence: &rec, SeriesID: done.SeriesID, Position: pos,
	}
	return next, tx.CreateTask(ctx, next)
}

func (s *Service) DeleteTask(ctx context.Context, userID, id uuid.UUID) error {
	return s.store.DeleteTask(ctx, userID, id)
}

func (s *Service) Stats(ctx context.Context, userID uuid.UUID) (*Stats, error) {
	return s.store.Stats(ctx, userID, s.store.Timezone(ctx, userID))
}

func (s *Service) check(ctx context.Context, userID uuid.UUID, t *Task) error {
	return s.checkWith(ctx, s.store, userID, t)
}

// checkWith validates the task and that its project and category belong to the user.
func (s *Service) checkWith(ctx context.Context, st *Store, userID uuid.UUID, t *Task) error {
	errs := ValidationError{}
	if err := t.validate(); err != nil {
		var ve ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		errs = ve
	}
	for field, ref := range map[string]struct {
		table string
		id    *uuid.UUID
	}{"project_id": {"projects", t.ProjectID}, "category_id": {"task_categories", t.CategoryID}} {
		if ref.id == nil {
			continue
		}
		ok, err := st.owns(ctx, ref.table, userID, *ref.id)
		if err != nil {
			return err
		}
		if !ok {
			errs[field] = "not found"
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// --- projects ---

func (s *Service) ListProjects(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Project, error) {
	return s.store.ListProjects(ctx, userID, includeArchived)
}

func (s *Service) GetProject(ctx context.Context, userID, id uuid.UUID) (*Project, error) {
	return s.store.GetProject(ctx, userID, id)
}

func (s *Service) CreateProject(ctx context.Context, userID uuid.UUID, in ProjectInput) (*Project, error) {
	p := &Project{UserID: userID, Color: "blue"}
	return s.saveProject(ctx, p, in)
}

func (s *Service) UpdateProject(ctx context.Context, userID, id uuid.UUID, in ProjectInput) (*Project, error) {
	p, err := s.store.GetProject(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return s.saveProject(ctx, p, in)
}

func (s *Service) saveProject(ctx context.Context, p *Project, in ProjectInput) (*Project, error) {
	if in.Name.Set {
		p.Name = ""
		if in.Name.Value != nil {
			p.Name = strings.TrimSpace(*in.Name.Value)
		}
	}
	if in.Description.Set {
		p.Description = nil
		if v := in.Description.Value; v != nil && strings.TrimSpace(*v) != "" {
			d := strings.TrimSpace(*v)
			p.Description = &d
		}
	}
	if in.Color.Set && in.Color.Value != nil {
		p.Color = *in.Color.Value
	}
	if in.Archived.Set && in.Archived.Value != nil {
		if *in.Archived.Value && p.ArchivedAt == nil {
			now := time.Now().UTC()
			p.ArchivedAt = &now
		} else if !*in.Archived.Value {
			p.ArchivedAt = nil
		}
	}
	errs := ValidationError{}
	validateName(p.Name, 100, errs)
	validateColor(p.Color, errs)
	if p.Description != nil && len(*p.Description) > 2000 {
		errs["description"] = "is too long"
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if err := s.store.SaveProject(ctx, p); err != nil {
		return nil, err
	}
	return s.store.GetProject(ctx, p.UserID, p.ID)
}

// DeleteProject removes the project; its tasks move to the inbox (project_id set to NULL).
func (s *Service) DeleteProject(ctx context.Context, userID, id uuid.UUID) error {
	return s.store.DeleteProject(ctx, userID, id)
}

// --- categories ---

func (s *Service) ListCategories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	return s.store.ListCategories(ctx, userID)
}

func (s *Service) CreateCategory(ctx context.Context, userID uuid.UUID, in CategoryInput) (*Category, error) {
	return s.saveCategory(ctx, &Category{UserID: userID, Color: "blue"}, in)
}

func (s *Service) UpdateCategory(ctx context.Context, userID, id uuid.UUID, in CategoryInput) (*Category, error) {
	c, err := s.store.GetCategory(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return s.saveCategory(ctx, c, in)
}

func (s *Service) saveCategory(ctx context.Context, c *Category, in CategoryInput) (*Category, error) {
	if in.Name.Set {
		c.Name = ""
		if in.Name.Value != nil {
			c.Name = strings.TrimSpace(*in.Name.Value)
		}
	}
	if in.Color.Set && in.Color.Value != nil {
		c.Color = *in.Color.Value
	}
	errs := ValidationError{}
	validateName(c.Name, 50, errs)
	validateColor(c.Color, errs)
	if len(errs) > 0 {
		return nil, errs
	}
	if err := s.store.SaveCategory(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) DeleteCategory(ctx context.Context, userID, id uuid.UUID) error {
	return s.store.DeleteCategory(ctx, userID, id)
}
