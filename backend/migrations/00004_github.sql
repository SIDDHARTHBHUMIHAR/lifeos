-- +goose Up
-- Synced GitHub data. Every row hangs off an integration, so disconnecting GitHub deletes it all.
-- user_id is denormalised onto each table so ownership checks never need a join.

CREATE TABLE github_repositories (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    integration_id    uuid NOT NULL REFERENCES integrations (id) ON DELETE CASCADE,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    github_id         bigint NOT NULL,
    full_name         text NOT NULL,
    name              text NOT NULL,
    owner_login       text NOT NULL,
    private           boolean NOT NULL,
    fork              boolean NOT NULL,
    archived          boolean NOT NULL,
    description       text,
    html_url          text NOT NULL,
    default_branch    text,
    language          text,
    languages         jsonb NOT NULL DEFAULT '{}',
    stargazers        int NOT NULL DEFAULT 0,
    forks             int NOT NULL DEFAULT 0,
    open_issues       int NOT NULL DEFAULT 0,
    pushed_at         timestamptz,
    github_created_at timestamptz NOT NULL,
    github_updated_at timestamptz NOT NULL,
    synced_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (integration_id, github_id)
);
CREATE INDEX github_repositories_user_idx ON github_repositories (user_id, pushed_at DESC);

CREATE TABLE github_commits (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id uuid NOT NULL REFERENCES github_repositories (id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    sha           text NOT NULL,
    message       text NOT NULL,
    html_url      text NOT NULL,
    authored_at   timestamptz NOT NULL,
    UNIQUE (repository_id, sha)
);
CREATE INDEX github_commits_user_idx ON github_commits (user_id, authored_at DESC);

CREATE TABLE github_pull_requests (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id     uuid NOT NULL REFERENCES github_repositories (id) ON DELETE CASCADE,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    github_id         bigint NOT NULL,
    number            int NOT NULL,
    title             text NOT NULL,
    state             text NOT NULL,
    draft             boolean NOT NULL DEFAULT false,
    author_login      text NOT NULL,
    html_url          text NOT NULL,
    github_created_at timestamptz NOT NULL,
    github_updated_at timestamptz NOT NULL,
    closed_at         timestamptz,
    merged_at         timestamptz,
    UNIQUE (repository_id, github_id)
);
CREATE INDEX github_pull_requests_user_idx ON github_pull_requests (user_id, github_updated_at DESC);

CREATE TABLE github_issues (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id     uuid NOT NULL REFERENCES github_repositories (id) ON DELETE CASCADE,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    github_id         bigint NOT NULL,
    number            int NOT NULL,
    title             text NOT NULL,
    state             text NOT NULL,
    author_login      text NOT NULL,
    html_url          text NOT NULL,
    github_created_at timestamptz NOT NULL,
    github_updated_at timestamptz NOT NULL,
    closed_at         timestamptz,
    UNIQUE (repository_id, github_id)
);
CREATE INDEX github_issues_user_idx ON github_issues (user_id, github_updated_at DESC);

CREATE TABLE github_workflow_runs (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id     uuid NOT NULL REFERENCES github_repositories (id) ON DELETE CASCADE,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    github_id         bigint NOT NULL,
    name              text NOT NULL,
    event             text NOT NULL,
    status            text NOT NULL,
    conclusion        text,
    head_branch       text,
    html_url          text NOT NULL,
    run_started_at    timestamptz,
    github_updated_at timestamptz NOT NULL,
    UNIQUE (repository_id, github_id)
);
CREATE INDEX github_workflow_runs_user_idx ON github_workflow_runs (user_id, github_updated_at DESC);

-- GitHub's contribution calendar (commits, PRs, issues, reviews per day), as GitHub counts them.
CREATE TABLE github_contribution_days (
    integration_id uuid NOT NULL REFERENCES integrations (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day            date NOT NULL,
    count          int NOT NULL,
    PRIMARY KEY (integration_id, day)
);

-- +goose Down
DROP TABLE IF EXISTS github_contribution_days;
DROP TABLE IF EXISTS github_workflow_runs;
DROP TABLE IF EXISTS github_issues;
DROP TABLE IF EXISTS github_pull_requests;
DROP TABLE IF EXISTS github_commits;
DROP TABLE IF EXISTS github_repositories;
