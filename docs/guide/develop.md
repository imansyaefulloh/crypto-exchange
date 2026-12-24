# Develop

- [The way of working](#the-way-of-working)
- [Where does my change belong?](#where-does-my-change-belong)
- [Add a trading feature](#add-a-trading-feature)
- [Smaller recipes](#smaller-recipes)
- [Rules that protect the money](#rules-that-protect-the-money)
- [Test](#test)
- [Change a running system safely](#change-a-running-system-safely)
- [Maintain](#maintain)

## The way of working

1. Start a branch from `development`, such as `feature/post-only`.
2. If a rule or an address changes, change [the specification](../SPEC.md) first.
3. Write the failing test, then the code. Keep each commit small and working.
4. Run `make lint` and the tests for your change.
5. Change the [diagrams](../diagrams/README.md) and this guide in the same commit when they are no longer true.
6. Add one line per feature to "Unreleased" in the [changelog](../../CHANGELOG.md), in the same branch. Write what a user notices. Leave out tests, refactorings, and fixes of something that is still unreleased.
7. Merge into `development`. The owner reviews it there and merges into `main`. "Unreleased" then gets a version and a date.

GitHub runs all checks for every pushed branch. A push to `main` also publishes new images, but doesn't change the server. Collect commits before you push, to save GitHub Actions minutes.

A commit message says why, how, and how to try it:

```
feat(trading): match limit orders by price and time

Why: resting orders must fill in a fair and predictable order.

How: each price level keeps a FIFO queue, so the oldest order fills first.

Go concepts: slices, pointer receivers, table-driven tests.

Try it: go test ./internal/engine -run TestBook_PriceTimePriority -v
```

## Where does my change belong?

| Change | Place |
|---|---|
| A rule about orders, money, or risk | `internal/engine`. The API may check it too, but only to answer faster |
| Reading or checking a request, an answer | `internal/api` for HTTP, `internal/trading` and `internal/accounts` for the meaning |
| Login, emails with links | `internal/identity` |
| A new table, or what is saved | `db/migrations`, `db/queries`, `internal/worker` |
| What appears live | `internal/api/feed.go` |
| Behaviour of bots and prices | `internal/simulator` |
| Fees, limits, leverage of a market | `internal/markets/markets.json` |
| Settings, logs, traces, connections | `internal/platform` |
| The page | `web/src/features/<topic>` |

Never edit `gen/` by hand. Change `proto/` or `db/queries/` and run `make generate`. CI fails when somebody forgets it.

## Add a trading feature

Take-profit and stop-loss touched every layer, so their commits are the best example:

```bash
git log --reverse --stat slice-15-liquidation..slice-16-tpsl
```

Go from the inside to the outside. Each step can be tested before the next one exists:

| Step | Files | Prove it with |
|---|---|---|
| 1. The message | [events.proto](../../proto/exchange/v1/events.proto): a new action in `Command`, a new kind in `Event`. Then `make generate` | It compiles |
| 2. The rule | A new file in `internal/engine`, and a `case` in `Engine.Apply` in [engine.go](../../internal/engine/engine.go) | A test with `newHarness` |
| 3. Random tests | Add the command to [fuzz_test.go](../../internal/engine/fuzz_test.go) | `go test ./internal/engine -run Random` |
| 4. The table | A new file in `db/migrations` and one in `db/queries`. Then `make generate` | `go test -tags=integration ./internal/worker` |
| 5. Saving | A `case` in `saveEvents` in [events.go](../../internal/worker/events.go) | The same |
| 6. The service | `internal/trading`: check the input, publish the command | A test there |
| 7. The address | A handler in `internal/api`, a line in [server.go](../../internal/api/server.go), a `case` for each new error in `fail` | A test with a simple replacement for the service |
| 8. Live results | A `case` in `handle` in [feed.go](../../internal/api/feed.go) | `feed_test.go` |
| 9. The page | `web/src/features/trade`: `api.ts`, `useLive.ts`, a component, a text in `reasons.ts` | Vitest, then a browser test in `web/e2e` |

**The compiler doesn't notice a missing step 5 or 8.** The worker and the feed silently ignore events they don't know. If something works live but is missing in the history, or the other way round, look there first.

## Smaller recipes

**An address that only reads.** Write the query in `db/queries`, run `make generate`, add a method to the service, a handler, and a line in `server.go`. Put it inside the group with `requireUser` if it shows private data, and add it to [security_integration_test.go](../../internal/api/security_integration_test.go), which proves that users can't read each other's data.

**A migration.** Add the next number, with `-- +goose Up` and `-- +goose Down`. Never change one that has already run on the server. New tables are open to our services for reading and writing. If a table must only grow, take rights away as [0005_ledger.sql](../../db/migrations/0005_ledger.sql) does. `make migrate` applies it to the local database, and so does `make dev`.

**A log line.** Use the logger with a context, or the line has no `trace_id`. The message stays the same text, and values go into fields:

```go
log.WarnContext(ctx, "couldn't quote", "market", symbol, "error", err)
```

Write an error once, where it is handled. Everywhere else, wrap it with `fmt.Errorf("save order: %w", err)` and return it. Never log emails, tokens, or request bodies. There is no debug level: anything below `INFO` is dropped.

**A metric.** Register it with `s.Metrics`, as in [metrics.go](../../internal/engine/runner/metrics.go). Never use an id of a user or an order as a label, because Prometheus keeps every value in memory. Let counters start at zero, or the first event is invisible. Then add a panel to a file in `deploy/observability/dashboards`: changes made in Grafana itself are not kept.

**A step in the trace.** Start a span from the context and end it with `platform.EndSpan(span, err)`. Details appear only if their name is in `publicFacts` in [telemetry.go](../../internal/platform/telemetry.go). This keeps private values out of Tempo.

**A setting.** Read it in `main.go` with `s.Settings`, and add it to [compose.yml](../../deploy/compose.yml). If the server needs another value, also change [compose.prod.yml](../../deploy/compose.prod.yml) and `deploy/.env.example`. `make lint-deploy` checks the result.

**A page.** Add a route in [router.tsx](../../web/src/router.tsx) and a folder in `web/src/features`. All calls go through `request` in [api.ts](../../web/src/lib/api.ts). Numbers arrive as text. Calculate with [decimal.ts](../../web/src/lib/decimal.ts), not with `Number`.

## Rules that protect the money

- **The engine reads nothing but its commands.** No clock, no network, no random numbers, no goroutines. The time comes from Kafka. The linter blocks the wrong imports.
- **Sort before you loop over a map** in the engine, when the order can change the result. Go visits maps in a random order, and a replay would then differ.
- **Money is a whole number.** Use the types in [fixed.go](../../internal/fixed/fixed.go), never a float.
- **Every change of a balance is also a ledger entry**, made with `post` or `moveMoney`. Otherwise the check fails a minute later.
- **Never reuse or change a number in a `.proto` file.** Old messages stay in Kafka for days. Add a new field.
- **Never change a reason** such as `price_band`. The website and saved orders use it.
- **Repeating must be harmless.** Every message can arrive twice.

## Test

| Command | Checks | Needs |
|---|---|---|
| `go test ./internal/engine -run Cancel -v` | One topic, in seconds | Go |
| `npm --prefix web test -- --run src/lib/live.test.ts` | One file of the page | Node |
| `make test` | All quick tests | Go, Node |
| `go test -tags=integration ./internal/worker -run Save` | One package with real databases | Docker |
| `make test-integration` | Everything in Go | Docker |
| `make test-e2e` | Real browsers against the local exchange | Docker, `npx playwright install chromium` in `web/` |
| `make test-crash` | Killing the engine and the worker loses nothing | Docker |
| `make test-million` | A million random commands break no rule | Time |
| `make bench` | The speed of the engine | A quiet computer |
| `make lint` | Style, known vulnerabilities, server settings | Go, Node, Docker |

Which ones for which change:

| You changed | At least run |
|---|---|
| `internal/engine` | Its tests, and `make test-million` for a new rule |
| `internal/engine/runner`, `internal/worker`, `internal/platform` | `make test-integration` and `make test-crash` |
| `internal/api`, `internal/trading` | `make test-integration` |
| `web/` | Its tests, `make lint-web`, and `make test-e2e` for a new flow |
| `deploy/` | `make lint-deploy` and `make dev` |

`make test-e2e` uses port 3000 and your local data: it adds users and crashes the market. It also restarts the services with its own seed, and without traces.

A test that fails only sometimes usually has one of three causes: a loop over a map, a wait with a fixed time, or tests that share data. The crash test prints its `seed`. The fuzz test saves the commands that failed under `internal/engine/testdata/fuzz`, and repeats them from then on.

## Change a running system safely

The commands are in the [runbook](../runbook.md#update). Three kinds of changes need more thought:

**New rules in the engine.** A replay uses the new code. If the old engine was killed, the new one would decide old orders with new rules, and could get other balances than those already saved. A normal stop writes a snapshot, so nothing is left to repeat. Update only while the engine is healthy, and never with `docker kill`.

**A new field in the engine's state.** Old snapshots don't have it, so zero must mean "as before". [snapshot-v1.json](../../internal/engine/testdata/snapshot-v1.json) is an old snapshot that a test must still read. The other direction fails: **an older version refuses a snapshot with an unknown field, so after such a release you can't simply go back.** Raise `snapshotVersion` only when old data really can't be used. The engine then refuses every old snapshot.

**A new event.** An old worker ignores it and moves on, and the data is missing forever. Make sure that the new worker runs before anybody can cause the event.

For the database, only add things. Remove a column in a later release than the code that used it, so that going back stays possible.

## Maintain

| What | How |
|---|---|
| Go libraries | `go get <module>@<version>`, `go mod tidy`, `make test-integration` |
| Known vulnerabilities | `make lint-vulns` |
| npm packages | Change the exact version in `web/package.json`, then `npm --prefix web install` |
| PostgreSQL, Redis, Kafka | Change [compose.yml](../../deploy/compose.yml) **and** the same image in [internal/testkit](../../internal/testkit), so that the tests use what we run |
| Tools such as `buf` and `sqlc` | The versions at the top of the [Makefile](../../Makefile). `goose` is also in the [Dockerfile](../../deploy/Dockerfile), and `buf` in [debug.sh](../../scripts/debug.sh) |
| Go itself | `go.mod` and the Dockerfile |

What cleans up after itself, and what doesn't:

| Data | Kept for |
|---|---|
| Kafka messages | 48 hours or 2 GB per topic |
| Public trades, candles | 30 days, 1 year |
| Metrics, logs, traces | 7, 3, and 2 days |
| Orders, fills, ledger, users | **Forever.** The ledger grows with every trade of the bots |
| Old Docker images | Until you delete them, see [the runbook](../runbook.md#when-an-alert-fires) |

See what needs the most space:

```bash
sql "select relname, pg_size_pretty(pg_total_relation_size(relid)) as size from pg_stat_user_tables order by pg_total_relation_size(relid) desc limit 8"
docker system df
```
