# Tasks: Crypto Futures Exchange Simulation — V1

Plan: [plan.md](plan.md) · Spec: [SPEC.md](../SPEC.md)

87 tasks in 20 slices. Work from top to bottom; every task depends only on earlier ones.

- **Size:** S is up to 3 main files. M is 4 or 5 files, or a harder change in fewer files. File lists are estimates.
- **Every task must also** pass `make lint` and `make test`, and be committed in the lesson format from spec section 13.
- **At a checkpoint,** run its checks and continue. On 2026-12-22 the owner asked for the work to go on without stopping, so items that only the owner can confirm stay unchecked.

## Slice 01: Running skeleton

Module: `platform` · Tag: `slice-01-skeleton`

**Result:** The browser shows a page that reads the API's health status, all started by one command.

### T01: Start the repository with a health endpoint

Create the Git repository, Go module, Makefile, and the smallest useful API service.

- [x] **T01 done**
  - [x] `GET /healthz` returns 200 as JSON
  - [x] A missing or invalid setting stops startup with a clear message
  - [x] Ctrl+C shuts the server down cleanly
- **Verify:** `make lint build && go test ./internal/platform/...`; then `curl localhost:8080/healthz`
- **Depends on:** None
- **Size:** M
- **Files:** `go.mod`, `Makefile`, `.golangci.yml`, `cmd/api/main.go`, `internal/platform/config.go`

### T02: Run the API and database with Docker Compose

Add PostgreSQL with TimescaleDB, a one-shot migration job, and one Dockerfile for all Go services.

- [x] **T02 done**
  - [x] `make dev` works from a clean checkout
  - [x] `GET /readyz` returns 503 when the database is stopped
  - [x] Containers run as a non-root user, and the database is not exposed beyond localhost
- **Verify:** `make dev && curl localhost:8080/readyz`
- **Depends on:** T01
- **Size:** M
- **Files:** `deploy/compose.yml`, `deploy/Dockerfile`, `db/migrations/0001_init.sql`, `internal/platform/postgres.go`, `Makefile`

### T03: Show API status in the React app

Create the React app with TypeScript strict mode, Tailwind, TanStack Query, and the dark theme.

- [x] **T03 done**
  - [x] The page shows whether the API is healthy or unreachable
  - [x] The browser reaches the API through the same origin
  - [x] Every page says that prices and money are simulated
- **Verify:** `npm --prefix web test -- --run && npm --prefix web run build`; then open the site
- **Depends on:** T02
- **Size:** M
- **Files:** `web/package.json`, `web/vite.config.ts`, `web/src/App.tsx`, `web/src/lib/api.ts`, `web/Dockerfile`

### T04: Add logs, trace ids, and metrics to every request

Set up `slog`, OpenTelemetry, and Prometheus once, so later services can reuse them.

- [x] **T04 done**
  - [x] Each request logs one JSON line with its status, duration, and trace id
  - [x] Errors use the shape in spec section 8.1
  - [x] `GET /metrics` reports request counts and latency on an internal port
- **Verify:** `go test ./internal/platform/... ./internal/api/...`
- **Depends on:** T01
- **Size:** M
- **Files:** `internal/platform/log.go`, `internal/platform/telemetry.go`, `internal/api/middleware.go`, `internal/api/errors.go`, `cmd/api/main.go`

### T05: Check every push with GitHub Actions

Run the same Make targets in CI that developers run locally.

- [x] **T05 done**
  - [x] CI runs lint, unit tests, integration tests, and builds
  - [x] Any failure fails the workflow
  - [x] Tool versions are pinned
- **Verify:** `make lint test test-integration build` locally; check the workflow run after the first approved push
- **Depends on:** T03, T04
- **Size:** S
- **Files:** `.github/workflows/ci.yml`, `Makefile`

## Slice 02: Register and verify email

Module: `identity` · Tag: `slice-02-register`

**Result:** A visitor registers, opens the email in Mailpit, and becomes verified.

### T06: Register an account

Save the user and the email job in one transaction, as spec section 7 describes.

- [x] **T06 done**
  - [x] Passwords follow the length rule and are stored with argon2id
  - [x] New and existing emails get the same response, and an existing owner gets a notice job
  - [x] If saving the email job fails, no user is created
- **Verify:** `go test ./internal/identity/... && go test -tags=integration ./internal/identity/...`
- **Depends on:** T02, T04
- **Size:** M
- **Files:** `db/migrations/0002_users.sql`, `db/queries/users.sql`, `internal/identity/password.go`, `internal/identity/register.go`, `internal/api/auth.go`

### T07: Send queued emails from a worker service

Add the worker service, Mailpit, and single-use tokens created at sending time.

- [x] **T07 done**
  - [x] A verification email arrives in Mailpit
  - [x] Failed sends are retried with growing delays, and other emails still go out
  - [x] Only the token's hash is stored, and tokens never appear in logs
- **Verify:** `go test -tags=integration ./internal/worker/...`; then see the email in Mailpit
- **Depends on:** T06
- **Size:** M
- **Files:** `cmd/worker/main.go`, `internal/worker/email.go`, `internal/identity/token.go`, `db/migrations/0003_email_tokens.sql`, `deploy/compose.yml`

### T08: Verify and resend email links

Add the verify and resend endpoints.

- [x] **T08 done**
  - [x] A valid link verifies the user exactly once, even with two requests at the same time
  - [x] Expired, used, and unknown links are rejected with the same error
  - [x] Resending cancels older links and doesn't reveal whether the email exists
- **Verify:** `go test -tags=integration ./internal/identity/...`
- **Depends on:** T07
- **Size:** S
- **Files:** `internal/identity/verify.go`, `internal/api/auth.go`, `db/queries/tokens.sql`

### T09: Build the registration and verification screens

Connect registration, verification, and resend to the API.

- [x] **T09 done**
  - [x] A visitor can go from the form to a verified account
  - [x] Forms show useful errors and work by keyboard
  - [x] An expired link offers a resend button
- **Verify:** `npm --prefix web test -- --run`; then register through the browser
- **Depends on:** T08, T03
- **Size:** M
- **Files:** `web/src/features/auth/RegisterPage.tsx`, `web/src/features/auth/VerifyEmailPage.tsx`, `web/src/features/auth/api.ts`, `web/src/router.tsx`

## Slice 03: Log in safely

Module: `identity` · Tag: `slice-03-login`

**Result:** A user can log in and out, and repeated attempts are blocked.

### T10: Log in with Redis sessions

Add Redis, login, logout, `GET /me`, and the allowed-origin check.

- [x] **T10 done**
  - [x] The cookie and stored hash follow spec section 7
  - [x] Unknown email and wrong password give the same error with similar timing
  - [x] Logout ends the session at once, and other origins can't make changes
- **Verify:** `go test ./internal/api/... && go test -tags=integration ./internal/identity/...`
- **Depends on:** T06
- **Size:** M
- **Files:** `internal/identity/session.go`, `internal/identity/login.go`, `internal/api/auth.go`, `internal/api/session_middleware.go`, `deploy/compose.yml`

