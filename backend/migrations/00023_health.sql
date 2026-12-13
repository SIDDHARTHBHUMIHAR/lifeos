-- +goose Up
-- Personal access tokens (decision 30): for clients that can't sign in with a browser, such as
-- an iPhone Shortcut sending Apple Health data. Only a SHA-256 of the token is stored.
CREATE TABLE api_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    token_hash   text NOT NULL UNIQUE,
    prefix       text NOT NULL, -- the first characters, so the owner can tell tokens apart
    scopes       text[] NOT NULL DEFAULT '{}',
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);

-- Daily health totals imported from Apple Health (steps, rings, sleep…). NULL: not sent.
CREATE TABLE health_daily (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day          date NOT NULL,
    steps        integer CHECK (steps >= 0),
    distance_km  double precision CHECK (distance_km >= 0),
    active_kcal  double precision CHECK (active_kcal >= 0),
    exercise_min double precision CHECK (exercise_min >= 0),
    stand_hours  double precision CHECK (stand_hours >= 0),
    flights      integer CHECK (flights >= 0),
    sleep_hours  double precision CHECK (sleep_hours >= 0),
    resting_hr   double precision CHECK (resting_hr > 0),
    weight_kg    double precision CHECK (weight_kg > 0),
    source       text NOT NULL DEFAULT 'apple_health',
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);

-- Habits can complete themselves when a health number reaches a target (e.g. 8,000 steps).
ALTER TABLE habits
    ADD COLUMN health_metric text CHECK (health_metric IN ('steps', 'distance_km', 'active_kcal', 'exercise_min', 'stand_hours', 'flights', 'sleep_hours')),
    ADD COLUMN health_target double precision CHECK (health_target > 0),
    ADD CONSTRAINT habits_health_pair CHECK ((health_metric IS NULL) = (health_target IS NULL));

-- Daily targets shown on the Health page ({} = defaults).
ALTER TABLE user_profiles ADD COLUMN health_goals jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN health_goals;
ALTER TABLE habits DROP CONSTRAINT habits_health_pair, DROP COLUMN health_target, DROP COLUMN health_metric;
DROP TABLE health_daily;
DROP TABLE api_tokens;
