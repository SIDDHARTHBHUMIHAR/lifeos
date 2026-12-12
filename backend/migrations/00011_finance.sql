-- +goose Up

-- One currency per user (decision 21). Amounts everywhere are integers in the currency's minor
-- unit (paise for INR), never floats. Changing currency does not convert existing amounts.
ALTER TABLE user_profiles ADD COLUMN currency text NOT NULL DEFAULT 'INR' CHECK (currency ~ '^[A-Z]{3}$');

CREATE TABLE finance_categories (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('income', 'expense')),
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 50),
    color       text NOT NULL DEFAULT 'blue',
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX finance_categories_name_idx ON finance_categories (user_id, kind, lower(name));

CREATE TABLE transactions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('income', 'expense')),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    occurred_on  date NOT NULL,
    category_id  uuid REFERENCES finance_categories (id) ON DELETE SET NULL,
    description  text NOT NULL CHECK (length(description) BETWEEN 1 AND 200),
    notes        text,
    tags         text[] NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX transactions_user_date_idx ON transactions (user_id, occurred_on DESC);
CREATE INDEX transactions_user_category_idx ON transactions (user_id, category_id, occurred_on);
CREATE TRIGGER transactions_set_updated_at BEFORE UPDATE ON transactions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Monthly budgets: one per expense category, plus at most one overall budget (category NULL).
CREATE TABLE budgets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id  uuid REFERENCES finance_categories (id) ON DELETE CASCADE,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (user_id, category_id)
);
CREATE TRIGGER budgets_set_updated_at BEFORE UPDATE ON budgets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE savings_goals (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    target_minor bigint NOT NULL CHECK (target_minor > 0),
    saved_minor  bigint NOT NULL DEFAULT 0 CHECK (saved_minor >= 0),
    target_date  date,
    color        text NOT NULL DEFAULT 'green',
    achieved_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER savings_goals_set_updated_at BEFORE UPDATE ON savings_goals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS savings_goals;
DROP TABLE IF EXISTS budgets;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS finance_categories;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS currency;
