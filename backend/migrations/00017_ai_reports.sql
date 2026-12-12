-- +goose Up
ALTER TABLE ai_settings ADD COLUMN weekly_report boolean NOT NULL DEFAULT true;

-- One AI report per user per week (Monday start). The report itself is a note, so it is
-- searchable and editable like any other; deleting the note keeps this row (no re-send).
CREATE TABLE ai_reports (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL DEFAULT 'weekly' CHECK (kind IN ('weekly')),
    period_start date NOT NULL,
    period_end   date NOT NULL,
    note_id      uuid REFERENCES notes (id) ON DELETE SET NULL,
    ai_summary   boolean NOT NULL DEFAULT false, -- false when the AI was unavailable (numbers only)
    complete     boolean NOT NULL DEFAULT false, -- true once generated after the week ended
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, kind, period_start)
);

-- +goose Down
DROP TABLE ai_reports;
ALTER TABLE ai_settings DROP COLUMN weekly_report;
