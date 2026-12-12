-- +goose Up

-- Goals measure progress one of three ways:
--   milestone: share of milestones completed
--   numeric:   current_value / target_value (updated by the user), e.g. 12 / 20 books
--   coding:    a metric summed from developer_daily_stats over a period, e.g. 40 problems this month
CREATE TABLE goals (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title         text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description   text,
    kind          text NOT NULL CHECK (kind IN ('milestone', 'numeric', 'coding')),
    color         text NOT NULL DEFAULT 'blue',
    target_value  double precision CHECK (target_value IS NULL OR target_value > 0),
    current_value double precision NOT NULL DEFAULT 0,
    unit          text,
    metric        text CHECK (metric IN ('commits', 'problems_solved', 'active_days', 'github_contributions')),
    period        text CHECK (period IN ('week', 'month', 'custom')),
    start_date    date,
    target_date   date,
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'achieved', 'abandoned')),
    achieved_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (kind <> 'numeric' OR target_value IS NOT NULL),
    CHECK (kind <> 'coding' OR (target_value IS NOT NULL AND metric IS NOT NULL AND period IS NOT NULL)),
    CHECK (period <> 'custom' OR (start_date IS NOT NULL AND target_date IS NOT NULL))
);
CREATE INDEX goals_user_idx ON goals (user_id, status);
CREATE TRIGGER goals_set_updated_at BEFORE UPDATE ON goals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE milestones (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    goal_id      uuid NOT NULL REFERENCES goals (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    due_date     date,
    position     int NOT NULL DEFAULT 0,
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX milestones_goal_idx ON milestones (goal_id, position);

-- Habits are scheduled one of three ways:
--   daily:     every day
--   weekdays:  on chosen weekdays (0 = Sunday ... 6 = Saturday)
--   weekly:    target_per_week times in any days of the week (weeks start Monday)
CREATE TABLE habits (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    goal_id         uuid REFERENCES goals (id) ON DELETE SET NULL,
    name            text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description     text,
    color           text NOT NULL DEFAULT 'blue',
    schedule        text NOT NULL CHECK (schedule IN ('daily', 'weekdays', 'weekly')),
    weekdays        smallint[] NOT NULL DEFAULT '{}',
    target_per_week smallint CHECK (target_per_week BETWEEN 1 AND 7),
    archived_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (schedule <> 'weekdays' OR cardinality(weekdays) > 0),
    CHECK (schedule <> 'weekly' OR target_per_week IS NOT NULL)
);
CREATE INDEX habits_user_idx ON habits (user_id) WHERE archived_at IS NULL;
CREATE TRIGGER habits_set_updated_at BEFORE UPDATE ON habits
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One row per habit per day (the user's local date) it was done.
CREATE TABLE habit_logs (
    habit_id   uuid NOT NULL REFERENCES habits (id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day        date NOT NULL,
    note       text,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, day)
);
CREATE INDEX habit_logs_user_day_idx ON habit_logs (user_id, day);

-- +goose Down
DROP TABLE IF EXISTS habit_logs;
DROP TABLE IF EXISTS habits;
DROP TABLE IF EXISTS milestones;
DROP TABLE IF EXISTS goals;
