-- +goose Up
-- How far a consumer has come in the events topic. It is updated in the same
-- transaction as the data, so the two can't disagree.
CREATE TABLE event_progress (
    consumer       text PRIMARY KEY,
    record_offset  bigint NOT NULL, -- the last record it has read
    command_offset bigint NOT NULL  -- the last command whose events are saved
);

-- +goose Down
DROP TABLE event_progress;
