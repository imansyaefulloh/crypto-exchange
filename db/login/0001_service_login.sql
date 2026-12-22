-- Runs after every migration, so changing the password only takes a restart.
-- +goose Up
-- +goose ENVSUB ON
ALTER ROLE exchange_app LOGIN PASSWORD '${APP_DATABASE_PASSWORD}';
-- +goose ENVSUB OFF

-- +goose Down
ALTER ROLE exchange_app NOLOGIN;
