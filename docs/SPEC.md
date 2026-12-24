# Spec: Crypto Futures Exchange Simulation — V1

Status: **approved on 2026-12-22** · Date: 2026-12-22 · Intent: [crypto-exchange.md](intent/crypto-exchange.md)

## Contents

1. [Objective](#1-objective)
2. [Capability map](#2-capability-map)
3. [Architecture](#3-architecture)
4. [Trading rules](#4-trading-rules)
5. [Ledger](#5-ledger)
6. [Market simulation](#6-market-simulation)
7. [Accounts and security](#7-accounts-and-security)
8. [Interfaces](#8-interfaces)
9. [Observability](#9-observability)
10. [Tech stack](#10-tech-stack)
11. [Commands](#11-commands)
12. [Project structure](#12-project-structure)
13. [Code style and commits](#13-code-style-and-commits)
14. [Testing strategy](#14-testing-strategy)
15. [Boundaries](#15-boundaries)
16. [Success criteria](#16-success-criteria)
17. [Out of scope](#17-out-of-scope-deferred)
18. [Assumptions and open questions](#18-assumptions-and-open-questions)

## 1. Objective

Build a futures-only crypto exchange that uses fake money and generates its own market. It has two purposes: teach its owner Go through readable commits, and work as a public portfolio demo.

### User stories

| As a | I want to | So that |
|---|---|---|
| Visitor | register, verify my email, log in, and reset my password | I have my own account |
| Trader | deposit fake USDT | I can trade without real money |
| Trader | see a live book, trades, and candles | I can follow the market |
| Trader | choose leverage and place or cancel limit and market orders | I can go long or short |
| Trader | set a take-profit and a stop-loss | my position closes without me watching it |
| Trader | see my margin, PnL, and liquidation price update live | I understand my risk |
| Trader | review orders, fills, fees, funding, and liquidations | I can see where my money went |
| Trader | pump, dump, or calm the market | I can try what a crash does to my position |
| Owner | read one working slice at a time | I learn how each Go feature is built |

## 2. Capability map

This project contains several capabilities that can be tested separately. They stay in one spec because they share one engine and one set of money rules. The module ids below are stable, and the plan will refer to them.

| Module id | Responsibility | Depends on |
|---|---|---|
| `platform` | Repository, Compose, config, migrations, CI, basic logs, metrics, and traces | — |
| `identity` | Registration, email verification, login, sessions, password reset, email sending, rate limiter | `platform` |
| `accounts` | Fake deposits, balances, ledger, engine command loop, snapshots, and recovery | `identity` |
| `trading` | Order book, matching, orders, fees, leverage, positions | `accounts` |
| `market-data` | WebSockets, live book, trades, candles, chart | `trading` |
| `simulation` | Index price generator, market maker (liquidity bot), noise trader, scenarios | `trading` |
| `risk` | Mark price, liquidation, insurance fund, take-profit and stop-loss | `trading`, `simulation` |
| `funding` | Funding rate and settlement | `risk` |
| `observability` | Dashboards, alerts, full trace path across services | all modules above |
| `delivery` | Production Compose, Nginx, image publishing, README, demo | all modules above |

**Build order:** `platform` → `identity` → `accounts` → `trading` → `market-data` → `simulation` → `risk` → `funding` → `observability` → `delivery`

Each module includes its own screens. The backend is never finished first with the frontend left for later.

## 3. Architecture

```
Browser ── HTTPS/WSS ──> Nginx (existing on VPS)
                           ├──> web   (static React files)
                           └──> api ──────── Redis (sessions, rate limits)
                                 │ │ └────── PostgreSQL + TimescaleDB
            gRPC: queries        │ │
     engine <────────────────────┘ │ Kafka: exchange.commands
       ▲ │                         ▼
       │ └── Kafka: exchange.events ──> worker ──> PostgreSQL + TimescaleDB
       │                          └───> api ─────> WebSocket clients
       └──────── Kafka: exchange.commands <── simulator (index prices)
                                 simulator ── gRPC orders ──> api
```

| Service | Owns | Does not do |
|---|---|---|
| **api** | HTTP, WebSockets, login, input validation, rate limits, order gateway | Decide balances or fills |
| **engine** | Order books, balances, positions, liquidation, funding | Write to PostgreSQL's business tables |
| **worker** | Saving events as orders, fills, ledger entries, and trades; reconciliation; sending email | Make trading decisions |
| **simulator** | Index prices, market maker, noise trader, scenarios | Change balances directly |

### 3.1 How an order flows

1. The browser sends `POST /api/v1/orders`. The API checks the session, rate limit, and input.
2. The API writes a command to `exchange.commands` and returns `202 Accepted` with the order id.
3. The engine reads the command, checks margin, matches the order, and publishes one record to `exchange.events`.
4. The API sends the result to the browser over WebSocket. The worker saves it to the database.

A `202` means "received", not "filled". The UI shows the order as pending until its event arrives.

### 3.2 Engine rules

- **Single writer.** One goroutine applies all commands in order. Both markets share one command partition because they share each user's available balance.
- **Pure core.** The core takes state and a command, and returns events. It does no I/O, reads no system clock, and uses no unseeded randomness.
- **Time comes from the log.** The commands topic uses Kafka's `LogAppendTime`. Engine time never moves backwards.
- **Deterministic order.** Go map iteration order is random, so any loop that affects results must run over sorted keys.

### 3.3 Recovery and duplicates

- Each events record holds everything produced by one command, plus that command's Kafka offset.
- The engine saves a snapshot, including the last applied offset, to a Docker volume every 60 seconds and on graceful shutdown.
- On startup it loads the snapshot and replays later commands. It reads the last events record and does not republish results at or below that offset.
- The worker stores the last applied command offset in the same database transaction as its writes. A repeated record therefore changes nothing.
- The worker collects records for up to 100 ms and saves them together. Live results don't wait for this, because the API reads them from Kafka.
- The engine refuses to start, with a clear error, if Kafka no longer holds commands it needs to replay.
- A release that changes engine logic starts from a graceful-shutdown snapshot, so old commands are never replayed with new rules.

### 3.4 Kafka topics

| Topic | Partitions | Retention | Producer | Consumers |
|---|---|---|---|---|
| `exchange.commands` | 1 | 48 hours or 2 GB | api, simulator | engine |
| `exchange.events` | 1 | 48 hours or 2 GB | engine | api, worker |

Kafka runs as one KRaft broker with replication factor 1. Producers use `acks=all` and idempotent writes. Messages are Protobuf. A single broker is acceptable for a demo but is not highly available.

## 4. Trading rules

### 4.1 Markets

| Setting | BTCUSDT-PERP | ETHUSDT-PERP |
|---|---|---|
| Starting index price | 60,000 | 3,000 |
| Tick size (price step) | 0.1 USDT | 0.01 USDT |
| Lot size (quantity step) | 0.001 BTC | 0.01 ETH |
| Maximum order size | 10 BTC | 200 ETH |
| Leverage | 1x to 50x, default 10x | 1x to 50x, default 10x |
| Maintenance margin rate | 0.5% | 0.5% |
| Maker / taker fee | 0.02% / 0.05% | 0.02% / 0.05% |
| Liquidation fee | 0.5% | 0.5% |

These values are configuration, not constants in the code. The UI always shows that prices are simulated.

### 4.2 Numbers

- Prices are whole ticks, quantities are whole lots, and money is whole micro-USDT (0.000001 USDT), all in `int64`.
- One tick times one lot is exactly 100 micro-USDT in both markets, so trade value never needs rounding.
- Multiply-then-divide operations use a 128-bit intermediate value. Overflow is an error, never a silent wrap.
- Fees round **up**. Margin released to users rounds **down**. Money is never created by rounding.
- A position stores its total entry cost, not an average price. The average entry price is calculated for display only.
- JSON sends prices, quantities, and money as decimal strings. Floats never touch money.

### 4.3 Orders

- **Types:** limit (good until cancelled) and market (immediate or cancel).
- **Flags:** `reduce_only`, which can only shrink a position.
- **Triggers:** take-profit and stop-loss, described in [section 4.8](#48-take-profit-and-stop-loss).
- **Matching:** best price first, then oldest first. The resting order sets the trade price.
- **States:** `pending` → `open` → `partially_filled` → `filled`, or `cancelled` / `rejected`.
- **Price band:** a buy limit above mark × 1.01, or a sell limit below mark × 0.99, is rejected. A market order is limited to the same prices, and any remainder is cancelled.
- **Far orders:** a limit order more than 50% away from mark is rejected.
- **Self-trading:** if an order would match the same user's resting order, the rest of the incoming order is cancelled.
- **Open order limit:** 100 per user per market.
- **Duplicates:** the same `Idempotency-Key` within 10 minutes returns the original order id. The engine also rejects an order id it has seen in that period.

### 4.4 Margin

Each user has one position per market (one-way mode), and each position has its own isolated margin.

**Reserving margin.** Every order that is not reduce-only reserves:

```
reserve = (reserve_price × quantity / leverage) + taker_fee(reserve_price × quantity)

reserve_price for a buy  = limit price (for a market order, the band price)
reserve_price for a sell = the higher of the limit price and the best bid
```

`reserve_price` is the highest price at which the order can fill, so a fill never needs more than was reserved. The unused part is released.

- An order that would close a position also needs a reserve unless it is reduce-only. This is deliberately stricter than large exchanges, and keeps the logic easy to follow. The UI's **Close** button sends a reduce-only market order. **Flip** sends the same, waits until it is filled, and then opens the other side with a second market order, so the new position can use the margin that the old one returned.
- When a fill reduces a position, that part of the reserve is released.
- An order larger than the opposite position closes it and opens a new one with the rest.
- Total resting reduce-only quantity can't exceed the position. The engine trims the newest orders first.
- Leverage can only change when the user has no position and no open orders in that market.

**Formulas.** `side` is +1 for long and −1 for short.

| Value | Formula |
|---|---|
| Initial margin | `entry_cost / leverage` |
| Unrealized PnL | `side × (mark × quantity − entry_cost)` |
| Equity | `position_margin + unrealized_pnl` |
| Maintenance margin | `mark × quantity × 0.005` |
| Liquidation price, long | `(entry_cost − position_margin) / (quantity × 0.995)` |
| Liquidation price, short | `(entry_cost + position_margin) / (quantity × 1.005)` |

The displayed liquidation price rounds down for longs and up for shorts. The engine doesn't use the displayed price; it compares equity with maintenance margin directly.

**Closing.** Closing part of a position releases the same share of its margin and entry cost. Losses are taken from the released margin, then the position's remaining margin, then the insurance fund. They never reach the user's available balance. The trading fee is collected last, only from what is left.

### 4.5 Mark price

The engine updates the mark price on every index tick, twice per second:

```
basis = 30-second exponential moving average of (book midpoint − index)
mark  = index + clamp(basis, −0.5% × index, +0.5% × index)
```

If either side of the book is empty, that sample counts as zero. The mark price, not the last trade, drives PnL and liquidation, so one odd trade can't liquidate anyone.

On each tick, the engine performs these steps in order: index, mark, funding if due, liquidation checks, then take-profit and stop-loss checks. A user's position is also checked right after each of their fills.

### 4.6 Liquidation

A position is liquidated when `equity ≤ maintenance margin`:

1. Cancel the user's open orders in that market and block new ones.
2. Send a reduce-only, immediate-or-cancel order for the whole position, limited to 5% beyond the mark price.
3. If some of the position remains, retry on the next tick until it is closed.
4. From any margin left, pay the liquidation fee to the insurance fund, up to what is available. Return the rest to the user.
5. If losses exceed the margin, the insurance fund pays the difference.

The liquidated user doesn't also pay a taker fee. The other side pays its normal maker fee. The fund starts with 1,000,000 fake USDT. Because there is no auto-deleveraging, it may go negative; that is recorded in the ledger and triggers an alert.

**Worked example.** A 10x long of 0.1 BTC at 60,000 has an entry cost of 6,000, a margin of 600, and a taker fee of 3.

| Event | Result |
|---|---|
| Displayed liquidation price | 5,400 / 0.0995 = 54,271.3 |
| Closed at 54,271.3 | Loss 572.87; the remaining 27.13 goes to the insurance fund |
| Closed at 53,900 instead | Loss 610; the user loses 600 and the fund pays 10 |

### 4.7 Funding

Funding settles at 00:00, 08:00, and 16:00 UTC. The engine samples the premium on every index tick.

```
premium = average of (book midpoint − index) / index over the period
rate    = premium + clamp(0.01% − premium, −0.05%, +0.05%)
rate    = clamp(rate, −0.5%, +0.5%)
payment = mark × quantity × rate
```

- A positive rate means longs pay shorts. A negative rate means shorts pay longs.
- Payments change the position's margin, so its liquidation price moves too.
- If a payment is larger than the position's margin, the insurance fund covers the difference.
- Payers round up and receivers round down. The tiny remainder goes to the insurance fund.
- If the system was down at the settlement time, it settles once on the next tick.
- The interval is configurable, so local demos can use a few minutes.

**Example:** at a mark price of 60,000 and a rate of 0.01%, a 0.1 BTC long pays 0.60 USDT.

### 4.8 Take-profit and stop-loss

A take-profit (TP) or stop-loss (SL) closes the **whole position** when the mark price reaches a chosen level. Each position can have one of each.

| Position | Take-profit triggers when | Stop-loss triggers when |
|---|---|---|
| Long | mark ≥ TP price | mark ≤ SL price |
| Short | mark ≤ TP price | mark ≥ SL price |

- **Setting them:** on an open position, or as optional fields on a new order. Those from an order become active at the first fill that opens or adds to a position, and replace any existing ones.
- **Validation:** a price on the wrong side is rejected. An open position is checked against the mark price, a limit order against its limit price, and a market order against the mark price.
- **When triggered:** the engine cancels the other one and sends a reduce-only market order for the position's current size. If some remains, it retries on each tick until the position is closed. If one of the user's own resting orders is in the way, that order is cancelled, because protecting the position is more important.
- **Fees and price:** the normal taker fee applies. The fill price isn't guaranteed, so a stop-loss can lose more than expected in a fast market.
- **Clean-up:** both are cancelled when the position closes, flips, or is liquidated.
- **Limits:** they reserve no margin and don't count toward the 100-order limit.
- **Liquidation wins:** if one tick would trigger both liquidation and a stop-loss, the position is liquidated.
- **UI warning:** the form warns when a stop-loss is beyond the liquidation price, because it would never trigger.

## 5. Ledger

The engine decides balances in memory. The ledger is the permanent double-entry record that proves they are right.

- Every movement is one transaction with two or more entries that **sum to zero**. PostgreSQL checks this at commit.
- Entries are append-only. The application's database role can't update or delete them; corrections are new entries.
- The one exception is a job inside the database. Every hour, it joins transactions between bots and the house that are older than 24 hours into one per reason. All balances stay equal to the sum of their entries. A transaction with a user in it is never changed.
- Each transaction stores the command offset and event index that caused it, with a unique constraint.
- Order reserves are not ledger entries, because no money moves. They are engine state shown as "in orders".

| Account | Purpose |
|---|---|
| `user:{id}:wallet` | Available balance plus order reserves |
| `user:{id}:margin:{market}` | Isolated margin of one position |
| `house:faucet` | Source of fake deposits; negative by design |
| `house:fees` | Trading fees collected |
| `house:insurance` | Insurance fund |
| `house:pnl_clearing` | Other side of every realized profit or loss |

`house:pnl_clearing` is needed because one trader can realize a profit while the opposite side is still open.

**Checks that must always hold:**

1. All ledger entries sum to zero.
2. Long quantity equals short quantity in each market.
3. `house:pnl_clearing` equals the sum of all open positions' unrealized PnL.
4. At the same command offset, engine balances equal ledger balances.

The worker checks these every minute and raises an alert on any mismatch.

## 6. Market simulation

- **Index price:** a random walk with drift back toward the starting price and changing volatility. It publishes twice per second, uses a seeded generator, and continues from the last price after a restart.
- **Market maker (the liquidity bot):** quotes 19 levels on each side of the index in both markets, refreshing at most twice per second as one replace-quotes command. It shifts its prices to reduce its inventory, but always quotes both sides.
- **Noise trader:** a second bot that sends about one small market order per second and market, in bursts of the same side, with pauses of up to 4 seconds. It trades up to 3 times as often when the index moves a lot. Without it, the chart would barely move when no visitors are trading. It leans against its own position to keep it small.
- **Fair play:** both bots are normal accounts with fake deposits and 1x leverage. They pay fees and follow the same margin and liquidation rules. They skip only the rate limiter, the 100-order limit, and the deposit limits.
- **Scenarios:** `crash` moves the index down 15% over 60 seconds, `pump` moves it up 15%, and `calm` lowers volatility. Every verified user can start them, under the names Pump, Dump, and Sideways. Only one runs at a time for the whole site, and each use is logged with the user's id. A pump is refused while a price is above 1.5 times its start, and a crash while one is below 1/1.5 of it. Otherwise, an hour of pumps would multiply the price by 4,000.

## 7. Accounts and security

- **Passwords:** 10 to 128 characters, hashed with argon2id.
- **Sessions:** a random token in a `Secure`, `HttpOnly`, `SameSite=Lax` cookie. Redis stores only its hash. Sessions last 7 days.
- **Cross-site requests:** state-changing requests and WebSocket connections must come from an allowed origin.
- **Email verification:** registering sends a single-use link valid for 24 hours. Until it is used, the user can log in and look around, but can't deposit or trade. The user can request a new link.
- **Password reset:** an emailed single-use link valid for 30 minutes. A completed reset also verifies the address, because it proves access to the inbox. It ends all of that user's sessions.
- **Sending email:** the API saves an email job in the same database transaction as the change that caused it. The worker creates the token, stores only its hash, sends the email, and retries failures. Email problems therefore never block a request. Every email has a designed form and a plain text one with the same content, and loads nothing from the internet.
- **No account discovery:** registration, resend, and reset requests get the same answer whether or not the email exists. Registering an existing address emails its owner a notice instead. Login errors don't say which field was wrong.
- **Admin role:** granted only from the command line on the server.
- **Fake deposits:** up to 10,000 USDT each and 50,000 USDT per user per day.
- **Internal gRPC:** reachable only on the Docker network, and each caller sends a service token.
- **Privacy:** passwords, tokens, cookies, and email addresses never appear in logs, metrics, or traces.

### Rate limits

A token bucket in Redis, written by us as an atomic Lua script. A blocked request gets `429` with a `Retry-After` header.

| Action | Limit |
|---|---|
| Register | 5 per hour per IP |
| Login | 5 per minute per IP, and 10 per hour per email |
| Resend a verification email | 3 per hour per email, and 10 per hour per IP |
| Request a password reset | 3 per hour per email, and 10 per hour per IP |
| Place an order | 10 per second per user, burst 20 |
| Cancel an order | 20 per second per user, burst 40 |
| Everything else | 20 per second per IP, burst 40 |

If Redis is down, login and trading requests are refused, and public market data stays available. The client IP is taken from Nginx's header only when the request comes from a trusted proxy.

## 8. Interfaces

### 8.1 REST, under `/api/v1`

| Method and path | Purpose |
|---|---|
| `POST /auth/register`, `/auth/login`, `/auth/logout` | Account access |
| `POST /auth/email/verify`, `/auth/email/resend` | Email verification |
| `POST /auth/password/forgot`, `/auth/password/reset` | Password reset |
| `GET /me` | Current user |
| `GET /markets` | Market settings and current prices |
| `GET /markets/{symbol}/book`, `/trades`, `/candles` | Market data. Candles can have any length up to 59m, 23h, 365d, 52w, or 12M |
| `GET /markets/{symbol}/funding` | Current estimate and past rates |
| `POST /deposits`, `GET /deposits` | Fake deposits |
| `GET /account` | Balances and positions |
| `PUT /markets/{symbol}/leverage` | Change leverage |
| `POST /orders` | Place an order, with optional `take_profit` and `stop_loss`; needs an `Idempotency-Key` header |
| `DELETE /orders/{id}`, `DELETE /orders?symbol=` | Cancel one order or all |
| `PUT /positions/{symbol}/triggers`, `DELETE /positions/{symbol}/triggers` | Set or remove take-profit and stop-loss |
| `GET /orders`, `/fills`, `/triggers`, `/funding`, `/liquidations`, `/ledger` | History, newest first, with cursor paging |
| `POST /scenarios`, `GET /scenarios` | Start a scenario, and see what is running |
| `GET /admin/status` | Bots, and who started which scenario, for admins |

All errors have the same shape:

```json
{"error": {"code": "insufficient_margin", "message": "Not enough available balance.", "trace_id": "4bf92f35"}}
```

### 8.2 WebSocket, at `/ws`

| Channel | Access | Content |
|---|---|---|
| `book:{symbol}` | Public | Top 20 levels per side, at most every 100 ms |
| `trades:{symbol}` | Public | New trades |
| `ticker:{symbol}` | Public | Index, mark, last price, and funding estimate |
| `candles:{symbol}:{interval}` | Public | Updates to the current candle, with its volume and how much of it takers bought |
| `account` | Logged-in user | Orders, fills, balances, positions, liquidations, funding |

Book messages contain full snapshots of those levels, so clients never have to rebuild missed changes. After reconnecting, the client reloads its state over REST. A client that reads too slowly is disconnected.

### 8.3 gRPC, internal only

| Service | Served by | Called by | Methods |
|---|---|---|---|
| `EngineQuery` | engine | api, worker, simulator | `GetBook`, `GetAccount`, `GetMarkets` |
| `OrderGateway` | api | simulator | `PlaceOrder`, `CancelOrder`, `ReplaceQuotes`, `StreamAccount` |
| `SimulatorControl` | simulator | api | `StartScenario`, `GetStatus` |

Commands that change engine state always go through Kafka, because replay depends on a complete log. gRPC is for queries, the bots' order entry, and simulator control.

### 8.4 Stored data

| Data | Storage | Kept for |
|---|---|---|
| Users, email tokens and jobs, deposits, orders, take-profit and stop-loss history, fills, funding, liquidations, ledger | PostgreSQL tables | No automatic deletion for users. Orders, fills, and ledger entries of bots: 24 hours |
| Public trades | TimescaleDB hypertable, compressed after 1 day | 30 days, because the candles are made from them |
| Candles: 1m, 3m, 5m, 15m, 30m, 1h, 2h, 4h, 6h, 8h, 12h, 1d, 1w | TimescaleDB continuous aggregates. Other lengths are joined from these | 1 year |
| Sessions, rate limits, idempotency keys | Redis | Until they expire |

Bot orders are saved only if they fill. Otherwise, constant requoting would fill the disk.

### 8.5 Screens

| Screen | Content |
|---|---|
| Register, verify email, log in, forgot password, reset password | Account forms |
| Trade | Chart, book, trades, order form, positions with take-profit and stop-loss, open orders |
| Wallet | Balances, fake deposit, ledger history |
| History | Orders, take-profit and stop-loss, fills, funding, liquidations. Grouped by day, filtered by market, with totals of the rows shown |
| Admin | Scenario buttons and simulator status |

The trading screen is designed for desktop first and stays usable at 375 px wide. Forms and orders work by keyboard, and color is never the only sign of buy or sell.

## 9. Observability

- **Traces:** OpenTelemetry context travels in HTTP, gRPC, and Kafka headers. One trace shows an order going through API, Kafka, engine, and worker. Production keeps 10% of user requests; index ticks and bot quotes are not traced.
- **Logs:** JSON from Go's `slog`, with a `trace_id` where one exists. Alloy sends them to Loki.
- **Metrics:** Prometheus collects request rates, errors, and latency; Kafka lag; engine command time; WebSocket clients; open interest; liquidations; take-profit and stop-loss triggers; insurance fund balance; failed emails; and ledger mismatches.
- **Dashboards:** service health, trading engine, and business view, all stored in the repository.
- **Alerts in Grafana:** ledger mismatch, service down, consumer lag over 30 seconds, negative insurance fund, and disk over 80% full.
- **Retention on the VPS:** metrics 7 days, logs 3 days, traces 2 days.
- **Access:** Grafana is not public. The owner reaches it through an SSH tunnel.

### Memory limits on the VPS

| Container | Limit | Container | Limit |
|---|---|---|---|
| kafka | 1,024 MB | prometheus | 384 MB |
| postgres + timescaledb | 768 MB | loki | 384 MB |
| api | 256 MB | tempo | 384 MB |
| engine | 256 MB | grafana | 256 MB |
| worker | 128 MB | alloy | 256 MB |
| simulator | 128 MB | redis | 128 MB |
| web | 32 MB | **Total** | **4,384 MB** |

These are starting limits, to be checked under load. The total leaves about 2.6 GB of the 7 GB free.

## 10. Tech stack

Use Go 1.27 and Node 26. `go.mod` pins the exact Go version, and Go downloads it when needed. For everything else, use the current stable version when it is first added, and pin it exactly in `go.mod`, the npm lockfile, or the image tag.

| Area | Choice |
|---|---|
| HTTP and WebSocket | `chi`, `coder/websocket` |
| Database | PostgreSQL with TimescaleDB, `pgx`, `sqlc`, `goose` |
| Messaging and cache | Apache Kafka with `franz-go`, Redis with `go-redis` |
| Internal calls | gRPC and Protobuf, generated with `buf` |
| Observability | OpenTelemetry, Prometheus, Loki, Tempo, Alloy, Grafana |
| Frontend | React, TypeScript in strict mode, Vite, Tailwind CSS, TradingView Lightweight Charts, TanStack Query, Zustand |
| Tests | Go `testing`, `testcontainers-go`, Vitest, Playwright |
| Quality | `golangci-lint`, `govulncheck`, ESLint, GitHub Actions |
| Email | Mailpit locally, an SMTP provider in production |

## 11. Commands

The Makefile created in the first slice will provide these. None exist yet.

| Command | What it runs |
|---|---|
| `make dev` | `docker compose -f deploy/compose.yml up --build -d --wait` |
| `make dev-obs` | The same with `--profile observability` |
| `make down` | `docker compose -f deploy/compose.yml --profile observability down` |
| `make generate` | `buf generate && sqlc generate` |
| `make migrate` | `goose -dir db/migrations postgres "$DATABASE_URL" up` |
| `make test` | `go test -race ./...` and `npm --prefix web test -- --run` |
| `make test-integration` | `go test -race -tags=integration ./...` |
| `make test-e2e` | `npm --prefix web run test:e2e` |
| `make bench` | `go test -run='^$' -bench=. -benchmem ./internal/engine/...` |
| `make lint` | `golangci-lint run ./... && govulncheck ./... && npm --prefix web run lint` |
| `make build` | `go build ./cmd/... && npm --prefix web run build` |
| `make admin EMAIL=…` | Grants the admin role to one account |

GitHub Actions builds the production images. The VPS only pulls and starts them:

```bash
docker compose -f deploy/compose.prod.yml pull && docker compose -f deploy/compose.prod.yml up -d --wait
```

## 12. Project structure

```
cmd/
  api/ engine/ worker/ simulator/   → One small main.go per service
  admin/ loadtest/                  → Commands: make an admin, and measure the exchange
internal/
  engine/                           → Pure core: book, margin, liquidation, funding
  engine/runner/                    → Kafka loop, snapshots, and recovery
  api/                              → HTTP, WebSocket, and order gateway
  identity/                         → Users, sessions, and password reset
  ledger/                           → Entries, balance checks, and reconciliation
  worker/                           → Event consumers and database writes
  simulator/                        → Price generator, bots, and scenarios
  ratelimit/                        → Redis token bucket
  fixed/                            → Integer money, price, and quantity types
  platform/                         → Config, logging, telemetry, and clients
proto/                              → gRPC and Kafka message definitions
gen/                                → Generated Go code; never edited by hand
db/migrations/  db/queries/         → goose migrations and sqlc queries
scripts/                            → Checks used by the Makefile and CI
web/src/                            → React app, grouped by feature
web/e2e/                            → Playwright tests
deploy/                             → Compose files, Nginx example, dashboards
docs/                               → This spec, intent, and decisions
```

Go unit tests sit beside the code they test. Files that need Docker end in `_integration_test.go`.

## 13. Code style and commits

```go
// Fee returns the trading fee for a notional value, rounded up so that
// rounding never favors the user over the ledger.
func Fee(notional fixed.USDT, rate fixed.PPM) (fixed.USDT, error) {
	if notional < 0 || rate < 0 {
		return 0, fmt.Errorf("fee: notional %d and rate %d must not be negative", notional, rate)
	}
	return fixed.MulDivCeil(notional, int64(rate), fixed.PPMScale)
}
```

- Use distinct types for prices, quantities, and money, so the compiler catches mix-ups.
- Return errors with context and handle each one once. Don't panic in normal operation.
- Pass `context.Context` first to anything that does I/O. Every goroutine has a clear owner and a way to stop.
- Define small interfaces where they are used, not where they are implemented.
- Prefer plain, readable Go over clever abstractions. Comments explain why, not what.
- Format with `gofmt`. In TypeScript, avoid `any` and keep server data in TanStack Query.

### Commits as lessons

Commits are small, build successfully, and pass their tests. Aim for under 300 changed lines, not counting generated code. Each message follows this pattern:

```
feat(trading): match limit orders by price and time

Why: resting orders must fill in a fair and predictable order.

How: each price level keeps a FIFO queue, so the oldest order fills first.

Go concepts: slices, pointer receivers, table-driven tests.

Try it: go test ./internal/engine -run TestBook_PriceTimePriority -v
```

A slice ends with a working feature that can be seen in the browser and a tag such as `slice-03-deposit`. Slices that only add groundwork must end with a command that shows them working.

## 14. Testing strategy

Write the failing test first for engine, ledger, and identity code.

| Level | Covers | Tools |
|---|---|---|
| Unit | Matching, margin, funding, liquidation, take-profit and stop-loss, rounding | Table-driven Go tests |
| Property and fuzz | The ledger checks in section 5, a book that is never crossed, no negative available balance | Go fuzzing with random command sequences |
| Replay | The same commands always give identical events and state, with or without a restart | Go tests |
| Integration | PostgreSQL, Redis, Kafka, duplicate delivery, crash recovery | `testcontainers-go` |
| Frontend unit | Order form, number formatting, WebSocket reconnect | Vitest |
| End to end | Register → verify email → deposit → trade → crash → liquidation → history; stop-loss trigger; password reset | Playwright |
| Load | Order latency and memory on the VPS | A small Go load tool |

**Coverage:** at least 90% of lines in `internal/engine`, `internal/ledger`, and `internal/fixed`, and 70% in other hand-written Go packages. CI runs lint, unit, and integration tests on every push, and end-to-end tests before images are published.

## 15. Boundaries

**Always**

- Run lint and the relevant tests before each commit.
- Check all outside input at the API, and check trading rules again in the engine.
- Update this spec first when a decision changes.
- Explain the reason and the Go concepts in each commit.

**Ask first**

- Adding a dependency or service that isn't in this spec.
- Changing a trading formula, ledger rule, or public API after its slice is finished.
- Changing or deleting a migration that has already run on the VPS.
- Pushing to GitHub, publishing images, or doing anything on the VPS.

**Never**

- Commit secrets, or put them in images or logs.
- Use floats for money, or change a balance without an event and ledger entry.
- Read the clock, do I/O, or start goroutines inside the engine core.
- Edit generated files, or skip or remove a failing test to make CI pass.
- Connect to real wallets, blockchains, or payment providers.
- Expose Kafka, Redis, PostgreSQL, gRPC, Grafana, or Mailpit to the internet.
- Touch other projects or their Nginx configuration on the VPS.

## 16. Success criteria

**Product**

- [ ] A new visitor can register, verify their email, deposit, and open a leveraged position within 3 minutes, without instructions.
- [x] Limit, market, reduce-only, and cancel all work in both markets, and the UI updates without a refresh.
- [x] An unverified user can't deposit or trade; using the emailed link unlocks both, and the link works only once.
- [x] A password reset works from email to new login, and old sessions stop working.
- [x] A crash scenario liquidates a 10x long, and the user can see the liquidation, fee, and ledger entries.
- [x] Take-profit and stop-loss each close a long and a short at the right trigger, and the other one is cancelled.
- [x] Funding settles on schedule, and total payments, receipts, and rounding balance to zero.

**Correctness**

- [x] The four ledger checks hold after 1,000,000 random commands.
- [x] Killing the engine during a load test loses no accepted command, creates no duplicate, and ends in the same state as an uninterrupted run.
- [x] Killing the worker during a load test leaves no missing or repeated ledger entries.
- [x] The examples in sections 4.6 and 4.7 exist as passing tests.

**Performance**

- [x] The engine core handles at least 100,000 orders per second in a single-threaded benchmark on the development machine.
- [ ] On the VPS at 100 orders per second, the time from API request to WebSocket result is under 150 ms for 99% of orders.
- [ ] All containers stay within their memory limits during a 24-hour run.

**Operations**

- [ ] On a clean machine with Docker, `make dev` starts a working local exchange.
- [x] One order can be followed through API, Kafka, engine, and worker in a single Grafana trace, with matching logs.
- [x] The public site runs over HTTPS behind the existing Nginx, and only the site itself is reachable from the internet.

**Learning**

- [ ] Every slice is tagged, builds on its own, and has commits that follow section 13.
- [ ] The owner can explain each slice from its commits. Only the owner can check this one.

## 17. Out of scope (deferred)

| Idea | Why it is deferred |
|---|---|
| Cross margin | Much harder risk calculations |
| Hedge mode | Doubles position logic for little extra learning |
| Auto-deleveraging | The insurance fund is enough for a demo |
| Tiered margin limits | Not needed at these order sizes |
| Post-only orders and partial take-profit or stop-loss | One of each for the whole position covers the main idea |
| Adding margin to an open position | Leverage already covers the main idea |
| Two-factor login | Not needed to protect fake money |
| Public API keys for traders | Bots use internal gRPC instead |
| Kafka cluster and multiple engines | Doesn't fit the VPS or the learning goal |
| Automated off-server backups | Losing demo data is acceptable in V1 |

These are excluded from the project, not only from V1: spot trading, real money, blockchain deposits, KYC, a mobile app, and Kubernetes.

## 18. Assumptions and open questions

**Decisions made while writing this spec.** These weren't covered in the interview. They were listed for review before the spec was approved:

1. Maximum leverage is 50x, with the fees, margin rates, and limits in section 4.
2. A noise trader bot runs beside the market maker, so the chart moves without visitors.
3. Ordinary closing orders need free margin; reduce-only orders don't.
4. There are no withdrawals, because deposits are fake.
5. The UI is in English and uses a dark theme.
6. Take-profit and stop-loss use the mark price and close the whole position.
7. Unverified users can log in and watch the market, but can't deposit or trade.
8. Every verified user can start a crash or pump. At first, only admins could. The price limits in section 6 keep the market usable.

**Open questions.** None blocks the early work.

| # | Question | Default |
|---|---|---|
| 1 | What is the GitHub repository path? It becomes the Go module name. | A placeholder until the first push |
| 2 | Which domain or subdomain will the site use? | Decide before `delivery` |
| 3 | Which SMTP provider will send verification and reset emails? | Decide before `delivery` |
| 4 | Does Nginx run directly on the VPS or in a container? | Directly on the VPS, forwarding to localhost ports |
