-- The bots trade about twice per second. Without a cleanup, their records would
-- fill the disk, while nobody ever looks at old ones.

-- +goose Up
-- +goose StatementBegin
CREATE PROCEDURE clean_up_bot_records(job_id int, config jsonb) LANGUAGE plpgsql AS $$
DECLARE
    keep   interval := (config ->> 'keep')::interval;
    before timestamptz := now() - keep;
BEGIN
    -- The checks compare balances with recent commands, so those must stay.
    IF keep IS NULL OR keep < INTERVAL '24 hours' THEN
        RAISE EXCEPTION 'records must be kept for at least 24 hours, not %', keep;
    END IF;

    -- Every side of a trade has its own fill, so users keep theirs.
    DELETE FROM fills f USING users u WHERE u.id = f.user_id AND u.is_bot AND f.created_at < before;
    DELETE FROM orders o USING users u
    WHERE u.id = o.user_id AND u.is_bot AND o.updated_at < before AND o.status NOT IN ('open', 'partially_filled');

    -- Entries can't just disappear, because the balance of an account is the sum
    -- of its entries. So all old transactions with the same reason become one,
    -- which moves the same money as all of them together. This is only for those
    -- between bots and the house: a transaction with a user in it stays as it is.
    CREATE TEMP TABLE old_transactions ON COMMIT DROP AS
    SELECT t.id, max(t.id) OVER (PARTITION BY t.reason) AS stays
    FROM ledger_transactions t
    WHERE t.created_at < before AND NOT EXISTS (
        SELECT FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
        WHERE e.transaction_id = t.id AND a.name NOT LIKE 'house:%'
          AND NOT EXISTS (SELECT FROM users u WHERE u.is_bot AND a.name LIKE 'user:' || u.id || ':%')
    );
    CREATE TEMP TABLE sums ON COMMIT DROP AS
    SELECT o.stays, e.account_id, sum(e.amount)::bigint AS amount
    FROM old_transactions o JOIN ledger_entries e ON e.transaction_id = o.id
    GROUP BY o.stays, e.account_id;

    DELETE FROM ledger_entries e USING old_transactions o WHERE e.transaction_id = o.id;
    INSERT INTO ledger_entries (transaction_id, account_id, amount)
    SELECT stays, account_id, amount FROM sums WHERE amount <> 0;
    DELETE FROM ledger_transactions t USING old_transactions o
    WHERE t.id = o.id AND NOT EXISTS (SELECT FROM ledger_entries e WHERE e.transaction_id = t.id);
END $$;
-- +goose StatementEnd

-- TimescaleDB runs it as the owner of the tables. The services get no new
-- rights: they still can't change or delete anything in the ledger.
SELECT add_job('clean_up_bot_records', INTERVAL '1 hour', config => '{"keep": "24 hours"}');

-- Public trades must stay for 30 days, because candles of up to one week are
-- made from them. After a day they are stored by column, where similar values
-- are next to each other. That needs less than a tenth of the space.
ALTER TABLE trades SET (timescaledb.enable_columnstore, timescaledb.segmentby = 'symbol', timescaledb.orderby = 'created_at DESC, trade_id DESC');
CALL add_columnstore_policy('trades', after => INTERVAL '1 day');

-- +goose Down
CALL remove_columnstore_policy('trades');
SELECT decompress_chunk(c, if_compressed => true) FROM show_chunks('trades') c;
ALTER TABLE trades SET (timescaledb.enable_columnstore = false);
SELECT delete_job(job_id) FROM timescaledb_information.jobs WHERE proc_name = 'clean_up_bot_records';
DROP PROCEDURE clean_up_bot_records;
