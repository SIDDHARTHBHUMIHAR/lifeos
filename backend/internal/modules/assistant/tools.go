package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/modules/analytics"
	"github.com/siddharth/lifeos/backend/internal/modules/calendar"
	"github.com/siddharth/lifeos/backend/internal/modules/finance"
	"github.com/siddharth/lifeos/backend/internal/modules/github"
	"github.com/siddharth/lifeos/backend/internal/modules/goals"
	"github.com/siddharth/lifeos/backend/internal/modules/habits"
	"github.com/siddharth/lifeos/backend/internal/modules/knowledge"
	"github.com/siddharth/lifeos/backend/internal/modules/leetcode"
	"github.com/siddharth/lifeos/backend/internal/modules/tasks"
	"github.com/siddharth/lifeos/backend/internal/platform/fields"
)

// Modules a user can allow the assistant to read (Settings → AI).
const (
	ModulePlanning  = "planning" // tasks, calendar, goals, habits
	ModuleDeveloper = "developer"
	ModuleFinance   = "finance"
	ModuleKnowledge = "knowledge"
)

var AllModules = []string{ModulePlanning, ModuleDeveloper, ModuleFinance, ModuleKnowledge}

// Tool is one capability the assistant may call. It runs through the module's service with the
// caller's user ID, so the model never touches the database directly (SOP §12).
type Tool struct {
	Name        string
	Description string
	Module      string
	// Sensitive tools change data: they never run until the user approves them.
	Sensitive bool
	Params    map[string]any
	Run       func(ctx context.Context, env *ToolEnv, args json.RawMessage) (any, error)
	// Summary is the human-readable line shown on the approval card.
	Summary func(args json.RawMessage) string
}

// ToolEnv carries the per-request context a tool needs.
type ToolEnv struct {
	UserID   uuid.UUID
	Today    time.Time // user's local date
	Location *time.Location
	Currency string
	name     string // display name, for the system prompt
}

