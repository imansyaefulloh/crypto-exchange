-- name: RecordTransaction :exec
-- Saves one transaction with its entries and updates the balances.
WITH input AS (
    SELECT unnest(@accounts::text[]) AS name, unnest(@amounts::bigint[]) AS amount
), changed AS (
    INSERT INTO ledger_accounts (name, balance)
    SELECT name, amount FROM input
    ON CONFLICT (name) DO UPDATE SET balance = ledger_accounts.balance + excluded.balance
    RETURNING id, name
), tx AS (
    INSERT INTO ledger_transactions (command_offset, event_index, reason, created_at)
    VALUES (@command_offset, @event_index, @reason, @created_at)
    RETURNING id
)
INSERT INTO ledger_entries (transaction_id, account_id, amount)
SELECT tx.id, changed.id, input.amount
FROM input JOIN changed ON changed.name = input.name CROSS JOIN tx;

-- name: LedgerBalance :one
SELECT balance FROM ledger_accounts WHERE name = @name;
