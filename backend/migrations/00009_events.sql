-- +goose Up
-- Calendar events. Times are instants (timestamptz). A recurring event repeats in its own
-- `timezone`, so a 09:00 weekly meeting stays at 09:00 local time across DST changes.
-- All-day events start at local midnight and end at the following midnight after their last day.
CREATE TABLE events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title            text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description      text,
    location         text,
    color            text NOT NULL DEFAULT 'blue',
    all_day          boolean NOT NULL DEFAULT false,
    starts_at        timestamptz NOT NULL,
    ends_at          timestamptz NOT NULL,
    timezone         text NOT NULL,
    recurrence       jsonb,
    reminder_minutes int[] NOT NULL DEFAULT '{}', -- minutes before start; delivered in 3d
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at >= starts_at)
);
CREATE INDEX events_user_start_idx ON events (user_id, starts_at);
CREATE INDEX events_user_recurring_idx ON events (user_id) WHERE recurrence IS NOT NULL;
CREATE TRIGGER events_set_updated_at BEFORE UPDATE ON events
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS events;
