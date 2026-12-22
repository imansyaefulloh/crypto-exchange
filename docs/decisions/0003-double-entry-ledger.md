# 3. Every movement of money is written twice

Status: accepted

## The problem

A single number in a balance column can be wrong for months. When somebody notices, nobody can tell which change was the mistake.

## The decision

We use a method that is 500 years old. Every movement of money is a transaction with at least two entries that add up to zero: what one account gets, another one gives. Even fake deposits come from an account, the faucet, whose balance is negative. PostgreSQL refuses transactions that don't add up, and the role of our programs can't change or delete entries.

All amounts are whole numbers in millionths of a USDT. We never use floating-point numbers for money, because they can't store most decimals exactly.

## What else we considered

- **Only a balance per user.** Simple, but it can't explain itself.
- **Only the events of the engine.** They contain everything, but questions such as "why do I have less money?" would need a replay.

## What follows

- The engine and the ledger calculate the same balances in different ways. The worker compares them every minute, so a mistake in one of them raises an alert.
- Users see every change of their balance, with its reason.
- One trader can take a profit while the other side is still open, so one side of the entry is missing for a while. A house account, `pnl_clearing`, stands in for it. It always equals the unrealized profit of all open positions.
- Rounding needs care. When a payment can't be divided evenly, the rest goes to the insurance fund instead of disappearing.
- The ledger grows forever, which is fine at the size of this demo.
