-- +goose Up
-- Dashboard customisation (SOP §6.1): widget order and hidden widgets, per user.
ALTER TABLE user_profiles ADD COLUMN dashboard jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN dashboard;