// Services are the module services tools call into.
type Services struct {
	DB        *gorm.DB
	Tasks     *tasks.Service
	Calendar  *calendar.Service
	Goals     *goals.Service
	Habits    *habits.Service
	Analytics *analytics.Service
	GitHub    *github.Store
	LeetCode  *leetcode.Service
	Finance   *finance.Service
	Knowledge *knowledge.Service
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func decode[T any](args json.RawMessage) (T, error) {
	var v T
	if len(args) == 0 || string(args) == "null" {
		args = []byte("{}")
	}
	if err := json.Unmarshal(args, &v); err != nil {
		return v, fmt.Errorf("invalid arguments: %v", err)
	}
	return v, nil
}

func opt[T any](v T) fields.Optional[T] { return fields.Optional[T]{Set: true, Value: &v} }

func parseDay(s string, fallback time.Time) (fields.Date, error) {
	if s == "" {
		return fields.Date{Time: fallback}, nil
	}
	d, err := fields.ParseDate(s)
	if err != nil {
		return d, fmt.Errorf("dates must look like 2026-12-31, got %q", s)
	}
	return d, nil
}

// compactTask is what the model sees of a task.
type compactTask struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Status   string    `json:"status"`
	Priority int16     `json:"priority"`
	Due      string    `json:"due,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
}

func compactTasks(list []tasks.Task) []compactTask {
	out := make([]compactTask, 0, len(list))
	for _, t := range list {
		ct := compactTask{ID: t.ID, Title: t.Title, Status: t.Status, Priority: t.Priority, Tags: t.Tags}
		if t.DueDate != nil {
			ct.Due = t.DueDate.String()
			if t.DueTime != nil {
				ct.Due += " " + t.DueTime.String()
			}
		}
		out = append(out, ct)
	}
	return out
}

// BuildTools returns the full registry. Which tools a given user gets depends on their settings.
func BuildTools(s Services) []Tool {
	var t []Tool

	// ---------- planning: read ----------
	t = append(t, Tool{
		Name: "get_today_overview", Module: ModulePlanning,
		Description: "Today's agenda: events, tasks due today, overdue tasks, habits still to do, and task counts. Use for 'what's on today' or planning the day.",
		Params:      obj(map[string]any{}),
		Run: func(ctx context.Context, env *ToolEnv, _ json.RawMessage) (any, error) {
			today := fields.Date{Time: env.Today}
			view, err := s.Calendar.View(ctx, env.UserID, today, today)
			if err != nil {
				return nil, err
			}
			overdueTo := fields.Date{Time: env.Today.AddDate(0, 0, -1)}
			overdue, _, err := s.Tasks.ListTasks(ctx, env.UserID, tasks.TaskFilter{DueTo: &overdueTo, Page: 1, PageSize: 20})
			if err != nil {
				return nil, err
			}
			habitList, err := s.Habits.List(ctx, env.UserID, false)
			if err != nil {
				return nil, err
			}
			var habitsDue []string
			for _, h := range habitList {
				if h.Stats.ScheduledToday && !h.Stats.DoneToday {
					habitsDue = append(habitsDue, h.Name)
				}
			}
			stats, err := s.Tasks.Stats(ctx, env.UserID)
			if err != nil {
				return nil, err
			}
			events := []map[string]any{}
			for _, o := range view.Events {
				e := map[string]any{"title": o.Title, "all_day": o.AllDay}
				if !o.AllDay {
					e["starts"] = o.OccurrenceStart.In(env.Location).Format("15:04")
					e["ends"] = o.OccurrenceEnd.In(env.Location).Format("15:04")
				}
				if o.Location != nil {
					e["location"] = *o.Location
				}
				events = append(events, e)
			}
			var dueToday []tasks.Task
			for _, x := range view.Tasks {
				if x.Status != tasks.StatusDone {
					dueToday = append(dueToday, x)
				}
			}
			return map[string]any{
				"date": env.Today.Format("Monday 2 January 2006"), "events": events,
				"tasks_due_today": compactTasks(dueToday), "overdue_tasks": compactTasks(overdue),
				"habits_to_do": habitsDue, "open_tasks": stats.Open, "in_progress": stats.InProgress, "blocked": stats.Blocked,
			}, nil
		},
	})
	t = append(t, Tool{
		Name: "list_tasks", Module: ModulePlanning,
		Description: "Find tasks. Without filters returns open tasks sorted by due date.",
		Params: obj(map[string]any{
			"status":   enum("Only this status", "todo", "in_progress", "blocked", "done"),
			"due_from": str("Earliest due date, YYYY-MM-DD"),
			"due_to":   str("Latest due date, YYYY-MM-DD"),
			"query":    str("Text to search in title/description"),
			"limit":    num("Max results (default 25, max 50)"),
		}),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			in, err := decode[struct {
				Status  string `json:"status"`
				DueFrom string `json:"due_from"`
				DueTo   string `json:"due_to"`
				Query   string `json:"query"`
				Limit   int    `json:"limit"`
			}](raw)
			if err != nil {
				return nil, err
			}
			f := tasks.TaskFilter{Search: in.Query, Page: 1, PageSize: clamp(in.Limit, 25, 50)}
			if in.Status != "" {
				f.Statuses = []string{in.Status}
			}
			for src, dst := range map[string]**fields.Date{in.DueFrom: &f.DueFrom, in.DueTo: &f.DueTo} {
				if src != "" {
					d, err := parseDay(src, env.Today)
					if err != nil {
						return nil, err
					}
					*dst = &d
				}
			}
			list, total, err := s.Tasks.ListTasks(ctx, env.UserID, f)
			if err != nil {
				return nil, err
			}
			return map[string]any{"total": total, "tasks": compactTasks(list)}, nil
		},
	})
	t = append(t, Tool{
		Name: "list_events", Module: ModulePlanning,
		Description: "Calendar events (and tasks due) between two dates, inclusive. Max 62 days.",
		Params:      obj(map[string]any{"from": str("YYYY-MM-DD"), "to": str("YYYY-MM-DD")}, "from", "to"),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				From string `json:"from"`
				To   string `json:"to"`
			}](raw)
			if err != nil {
				return nil, err
			}
			from, err := parseDay(a.From, env.Today)
			if err != nil {
				return nil, err
			}
			to, err := parseDay(a.To, env.Today)
			if err != nil {
				return nil, err
			}
			if to.Before(from.Time) || to.Sub(from.Time) > 62*24*time.Hour {
				return nil, errors.New("range must be 0 to 62 days with from <= to")
			}
			view, err := s.Calendar.View(ctx, env.UserID, from, to)
			if err != nil {
				return nil, err
			}
			events := []map[string]any{}
			for _, o := range view.Events {
				e := map[string]any{"title": o.Title, "date": o.OccurrenceStart.In(env.Location).Format(time.DateOnly), "all_day": o.AllDay}
				if !o.AllDay {
					e["starts"] = o.OccurrenceStart.In(env.Location).Format("15:04")
					e["ends"] = o.OccurrenceEnd.In(env.Location).Format("15:04")
				}
				events = append(events, e)
			}
			return map[string]any{"events": events, "tasks_due": compactTasks(view.Tasks)}, nil
		},
	})
	t = append(t, Tool{
		Name: "list_goals_and_habits", Module: ModulePlanning,
		Description: "Active goals with progress, and habits with streaks and completion.",
		Params:      obj(map[string]any{}),
		Run: func(ctx context.Context, env *ToolEnv, _ json.RawMessage) (any, error) {
			gl, err := s.Goals.List(ctx, env.UserID, goals.StatusActive)
			if err != nil {
				return nil, err
			}
			hl, err := s.Habits.List(ctx, env.UserID, false)
			if err != nil {
				return nil, err
			}
			goalsOut := []map[string]any{}
			for _, g := range gl {
				goalsOut = append(goalsOut, map[string]any{"title": g.Title, "kind": g.Kind, "progress_percent": int(g.Progress.Ratio * 100),
					"value": g.Progress.Value, "target": g.Progress.Target, "target_date": g.TargetDate})
			}
			habitsOut := []map[string]any{}
			for _, h := range hl {
				habitsOut = append(habitsOut, map[string]any{"id": h.ID, "name": h.Name, "schedule": h.Schedule, "done_today": h.Stats.DoneToday,
					"streak": fmt.Sprintf("%d %ss", h.Stats.CurrentStreak, h.Stats.StreakUnit), "completion_30d_percent": int(h.Stats.Completion30d * 100)})
			}
			return map[string]any{"goals": goalsOut, "habits": habitsOut}, nil
		},
	})

	// ---------- developer ----------
	t = append(t, Tool{
		Name: "get_developer_stats", Module: ModuleDeveloper,
		Description: "Coding activity: streaks, active days, this week vs last, GitHub overview (commits, PRs, CI failures, languages) and LeetCode progress.",
		Params:      obj(map[string]any{}),
		Run: func(ctx context.Context, env *ToolEnv, _ json.RawMessage) (any, error) {
			rep, err := s.Analytics.Developer(ctx, env.UserID, 7, time.Now().In(env.Location))
			if err != nil {
				return nil, err
			}
			gh, err := s.GitHub.Overview(ctx, env.UserID)
			if err != nil {
				return nil, err
			}
			lc, err := s.LeetCode.Overview(ctx, env.UserID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"summary": rep.Summary, "last_7_days": rep.Days, "github": gh,
				"leetcode": map[string]any{"connected": lc.Connected, "solved": lc.Solved, "current_streak": lc.CurrentStreak, "acceptance_rate": lc.AcceptanceRate}}, nil
		},
	})

	// ---------- finance ----------
	t = append(t, Tool{
		Name: "get_finance_summary", Module: ModuleFinance,
		Description: "A month's income, expenses, net, savings rate, spending by category, top payees, budgets and the last 12 months. Amounts are in the user's currency (major units).",
		Params:      obj(map[string]any{"month": str("YYYY-MM; defaults to the current month")}),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Month string `json:"month"`
			}](raw)
			if err != nil {
				return nil, err
			}
			month := env.Today
			if a.Month != "" {
				if month, err = time.Parse("2006-01", a.Month); err != nil {
					return nil, errors.New("month must look like 2026-12")
				}
			}
			sum, err := s.Finance.Summary(ctx, env.UserID, month)
			if err != nil {
				return nil, err
			}
			m := func(v int64) float64 { return finance.FromMinor(v, env.Currency) }
			cats := []map[string]any{}
			for _, c := range sum.ByCategory {
				cats = append(cats, map[string]any{"category": c.Name, "amount": m(c.TotalMinor)})
			}
			payees := []map[string]any{}
			for _, p := range sum.TopDescription {
				payees = append(payees, map[string]any{"payee": p.Name, "amount": m(p.TotalMinor)})
			}
			budgets := []map[string]any{}
			for _, b := range sum.Budgets {
				budgets = append(budgets, map[string]any{"category_id": b.CategoryID, "limit": m(b.AmountMinor), "spent": m(b.SpentMinor), "percent_used": int(b.Ratio * 100)})
			}
			months := []map[string]any{}
			for _, mt := range sum.Last12Months {
				months = append(months, map[string]any{"month": mt.Month, "income": m(mt.IncomeMinor), "expenses": m(mt.ExpenseMinor)})
			}
			return map[string]any{"month": sum.Month, "currency": sum.Currency, "income": m(sum.IncomeMinor), "expenses": m(sum.ExpenseMinor),
				"net": m(sum.NetMinor), "savings_rate": sum.SavingsRate, "by_category": cats, "top_payees": payees, "budgets": budgets,
				"last_12_months": months}, nil
		},
	})
	t = append(t, Tool{
		Name: "list_transactions", Module: ModuleFinance,
		Description: "Find income/expense transactions by date range, type or text.",
		Params: obj(map[string]any{
			"from": str("YYYY-MM-DD"), "to": str("YYYY-MM-DD"), "kind": enum("income or expense", "income", "expense"),
			"query": str("Text in the description"), "limit": num("Max results (default 30, max 100)"),
		}),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				From  string `json:"from"`
				To    string `json:"to"`
				Kind  string `json:"kind"`
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}](raw)
			if err != nil {
				return nil, err
			}
			f := finance.TransactionFilter{Kind: a.Kind, Search: a.Query, Page: 1, PageSize: clamp(a.Limit, 30, 100)}
			if a.From != "" {
				d, err := parseDay(a.From, env.Today)
				if err != nil {
					return nil, err
				}
				f.From = &d
			}
			if a.To != "" {
				d, err := parseDay(a.To, env.Today)
				if err != nil {
					return nil, err
				}
				f.To = &d
			}
			list, total, err := s.Finance.Transactions(ctx, env.UserID, f)
			if err != nil {
				return nil, err
			}
			cats, _ := s.Finance.Categories(ctx, env.UserID)
			names := map[uuid.UUID]string{}
			for _, c := range cats {
				names[c.ID] = c.Name
			}
			out := []map[string]any{}
			for _, x := range list {
				row := map[string]any{"date": x.OccurredOn.String(), "kind": x.Kind, "amount": finance.FromMinor(x.AmountMinor, env.Currency), "description": x.Description}
				if x.CategoryID != nil {
					row["category"] = names[*x.CategoryID]
				}
				out = append(out, row)
			}
			return map[string]any{"currency": env.Currency, "total_matching": total, "transactions": out}, nil
		},
	})
	t = append(t, Tool{
		Name: "list_subscriptions", Module: ModuleFinance,
		Description: "Subscriptions and recurring payments with next renewal dates and monthly totals.",
		Params:      obj(map[string]any{}),
		Run: func(ctx context.Context, env *ToolEnv, _ json.RawMessage) (any, error) {
			l, err := s.Finance.Subscriptions(ctx, env.UserID)
			if err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, x := range l.Subscriptions {
				out = append(out, map[string]any{"name": x.Name, "amount": finance.FromMinor(x.AmountMinor, env.Currency), "cycle": x.Cycle,
					"next_renewal": x.NextRenewal.String(), "status": x.Status})
			}
			return map[string]any{"currency": env.Currency, "monthly_total": finance.FromMinor(l.MonthlyMinor, env.Currency), "subscriptions": out}, nil
		},
	})

	// ---------- knowledge ----------
	t = append(t, Tool{
		Name: "search_knowledge", Module: ModuleKnowledge,
		Description: "Full-text search over the user's notes, bookmarks, learning resources and documents. Returns titles, ids and snippets.",
		Params:      obj(map[string]any{"query": str("Search words")}, "query"),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Query string `json:"query"`
			}](raw)
			if err != nil {
				return nil, err
			}
			hits, err := s.Knowledge.Search(ctx, env.UserID, a.Query, 10)
			if err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, h := range hits {
				snippet := strings.NewReplacer("<mark>", "", "</mark>", "").Replace(h.Snippet)
				out = append(out, map[string]any{"kind": h.Kind, "id": h.ID, "title": h.Title, "snippet": snippet})
			}
			return out, nil
		},
	})
	t = append(t, Tool{
		Name: "get_note", Module: ModuleKnowledge,
		Description: "Read one note's full text by id (ids come from search_knowledge).",
		Params:      obj(map[string]any{"id": str("Note id")}, "id"),
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				ID string `json:"id"`
			}](raw)
			if err != nil {
				return nil, err
			}
			id, err := uuid.Parse(a.ID)
			if err != nil {
				return nil, errors.New("id must be a note id from search_knowledge")
			}
			n, err := s.Knowledge.Note(ctx, env.UserID, id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"title": n.Title, "body": n.Body, "tags": n.Tags, "updated_at": n.UpdatedAt}, nil
		},
	})

	// ---------- actions (need the user's approval) ----------
	t = append(t, Tool{
		Name: "create_task", Module: ModulePlanning, Sensitive: true,
		Description: "Create a task. The user must approve it before it is saved.",
		Params: obj(map[string]any{
			"title":    str("Task title"),
			"due_date": str("YYYY-MM-DD (optional)"),
			"due_time": str("HH:MM 24h (optional, needs due_date)"),
			"priority": map[string]any{"type": "integer", "description": "0 none, 1 low, 2 medium, 3 high, 4 urgent", "minimum": 0, "maximum": 4},
			"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, "title"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Title   string `json:"title"`
				DueDate string `json:"due_date"`
				DueTime string `json:"due_time"`
			}](raw)
			s := "Create task “" + a.Title + "”"
			if a.DueDate != "" {
				s += " due " + strings.TrimSpace(a.DueDate+" "+a.DueTime)
			}
			return s
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Title    string   `json:"title"`
				DueDate  string   `json:"due_date"`
				DueTime  string   `json:"due_time"`
				Priority int16    `json:"priority"`
				Tags     []string `json:"tags"`
			}](raw)
			if err != nil {
				return nil, err
			}
			p := tasks.TaskPatch{Title: opt(a.Title), Priority: opt(a.Priority)}
			if len(a.Tags) > 0 {
				p.Tags = opt(a.Tags)
			}
			if a.DueDate != "" {
				d, err := parseDay(a.DueDate, env.Today)
				if err != nil {
					return nil, err
				}
				p.DueDate = opt(d)
				if a.DueTime != "" {
					tm, err := fields.ParseTimeOfDay(a.DueTime)
					if err != nil {
						return nil, err
					}
					p.DueTime = opt(tm)
				}
			}
			task, err := s.Tasks.CreateTask(ctx, env.UserID, p)
			if err != nil {
				return nil, err
			}
			return map[string]any{"created_task_id": task.ID, "title": task.Title}, nil
		},
	})
	t = append(t, Tool{
		Name: "complete_task", Module: ModulePlanning, Sensitive: true,
		Description: "Mark a task done (ids come from list_tasks or get_today_overview). Needs approval.",
		Params:      obj(map[string]any{"task_id": str("Task id"), "title": str("Task title, for the approval card")}, "task_id"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Title string `json:"title"`
			}](raw)
			if a.Title == "" {
				return "Mark a task as done"
			}
			return "Mark “" + a.Title + "” as done"
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				TaskID string `json:"task_id"`
			}](raw)
			if err != nil {
				return nil, err
			}
			id, err := uuid.Parse(a.TaskID)
			if err != nil {
				return nil, errors.New("task_id must be an id from list_tasks")
			}
			res, err := s.Tasks.UpdateTask(ctx, env.UserID, id, tasks.TaskPatch{Status: opt(tasks.StatusDone)})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"completed": res.Task.Title}
			if res.Next != nil {
				out["next_occurrence"] = res.Next.DueDate.String()
			}
			return out, nil
		},
	})
	t = append(t, Tool{
		Name: "create_event", Module: ModulePlanning, Sensitive: true,
		Description: "Add a calendar event in the user's timezone. Needs approval.",
		Params: obj(map[string]any{
			"title": str("Event title"), "date": str("YYYY-MM-DD"),
			"start_time": str("HH:MM 24h; omit for an all-day event"), "end_time": str("HH:MM 24h (default: 1 hour after start)"),
			"location": str("Optional location"),
		}, "title", "date"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Title     string `json:"title"`
				Date      string `json:"date"`
				StartTime string `json:"start_time"`
			}](raw)
			when := a.Date
			if a.StartTime != "" {
				when += " at " + a.StartTime
			}
			return "Add event “" + a.Title + "” on " + when
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Title     string `json:"title"`
				Date      string `json:"date"`
				StartTime string `json:"start_time"`
				EndTime   string `json:"end_time"`
				Location  string `json:"location"`
			}](raw)
			if err != nil {
				return nil, err
			}
			day, err := parseDay(a.Date, env.Today)
			if err != nil {
				return nil, err
			}
			in := calendar.Input{Title: opt(a.Title), Timezone: opt(env.Location.String())}
			if a.Location != "" {
				in.Location = opt(a.Location)
			}
			if a.StartTime == "" {
				in.AllDay, in.StartDate = opt(true), opt(day)
			} else {
				st, err := fields.ParseTimeOfDay(a.StartTime)
				if err != nil {
					return nil, err
				}
				start := time.Date(day.Year(), day.Month(), day.Day(), st.H, st.M, 0, 0, env.Location)
				end := start.Add(time.Hour)
				if a.EndTime != "" {
					et, err := fields.ParseTimeOfDay(a.EndTime)
					if err != nil {
						return nil, err
					}
					end = time.Date(day.Year(), day.Month(), day.Day(), et.H, et.M, 0, 0, env.Location)
				}
				in.StartsAt, in.EndsAt = opt(start), opt(end)
			}
			e, err := s.Calendar.Create(ctx, env.UserID, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"created_event_id": e.ID, "title": e.Title}, nil
		},
	})
	t = append(t, Tool{
		Name: "add_transaction", Module: ModuleFinance, Sensitive: true,
		Description: "Record an expense or income in the user's currency. Needs approval.",
		Params: obj(map[string]any{
			"kind": enum("expense or income", "expense", "income"), "amount": num("Amount in major units, e.g. 450.50"),
			"description": str("Payee or description"), "category": str("Category name, e.g. 'Food & dining' (optional)"),
			"date": str("YYYY-MM-DD (default today)"),
		}, "kind", "amount", "description"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Kind        string  `json:"kind"`
				Amount      float64 `json:"amount"`
				Description string  `json:"description"`
			}](raw)
			return fmt.Sprintf("Record %s of %.2f: “%s”", a.Kind, a.Amount, a.Description)
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Kind        string  `json:"kind"`
				Amount      float64 `json:"amount"`
				Description string  `json:"description"`
				Category    string  `json:"category"`
				Date        string  `json:"date"`
			}](raw)
			if err != nil {
				return nil, err
			}
			day, err := parseDay(a.Date, env.Today)
			if err != nil {
				return nil, err
			}
			in := finance.TransactionInput{Kind: opt(a.Kind), AmountMinor: opt(finance.ToMinor(a.Amount, env.Currency)),
				Description: opt(a.Description), OccurredOn: opt(day)}
			if a.Category != "" {
				cats, err := s.Finance.Categories(ctx, env.UserID)
				if err != nil {
					return nil, err
				}
				for _, c := range cats {
					if strings.EqualFold(c.Name, a.Category) && c.Kind == a.Kind {
						in.CategoryID = opt(c.ID)
					}
				}
			}
			tx, err := s.Finance.SaveTransaction(ctx, env.UserID, nil, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"created_transaction_id": tx.ID}, nil
		},
	})
	t = append(t, Tool{
		Name: "create_note", Module: ModuleKnowledge, Sensitive: true,
		Description: "Save a Markdown note. Needs approval.",
		Params:      obj(map[string]any{"title": str("Title"), "body": str("Markdown body"), "tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "title", "body"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Title string `json:"title"`
			}](raw)
			return "Save note “" + a.Title + "”"
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				Title string   `json:"title"`
				Body  string   `json:"body"`
				Tags  []string `json:"tags"`
			}](raw)
			if err != nil {
				return nil, err
			}
			n, err := s.Knowledge.SaveNote(ctx, env.UserID, nil, knowledge.NoteInput{Title: opt(a.Title), Body: opt(a.Body), Tags: opt(a.Tags)})
			if err != nil {
				return nil, err
			}
			return map[string]any{"created_note_id": n.ID}, nil
		},
	})
	t = append(t, Tool{
		Name: "log_habit", Module: ModulePlanning, Sensitive: true,
		Description: "Mark a habit as done for a day (ids from list_goals_and_habits). Needs approval.",
		Params:      obj(map[string]any{"habit_id": str("Habit id"), "name": str("Habit name, for the approval card"), "date": str("YYYY-MM-DD (default today)")}, "habit_id"),
		Summary: func(raw json.RawMessage) string {
			a, _ := decode[struct {
				Name string `json:"name"`
				Date string `json:"date"`
			}](raw)
			s := "Log habit"
			if a.Name != "" {
				s += " “" + a.Name + "”"
			}
			if a.Date != "" {
				return s + " for " + a.Date
			}
			return s + " for today"
		},
		Run: func(ctx context.Context, env *ToolEnv, raw json.RawMessage) (any, error) {
			a, err := decode[struct {
				HabitID string `json:"habit_id"`
				Date    string `json:"date"`
			}](raw)
			if err != nil {
				return nil, err
			}
			id, err := uuid.Parse(a.HabitID)
			if err != nil {
				return nil, errors.New("habit_id must be an id from list_goals_and_habits")
			}
			day, err := parseDay(a.Date, env.Today)
			if err != nil {
				return nil, err
			}
			h, err := s.Habits.SetLog(ctx, env.UserID, id, day, true, nil)
			if err != nil {
				return nil, err
			}
			return map[string]any{"habit": h.Name, "streak": h.Stats.CurrentStreak}, nil
		},
	})
	return t
}

func clamp(v, def, hi int) int {
	if v <= 0 {
		return def
	}
	return min(v, hi)
}
