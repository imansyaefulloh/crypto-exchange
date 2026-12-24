# Crypto futures exchange simulation

A complete futures exchange with its own matching engine, written in Go. You can register, deposit fake money, trade BTC and ETH with leverage, and lose it all in a crash. The market never sleeps: bots trade day and night.

**Try it:** [exchange.imans.dev](https://exchange.imans.dev)

**Everything is simulated.** The project has no blockchain, no real money, and no connection to a real exchange.

![Opening a 25x long position, and its liquidation when the market crashes](docs/images/demo.gif)

## What it can do

- **Trading:** limit, market, and reduce-only orders, take-profit and stop-loss, and isolated margin with up to 50x leverage
- **Risk:** mark prices, liquidation with an insurance fund, and funding payments every 8 hours
- **Live data:** order book, trades, and candles over WebSocket
- **Accounts:** registration with email verification, password reset, sessions, and rate limits
- **Simulation:** a price generator, a market maker, a noise trader, and buttons that let every user pump or dump the price
- **Operations:** metrics, logs, and traces, with dashboards and alerts in Grafana

## How it works

```mermaid
flowchart LR
  browser([Browser]) -->|HTTPS, WebSocket| nginx[Nginx + React]
  nginx --> api
  api -->|commands| kafka[(Kafka)]
  simulator -->|index prices| kafka
  kafka -->|commands| engine
  engine -->|events| kafka
  kafka -->|events| worker
  kafka -->|events| api
  worker --> postgres[(PostgreSQL + TimescaleDB)]
  api --> postgres
  api --> redis[(Redis)]
  api -.->|gRPC questions| engine
  simulator -.->|gRPC bot orders| api
```

1. The API checks an order, writes it to Kafka, and answers "received".
2. The engine reads one command after the other. It alone decides who trades and what everybody owns, in memory and without a database.
3. The worker saves the result in PostgreSQL, while the API shows it to the browser. This takes about 4 milliseconds from start to end.

[More diagrams](docs/diagrams/README.md) show each process step by step, the life of an order, the tables, and what runs where.

Three decisions shape everything else:

- [One goroutine owns the whole market](docs/decisions/0001-single-writer-engine.md), so there are no locks and every result can be repeated.
- [Kafka holds every command](docs/decisions/0002-kafka-command-log.md), so a killed engine continues where it stopped.
- [Every movement of money is written twice](docs/decisions/0003-double-entry-ledger.md), so a mistake can't hide.

## How well it works

Measured on the development computer, which has 16 threads. A small server will be slower. `make` lists the command behind each number.

| Question | Result |
|---|---|
| How fast is the engine alone? | About 380,000 orders per second on one CPU core |
| How long does an order take? | At 100 orders per second for 5 minutes, 99% were finished in 5.2 ms, from the request to the live result |
| And on the small live server? | 99% in 1.5 seconds, half of them in 92 ms. The goal was 150 ms, and [the results](docs/results.md) say why it was missed |
| What if the engine and the worker are killed under load? | Killed twice each during 9,000 orders: none lost, none repeated |
| Is the money always right? | Four checks hold after each of 1,000,000 random commands, with 13,423 liquidations |
| How well is it tested? | 98% of the engine is covered, and CI fails below 90% |

## Try it

You need Docker with Compose, `make`, and about 3 GB of free memory. The first start takes a few minutes, because it builds everything.

```bash
make dev
```

1. Open http://localhost:3000 and create an account. Any address works.
2. Your verification email is in the local mailbox: http://localhost:8025.
3. Log in, deposit money under **Wallet**, and open a position under **Trade**.

To crash the market, click **Move the market** at the top of the trade page. To see what the bots do and who moved the prices, make yourself an admin and open http://localhost:3000/admin:

```bash
make admin EMAIL=you@example.com
```

| Command | What it does |
|---|---|
| `make dev-obs` | Also starts Grafana at http://localhost:3001 (user `admin`, password `local-only`). Needs 1 GB more |
| `make test` | Runs the quick tests. Needs Go |
| `make test-integration` | Also runs the tests with real databases and Kafka. Needs Go and Docker |
| `make test-e2e` | Tests the whole system in a real browser. Needs Node, and once `npm --prefix web ci` |
| `make test-crash` | Kills the engine and the worker, and compares the result with a quiet run |
| `make load RATE=100` | Sends many orders and measures them |
| `make down` | Stops everything and keeps the data |

If a port is taken, choose another one, such as `make dev API_PORT=18080 WEB_PORT=3100`.

## Learn from the history

The project was built in 20 slices. Each one goes through the whole system and ends with something that works. Every commit explains why it exists, how it works, and which Go concepts it uses.

```bash
git log --reverse slice-06-recovery..slice-07-limit-orders   # read the commits of slice 7
git switch --detach slice-07-limit-orders                    # see the code at that point
```

| Tag | What works at the end | What it teaches |
|---|---|---|
| `slice-01-skeleton` | A page shows the status of the API | HTTP servers, configuration, graceful shutdown, Docker, CI |
| `slice-02-register` | Register and verify an email | SQL with sqlc, migrations, password hashing, a job queue in PostgreSQL |
| `slice-03-login` | Log in and out | Sessions in Redis, cookies, middleware, a rate limiter in Lua |
| `slice-04-reset` | Reset a password | Single-use tokens, browser tests |
| `slice-05-deposit` | A deposit passes through every service | Protobuf, Kafka, gRPC, exact money, a double-entry ledger |
| `slice-06-recovery` | Killing a service loses nothing | Snapshots, replay, repeated messages, crash tests |
| `slice-07-limit-orders` | Place and cancel orders | Order books, sorted slices, idempotency keys |
| `slice-08-positions` | Two people trade | Matching, margin, fees, profit and loss |
| `slice-09-market-orders` | Leverage and one-click close | Worst-case prices, fuzz tests |
| `slice-10-live` | Two browsers stay in step | WebSocket, channels, slow clients |
| `slice-11-chart` | Candles move with each trade | Time series and continuous aggregates |
| `slice-12-index` | Prices move by themselves | Random walks, seeds, mark prices |
| `slice-13-bots` | Orders fill at once | Market making, gRPC streams |
| `slice-14-scenarios` | Crash the market on demand | Roles, state machines |
| `slice-15-liquidation` | A crash liquidates a position | Risk, bankruptcy prices, an insurance fund |
| `slice-16-tpsl` | A stop-loss works while you are away | Triggers and their order |
| `slice-17-funding` | Longs and shorts pay each other | Schedules without a clock, rounding without losses |
| `slice-18-observability` | Follow one order through every service | OpenTelemetry, Prometheus, Loki, Tempo, alerts |
| `slice-19-hardening` | Tests prove speed and safety | Load tests, property tests, security headers, accessibility |
| `slice-20-launch` | Ready for a public server | Production settings, releases, writing decisions down |

## Find your way

New here? [The developer guide](docs/guide/README.md) shows how to operate, debug, and extend the exchange. [The changelog](CHANGELOG.md) lists every feature.

| Folder | Content |
|---|---|
| `cmd/` | One small `main.go` per program |
| `internal/engine/` | The heart: order book, margin, liquidation, funding. Start here |
| `internal/` | Everything else in Go, one folder per topic |
| `web/` | The React app and the browser tests |
| `deploy/` | Docker Compose, dashboards, and an Nginx example |
| `docs/` | [Specification](docs/SPEC.md), [plan](docs/tasks/plan.md), [diagrams](docs/diagrams/README.md), [runbook](docs/runbook.md), and decisions |

## Limits

One Kafka broker and one engine mean that a broken server stops the exchange. That is fine for a demo, and [the specification](docs/SPEC.md) lists what was left out on purpose, such as cross margin and automatic deleveraging.

Charts by [TradingView Lightweight Charts™](https://www.tradingview.com/).
