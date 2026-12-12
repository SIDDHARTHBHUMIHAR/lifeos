-- +goose Up

-- Accounts created through "Sign in with GitHub" have no password.
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

-- External identities that can sign a user in.
CREATE TABLE oauth_accounts (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         text NOT NULL,
    provider_user_id text NOT NULL,
    provider_login   text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_user_id),
    UNIQUE (user_id, provider)
);
CREATE TRIGGER oauth_accounts_set_updated_at BEFORE UPDATE ON oauth_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One row per connected data source per user.
CREATE TABLE integrations (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id               uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider              text NOT NULL,
    status                text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'error', 'reauth_required')),
    external_account_id   text,
    external_account_name text,
    permissions           jsonb NOT NULL DEFAULT '{}',
    settings              jsonb NOT NULL DEFAULT '{}',
    last_sync_started_at  timestamptz,
    last_success_at       timestamptz,
    last_failure_at       timestamptz,
    last_error            text,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, provider)
);
CREATE TRIGGER integrations_set_updated_at BEFORE UPDATE ON integrations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Tokens are AES-256-GCM sealed by the application (see internal/platform/encryption);
-- the database never sees plaintext. Kept apart from integrations so normal reads never load them.
CREATE TABLE integration_credentials (
    integration_id uuid PRIMARY KEY REFERENCES integrations (id) ON DELETE CASCADE,
    key_id         text NOT NULL,
    ciphertext     bytea NOT NULL,
    expires_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER integration_credentials_set_updated_at BEFORE UPDATE ON integration_credentials
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Execution log: one row per sync attempt.
CREATE TABLE sync_history (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    integration_id uuid NOT NULL REFERENCES integrations (id) ON DELETE CASCADE,
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    trigger        text NOT NULL CHECK (trigger IN ('connect', 'manual', 'schedule', 'webhook')),
    status         text NOT NULL CHECK (status IN ('running', 'succeeded', 'failed')),
    attempt        int NOT NULL DEFAULT 1,
    stats          jsonb NOT NULL DEFAULT '{}',
    error          text,
    started_at     timestamptz NOT NULL DEFAULT now(),
    finished_at    timestamptz
);
CREATE INDEX sync_history_integration_idx ON sync_history (integration_id, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS sync_history;
DROP TABLE IF EXISTS integration_credentials;
DROP TABLE IF EXISTS integrations;
DROP TABLE IF EXISTS oauth_accounts;
UPDATE users SET password_hash = '' WHERE password_hash IS NULL;
ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;