### T11: Build the login screen and protected pages

Add login, logout, and redirects for private pages.

- [x] **T11 done**
  - [x] The session survives a page refresh
  - [x] Private pages send logged-out visitors to login
  - [x] Unverified users see a reminder with a resend button
- **Verify:** `npm --prefix web test -- --run`; then log in, refresh, and log out
- **Depends on:** T10, T09
- **Size:** S
- **Files:** `web/src/features/auth/LoginPage.tsx`, `web/src/features/auth/useSession.ts`, `web/src/router.tsx`

### T12: Write a token bucket rate limiter

Implement the bucket as one atomic Redis script.

- [x] **T12 done**
  - [x] Parallel requests never exceed the limit
  - [x] Tokens refill at the configured rate up to the burst size
  - [x] The result includes how long to wait
- **Verify:** `go test -race -tags=integration ./internal/ratelimit/...`
- **Depends on:** T10
- **Size:** S
- **Files:** `internal/ratelimit/ratelimit.go`, `internal/ratelimit/bucket.lua`, `internal/ratelimit/ratelimit_integration_test.go`

### T13: Limit login, registration, and email requests

Apply the identity limits and the general per-IP limit from spec section 7.

- [x] **T13 done**
  - [x] Blocked requests return 429 with `Retry-After`
  - [x] A forged forwarding header from an untrusted address is ignored
  - [x] When Redis is down, login is refused but public routes still work
- **Verify:** `go test ./internal/api/... && go test -tags=integration ./internal/api/...`
- **Depends on:** T12, T08
- **Size:** S
- **Files:** `internal/api/ratelimit_middleware.go`, `internal/api/client_ip.go`, `internal/api/router.go`

## Slice 04: Reset a password

Module: `identity` · Tag: `slice-04-reset`

**Result:** A user resets a password from an email, and old sessions stop working.

### T14: Request and complete a password reset

Reuse email jobs and tokens for password resets.

- [x] **T14 done**
  - [x] A link works once within 30 minutes
  - [x] A reset ends every session for that user and verifies the email
  - [x] Known and unknown emails get the same response
- **Verify:** `go test -tags=integration ./internal/identity/...`
- **Depends on:** T07, T10, T13
- **Size:** M
- **Files:** `internal/identity/reset.go`, `internal/api/auth.go`, `internal/worker/email.go`, `internal/identity/session.go`

### T15: Build the reset screens and first browser test

Finish the identity screens and test the full journey, reading links from Mailpit.

- [x] **T15 done**
  - [x] A user can request a reset and log in with the new password
  - [x] The test covers register, verify, log in, reset, and log in again
  - [x] Reset tokens are removed from the address bar after they are read
- **Verify:** `make test-e2e`
- **Depends on:** T14, T11
- **Size:** M
- **Files:** `web/src/features/auth/ForgotPasswordPage.tsx`, `web/src/features/auth/ResetPasswordPage.tsx`, `web/e2e/identity.spec.ts`, `web/playwright.config.ts`

## Checkpoint 1: Identity works

- [x] Register, verify, log in, and reset a password in the browser
- [x] `make lint test test-integration test-e2e` passes
- [ ] The owner has read slices 1 to 4 and can explain how a session works

## Slice 05: Deposit fake USDT

Module: `accounts` · Tag: `slice-05-deposit`

**Result:** A deposit travels through every backend service and appears in the wallet with its ledger entry.

### T16: Create the exact number types

Add the price, quantity, and money types from spec section 4.2.

- [x] **T16 done**
  - [x] 128-bit multiply and divide matches Go's `math/big` in fuzz tests
  - [x] Overflow and division by zero return errors
  - [x] Decimal text converts both ways without losing digits, and too many digits are rejected
- **Verify:** `go test -cover ./internal/fixed && go test -fuzz=Fuzz -fuzztime=30s ./internal/fixed`
- **Depends on:** T01
- **Size:** S
- **Files:** `internal/fixed/fixed.go`, `internal/fixed/muldiv.go`, `internal/fixed/fixed_test.go`

### T17: Add Kafka and the message definitions

Run one Kafka broker, create both topics, and add shared producer and consumer code.

- [x] **T17 done**
  - [x] Topics match spec section 3.4, including broker timestamps
  - [x] A Protobuf message makes the round trip with its trace context in the headers
  - [x] Generated code is up to date, and CI checks this
- **Verify:** `make generate && go test -tags=integration ./internal/platform/...`
- **Depends on:** T02, T04
- **Size:** M
- **Files:** `proto/exchange/v1/events.proto`, `buf.gen.yaml`, `internal/platform/kafka.go` (also creates the topics), `deploy/compose.yml`

### T18: Apply deposits in the engine core

Create the pure function that turns state and a command into events.

- [x] **T18 done**
  - [x] A deposit increases the available balance by the exact amount
  - [x] A repeated deposit id changes nothing
  - [x] The package has no I/O, clock, or goroutines, and a lint rule enforces its imports
- **Verify:** `go test -cover ./internal/engine`
- **Depends on:** T16, T17
- **Size:** M
- **Files:** `internal/engine/engine.go`, `internal/engine/state.go`, `internal/engine/deposit.go`, `internal/engine/engine_test.go`

### T19: Run the engine from Kafka

Read commands in order and publish one events record for each.

- [x] **T19 done**
  - [x] Each events record contains its command's offset
  - [x] An unreadable command is logged and produces a rejection, without stopping the engine
  - [x] Shutdown finishes the current command first
- **Verify:** `go test -tags=integration ./internal/engine/runner/...`
- **Depends on:** T18
- **Size:** M
- **Files:** `cmd/engine/main.go`, `internal/engine/runner/runner.go`, `internal/engine/runner/runner_integration_test.go`, `deploy/compose.yml`

### T20: Request a deposit

Validate a deposit and send it to the engine. This also adds the shared idempotency check.

- [x] **T20 done**
  - [x] Unverified users are refused
  - [x] The per-deposit and daily limits hold when requests arrive together
  - [x] Repeating an `Idempotency-Key` returns the first deposit id
- **Verify:** `go test -tags=integration ./internal/api/...`
- **Depends on:** T17, T10, T08, T12
- **Size:** M
- **Files:** `internal/api/deposits.go`, `internal/api/idempotency.go`, `db/migrations/0004_deposits.sql`, `db/queries/deposits.sql`

### T21: Create the double-entry ledger

Create the accounts, transactions, and entries from spec section 5.

- [x] **T21 done**
  - [x] PostgreSQL refuses to commit entries that don't sum to zero
  - [x] The application's database role can't update or delete entries
  - [x] The same command offset and event index can't be recorded twice
- **Verify:** `go test -tags=integration ./internal/ledger/...`
- **Depends on:** T16, T02
- **Size:** M
- **Files:** `db/migrations/0005_ledger.sql`, `db/queries/ledger.sql`, `internal/ledger/ledger.go`, `internal/ledger/ledger_integration_test.go`

