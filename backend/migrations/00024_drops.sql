-- +goose Up
-- Drop (decision 31): files, text and links sent between the owner's own devices. Drops expire
-- after a few days unless kept; files live in the same storage as documents.
CREATE TABLE drops (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('file', 'text')),
    filename     text,
    content_type text,
    size_bytes   bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    sha256       text,
    storage_key  text,
    text         text CHECK (length(text) <= 100000),
    device       text NOT NULL DEFAULT '',
    expires_at   timestamptz, -- NULL: kept
    created_at   timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'file') = (storage_key IS NOT NULL)),
    CHECK (kind <> 'text' OR text IS NOT NULL)
);
CREATE INDEX drops_user_idx ON drops (user_id, created_at DESC);
CREATE INDEX drops_expiry_idx ON drops (expires_at) WHERE expires_at IS NOT NULL;

-- +goose Down
DROP TABLE drops;
