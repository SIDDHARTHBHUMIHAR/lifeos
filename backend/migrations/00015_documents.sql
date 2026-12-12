-- +goose Up
-- Uploaded files. Bytes live in the storage backend under storage_key (server-generated);
-- filename is only a display name.
CREATE TABLE documents (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    note_id      uuid REFERENCES notes (id) ON DELETE SET NULL,
    filename     text NOT NULL CHECK (length(filename) BETWEEN 1 AND 255),
    content_type text NOT NULL,
    size_bytes   bigint NOT NULL CHECK (size_bytes > 0),
    sha256       text NOT NULL,
    storage_key  text NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    search       tsvector GENERATED ALWAYS AS (to_tsvector('simple', replace(replace(filename, '_', ' '), '-', ' '))) STORED
);
CREATE INDEX documents_user_idx ON documents (user_id, created_at DESC);
CREATE INDEX documents_note_idx ON documents (note_id);
CREATE INDEX documents_search_idx ON documents USING gin (search);

-- +goose Down
DROP TABLE IF EXISTS documents;
