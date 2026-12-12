// Package assistant is the LifeOS AI assistant (SOP §6.8, §12): a tool-calling loop over an
// OpenAI-compatible model, where tools run through LifeOS services with the user's identity,
// reads are limited to the modules the user allows, and every change waits for approval.
package assistant

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/platform/fields"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/ratelimit"
)

const (
	maxToolRounds   = 6    // model <-> tool round trips per user message
	historyMessages = 30   // messages of context sent to the model
	maxToolResult   = 6000 // characters of tool output passed back to the model
	maxUserMessage  = 4000 // characters
	defaultTitle    = "New conversation"
	resultForModel  = 12000 // cap on any single tool-result message
)

var (
	ErrNotFound       = errors.New("not found")
	ErrDisabled       = errors.New("the assistant is turned off in settings")
	ErrNotConfigured  = errors.New("no AI provider is configured on this server")
	ErrAlreadyDecided = errors.New("this action was already approved or rejected")
	ErrDailyLimit     = errors.New("daily assistant limit reached")
)

type Settings struct {
	UserID         uuid.UUID   `gorm:"type:uuid;primaryKey" json:"-"`
	Enabled        bool        `json:"enabled"`
	AllowedModules fields.Tags `gorm:"type:text[]" json:"allowed_modules"`
	WeeklyReport   bool        `json:"weekly_report"`
	UpdatedAt      time.Time   `json:"-"`
}

func (Settings) TableName() string { return "ai_settings" }

type Conversation struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID    uuid.UUID `gorm:"type:uuid" json:"-"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Conversation) TableName() string { return "ai_conversations" }

type Message struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ConversationID uuid.UUID      `gorm:"type:uuid" json:"-"`
	Role           string         `json:"role"`
	Content        string         `json:"content"`
	ToolCalls      toolCallColumn `gorm:"type:jsonb" json:"tool_calls,omitempty"`
	ToolCallID     *string        `json:"tool_call_id,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

func (Message) TableName() string { return "ai_messages" }

type toolCallColumn []llm.ToolCall

func (c toolCallColumn) Value() (driver.Value, error) {
	if len(c) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(c)
	return string(b), err
}

func (c *toolCallColumn) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		return nil
	case []byte:
		return json.Unmarshal(v, c)
	case string:
		return json.Unmarshal([]byte(v), c)
	}
	return fmt.Errorf("tool_calls: unsupported type %T", src)
}

