-- +goose Up
CREATE TABLE orders (
    -- Chosen by the API. UUIDv7 values increase over time, so sorting by id also
    -- sorts by age.
    id             uuid PRIMARY KEY,
    user_id        uuid NOT NULL REFERENCES users (id),
    symbol         text NOT NULL,
    side           text NOT NULL CHECK (side IN ('buy', 'sell')),
    type           text NOT NULL CHECK (type IN ('limit', 'market')),
    price          bigint NOT NULL, -- in ticks
    qty            bigint NOT NULL, -- in lots
    filled         bigint NOT NULL,
    status         text NOT NULL CHECK (status IN ('open', 'partially_filled', 'filled', 'cancelled', 'rejected')),
    reason         text NOT NULL,
    -- The command that caused this state. An older one can't replace it.
    command_offset bigint NOT NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);

CREATE INDEX orders_history ON orders (user_id, id DESC);
CREATE INDEX orders_open ON orders (user_id, id DESC) WHERE status IN ('open', 'partially_filled');

-- +goose Down
DROP TABLE orders;