### T22: Save engine events exactly once

Save deposit results, ledger entries, and the applied offset in one transaction.

- [x] **T22 done**
  - [x] Reading the same record twice changes nothing
  - [x] A failure halfway through saves nothing
  - [x] A bad record stops consumption and raises an error instead of being skipped
- **Verify:** `go test -tags=integration ./internal/worker/...`
- **Depends on:** T19, T21, T20
- **Size:** M
- **Files:** `internal/worker/events.go`, `internal/worker/deposits.go`, `db/migrations/0006_offsets.sql`, `cmd/worker/main.go`

### T23: Show live balances over gRPC

Let the API ask the engine for an account, and return it from `GET /account`.

- [x] **T23 done**
  - [x] The reply includes balances and the command offset they belong to
  - [x] Calls without a valid service token are refused
  - [x] Queries never read engine state while a command is changing it
- **Verify:** `go test -race ./internal/engine/runner/... ./internal/api/...`
- **Depends on:** T19, T10
- **Size:** M
- **Files:** `proto/exchange/v1/engine.proto`, `internal/engine/runner/query.go`, `internal/platform/grpc.go`, `internal/api/account.go`

### T24: Build the wallet screen and ledger history

Add the deposit form, balances, and `GET /ledger` with cursor paging.

- [x] **T24 done**
  - [x] A new deposit appears without a manual refresh
  - [x] Paging doesn't skip or repeat entries when new ones arrive
  - [x] A user can only see their own entries
- **Verify:** `npm --prefix web test -- --run && go test -tags=integration ./internal/api/...`; then deposit through the browser
- **Depends on:** T22, T23, T11
- **Size:** M
- **Files:** `internal/api/ledger.go`, `db/queries/ledger.sql`, `web/src/features/wallet/WalletPage.tsx`, `web/src/features/wallet/DepositForm.tsx`, `web/src/features/wallet/api.ts`

## Slice 06: Survive a crash

Module: `accounts` · Tag: `slice-06-recovery`

**Result:** A command shows that killing the engine or worker loses and repeats nothing.

### T25: Save and restore engine snapshots

Write the complete engine state to disk every 60 seconds and at shutdown.

- [x] **T25 done**
  - [x] Restoring a snapshot gives identical state
  - [x] A crash while writing leaves the previous snapshot usable
  - [x] Snapshots have a version, and unknown versions are refused
- **Verify:** `go test ./internal/engine/...`
- **Depends on:** T19
- **Size:** S
- **Files:** `internal/engine/snapshot.go`, `internal/engine/runner/snapshot_store.go`, `internal/engine/snapshot_test.go`

### T26: Replay commands after a restart

Continue from the latest snapshot, following spec section 3.3.

- [x] **T26 done**
  - [x] Results that were already published aren't published again
  - [x] The engine doesn't answer queries until replay is finished
  - [x] Missing Kafka commands cause a clear startup error
- **Verify:** `go test -tags=integration ./internal/engine/runner/...`
- **Depends on:** T25
- **Size:** S
- **Files:** `internal/engine/runner/recovery.go`, `internal/engine/runner/recovery_integration_test.go`, `cmd/engine/main.go`

### T27: Test crashes of the engine and worker

Kill each service at random points while deposits are being processed.

- [x] **T27 done**
  - [x] The final state equals an uninterrupted run
  - [x] Every accepted deposit has exactly one ledger transaction
  - [x] The test prints its random seed so that a failure can be repeated
- **Verify:** `make test-crash`
- **Depends on:** T26, T22
- **Size:** S
- **Files:** `internal/crashtest/crash_integration_test.go`, `Makefile`

### T28: Compare engine and ledger balances

Run ledger checks 1 and 4 every minute. The position checks come later.

- [x] **T28 done**
  - [x] Balances are compared at the same command offset, so normal delay isn't reported as an error
  - [x] A deliberate mismatch is logged and counted in a metric
  - [x] The job never changes balances
- **Verify:** `go test -tags=integration ./internal/ledger/... ./internal/worker/...`
- **Depends on:** T22, T23
- **Size:** S
- **Files:** `internal/ledger/reconcile.go`, `internal/worker/reconcile.go`, `internal/ledger/reconcile_integration_test.go`

## Checkpoint 2: Money is safe

- [x] A deposit works from the browser to the ledger
- [x] `make test-crash` passes 20 times in a row
- [ ] The owner has read slices 5 and 6 and can explain why replay gives the same result

## Slice 07: Place and cancel limit orders

Module: `trading` · Tag: `slice-07-limit-orders`

**Result:** A user places a limit order, sees it in the book, and cancels it.

### T29: Build the order book

Store resting orders by best price, then oldest first.

- [x] **T29 done**
  - [x] Orders keep price and time priority after adds and cancels
  - [x] Cancelling by id doesn't scan the whole book
  - [x] A benchmark records speed and memory use as a starting point
- **Verify:** `go test ./internal/engine && make bench`
- **Depends on:** T16
- **Size:** M
- **Files:** `internal/engine/book.go`, `internal/engine/book_test.go`, `internal/engine/book_bench_test.go`

### T30: Reserve margin for limit orders

Validate limit orders and reserve margin using spec sections 4.3 and 4.4. Mark price equals the starting index price for now.

- [x] **T30 done**
  - [x] Tick, lot, size, price band, far-order, open-order, and duplicate rules each have a test
  - [x] The reserve matches the formula for both buys and sells
  - [x] A rejected order changes no balance
- **Verify:** `go test -cover ./internal/engine`
- **Depends on:** T29, T18
- **Size:** M
- **Files:** `internal/engine/markets.go`, `internal/engine/margin.go`, `internal/engine/place.go`, `internal/engine/place_test.go`

### T31: Cancel one order or all orders

Remove resting orders and release their reserves.

- [x] **T31 done**
  - [x] The exact remaining reserve is released
  - [x] Cancelling another user's order or a finished order is rejected
  - [x] Cancelling all works in a fixed order
- **Verify:** `go test ./internal/engine`
- **Depends on:** T30
- **Size:** S
- **Files:** `internal/engine/cancel.go`, `internal/engine/cancel_test.go`

### T32: Add the order endpoints

Send place and cancel commands to the engine.

- [x] **T32 done**
  - [x] A valid order returns 202 with its id
  - [x] Unverified users are refused, and order rate limits apply
  - [x] Order repeats use the shared idempotency check, and trading is refused when Redis is down
- **Verify:** `go test ./internal/api/... && go test -tags=integration ./internal/api/...`
- **Depends on:** T31, T20
- **Size:** M
- **Files:** `internal/api/orders.go`, `internal/api/orders_test.go`, `internal/api/router.go`

### T33: Save orders and show their history

Save order changes from engine events and add `GET /orders`.

- [x] **T33 done**
  - [x] Accepted, rejected, and cancelled orders show the right state and reason
  - [x] Old events can't replace a newer state
  - [x] Results can be filtered by market and state, with paging
