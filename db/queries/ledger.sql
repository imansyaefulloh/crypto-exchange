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

-- name: ListLedgerEntries :many
-- The account comes first, in its own query. In a join, the database could also
-- go through the entries of everybody until it has found enough of this one.
SELECT e.id, e.amount, t.reason, t.created_at
FROM ledger_entries e JOIN ledger_transactions t ON t.id = e.transaction_id
WHERE e.account_id = (SELECT a.id FROM ledger_accounts a WHERE a.name = @account) AND e.id < @before
ORDER BY e.id DESC
LIMIT @page_size;

-- name: BalancesAt :many
-- The balance of every account right after one command. The table has the
-- newest balances, so later entries are taken off again.
SELECT a.name, (a.balance - coalesce(later.amount, 0))::bigint AS balance
FROM ledger_accounts a
LEFT JOIN (
    SELECT e.account_id, sum(e.amount) AS amount
    FROM ledger_transactions t JOIN ledger_entries e ON e.transaction_id = t.id
    WHERE t.command_offset > @command_offset
    GROUP BY e.account_id
) later ON later.account_id = a.id
ORDER BY a.name;

-- name: WrongBalances :many
-- Adds up all entries, which takes a while when there are many.
SELECT a.name, a.balance, coalesce(sum(e.amount), 0)::bigint AS entries
FROM ledger_accounts a LEFT JOIN ledger_entries e ON e.account_id = a.id
GROUP BY a.id
HAVING a.balance <> coalesce(sum(e.amount), 0);

-- name: SavedCommand :one
SELECT coalesce(max(command_offset), -1)::bigint FROM event_progress WHERE consumer = @consumer;