type Execution struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         uuid.UUID       `gorm:"type:uuid" json:"-"`
	ConversationID *uuid.UUID      `gorm:"type:uuid" json:"conversation_id"`
	Tool           string          `json:"tool"`
	Arguments      json.RawMessage `gorm:"type:jsonb" json:"arguments"`
	Sensitive      bool            `json:"sensitive"`
	Status         string          `json:"status"`
	Result         *string         `json:"result,omitempty"`
	Error          *string         `json:"error,omitempty"`
	DurationMS     *int            `gorm:"column:duration_ms" json:"duration_ms,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	DecidedAt      *time.Time      `json:"decided_at,omitempty"`

	Summary string `gorm:"-" json:"summary,omitempty"`
}

func (Execution) TableName() string { return "ai_tool_executions" }

type Limits struct {
	PerMinute int
	PerDay    int
}

type Service struct {
	db      *gorm.DB
	llm     *llm.Client
	tools   map[string]Tool
	order   []string
	limiter *ratelimit.Limiter
	limits  Limits
	log     *slog.Logger
}

func NewService(db *gorm.DB, client *llm.Client, tools []Tool, limiter *ratelimit.Limiter, limits Limits, log *slog.Logger) *Service {
	s := &Service{db: db, llm: client, tools: map[string]Tool{}, limiter: limiter, limits: limits, log: log}
	for _, t := range tools {
		s.tools[t.Name] = t
		s.order = append(s.order, t.Name)
	}
	return s
}

// --- settings ---

func (s *Service) Settings(ctx context.Context, userID uuid.UUID) (*Settings, error) {
	return loadSettings(ctx, s.db, userID)
}

func loadSettings(ctx context.Context, db *gorm.DB, userID uuid.UUID) (*Settings, error) {
	st := &Settings{UserID: userID, Enabled: true, AllowedModules: fields.Tags(AllModules), WeeklyReport: true}
	err := db.WithContext(ctx).Where("user_id = ?", userID).First(st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return st, nil
	}
	return st, err
}

type SettingsInput struct {
	Enabled        *bool    `json:"enabled"`
	AllowedModules []string `json:"allowed_modules"`
	WeeklyReport   *bool    `json:"weekly_report"`
}

func (s *Service) UpdateSettings(ctx context.Context, userID uuid.UUID, in SettingsInput) (*Settings, error) {
	st, err := s.Settings(ctx, userID)
	if err != nil {
		return nil, err
	}
	if in.Enabled != nil {
		st.Enabled = *in.Enabled
	}
	if in.WeeklyReport != nil {
		st.WeeklyReport = *in.WeeklyReport
	}
	if in.AllowedModules != nil {
		mods := fields.Tags{}
		for _, m := range in.AllowedModules {
			if !slices.Contains(AllModules, m) {
				return nil, fields.ValidationError{"allowed_modules": "unknown module " + m}
			}
			if !slices.Contains(mods, m) {
				mods = append(mods, m)
			}
		}
		st.AllowedModules = mods
	}
	st.UpdatedAt = time.Now().UTC()
	return st, s.db.WithContext(ctx).Save(st).Error
}

// --- conversations ---

func (s *Service) Conversations(ctx context.Context, userID uuid.UUID) ([]Conversation, error) {
	out := []Conversation{}
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("updated_at DESC").Limit(100).Find(&out).Error
	return out, err
}

func (s *Service) CreateConversation(ctx context.Context, userID uuid.UUID) (*Conversation, error) {
	c := &Conversation{UserID: userID, Title: defaultTitle}
	return c, s.db.WithContext(ctx).Create(c).Error
}

func (s *Service) conversation(ctx context.Context, userID, id uuid.UUID) (*Conversation, error) {
	var c Conversation
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &c, err
}

type ConversationDetail struct {
	Conversation
	Messages []Message   `json:"messages"`
	Pending  []Execution `json:"pending_actions"`
}

func (s *Service) Conversation(ctx context.Context, userID, id uuid.UUID) (*ConversationDetail, error) {
	c, err := s.conversation(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	d := &ConversationDetail{Conversation: *c, Messages: []Message{}}
	if err := s.db.WithContext(ctx).Where("conversation_id = ?", id).Order("created_at, id").Find(&d.Messages).Error; err != nil {
		return nil, err
	}
	d.Pending, err = s.pending(ctx, userID, id)
	return d, err
}

func (s *Service) DeleteConversation(ctx context.Context, userID, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Conversation{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

func (s *Service) pending(ctx context.Context, userID, convID uuid.UUID) ([]Execution, error) {
	out := []Execution{}
	err := s.db.WithContext(ctx).Where("user_id = ? AND conversation_id = ? AND status = 'pending_approval'", userID, convID).
		Order("created_at").Find(&out).Error
	for i := range out {
		out[i].Summary = s.summary(out[i])
	}
	return out, err
}

func (s *Service) summary(e Execution) string {
	if t, ok := s.tools[e.Tool]; ok && t.Summary != nil {
		return t.Summary(e.Arguments)
	}
	return e.Tool
}

// --- the assistant loop ---

// TurnResult is what one user message produced.
type TurnResult struct {
	Messages []Message   `json:"messages"` // new messages, user's first
	Pending  []Execution `json:"pending_actions"`
}

func (s *Service) Send(ctx context.Context, userID, convID uuid.UUID, text string) (*TurnResult, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxUserMessage {
		return nil, fields.ValidationError{"content": fmt.Sprintf("must be 1 to %d characters", maxUserMessage)}
	}
	if !s.llm.Enabled() {
		return nil, ErrNotConfigured
	}
	settings, err := s.Settings(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !settings.Enabled {
		return nil, ErrDisabled
	}
	conv, err := s.conversation(ctx, userID, convID)
	if err != nil {
		return nil, err
	}
	if err := s.charge(ctx, userID); err != nil {
		return nil, err
	}

	env, err := s.env(ctx, userID)
	if err != nil {
		return nil, err
	}
	res := &TurnResult{Pending: []Execution{}}
	save := func(m *Message) error {
		m.ConversationID = convID
		if err := s.db.WithContext(ctx).Create(m).Error; err != nil {
			return err
		}
		res.Messages = append(res.Messages, *m)
		return nil
	}
	if err := save(&Message{Role: "user", Content: text}); err != nil {
		return nil, err
	}
	if conv.Title == defaultTitle {
		s.db.WithContext(ctx).Model(conv).Update("title", titleFrom(text))
	}

	history, err := s.history(ctx, convID)
	if err != nil {
		return nil, err
	}
	allowed := s.allowedTools(settings)
	msgs := append([]llm.Message{{Role: "system", Content: systemPrompt(env, settings)}}, history...)

	for round := 0; round < maxToolRounds; round++ {
		resp, err := s.llm.Chat(ctx, msgs, allowed)
		if err != nil {
			return res, err
		}
		s.log.Info("ai round", "round", round, "prompt_tokens", resp.Usage.PromptTokens, "completion_tokens", resp.Usage.CompletionTokens, "tool_calls", len(resp.Message.ToolCalls))
		reply := resp.Message
		if len(reply.ToolCalls) == 0 {
			content := strings.TrimSpace(reply.Content)
			if content == "" {
				content = "(No response.)"
			}
			if err := save(&Message{Role: "assistant", Content: content}); err != nil {
				return res, err
			}
			break
		}
		if err := save(&Message{Role: "assistant", Content: reply.Content, ToolCalls: reply.ToolCalls}); err != nil {
			return res, err
		}
		msgs = append(msgs, llm.Message{Role: "assistant", Content: reply.Content, ToolCalls: reply.ToolCalls})
		for _, call := range reply.ToolCalls {
			output, exec := s.runTool(ctx, env, settings, convID, call)
			if exec != nil && exec.Status == "pending_approval" {
				res.Pending = append(res.Pending, *exec)
			}
			id := call.ID
			if err := save(&Message{Role: "tool", Content: output, ToolCallID: &id}); err != nil {
				return res, err
			}
			msgs = append(msgs, llm.Message{Role: "tool", Content: output, ToolCallID: call.ID})
		}
		if round == maxToolRounds-1 {
			msg := "I couldn't finish that within my step limit. Try asking more specifically."
			if err := save(&Message{Role: "assistant", Content: msg}); err != nil {
				return res, err
			}
		}
	}
	s.db.WithContext(ctx).Model(conv).Update("updated_at", time.Now().UTC())
	return res, nil
}

// charge applies the per-user quotas that protect the provider's free tier: a burst limit and a
// daily cap. Chat messages and on-demand reports share them.
func (s *Service) charge(ctx context.Context, userID uuid.UUID) error {
	if ok, retry := s.limiter.Allow(ctx, "ai-minute:"+userID.String(), s.limits.PerMinute, time.Minute); !ok {
		return &llm.RateLimitedError{RetryAfter: retry}
	}
	if ok, _ := s.limiter.Allow(ctx, "ai-day:"+userID.String()+":"+time.Now().UTC().Format(time.DateOnly), s.limits.PerDay, 24*time.Hour); !ok {
		return ErrDailyLimit
	}
	return nil
}

// GenerateReport writes this week's report so far, on request.
func (s *Service) GenerateReport(ctx context.Context, r *Reporter, userID uuid.UUID) (*Report, error) {
	if s.llm.Enabled() {
		if err := s.charge(ctx, userID); err != nil {
			return nil, err
		}
	}
	env, err := s.env(ctx, userID)
	if err != nil {
		return nil, err
	}
	return r.Generate(ctx, userID, env.Today, false, false)
}

// runTool checks permissions, records the call, and either runs it (reads) or parks it for the
// user's approval (changes). It returns the text the model sees as the tool result.
func (s *Service) runTool(ctx context.Context, env *ToolEnv, settings *Settings, convID uuid.UUID, call llm.ToolCall) (string, *Execution) {
	args := json.RawMessage(call.Function.Arguments)
	if !json.Valid(args) {
		args = json.RawMessage("{}")
	}
	exec := &Execution{UserID: env.UserID, ConversationID: &convID, Tool: call.Function.Name, Arguments: args}
	record := func(status string, result any, err error, dur time.Duration) {
		exec.Status = status
		if result != nil {
			b, _ := json.Marshal(result)
			r := truncate(string(b), 4000)
			exec.Result = &r
		}
		if err != nil {
			e := truncate(err.Error(), 500)
			exec.Error = &e
		}
		ms := int(dur.Milliseconds())
		exec.DurationMS = &ms
		if dbErr := s.db.WithContext(ctx).Create(exec).Error; dbErr != nil {
			s.log.Error("ai tool audit write failed", "error", dbErr)
		}
	}

	tool, ok := s.tools[call.Function.Name]
	if !ok {
		record("denied", nil, errors.New("unknown tool"), 0)
		return `{"error":"unknown tool"}`, exec
	}
	exec.Sensitive = tool.Sensitive
	if !slices.Contains(settings.AllowedModules, tool.Module) {
		record("denied", nil, errors.New("module not allowed"), 0)
		return fmt.Sprintf(`{"error":"the user has not allowed the assistant to access %s data"}`, tool.Module), exec
	}
	if tool.Sensitive {
		record("pending_approval", nil, nil, 0)
		exec.Summary = s.summary(*exec)
		out, _ := json.Marshal(map[string]any{
			"status":  "waiting_for_user_approval",
			"action":  exec.Summary,
			"message": "Not done yet; the user sees an Approve button. Tell them in one sentence, quoting the action text above exactly (do not restate dates in your own words), and do not claim it is done.",
		})
		return string(out), exec
	}

	start := time.Now()
	result, err := tool.Run(ctx, env, args)
	if err != nil {
		record("failed", nil, err, time.Since(start))
		out, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(out), exec
	}
	record("executed", map[string]string{"summary": "ok"}, nil, time.Since(start))
	b, err := json.Marshal(result)
	if err != nil {
		return `{"error":"could not encode result"}`, exec
	}
	return truncate(string(b), maxToolResult), exec
}

// Decide approves or rejects a pending action. Approval runs the tool with the user's identity.
func (s *Service) Decide(ctx context.Context, userID, execID uuid.UUID, approve bool) (*Execution, *Message, error) {
	var exec Execution
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", execID, userID).First(&exec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	// Claim it atomically so a double click can't run an action twice.
	newStatus := "rejected"
	if approve {
		newStatus = "approved"
	}
	now := time.Now().UTC()
	claim := s.db.WithContext(ctx).Model(&Execution{}).Where("id = ? AND status = 'pending_approval'", execID).
		Updates(map[string]any{"status": newStatus, "decided_at": now})
	if claim.Error != nil {
		return nil, nil, claim.Error
	}
	if claim.RowsAffected == 0 {
		return nil, nil, ErrAlreadyDecided
	}
	exec.Status, exec.DecidedAt = newStatus, &now
	exec.Summary = s.summary(exec)

	text := "✕ Cancelled: " + exec.Summary
	if approve {
		tool, ok := s.tools[exec.Tool]
		if !ok {
			return nil, nil, fmt.Errorf("unknown tool %q", exec.Tool)
		}
		env, err := s.env(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		start := time.Now()
		result, runErr := tool.Run(ctx, env, exec.Arguments)
		ms := int(time.Since(start).Milliseconds())
		updates := map[string]any{"duration_ms": ms}
		if runErr != nil {
			exec.Status = "failed"
			e := truncate(runErr.Error(), 500)
			exec.Error = &e
			updates["status"], updates["error"] = "failed", e
			text = "⚠ Couldn't do it: " + exec.Summary + " (" + e + ")"
		} else {
			b, _ := json.Marshal(result)
			r := truncate(string(b), 4000)
			exec.Result = &r
			updates["result"] = r
			text = "✓ Done: " + exec.Summary
			s.audit(ctx, userID, exec)
		}
		s.db.WithContext(ctx).Model(&Execution{}).Where("id = ?", execID).Updates(updates)
	}

	var msg *Message
	if exec.ConversationID != nil {
		msg = &Message{ConversationID: *exec.ConversationID, Role: "assistant", Content: text}
		if err := s.db.WithContext(ctx).Create(msg).Error; err != nil {
			return &exec, nil, err
		}
	}
	return &exec, msg, nil
}

func (s *Service) audit(ctx context.Context, userID uuid.UUID, exec Execution) {
	meta, _ := json.Marshal(map[string]any{"execution_id": exec.ID, "arguments": exec.Arguments})
	err := s.db.WithContext(ctx).Exec(`INSERT INTO audit_logs (user_id, actor, action, entity_type, metadata) VALUES (?, 'ai', ?, 'ai_tool_execution', ?)`,
		userID, "ai."+exec.Tool, string(meta)).Error
	if err != nil {
		s.log.Error("audit log write failed", "error", err)
	}
}

// Executions lists recent tool calls for the activity/audit view.
func (s *Service) Executions(ctx context.Context, userID uuid.UUID, limit int) ([]Execution, error) {
	out := []Execution{}
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Limit(limit).Find(&out).Error
	for i := range out {
		out[i].Summary = s.summary(out[i])
	}
	return out, err
}

func (s *Service) Status() map[string]any {
	return map[string]any{"configured": s.llm.Enabled(), "model": s.llm.Model(), "daily_limit": s.limits.PerDay}
}

// --- helpers ---

func (s *Service) allowedTools(st *Settings) []llm.Tool {
	var out []llm.Tool
	for _, name := range s.order {
		t := s.tools[name]
		if slices.Contains(st.AllowedModules, t.Module) {
			out = append(out, llm.Tool{Type: "function", Function: llm.ToolFunction{Name: t.Name, Description: t.Description, Parameters: t.Params}})
		}
	}
	return out
}

// history returns the most recent messages in provider shape, never starting with a tool reply
// whose assistant call was cut off (providers reject that).
func (s *Service) history(ctx context.Context, convID uuid.UUID) ([]llm.Message, error) {
	var rows []Message
	if err := s.db.WithContext(ctx).Where("conversation_id = ?", convID).Order("created_at DESC, id DESC").
		Limit(historyMessages).Find(&rows).Error; err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	for len(rows) > 0 && rows[0].Role != "user" {
		rows = rows[1:]
	}
	out := make([]llm.Message, 0, len(rows))
	for _, m := range rows {
		lm := llm.Message{Role: m.Role, Content: m.Content, ToolCalls: m.ToolCalls}
		if m.ToolCallID != nil {
			lm.ToolCallID = *m.ToolCallID
		}
		if m.Role == "tool" {
			lm.Content = truncate(lm.Content, resultForModel)
		}
		out = append(out, lm)
	}
	return out, nil
}

func (s *Service) env(ctx context.Context, userID uuid.UUID) (*ToolEnv, error) {
	return loadEnv(ctx, s.db, userID)
}

func loadEnv(ctx context.Context, db *gorm.DB, userID uuid.UUID) (*ToolEnv, error) {
	var p struct {
		Timezone, Currency, DisplayName string
	}
	if err := db.WithContext(ctx).Raw(`SELECT p.timezone, p.currency, u.display_name FROM users u
		JOIN user_profiles p ON p.user_id = u.id WHERE u.id = ?`, userID).Scan(&p).Error; err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil || p.Timezone == "" {
		loc = time.UTC
	}
	y, m, d := time.Now().In(loc).Date()
	return &ToolEnv{UserID: userID, Today: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Location: loc, Currency: p.Currency, name: p.DisplayName}, nil
}

func titleFrom(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	if utf8.RuneCountInString(line) > 60 {
		line = string([]rune(line)[:57]) + "…"
	}
	return line
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…(truncated)"
}