- **Verify:** `go test -tags=integration ./internal/worker/... ./internal/api/...`
- **Depends on:** T32, T22
- **Size:** M
- **Files:** `db/migrations/0007_orders.sql`, `db/queries/orders.sql`, `internal/worker/orders.go`, `internal/api/order_history.go`

### T34: Return markets and the current book

Add `GetMarkets` and `GetBook`, with their REST endpoints.

- [x] **T34 done**
  - [x] Both markets and their settings are returned
  - [x] The book shows totals per price for the top 20 levels
  - [x] These endpoints work without logging in
- **Verify:** `go test ./internal/engine/runner/... ./internal/api/...`
- **Depends on:** T29, T23
- **Size:** S
- **Files:** `internal/engine/runner/query.go`, `internal/api/markets.go`, `internal/api/markets_test.go`

### T35: Build the limit order form and book view

Create the first trading screen. It refreshes by polling until WebSockets arrive.

- [x] **T35 done**
  - [x] The form shows the cost and fee before sending
  - [x] An order moves from pending to open, then disappears after cancellation
  - [x] Buy and sell have labels as well as colors
- **Verify:** `npm --prefix web test -- --run`; then place and cancel an order in each market
- **Depends on:** T33, T34, T24
- **Size:** M
- **Files:** `web/src/features/trade/TradePage.tsx`, `web/src/features/trade/OrderForm.tsx`, `web/src/features/trade/OrderBook.tsx`, `web/src/features/trade/OpenOrders.tsx`, `web/src/lib/decimal.ts`

## Slice 08: Match orders and open positions

Module: `trading` · Tag: `slice-08-positions`

**Result:** Two users trade with each other and see their positions, fees, and fills.

### T36: Match orders into positions

Fill crossing orders and open or increase isolated positions.

- [x] **T36 done**
  - [x] Partial and multi-level fills use the resting order's price
  - [x] Margin, fees, and unused reserves match hand-calculated examples
  - [x] Matching the same user's order cancels the rest of the incoming order
- **Verify:** `go test -cover ./internal/engine`
- **Depends on:** T31
- **Size:** M
- **Files:** `internal/engine/match.go`, `internal/engine/position.go`, `internal/engine/fees.go`, `internal/engine/match_test.go`

### T37: Reduce, close, and flip positions

Realize profit and loss with the loss order in spec section 4.4, and create the starting insurance fund.

- [x] **T37 done**
  - [x] Partial closes share margin and cost correctly, with rounding down
  - [x] A flip closes the old position and opens the new one with the right margin
  - [x] Losses never reach the available balance, and the insurance fund covers any shortfall
- **Verify:** `go test -cover ./internal/engine`
- **Depends on:** T36
- **Size:** M
- **Files:** `internal/engine/close.go`, `internal/engine/house.go`, `internal/engine/close_test.go`

### T38: Save fills and their ledger entries

Turn fills, fees, margin moves, and profit or loss into balanced entries.

- [x] **T38 done**
  - [x] Ledger balances equal engine balances after opening, reducing, and flipping
  - [x] Both sides of a trade are saved with their maker or taker fee
  - [x] `GET /fills` returns only the user's own fills
- **Verify:** `go test -tags=integration ./internal/worker/... ./internal/ledger/...`
- **Depends on:** T37, T33, T21
- **Size:** M
- **Files:** `db/migrations/0008_fills.sql`, `internal/worker/fills.go`, `internal/ledger/postings.go`, `internal/api/fills.go`, `db/queries/fills.sql`

### T39: Show positions and trade history

Display position values and add the history screen.

- [x] **T39 done**
  - [x] Size, average entry, margin, profit or loss, and liquidation price are correct for a long and a short
  - [x] History shows orders and fills with fees
  - [x] Empty and error states are clear
- **Verify:** `npm --prefix web test -- --run`; then trade between two accounts
- **Depends on:** T38, T35
- **Size:** M
- **Files:** `web/src/features/trade/Positions.tsx`, `web/src/features/history/HistoryPage.tsx`, `web/src/features/history/api.ts`, `internal/api/account.go`

## Slice 09: Market orders and leverage

Module: `trading` · Tag: `slice-09-market-orders`

**Result:** A user picks leverage, opens with a market order, and closes with one click.

### T40: Add market orders

Fill immediately within the price band and cancel the rest.

- [x] **T40 done**
  - [x] Fills never go beyond the price band
  - [x] An empty book cancels the order and releases its full reserve
  - [x] A sell reserves enough when the best bid is above its band price
- **Verify:** `go test ./internal/engine ./internal/api/...`
- **Depends on:** T37
- **Size:** S
- **Files:** `internal/engine/market_order.go`, `internal/engine/market_order_test.go`, `internal/api/orders.go`

### T41: Add reduce-only orders

Allow orders that can only shrink a position and need no free margin.

- [x] **T41 done**
  - [x] A reduce-only order never increases or flips a position
  - [x] When the position shrinks, the newest reduce-only orders are trimmed first
  - [x] A user with no available balance can still close a position
- **Verify:** `go test ./internal/engine ./internal/api/...`
- **Depends on:** T40
- **Size:** S
- **Files:** `internal/engine/reduce_only.go`, `internal/engine/reduce_only_test.go`, `internal/api/orders.go`

### T42: Change leverage

Set leverage from 1x to 50x for each user and market.

- [x] **T42 done**
  - [x] The new value applies to the next order
  - [x] The change is rejected while a position or open order exists
  - [x] Values outside 1x to 50x are rejected
- **Verify:** `go test ./internal/engine ./internal/api/...`
- **Depends on:** T36, T32
- **Size:** S
- **Files:** `internal/engine/leverage.go`, `internal/engine/leverage_test.go`, `internal/api/leverage.go`

### T43: Complete the order form

Add market orders, reduce-only, leverage, and the **Close** button.

- [x] **T43 done**
  - [x] All order types work in both markets
  - [x] Close sends a reduce-only market order for the full size
  - [x] Rejection messages explain what to do next
- **Verify:** `npm --prefix web test -- --run`; then open and close a 10x position
- **Depends on:** T41, T42, T39
- **Size:** M
- **Files:** `web/src/features/trade/OrderForm.tsx`, `web/src/features/trade/LeverageControl.tsx`, `web/src/features/trade/Positions.tsx`, `web/src/features/trade/OrderForm.test.tsx`

### T44: Test the engine with random commands

Check the engine against every rule that must always hold, and compare full runs with restarted runs.

- [x] **T44 done**
  - [x] Money, position, and profit checks hold, the book never crosses, and no available balance is negative
  - [x] The same commands always give identical events, with or without a snapshot
  - [x] The benchmark reaches 100,000 orders per second, or the gap is recorded before continuing
- **Verify:** `go test ./internal/engine && go test -fuzz=Fuzz -fuzztime=60s ./internal/engine && make bench`
- **Depends on:** T41, T42, T25
- **Size:** M
- **Files:** `internal/engine/fuzz_test.go`, `internal/engine/invariants_test.go`, `internal/engine/replay_test.go`, `internal/engine/book_bench_test.go`

