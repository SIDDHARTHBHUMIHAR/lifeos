-- +goose Up
-- Knowledge hub. Each table keeps a generated tsvector for full-text search (title weighted
-- above body). Semantic search (pgvector) comes with the AI phase.

CREATE TABLE notes (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title       text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    body        text NOT NULL DEFAULT '' CHECK (length(body) <= 100000), -- Markdown
    tags        text[] NOT NULL DEFAULT '{}',
    pinned      boolean NOT NULL DEFAULT false,
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    search      tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', title), 'A') || setweight(to_tsvector('english', body), 'B')
    ) STORED
);
CREATE INDEX notes_user_idx ON notes (user_id, pinned DESC, updated_at DESC);
CREATE INDEX notes_search_idx ON notes USING gin (search);
CREATE INDEX notes_tags_idx ON notes USING gin (tags);
CREATE TRIGGER notes_set_updated_at BEFORE UPDATE ON notes FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE bookmarks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    url         text NOT NULL CHECK (length(url) <= 2048),
    title       text NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    description text,
    tags        text[] NOT NULL DEFAULT '{}',
    read_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    search      tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', title), 'A') || setweight(to_tsvector('english', coalesce(description, '')), 'B')
        || setweight(to_tsvector('simple', url), 'C')
    ) STORED,
    UNIQUE (user_id, url)
);
CREATE INDEX bookmarks_search_idx ON bookmarks USING gin (search);
CREATE TRIGGER bookmarks_set_updated_at BEFORE UPDATE ON bookmarks FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Books, courses, articles, videos, podcasts. status = 'want' is the reading/learning list.
CREATE TABLE learning_resources (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('book', 'course', 'article', 'video', 'podcast', 'other')),
    title            text NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    creator          text, -- author, instructor, channel
    url              text CHECK (length(url) <= 2048),
    status           text NOT NULL DEFAULT 'want' CHECK (status IN ('want', 'in_progress', 'done', 'dropped')),
    progress_current int NOT NULL DEFAULT 0 CHECK (progress_current >= 0),
    progress_total   int CHECK (progress_total > 0),
    unit             text, -- pages, lessons, chapters, minutes
    rating           smallint CHECK (rating BETWEEN 1 AND 5),
    notes            text,
    tags             text[] NOT NULL DEFAULT '{}',
    started_on       date,
    finished_on      date,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    search           tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', title), 'A') || setweight(to_tsvector('english', coalesce(creator, '')), 'B')
        || setweight(to_tsvector('english', coalesce(notes, '')), 'C')
    ) STORED
);
CREATE INDEX learning_resources_user_idx ON learning_resources (user_id, status);
CREATE INDEX learning_resources_search_idx ON learning_resources USING gin (search);
CREATE TRIGGER learning_resources_set_updated_at BEFORE UPDATE ON learning_resources FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS learning_resources;
DROP TABLE IF EXISTS bookmarks;
DROP TABLE IF EXISTS notes;
