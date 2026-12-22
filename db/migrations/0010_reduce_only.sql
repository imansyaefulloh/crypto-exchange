-- +goose Up
ALTER TABLE orders ADD COLUMN reduce_only boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE orders DROP COLUMN reduce_only;