### T45: Check positions during reconciliation

Add ledger checks 2 and 3 now that positions exist.

- [x] **T45 done**
  - [x] Long and short quantities are compared in each market
  - [x] Clearing is compared with total unrealized profit and loss at the same offset
  - [x] A deliberate mismatch in either check is reported
- **Verify:** `go test -tags=integration ./internal/ledger/...`
- **Depends on:** T28, T38
- **Size:** S
- **Files:** `internal/ledger/reconcile.go`, `internal/ledger/reconcile_integration_test.go`, `internal/engine/runner/query.go`

## Checkpoint 3: Trading works

- [x] Two accounts can trade, reduce, flip, and close in both markets
- [x] All four ledger checks pass after a manual trading session
- [x] `make test-crash` also passes with orders and fills
- [ ] The owner has read slices 7 to 9 and can explain one trade's ledger entries

## Slice 10: Live trading screen

Module: `market-data` · Tag: `slice-10-live`

**Result:** Two browsers see book, trade, order, and balance changes without polling.

### T46: Create the WebSocket server

Manage connections and channel subscriptions.

- [x] **T46 done**
  - [x] Clients can subscribe and unsubscribe, and bad messages get an error
  - [x] A slow client is disconnected without delaying others
  - [x] Unknown origins are refused, and closing leaves no goroutines behind
- **Verify:** `go test -race ./internal/api/ws/...`
- **Depends on:** T10, T04
- **Size:** M
- **Files:** `internal/api/ws/hub.go`, `internal/api/ws/client.go`, `internal/api/ws/protocol.go`, `internal/api/ws/hub_test.go`

### T47: Stream the book, trades, and ticker

Send trades and ticker values from engine events, and the book from engine queries.

- [x] **T47 done**
  - [x] Book updates arrive at most every 100 ms and only after a change
  - [x] The engine is queried once per market, however many clients are connected
  - [x] A public client never receives user ids
- **Verify:** `go test -race ./internal/api/ws/...`
- **Depends on:** T46, T34, T36
- **Size:** M
- **Files:** `internal/api/ws/events.go`, `internal/api/ws/book.go`, `internal/api/ws/ticker.go`, `internal/api/ws/public_test.go`

### T48: Stream account changes

Send each user their own orders, fills, balances, and positions.

- [x] **T48 done**
  - [x] A user never receives another user's data
  - [x] Logged-out clients can't subscribe
  - [x] Logging out or resetting a password closes the user's private streams
- **Verify:** `go test -race ./internal/api/ws/...`
- **Depends on:** T46, T37
- **Size:** S
- **Files:** `internal/api/ws/account.go`, `internal/api/ws/account_test.go`, `internal/api/ws/client.go`

### T49: Update the trading screen live

Replace polling with WebSocket updates and add recent trades.

- [x] **T49 done**
  - [x] Orders, balances, and positions update without a refresh
  - [x] After a lost connection, the client reconnects with growing delays and reloads its state
  - [x] The page shows clearly when its data is stale
- **Verify:** `npm --prefix web test -- --run`; then trade with two browsers open
- **Depends on:** T47, T48, T43
- **Size:** M
- **Files:** `web/src/lib/ws.ts`, `web/src/lib/ws.test.ts`, `web/src/features/trade/marketStore.ts`, `web/src/features/trade/TradePage.tsx`, `web/src/features/trade/RecentTrades.tsx`

## Slice 11: Candlestick chart

Module: `market-data` · Tag: `slice-11-chart`

**Result:** The chart shows past candles, and the current one moves with each trade.

### T50: Build candles in TimescaleDB

Save public trades and create candles for all six intervals.

- [x] **T50 done**
  - [x] Open, high, low, close, and volume match a known set of trades
  - [x] Recent trades are included before the background refresh runs
  - [x] Trades are kept for 30 days and candles for 1 year
- **Verify:** `go test -tags=integration ./internal/worker/...`
- **Depends on:** T38
- **Size:** M
- **Files:** `db/migrations/0009_trades.sql`, `db/migrations/0010_candles.sql`, `internal/worker/trades.go`, `internal/worker/candles_integration_test.go`

### T51: Serve past and live candles

Add the candle and trade endpoints and the live candle channel.

- [x] **T51 done**
  - [x] Requests have a maximum range and support all six intervals
  - [x] The live candle agrees with the stored candle after it closes
  - [x] After an API restart, the current candle continues with the right values
- **Verify:** `go test -race ./internal/api/... && go test -tags=integration ./internal/api/...`
- **Depends on:** T50, T47
- **Size:** M
- **Files:** `internal/api/candles.go`, `internal/api/ws/candles.go`, `db/queries/candles.sql`, `internal/api/candles_test.go`

### T52: Add the candlestick chart

Use TradingView Lightweight Charts with volume and its required attribution.

- [x] **T52 done**
  - [x] History and live updates join without gaps or duplicates
  - [x] Switching market or interval never shows the previous data
  - [x] The trading screen is usable at 375 px wide
- **Verify:** `npm --prefix web test -- --run`; then switch markets and intervals
- **Depends on:** T51, T49
- **Size:** M
- **Files:** `web/src/features/trade/Chart.tsx`, `web/src/features/trade/useCandles.ts`, `web/src/features/trade/Chart.test.tsx`, `web/src/features/trade/TradePage.tsx`

## Checkpoint 4: The market is live

- [x] The trading screen updates in two browsers at once
- [ ] Restarting the API reconnects both browsers automatically
- [ ] The owner has read slices 10 and 11 and can explain goroutines and channels in the WebSocket hub

## Slice 12: Moving prices

Module: `simulation` · Tag: `slice-12-index`

**Result:** Index prices move on their own and appear on the trading screen.

### T53: Generate index prices

Create the seeded random walk from spec section 6.

- [x] **T53 done**
  - [x] The same seed gives the same prices
  - [x] Over a long run, prices stay positive and return toward the starting price
  - [x] Only the final price is converted to whole ticks, and floats never reach money code
- **Verify:** `go test ./internal/simulator/...`
- **Depends on:** T16
- **Size:** S
- **Files:** `internal/simulator/price.go`, `internal/simulator/price_test.go`

### T54: Send index prices to the engine

Publish two ticks per second for both markets. Mark price equals the index until the risk module.

- [x] **T54 done**
  - [x] The ticker shows moving index and mark prices
  - [x] After a restart, prices continue from the engine's last value
  - [x] If the engine falls behind, old ticks don't pile up in the simulator
- **Verify:** `make dev`; then watch the ticker, and run `go test ./internal/engine ./internal/simulator/...`
- **Depends on:** T53, T19, T34, T47
- **Size:** M
- **Files:** `cmd/simulator/main.go`, `internal/simulator/publisher.go`, `internal/engine/tick.go`, `internal/engine/tick_test.go`, `deploy/compose.yml`

## Slice 13: Liquidity bots

Module: `simulation` · Tag: `slice-13-bots`

**Result:** A visitor's market order fills at once, and the chart moves without any visitors.

