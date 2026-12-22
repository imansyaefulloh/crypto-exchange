-- +goose Up
CREATE TABLE liquidations (
    id             uuid PRIMARY KEY, -- also the id of the closing order
    user_id        uuid NOT NULL REFERENCES users (id),
    symbol         text NOT NULL,
    size           bigint NOT NULL CHECK (size <> 0), -- in lots; negative for a short position
    entry_cost     bigint NOT NULL, -- in millionths of a USDT, like all money
    margin         bigint NOT NULL,
    mark_price     bigint NOT NULL, -- in ticks
    closed_qty     bigint NOT NULL,
    closed_value   bigint NOT NULL,
    realized_pnl   bigint NOT NULL,
    insured        bigint NOT NULL,
    fee            bigint NOT NULL,
    returned       bigint NOT NULL,
    finished       boolean NOT NULL,
    command_offset bigint NOT NULL,
    created_at     timestamptz NOT NULL,
    -- Every USDT of the margin must be explained at the end.
    CHECK (NOT finished OR margin + realized_pnl + insured = fee + returned)
);

CREATE INDEX liquidations_history ON liquidations (user_id, id DESC);

REVOKE DELETE, TRUNCATE ON liquidations FROM exchange_app;

-- +goose Down
DROP TABLE liquidations;
