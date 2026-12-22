-- +goose Up
CREATE TABLE ledger_accounts (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    text NOT NULL UNIQUE,
    -- The sum of all entries, kept up to date so that nobody has to add up
    -- millions of rows. Reconciliation checks that it is right.
    balance bigint NOT NULL
);

CREATE TABLE ledger_transactions (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    command_offset bigint NOT NULL,
    event_index    int NOT NULL,
    reason         text NOT NULL,
    created_at     timestamptz NOT NULL,
    UNIQUE (command_offset, event_index)
);

CREATE TABLE ledger_entries (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id bigint NOT NULL REFERENCES ledger_transactions (id),
    account_id     bigint NOT NULL REFERENCES ledger_accounts (id),
    -- In millionths of a USDT.
    amount         bigint NOT NULL CHECK (amount <> 0)
);

CREATE INDEX ledger_entries_transaction ON ledger_entries (transaction_id);
CREATE INDEX ledger_entries_history ON ledger_entries (account_id, id DESC);
-- (command_offset, event_index) is unique above, which also makes it an index.

-- Money may move, but never appear or disappear.
-- +goose StatementBegin
CREATE FUNCTION check_ledger_balance() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    tx bigint;
BEGIN
    IF TG_TABLE_NAME = 'ledger_entries' THEN tx := NEW.transaction_id; ELSE tx := NEW.id; END IF;
    IF (SELECT coalesce(sum(amount), 1) FROM ledger_entries WHERE transaction_id = tx) <> 0 THEN
        RAISE EXCEPTION 'ledger transaction % does not add up to zero', tx USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- "Deferred" means at commit, when all entries are there. Checking both tables
-- also catches a transaction without any entries.
CREATE CONSTRAINT TRIGGER ledger_entries_balance AFTER INSERT OR UPDATE ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_ledger_balance();
CREATE CONSTRAINT TRIGGER ledger_transactions_balance AFTER INSERT ON ledger_transactions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_ledger_balance();

-- History can only grow. A mistake is corrected with a new transaction.
REVOKE UPDATE, DELETE, TRUNCATE ON ledger_transactions, ledger_entries FROM exchange_app;
REVOKE DELETE, TRUNCATE ON ledger_accounts FROM exchange_app;

-- +goose Down
DROP TABLE ledger_entries;
DROP TABLE ledger_transactions;
DROP TABLE ledger_accounts;
DROP FUNCTION check_ledger_balance;