### T55: Let bots trade over gRPC

Serve `PlaceOrder`, `CancelOrder`, and `StreamAccount` to the simulator.

- [x] **T55 done**
  - [x] Bot orders follow the same checks as REST orders, except the limits named in the spec
  - [x] Only a valid service token can act, and only for bot accounts
  - [x] Trace context passes through gRPC to Kafka
- **Verify:** `go test -race ./internal/api/...`
- **Depends on:** T48, T32, T41
- **Size:** M
- **Files:** `proto/exchange/v1/gateway.proto`, `internal/api/gateway.go`, `internal/api/gateway_test.go`, `cmd/api/main.go`

### T56: Replace all of a bot's quotes at once

Cancel old quotes and place new ones in one command.

- [x] **T56 done**
  - [x] Other commands never see a half-replaced set
  - [x] One bad quote is rejected without removing the good ones
  - [x] Normal users can't send this command
- **Verify:** `go test ./internal/engine ./internal/api/...`
- **Depends on:** T55
- **Size:** S
- **Files:** `internal/engine/replace_quotes.go`, `internal/engine/replace_quotes_test.go`, `internal/api/gateway.go`

### T57: Create and fund the bot accounts

Add two verified system accounts and fund them through deposit commands.

- [x] **T57 done**
  - [x] Restarting never funds a bot twice by accident, and low balances are topped up
  - [x] Nobody can log in as a bot
  - [x] Bot orders without fills aren't saved to the database
- **Verify:** `go test -tags=integration ./internal/simulator/... ./internal/worker/...`
- **Depends on:** T54, T22, T33
- **Size:** M
- **Files:** `db/migrations/0011_bots.sql`, `internal/simulator/accounts.go`, `internal/worker/orders.go`, `internal/simulator/accounts_integration_test.go`

### T58: Run the market maker

Quote five levels on each side around the index price.

- [x] **T58 done**
  - [x] Both books stay two-sided and refresh at most once per second
  - [x] Quotes shift to reduce the bot's inventory
  - [x] The bot recovers after losing its connection to the API
- **Verify:** `go test ./internal/simulator/...`; then watch both books
- **Depends on:** T56, T57
- **Size:** M
- **Files:** `internal/simulator/maker.go`, `internal/simulator/maker_test.go`, `cmd/simulator/main.go`

### T59: Run the noise trader

Send small market orders so the chart keeps moving.

- [x] **T59 done**
  - [x] Each market gets a trade about every five seconds
  - [x] The bot leans against its position, which stays small
  - [x] The seed makes its decisions repeatable in tests
- **Verify:** `go test ./internal/simulator/...`; then watch the chart for five minutes
- **Depends on:** T58
- **Size:** S
- **Files:** `internal/simulator/noise.go`, `internal/simulator/noise_test.go`, `cmd/simulator/main.go`

## Slice 14: Crash on demand

Module: `simulation` · Tag: `slice-14-scenarios`

**Result:** An admin starts a crash and everyone sees the price fall.

### T60: Add crash, pump, and calm scenarios

Change the price model on request over gRPC.

- [x] **T60 done**
  - [x] A crash falls 15% over 60 seconds, and a pump rises 15%
  - [x] A second scenario is refused while one is running
  - [x] Prices continue smoothly from the final value
- **Verify:** `go test ./internal/simulator/...`
- **Depends on:** T59
- **Size:** M
- **Files:** `proto/exchange/v1/simulator.proto`, `internal/simulator/scenario.go`, `internal/simulator/control.go`, `internal/simulator/scenario_test.go`

### T61: Restrict scenario control to admins

Add the admin role, its command, and the admin endpoints.

- [x] **T61 done**
  - [x] Normal and logged-out users are refused
  - [x] `make admin EMAIL=…` is the only way to grant the role
  - [x] Every use is saved with the admin's id and time
- **Verify:** `go test ./internal/api/... && go test -tags=integration ./internal/api/...`
- **Depends on:** T60, T10
- **Size:** M
- **Files:** `db/migrations/0012_admin.sql`, `cmd/admin/main.go`, `internal/api/admin.go`, `internal/api/admin_test.go`, `Makefile`

### T62: Build the admin screen

Add scenario buttons and simulator status.

- [x] **T62 done**
  - [x] An admin can start each scenario and see its progress
  - [x] Starting a crash asks for confirmation
  - [x] Other users never see the page
- **Verify:** `npm --prefix web test -- --run`; then start a crash
- **Depends on:** T61, T52
- **Size:** S
- **Files:** `web/src/features/admin/AdminPage.tsx`, `web/src/features/admin/api.ts`, `web/src/router.tsx`

## Checkpoint 5: The market runs itself

- [ ] The local exchange runs for 30 minutes with moving charts and two-sided books
- [x] An admin can crash the price, and the market maker keeps quoting
- [ ] All four ledger checks still pass

## Slice 15: Liquidation

Module: `risk` · Tag: `slice-15-liquidation`

**Result:** A crash liquidates a 10x long, and the user sees exactly what happened.

### T63: Calculate the mark price

Replace the temporary mark price with the formula in spec section 4.5.

- [x] **T63 done**
  - [x] The average and the 0.5% limit match hand-calculated values using integers only
  - [x] An empty side of the book counts as zero
  - [x] One unusual trade doesn't change the mark price
- **Verify:** `go test ./internal/engine`
- **Depends on:** T54, T44
- **Size:** S
- **Files:** `internal/engine/mark.go`, `internal/engine/mark_test.go`, `internal/engine/tick.go`

### T64: Liquidate unsafe positions

Follow the five steps in spec section 4.6.

- [x] **T64 done**
  - [x] Both worked examples in section 4.6 pass exactly, with matching short examples
  - [x] With too little liquidity, the position is blocked and retried on each tick
  - [x] Fuzz tests include price jumps, and all money checks still hold
- **Verify:** `go test -cover ./internal/engine && go test -fuzz=Fuzz -fuzztime=60s ./internal/engine`
- **Depends on:** T63
- **Size:** M
- **Files:** `internal/engine/liquidation.go`, `internal/engine/liquidation_test.go`, `internal/engine/tick.go`, `internal/engine/fuzz_test.go`

### T65: Save liquidations and their ledger entries

Record each liquidation, its fee, and any insurance fund payment.

- [x] **T65 done**
  - [x] Entries balance both with margin left and with a shortfall
  - [x] A liquidation closed in several steps appears as one record
  - [x] A negative insurance fund is saved correctly and counted in a metric
- **Verify:** `go test -tags=integration ./internal/worker/... ./internal/ledger/...`
- **Depends on:** T64, T38
- **Size:** M
- **Files:** `db/migrations/0013_liquidations.sql`, `internal/worker/liquidations.go`, `internal/ledger/postings.go`, `internal/api/history.go`

### T66: Show liquidation risk and results

Warn about risk and explain a liquidation after it happens.

- [x] **T66 done**
  - [x] The liquidation price and margin health update live
  - [x] A liquidated user gets a notice with the price, loss, and fee
  - [x] History shows the same amounts as the ledger
