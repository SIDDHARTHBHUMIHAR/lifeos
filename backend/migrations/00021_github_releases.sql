-- +goose Up
-- Release tracking (SOP §6.2 advanced features).
CREATE TABLE github_releases (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id uuid NOT NULL REFERENCES github_repositories (id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    github_id     bigint NOT NULL,
    tag_name      text NOT NULL,
    name          text,
    draft         boolean NOT NULL DEFAULT false,
    prerelease    boolean NOT NULL DEFAULT false,
    html_url      text NOT NULL,
    published_at  timestamptz,
    UNIQUE (repository_id, github_id)
);
CREATE INDEX github_releases_user_published_idx ON github_releases (user_id, published_at DESC);

-- +goose Down
DROP TABLE github_releases;
