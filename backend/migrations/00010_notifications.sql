-- +goose Up

CREATE TABLE notifications (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL,
    title        text NOT NULL,
    body         text,
    link         text, -- frontend path, e.g. /calendar
    -- Producers set a deterministic key ("event:<id>:<occurrence>:<minutes>") so a reminder
    -- scanned twice, or a retried job, never notifies twice.
    dedupe_key   text,
    in_app       boolean NOT NULL DEFAULT true,
    read_at      timestamptz,
    email_status text CHECK (email_status IN ('pending', 'sent', 'failed', 'skipped')),
    emailed_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX notifications_dedupe_idx ON notifications (user_id, dedupe_key) WHERE dedupe_key IS NOT NULL;
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC) WHERE in_app;
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE in_app AND read_at IS NULL;

-- Per-kind channel choices: {"event_reminder": {"in_app": true, "email": true}, ...}.
-- Missing kinds fall back to application defaults.
CREATE TABLE notification_preferences (
    user_id          uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    channels         jsonb NOT NULL DEFAULT '{}',
    digest_enabled   boolean NOT NULL DEFAULT false,
    digest_hour      smallint NOT NULL DEFAULT 8 CHECK (digest_hour BETWEEN 0 AND 23),
    last_digest_date date,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS notifications;