- **Verify:** `npm --prefix web test -- --run`; then crash the price with a 10x long open
- **Depends on:** T65, T62, T49
- **Size:** S
- **Files:** `web/src/features/trade/Positions.tsx`, `web/src/features/history/Liquidations.tsx`, `web/src/features/trade/LiquidationNotice.tsx`

## Slice 16: Take-profit and stop-loss

Module: `risk` · Tag: `slice-16-tpsl`

**Result:** A stop-loss closes a position while the user is away.

### T67: Trigger take-profit and stop-loss

Add one of each to a position, following spec section 4.8.

- [x] **T67 done**
  - [x] All four trigger directions work, and the other trigger is cancelled
  - [x] Unfilled size is retried on each tick until the position is closed
  - [x] Liquidation wins when both happen on one tick, and closed or flipped positions leave no triggers
- **Verify:** `go test -cover ./internal/engine && go test -fuzz=Fuzz -fuzztime=60s ./internal/engine`
- **Depends on:** T64
- **Size:** M
- **Files:** `internal/engine/triggers.go`, `internal/engine/triggers_test.go`, `internal/engine/tick.go`, `internal/engine/fuzz_test.go`

### T68: Attach triggers to new orders

Accept optional trigger prices with an order.

- [x] **T68 done**
  - [x] Triggers start at the first fill that opens or adds to a position, and replace existing ones
  - [x] Prices on the wrong side are rejected for limit and market orders
  - [x] An order that only reduces a position doesn't change its triggers
- **Verify:** `go test ./internal/engine`
- **Depends on:** T67
- **Size:** S
- **Files:** `internal/engine/order_triggers.go`, `internal/engine/order_triggers_test.go`, `internal/engine/place.go`

### T69: Set, remove, and save triggers

Add the endpoints, order fields, and history.

- [x] **T69 done**
  - [x] Users can set, replace, and remove triggers on their own positions
  - [x] History shows whether each trigger fired or was cancelled, and why
  - [x] Changes appear on the private WebSocket channel
- **Verify:** `go test ./internal/api/... && go test -tags=integration ./internal/worker/...`
- **Depends on:** T68, T33
- **Size:** M
- **Files:** `internal/api/triggers.go`, `internal/api/orders.go`, `db/migrations/0014_triggers.sql`, `internal/worker/triggers.go`

### T70: Add trigger controls to the trading screen

Set triggers from the order form or an open position.

- [x] **T70 done**
  - [x] The form shows the estimated profit or loss at each price
  - [x] It warns when a stop-loss is beyond the liquidation price
  - [x] Active triggers appear beside the position
- **Verify:** `npm --prefix web test -- --run`; then set and trigger a stop-loss
- **Depends on:** T69, T66
- **Size:** M
- **Files:** `web/src/features/trade/OrderForm.tsx`, `web/src/features/trade/TriggerDialog.tsx`, `web/src/features/trade/Positions.tsx`, `web/src/features/history/HistoryPage.tsx`

### T71: Test the main journey in a browser

Automate the most important promise in the spec.

- [x] **T71 done**
  - [x] The test goes from registration to liquidation and checks history and ledger amounts
  - [x] A second test proves that a stop-loss closes a position
  - [x] A fixed simulator seed keeps the tests repeatable
- **Verify:** `make test-e2e`
- **Depends on:** T70, T15
- **Size:** M
- **Files:** `web/e2e/trading.spec.ts`, `web/e2e/triggers.spec.ts`, `web/e2e/helpers.ts`, `.github/workflows/ci.yml`

## Checkpoint 6: Risk works

- [x] A new user can register and see a liquidation during a crash
- [x] Stop-loss and take-profit work for longs and shorts
- [x] All ledger checks and `make test-crash` pass
- [ ] The owner has read slices 12 to 16 and can work out a liquidation price by hand

## Slice 17: Funding payments

Module: `funding` · Tag: `slice-17-funding`

**Result:** Longs and shorts pay each other on schedule, with a visible countdown.

### T72: Calculate the funding rate

Sample the premium and apply the formula in spec section 4.7.

- [x] **T72 done**
  - [x] Positive, negative, and capped rates match hand-calculated values
  - [x] An empty side of the book counts as a zero sample
  - [x] The running average survives a snapshot
- **Verify:** `go test ./internal/engine`
- **Depends on:** T63
- **Size:** S
- **Files:** `internal/engine/funding_rate.go`, `internal/engine/funding_rate_test.go`, `internal/engine/tick.go`

### T73: Settle funding payments

Move funding between longs and shorts at each settlement time.

- [x] **T73 done**
  - [x] The spec example pays exactly 0.60 USDT, and payments, receipts, and rounding sum to zero
  - [x] A missed settlement runs once on the next tick
  - [x] The insurance fund covers payments beyond the margin, and unsafe positions are then liquidated
- **Verify:** `go test -cover ./internal/engine && go test -fuzz=Fuzz -fuzztime=60s ./internal/engine`
- **Depends on:** T72, T67
- **Size:** M
- **Files:** `internal/engine/funding.go`, `internal/engine/funding_test.go`, `internal/engine/fuzz_test.go`, `internal/engine/tick.go`

### T74: Save and publish funding

Record rates and payments, and add the current estimate to the ticker.

- [x] **T74 done**
  - [x] Past rates and the user's payments are available over REST
  - [x] Ledger entries balance, including rounding
  - [x] The estimate and next settlement time are sent live
- **Verify:** `go test -tags=integration ./internal/worker/... ./internal/ledger/... ./internal/api/...`
- **Depends on:** T73, T38, T47
- **Size:** M
- **Files:** `db/migrations/0015_funding.sql`, `internal/worker/funding.go`, `internal/ledger/postings.go`, `internal/api/funding.go`, `internal/api/ws/ticker.go`

### T75: Show the funding rate and history

Add the rate, countdown, and payment history.

- [x] **T75 done**
  - [x] The countdown matches the engine's settlement time
  - [x] The screen explains who pays whom
  - [x] Payments appear in history after settlement
- **Verify:** `npm --prefix web test -- --run`; then run a two-minute funding interval locally
- **Depends on:** T74, T66
- **Size:** S
- **Files:** `web/src/features/trade/MarketHeader.tsx`, `web/src/features/history/Funding.tsx`, `web/src/features/trade/MarketHeader.test.tsx`

## Slice 18: See inside the system

Module: `observability` · Tag: `slice-18-observability`

**Result:** One order can be followed through every service in Grafana.

### T76: Run the observability stack

Add Prometheus, Loki, Tempo, Alloy, and Grafana as an optional profile.

- [x] **T76 done**
  - [x] All three data types from every service reach Grafana
  - [x] `make dev` still works without this profile
  - [x] Retention matches spec section 9
- **Verify:** `make dev-obs`; then query metrics, logs, and traces in Grafana
- **Depends on:** T17, T54
- **Size:** M
- **Files:** `deploy/compose.yml`, `deploy/observability/alloy.config`, `deploy/observability/prometheus.yml`, `deploy/observability/loki.yml`, `deploy/observability/tempo.yml`

