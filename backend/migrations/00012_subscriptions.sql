-- +goose Up
-- Subscriptions and other recurring payments (rent, SIPs, EMIs). Renewal dates are computed
-- from started_on, so a plan billed on the 31st returns to the 31st after short months.
CREATE TABLE subscriptions (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    amount_minor       bigint NOT NULL CHECK (amount_minor > 0),
    cycle              text NOT NULL CHECK (cycle IN ('weekly', 'monthly', 'quarterly', 'yearly')),
    started_on         date NOT NULL,
    next_renewal       date NOT NULL,
    category_id        uuid REFERENCES finance_categories (id) ON DELETE SET NULL,
    auto_log           boolean NOT NULL DEFAULT true, -- record each payment as an expense
    remind_days_before smallint CHECK (remind_days_before BETWEEN 0 AND 30),
    status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'cancelled')),
    url                text,
    notes              text,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscriptions_due_idx ON subscriptions (next_renewal) WHERE status = 'active';
CREATE TRIGGER subscriptions_set_updated_at BEFORE UPDATE ON subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE transactions ADD COLUMN subscription_id uuid REFERENCES subscriptions (id) ON DELETE SET NULL;
-- One logged payment per subscription per date, so a retried renewal job can't double-charge.
CREATE UNIQUE INDEX transactions_subscription_date_idx ON transactions (subscription_id, occurred_on)
    WHERE subscription_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS transactions_subscription_date_idx;
ALTER TABLE transactions DROP COLUMN IF EXISTS subscription_id;
DROP TABLE IF EXISTS subscriptions;
