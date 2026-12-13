-- +goose Up
-- Error tracking (SOP §5, §16): server errors, panics, failed jobs and browser errors, grouped
-- by fingerprint so a repeating error is one row with a count.
CREATE TABLE error_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    fingerprint     text NOT NULL UNIQUE,
    source          text NOT NULL CHECK (source IN ('api', 'worker', 'web')),
    route           text NOT NULL,
    message         text NOT NULL,
    count           bigint NOT NULL DEFAULT 1,
    first_seen      timestamptz NOT NULL DEFAULT now(),
    last_seen       timestamptz NOT NULL DEFAULT now(),
    last_request_id text
);
CREATE INDEX error_events_last_seen_idx ON error_events (last_seen DESC);

-- +goose Down
DROP TABLE error_events;
