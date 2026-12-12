-- +goose Up

CREATE TABLE projects (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description text,
    color       text NOT NULL DEFAULT 'blue',
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX projects_user_name_idx ON projects (user_id, lower(name));
CREATE TRIGGER projects_set_updated_at BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE task_categories (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 50),
    color      text NOT NULL DEFAULT 'blue',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX task_categories_user_name_idx ON task_categories (user_id, lower(name));

-- Status columns are fixed (decision 17): todo -> in_progress -> blocked -> done.
-- Due date/time are in the user's own timezone (user_profiles.timezone): a task is "due Friday"
-- wherever the user is. Reminders (3d) turn them into instants.
-- Recurring tasks: completing one creates the next occurrence (same series_id); the completed
-- row stays as history.
CREATE TABLE tasks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    project_id  uuid REFERENCES projects (id) ON DELETE SET NULL,
    category_id uuid REFERENCES task_categories (id) ON DELETE SET NULL,
    title       text NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    description text,
    status      text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'blocked', 'done')),
    priority    smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 4), -- none, low, medium, high, urgent
    tags        text[] NOT NULL DEFAULT '{}',
    due_date    date,
    due_time    time,
    recurrence  jsonb,
    series_id   uuid,
    position    double precision NOT NULL DEFAULT 0, -- order within a status column
    completed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (due_time IS NULL OR due_date IS NOT NULL),
    CHECK (recurrence IS NULL OR due_date IS NOT NULL),
    CHECK ((status = 'done') = (completed_at IS NOT NULL))
);
CREATE INDEX tasks_user_status_idx ON tasks (user_id, status, position);
CREATE INDEX tasks_user_due_idx ON tasks (user_id, due_date) WHERE status <> 'done';
CREATE INDEX tasks_user_completed_idx ON tasks (user_id, completed_at) WHERE completed_at IS NOT NULL;
CREATE INDEX tasks_project_idx ON tasks (project_id);
CREATE INDEX tasks_tags_idx ON tasks USING gin (tags);
CREATE TRIGGER tasks_set_updated_at BEFORE UPDATE ON tasks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS task_categories;
DROP TABLE IF EXISTS projects;
