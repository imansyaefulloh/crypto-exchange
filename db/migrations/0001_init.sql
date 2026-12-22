-- goose runs these files in order and remembers which ones it has applied.
-- Never edit a migration after it has run on a server: add a new one.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS timescaledb;

-- +goose Down
DROP EXTENSION IF EXISTS timescaledb;
