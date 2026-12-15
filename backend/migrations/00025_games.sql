-- +goose Up
-- Games (decision 32): a small arcade corner. One row per user and game keeps the best run, so
-- the record follows the owner across devices.
CREATE TABLE game_stats (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    game        text NOT NULL CHECK (game ~ '^[a-z][a-z0-9-]{0,31}$'),
    best        double precision NOT NULL DEFAULT 0 CHECK (best >= 0),
    best_at     timestamptz,
    runs        integer NOT NULL DEFAULT 0 CHECK (runs >= 0),
    coins       bigint NOT NULL DEFAULT 0 CHECK (coins >= 0),
    total       double precision NOT NULL DEFAULT 0 CHECK (total >= 0),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, game)
);

-- +goose Down
DROP TABLE game_stats;
