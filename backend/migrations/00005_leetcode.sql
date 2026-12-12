-- +goose Up

-- Latest public profile snapshot for a connected LeetCode username (one per integration).
CREATE TABLE leetcode_profiles (
    integration_id          uuid PRIMARY KEY REFERENCES integrations (id) ON DELETE CASCADE,
    user_id                 uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    username                text NOT NULL,
    ranking                 int,
    solved_easy             int NOT NULL DEFAULT 0,
    solved_medium           int NOT NULL DEFAULT 0,
    solved_hard             int NOT NULL DEFAULT 0,
    questions_easy          int NOT NULL DEFAULT 0,
    questions_medium        int NOT NULL DEFAULT 0,
    questions_hard          int NOT NULL DEFAULT 0,
    accepted_submissions    int NOT NULL DEFAULT 0,
    total_submissions       int NOT NULL DEFAULT 0,
    total_active_days       int NOT NULL DEFAULT 0,
    contests_attended       int NOT NULL DEFAULT 0,
    contest_rating          double precision,
    contest_global_ranking  int,
    contest_top_percentage  double precision,
    synced_at               timestamptz NOT NULL DEFAULT now()
);

-- Accepted submissions: synced from LeetCode (integration_id set, cascades on disconnect)
-- or entered manually (integration_id NULL, kept when LeetCode is disconnected).
CREATE TABLE leetcode_submissions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    integration_id uuid REFERENCES integrations (id) ON DELETE CASCADE,
    source         text NOT NULL CHECK (source IN ('sync', 'manual')),
    external_id    text,
    title          text NOT NULL,
    title_slug     text,
    difficulty     text CHECK (difficulty IN ('Easy', 'Medium', 'Hard')),
    language       text,
    notes          text,
    submitted_at   timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK ((source = 'sync') = (integration_id IS NOT NULL AND external_id IS NOT NULL))
);
CREATE UNIQUE INDEX leetcode_submissions_external_idx ON leetcode_submissions (integration_id, external_id)
    WHERE external_id IS NOT NULL;
CREATE INDEX leetcode_submissions_user_idx ON leetcode_submissions (user_id, submitted_at DESC);

-- Submissions per day from LeetCode's public calendar (all submissions, not only accepted).
CREATE TABLE leetcode_calendar_days (
    integration_id uuid NOT NULL REFERENCES integrations (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day            date NOT NULL,
    count          int NOT NULL,
    PRIMARY KEY (integration_id, day)
);

-- +goose Down
DROP TABLE IF EXISTS leetcode_calendar_days;
DROP TABLE IF EXISTS leetcode_submissions;
DROP TABLE IF EXISTS leetcode_profiles;
