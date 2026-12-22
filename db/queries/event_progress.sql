-- name: GetEventProgress :one
SELECT record_offset, command_offset FROM event_progress WHERE consumer = @consumer FOR UPDATE;

-- name: SetEventProgress :exec
INSERT INTO event_progress (consumer, record_offset, command_offset)
VALUES (@consumer, @record_offset, @command_offset)
ON CONFLICT (consumer) DO UPDATE
SET record_offset = excluded.record_offset, command_offset = excluded.command_offset;

-- name: LookAtEventProgress :one
-- Like GetEventProgress, but without a lock that would stop the worker.
SELECT record_offset, command_offset FROM event_progress WHERE consumer = @consumer;
