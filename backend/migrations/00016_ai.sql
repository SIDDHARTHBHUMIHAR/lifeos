-- +goose Up

-- Per-user AI settings: the assistant can only read modules listed here (decision 24).
CREATE TABLE ai_settings (
    user_id         uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    enabled         boolean NOT NULL DEFAULT true,
    allowed_modules text[] NOT NULL DEFAULT '{planning,developer,finance,knowledge}',
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_conversations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title      text NOT NULL DEFAULT 'New conversation',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_conversations_user_idx ON ai_conversations (user_id, updated_at DESC);
CREATE TRIGGER ai_conversations_set_updated_at BEFORE UPDATE ON ai_conversations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Messages in the provider-neutral (OpenAI chat) shape: user / assistant (+ tool_calls) / tool.
CREATE TABLE ai_messages (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id uuid NOT NULL REFERENCES ai_conversations (id) ON DELETE CASCADE,
    role            text NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    content         text NOT NULL DEFAULT '',
    tool_calls      jsonb,
    tool_call_id    text,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_messages_conversation_idx ON ai_messages (conversation_id, created_at);

-- Every tool call the assistant makes, for audit and for approving actions that change data.
CREATE TABLE ai_tool_executions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    conversation_id uuid REFERENCES ai_conversations (id) ON DELETE SET NULL,
    tool            text NOT NULL,
    arguments       jsonb NOT NULL DEFAULT '{}',
    sensitive       boolean NOT NULL,
    status          text NOT NULL CHECK (status IN ('executed', 'pending_approval', 'approved', 'rejected', 'denied', 'failed')),
    result          text,
    error           text,
    duration_ms     int,
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz
);
CREATE INDEX ai_tool_executions_user_idx ON ai_tool_executions (user_id, created_at DESC);
CREATE INDEX ai_tool_executions_pending_idx ON ai_tool_executions (conversation_id) WHERE status = 'pending_approval';

-- General audit trail (SOP §13): who did what to which entity. Starts with AI-initiated changes.
CREATE TABLE audit_logs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid REFERENCES users (id) ON DELETE CASCADE,
    actor       text NOT NULL, -- 'user' | 'ai' | 'system'
    action      text NOT NULL,
    entity_type text,
    entity_id   uuid,
    metadata    jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_user_idx ON audit_logs (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS ai_tool_executions;
DROP TABLE IF EXISTS ai_messages;
DROP TABLE IF EXISTS ai_conversations;
DROP TABLE IF EXISTS ai_settings;
