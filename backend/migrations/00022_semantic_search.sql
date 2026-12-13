-- +goose Up
-- Semantic search (SOP §6.6, decision 29): text chunks of notes, bookmarks, learning resources
-- and documents with their embedding vectors. pgvector would need a custom database image, so
-- vectors are stored as real[] and compared in the API; at personal scale that's milliseconds.
CREATE TABLE knowledge_chunks (
    source_type  text NOT NULL CHECK (source_type IN ('note', 'bookmark', 'resource', 'document')),
    source_id    uuid NOT NULL,
    chunk        int NOT NULL,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text         text NOT NULL,
    vector       real[] NOT NULL,
    content_hash text NOT NULL, -- of the whole source text: re-index when it changes
    model        text NOT NULL,
    indexed_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source_type, source_id, chunk)
);
CREATE INDEX knowledge_chunks_user_idx ON knowledge_chunks (user_id);

-- AI document summaries.
ALTER TABLE documents ADD COLUMN summary text, ADD COLUMN summarized_at timestamptz;

-- +goose Down
ALTER TABLE documents DROP COLUMN summary, DROP COLUMN summarized_at;
DROP TABLE knowledge_chunks;