### T77: Follow one order through every service

Connect spans across HTTP, Kafka, gRPC, and the database.

- [x] **T77 done**
  - [x] One trace shows API, Kafka, engine, and worker, with links to its logs
  - [x] Ticks and bot quotes aren't traced, and production samples 10% of user requests
  - [x] A test checks that emails, tokens, and cookies never appear in telemetry
- **Verify:** `go test ./internal/platform/... ./internal/engine/runner/...`; then find one order's trace
- **Depends on:** T76, T69
- **Size:** M
- **Files:** `internal/platform/telemetry.go`, `internal/engine/runner/runner.go`, `internal/worker/events.go`, `internal/platform/telemetry_test.go`

### T78: Measure the exchange

Add the remaining metrics listed in spec section 9.

- [x] **T78 done**
  - [x] Every metric in section 9 exists
  - [x] User and order ids are never used as labels
  - [x] Metric code stays outside the engine core
- **Verify:** `go test ./...`; then check each metric in Prometheus
- **Depends on:** T76, T73
- **Size:** S
- **Files:** `internal/engine/runner/metrics.go`, `internal/worker/metrics.go`, `internal/api/metrics.go`

### T79: Create dashboards and alerts

Store the three dashboards and five alerts in the repository.

- [x] **T79 done**
  - [x] Dashboards load automatically on a clean start
  - [x] Each alert fires in a test and then clears
  - [x] Each alert says what it means and what to check first
- **Verify:** `make dev-obs`; then trigger each alert on purpose
- **Depends on:** T78, T77
- **Size:** M
- **Files:** `deploy/observability/dashboards/health.json`, `deploy/observability/dashboards/engine.json`, `deploy/observability/dashboards/business.json`, `deploy/observability/alerts.yml`

## Checkpoint 7: You can see everything

- [x] One order can be followed from the browser request to the database
- [x] Stopping the worker triggers the lag alert, and starting it clears the alert
- [ ] The owner can find a slow order in Grafana without help

## Slice 19: Prove it is ready

Module: `delivery` · Tag: `slice-19-hardening`

**Result:** Repeatable tests show that the correctness and speed targets are met.

### T80: Run one million random commands

Run a long random test that covers every engine feature.

- [x] **T80 done**
  - [x] All four ledger checks hold after 1,000,000 commands
  - [x] A restart in the middle gives the same final state
  - [x] The test reports how often each feature was used, so gaps are visible
- **Verify:** `make test-million`
- **Depends on:** T73, T68
- **Size:** S
- **Files:** `internal/engine/million_test.go`, `Makefile`

### T81: Create the load test

Send orders over REST and measure the time until the WebSocket result.

- [x] **T81 done**
  - [x] The report shows latency percentiles, errors, and missing results
  - [x] Killing the engine or worker during a run loses and repeats nothing
  - [x] It refuses to target anything except localhost unless a flag allows it
- **Verify:** `make load RATE=100 DURATION=5m`
- **Depends on:** T59, T69, T27
- **Size:** M
- **Files:** `cmd/loadtest/main.go`, `internal/loadtest/runner.go`, `internal/loadtest/report.go`, `Makefile`

### T82: Fix security, accessibility, and coverage gaps

Check the finished product against spec sections 7, 8.5, and 14.

- [x] **T82 done**
  - [x] Coverage targets are enforced in CI
  - [x] Automated accessibility checks pass, and the main journey works by keyboard and at 375 px
  - [x] Tests prove that users can't read or change each other's data
- **Verify:** `make lint test test-integration test-e2e` with the coverage check on
- **Depends on:** T71, T75
- **Size:** M
- **Files:** `.github/workflows/ci.yml`, `web/e2e/accessibility.spec.ts`, `internal/api/headers.go`, `internal/api/security_test.go`

## Slice 20: Live demo

Module: `delivery` · Tag: `slice-20-launch`

**Result:** The exchange runs on the VPS, and its README explains it.

### T83: Create the production Compose file

Set memory limits, log limits, restart rules, SMTP settings, and an Nginx example.

- [x] **T83 done**
  - [x] Memory limits match spec section 9
  - [x] Only the web and API ports are published, and only on localhost
  - [x] The runbook covers deploy, rollback, admin access, and the Grafana tunnel
- **Verify:** `docker compose -f deploy/compose.prod.yml config`; then run it locally with test settings
- **Depends on:** T79, T82
- **Size:** M
- **Files:** `deploy/compose.prod.yml`, `deploy/.env.example`, `deploy/nginx/exchange.conf.example`, `docs/runbook.md`

### T84: Publish images from GitHub Actions

Build once in CI, so the VPS never compiles anything.

- [ ] **T84 done** (written and tried with a local registry; the first real run needs an approved push)
  - [ ] Images are published only after all tests pass
  - [ ] Images are tagged by commit, so rollback is possible
  - [ ] No secret is stored in an image
- **Verify:** Run the workflow after an approved push, then pull the images locally
- **Depends on:** T05, T83
- **Size:** S
- **Files:** `.github/workflows/release.yml`, `deploy/compose.prod.yml`

### T85: Write the README and decision records

Explain the project to a recruiter in five minutes.

- [ ] **T85 done**
  - [ ] The demo GIF shows trading and a liquidation
  - [ ] Setup works from the written steps alone
  - [ ] A guide lists every slice tag and what it teaches
- **Verify:** Follow the README on a clean checkout
- **Depends on:** T71, T79
- **Size:** M
- **Files:** `README.md`, `docs/decisions/0001-single-writer-engine.md`, `docs/decisions/0002-kafka-command-log.md`, `docs/decisions/0003-double-entry-ledger.md`, `docs/images/demo.gif`

### T86: Deploy to the VPS

Put the exchange online. **Needs the owner's approval before each change on the VPS.**

- [ ] **T86 done**
  - [ ] The full journey works over HTTPS with a real email
  - [ ] Only the site is reachable from the internet
  - [ ] Other sites on the VPS still work
- **Verify:** Run the public smoke test in the runbook, then scan the open ports
- **Depends on:** T84, T80, T81
- **Size:** M
- **Files:** `docs/runbook.md`, `deploy/nginx/exchange.conf.example`

### T87: Measure the live system

Compare the live system with the targets in spec section 16.

- [ ] **T87 done**
  - [ ] At 100 orders per second, 99% finish in under 150 ms
  - [ ] Every container stays within its memory limit for 24 hours
  - [ ] Results are recorded, including any missed target
- **Verify:** `make load` against the VPS with approval, then review 24 hours of dashboards
- **Depends on:** T86, T85
- **Size:** S
- **Files:** `docs/results.md`, `README.md`

## Checkpoint 8: V1 is complete

- [ ] Every item in spec section 16 is checked, except the owner's own learning check
- [ ] The owner has tried the live demo and approved V1
- [ ] The final version is tagged `v1.0.0`
