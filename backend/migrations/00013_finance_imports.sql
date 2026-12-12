-- +goose Up
CREATE TABLE import_batches (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    filename      text NOT NULL,
    rows_imported int NOT NULL,
    rows_skipped  int NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX import_batches_user_idx ON import_batches (user_id, created_at DESC);

-- Undoing an import deletes its batch, and its transactions with it.
ALTER TABLE transactions ADD COLUMN import_id uuid REFERENCES import_batches (id) ON DELETE CASCADE;
-- Fingerprint of an imported row, so importing the same file twice adds nothing.
ALTER TABLE transactions ADD COLUMN import_hash text;
CREATE UNIQUE INDEX transactions_import_hash_idx ON transactions (user_id, import_hash) WHERE import_hash IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS transactions_import_hash_idx;
ALTER TABLE transactions DROP COLUMN IF EXISTS import_hash;
ALTER TABLE transactions DROP COLUMN IF EXISTS import_id;
DROP TABLE IF EXISTS import_batches;
