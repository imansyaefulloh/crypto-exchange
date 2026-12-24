# Debug

How to get from "something is wrong" to the line of code. Load the helpers first: `. scripts/debug.sh`.

- [The method](#the-method)
- [A worked example](#a-worked-example)
- [1. Start with the logs](#1-start-with-the-logs)
- [2. Find the command](#2-find-the-command)
- [3. Follow the trace](#3-follow-the-trace)
- [4. Look at the metrics](#4-look-at-the-metrics)
- [5. Ask who is right](#5-ask-who-is-right)
- [6. Turn it into a test](#6-turn-it-into-a-test)
- [From symptom to cause](#from-symptom-to-cause)
- [What the log messages mean](#what-the-log-messages-mean)

## The method

First decide what kind of problem you have. The two kinds need opposite directions:

- **One request or one user is affected.** Start with its log line, and follow its ids through the services: steps 1, 2, and 3.
- **Everybody is affected, or it is slow.** Start with the metrics to find the service and the moment: step 4. Then read the logs and traces of that moment.

Three ids lead from one place to the next:

| Id | Where you get it | Where it leads |
|---|---|---|
| **`trace_id`** | The JSON of every API error, and every `request` log line | API logs, the trace in Tempo, the headers in Kafka |
| **order id** | The answer to `POST /orders`, and the page **History** | The tables `orders` and `fills`, and the message in Kafka |
| **`command_offset`** | `orders`, `ledger_transactions`, worker errors ("events of command 379710") | The exact command and its results in Kafka |

```mermaid
flowchart LR
  problem([Problem]) --> log["API log line:<br/>trace_id, time"]
  log -->|"trace_id"| tempo["Trace: where was<br/>the time lost?"]
  log -->|"time and trace_id"| command["Command in Kafka:<br/>what was asked?"]
  row["Database row:<br/>command_offset"] <--> command
  command -->|"same number"| events["Events: what did<br/>the engine decide?"]
  events --> test["A test that<br/>repeats it"]
```

## A worked example

"I sold 1 ETH, but I don't know what happened." These are real results from a local exchange.

**The log** has the request, its trace, and the time (shortened here):

```bash
dc logs --no-log-prefix api | grep '"POST"' | grep '/api/v1/orders' | tail -1
```

```json
{"time":"2026-12-23T23:33:00…Z","level":"INFO","msg":"request","service":"api","method":"POST","route":"/api/v1/orders","status":202,"trace_id":"8f7514f32b11b42aa63acd0ea744ba6a"}
```

A `202` only proves that the command reached Kafka. **The command** is a moment before that time, and carries the same trace:

```bash
offset_at commands 2026-12-23T23:33:00.4Z                                  # 379710
headers commands 379705 20 | grep 8f7514f32b11b42aa63acd0ea744ba6a
```

```
LogAppendTime:1798068780534  Offset:379710  traceparent:00-8f7514f32b11b42aa63acd0ea744ba6a-faa38748c5ef7f5e-01
```

**What was asked, and what the engine decided:**

```bash
message commands 379710 | jq .
message events 379710 | jq -c '.events[]'
```

```
{"userId":"01a2a53f-…","placeOrder":{"orderId":"01a2a540-3ded-…","symbol":"ETHUSDT-PERP","side":"SIDE_SELL","type":"ORDER_TYPE_MARKET","qty":"100",…}}

triggerChanged ×2, trade, moneyMoved, orderChanged ×2, positionChanged ×2, accountChanged ×2
```

**What was saved.** The number of the command finds everything:

```bash
sql "select id, status, reason, filled from orders where command_offset = 379710"
sql "select t.reason, a.name, e.amount / 1e6 as usdt from ledger_transactions t
     join ledger_entries e on e.transaction_id = t.id join ledger_accounts a on a.id = e.account_id
     where t.command_offset = 379710"
```

Trades between two bots are only there for 24 hours. After that, the ledger has just their sum.

The order was filled, 201.247 USDT moved from the wallet to the margin, and 1.006235 was the fee. Every service agrees. If one of them had not, the bug would be between that one and the one before it. That is the whole idea of this page.

## 1. Start with the logs

Every error answer of the API contains the trace. Ask the reporter for it, or look at the response in the network tab of the browser:

```json
{"error":{"code":"unavailable","message":"This isn't available right now. …","trace_id":"bb6ddd2c732cf054dd8dee1f25adee77"}}
```

```bash
dc logs --no-log-prefix api | grep bb6ddd2c732cf054dd8dee1f25adee77
```

A `5xx` usually has two lines: one with the cause in `error`, and the `request` line. Read `error` from left to right. It goes from what we wanted to what really failed:

```
trading is unavailable: rpc error: code = Unavailable desc = … dial tcp 127.0.0.1:9000: connect: connection refused
└ the feature           └ the call                              └ the real cause: nobody listens there
```

Without a `trace_id`, use the time and the `route`.

**Only the API's lines have the `trace_id` of a user's request.** The engine and the worker handle many requests together, so their errors name the command instead, for example `save events of command 379710: …`. To get from a trace to them, go through step 2.

In Grafana, open **Explore**, choose **Loki**, and use these. They cover all services and survive a rebuild:

```logql
{service="api"} | trace_id="8f7514f32b11b42aa63acd0ea744ba6a"
{service=~"api|engine|worker|simulator", level=~"WARN|ERROR"}
{service="api"} |= `"msg":"request"` | json | status >= 500
{service="api"} |= `"msg":"request"` | json | duration_ms > 500 | line_format "{{.route}} {{.status}} {{.duration_ms}}ms"
sum by (route, status) (count_over_time({service="api"} |= `"msg":"request"` | json | __error__="" [5m]))
```

`service` and `level` are labels and belong inside the braces. `trace_id` isn't one, so it goes after a `|`.

## 2. Find the command

**From an order id**, if the order is saved:

```bash
sql "select command_offset, status, reason, filled, qty, created_at from orders where id = '<order id>'"
```

`command_offset` is the **last** command that changed the order. For a limit order that somebody else filled, that is the other person's command. The first command is near `created_at`.

**From a trace and its time**, for everything else:

```bash
start=$(offset_at commands 2026-12-23T23:33:00.4Z)     # a little earlier than the log line
headers commands "$start" 50 | grep <trace id>
```

The API logs a request when it is finished. So for a slow one, subtract `duration_ms` first.

The end of `traceparent` says whether the trace was sent to Tempo: `-01` yes, `-00` no. Bots are always `-00`, and prices have no header at all.

**Then read the decision** with `message events <offset>`. Both topics usually have the same numbers, because each command has exactly one result. After a crash of the engine they can drift apart, so check that `commandOffset` is what you expect.

Where to find the reason of a refusal:

| Command | Where the reason is |
|---|---|
| Order | `orders.reason`. [reasons.ts](../../web/src/features/trade/reasons.ts) explains most of them |
| Deposit | `deposits.status` says only `rejected`. The reason is in the events |
| Cancel, leverage, take-profit, stop-loss | Only in the events, as `commandRejected`. No table and no log has it |
| An order of a bot without a fill | Only in the events, because it is never saved |

Kafka deletes messages after 48 hours. Save the interesting ones early: `message commands 379710 > command.json`.

## 3. Follow the trace

A trace shows one request through all services, with the time of each step. Start with `make dev-obs`, repeat the problem, and open **Explore → Tempo** in Grafana. Paste the `trace_id`, or click **Trace** next to a log line in Loki. The dashboard **Trading engine** also lists the slowest orders.

An order looks like this:

| Span | Service | What it covers |
|---|---|---|
| `POST /api/v1/orders` | api | The whole request. It ends with the `202` |
| `publish` | api | Kafka stores the command |
| `engine.apply` | engine | The decision. Normally far below a millisecond |
| `publish` | engine | Kafka stores the results |
| `worker.save` | worker | The worker **prepares** the rows |

**Look at the gaps, not only at the bars.** A gap is time in which a command waited:

| What you see | What it means |
|---|---|
| Long first span, short `publish` | The API waited for Redis, PostgreSQL, or the engine. Those from the engine have a span of their own, named `exchange.v1.EngineQueryService/…` |
| Long `publish` | Kafka or the disk is slow |
| Gap before `engine.apply` | The engine was behind, or the computer had no processor time |
| Long `engine.apply` | Many matches or liquidations in one command. Rare |
| Gap before `worker.save` | Up to 100 ms is on purpose: it collects records. More means that saving is slow |
| No `engine.apply` | The engine is down or behind |
| No `worker.save` | The worker is down, behind, or can't get past an earlier record |

Searches with TraceQL. A new trace can be opened by its id at once, but **a search finds it only after about 30 seconds**:

```
{ rootName = "POST /api/v1/orders" && traceDuration > 150ms }
{ name = "engine.apply" && duration > 10ms }
{ resource.service.name = "api" && status = error }
```

What a trace doesn't show:

- **Most requests on the server.** It traces 10%. Every log line still has a `trace_id`, so an id that Tempo doesn't know is normal there. Go on with step 2, which works for all of them.
- **Why something failed.** A failed span only says "failed, see the logs", because the text could contain private values.
- **Writing to the database.** `worker.save` ends before the rows are written. Look at the metric `event_saves_failed_total` and the worker's log.
- **The WebSocket, prices, and bots.**

Tempo keeps traces for 2 days, Loki logs for 3, and Prometheus metrics for 7.

## 4. Look at the metrics

Grafana has three dashboards in the folder **Crypto exchange**. Open them in this order, and find out *when* it began:

1. **Service health**: is something down, failing, slow, or behind?
2. **Trading engine**: commands per second, and the time for one command.
3. **Business view**: trades, liquidations, the insurance fund, connections.

Then set the same time range in Loki and read what happened just before.

| Question | PromQL |
|---|---|
| Is everything running? | `up{job=~"api\|engine\|worker\|simulator"}` |
| How many requests fail? | `sum by (route, status) (rate(http_requests_total{status=~"5.."}[5m]))` |
| Which route is slow? | `histogram_quantile(0.99, sum by (le, route) (rate(http_request_duration_seconds_bucket[5m])))` |
| How far behind are engine and worker, in seconds? | `time() - kafka_position_timestamp_seconds` |
| Is saving failing? | `increase(event_saves_failed_total[10m])` |
| Do we lose slow browsers? | `increase(ws_slow_clients_total[10m])` |

**How to read "behind":** prices arrive twice per second, so both numbers are normally below a second.

| Engine | Worker | Look at |
|---|---|---|
| fine | behind | The worker or PostgreSQL |
| behind | behind | The engine first. If it is fine, no commands arrive: look at the simulator and Kafka |

Without Grafana, `metrics worker` shows the current values. Run it twice to see what grows.

The alerts and first steps are in the [runbook](../runbook.md#when-an-alert-fires). The repository sets up no way to send them, so you see them only in Grafana under **Alerting**.

## 5. Ask who is right

When two places disagree, compare them for the same user or order:

| Place | How to ask | Knows |
|---|---|---|
| Engine | `ask_engine GetAccount '{"user_id":"<id>"}'` | **The truth** about now |
| Events | `message events <offset>` | The truth about one moment |
| Database | `sql "…"` | History, a moment later |
| API | The network tab of the browser | What the page got |
| Page | Your eyes | What React made of it |

The first place that is wrong has the bug, or the step before it. For example: if the database is right and the page is wrong until you reload it, look at [feed.go](../../internal/api/feed.go) and [useLive.ts](../../web/src/features/trade/useLive.ts).

To see the live messages, open the browser's developer tools, **Network**, `ws`, **Messages**. A heartbeat must arrive every 5 seconds.

**Money** has its own check. Once a minute, the worker compares every balance of the engine with the ledger. A difference is always a bug in our code:

1. Don't delete or restart anything. The evidence is in Kafka for 48 hours.
2. `dc logs --no-log-prefix worker | grep "ledger mismatch"` names the account and both amounts.
3. Find the last good check before it. The bug is in a command between the two.
4. List the movements of that account, and compare each with its events:

   ```bash
   sql "select t.command_offset, t.reason, e.amount from ledger_entries e
        join ledger_transactions t on t.id = e.transaction_id join ledger_accounts a on a.id = e.account_id
        where a.name = 'user:<id>:wallet' order by e.id desc limit 20"
   ```

## 6. Turn it into a test

The engine is a plain calculation: the same commands always give the same result. So most trading bugs need no Docker to repeat. Write the commands you found in Kafka as a test in `internal/engine`:

```go
func TestPlace_WhatWentWrong(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	// 0.1 BTC at 59,000.0: prices are in ticks, quantities in lots.
	h.want(h.apply(limit("ana", "o1", btc, buy, 590_000, 100)), "o1", "OPEN")
	h.wantMoney("ana", 407_050_000, 592_950_000)
}
```

`h.apply` also fails when a command creates or destroys money. More helpers are in [engine_test.go](../../internal/engine/engine_test.go), [place_test.go](../../internal/engine/place_test.go), and [triggers_test.go](../../internal/engine/triggers_test.go).

```bash
go test ./internal/engine -run WhatWentWrong -v
```

See the test fail first, and only then fix the code. For other places:

| Bug in | Write a test like |
|---|---|
| Saving | [events_integration_test.go](../../internal/worker/events_integration_test.go) |
| Restart and replay | [recovery_integration_test.go](../../internal/engine/runner/recovery_integration_test.go) |
| An address of the API | [orders_test.go](../../internal/api/orders_test.go) |
| The page | [trade.test.tsx](../../web/src/features/trade/trade.test.tsx) |

## From symptom to cause

| Symptom | Look first | Usual cause |
|---|---|---|
| Order stays "pending" | `metrics engine \| grep kafka_position` | The engine is down or behind. The order isn't lost |
| Order disappears or is refused | `orders.reason` | A rule. `price_band`: more than 1% worse than the mark price. `no_liquidity`: the market maker offers nothing |
| Every market order ends with `no_liquidity` | `logs simulator` | `couldn't quote`: the bots can't reach the API, or have no money |
| Trade is on the page but not under **History** | `metrics worker`, `logs worker` | The worker is behind, or repeats `save events, will retry` |
| Prices don't move | `dc ps -a`, `logs simulator` | The simulator is down, or waits for the engine |
| Page works only after a reload | Messages of `ws` in the browser | The live feed. `the live feed can't start yet` needs the engine and PostgreSQL |
| `503`, log says `sessions` or `rate limiter unavailable` | `dc ps redis` | Redis is down. Login and orders are refused on purpose |
| `503`, log says `trading` or `engine unavailable` | Text of `error` | `rpc error`: the engine. Otherwise Kafka, or Redis when placing an order |
| `500`, log says `request failed` | Text of `error` | PostgreSQL, or a bug |
| `429` | `limits.go` | [Rate limits](../../internal/api/limits.go). Locally they are 100 times higher |
| `403 wrong_origin` | `PUBLIC_URL` of the API | The page has another address than the API expects |
| `403 email_not_verified` | http://localhost:8025 | The user didn't open the link |
| No email | `email_jobs`: `attempts`, `next_attempt_at` | The mail server refuses. The worker logs `email not sent` and waits longer each time, up to an hour |
| A deposit stays `pending` in the table | API log at that time | Kafka was down after the row was written. Repeating the request with the same key finishes it |
| Service stops right after the start | `dc logs --tail 20 <service>` | A setting is missing. The line lists all of them |
| Engine doesn't start | See below | |

**The engine doesn't start.** Read the last lines of its log:

| Text | Cause | What to do |
|---|---|---|
| `kafka no longer has the commands…` | It was off for longer than Kafka keeps messages, or only one volume was deleted | The state can't be rebuilt. Locally, [start from nothing](operate.md#start-and-stop) |
| `snapshot has another version`, `unknown field` | The code is older than the snapshot, for example after switching branches | Go back to the newer code, or locally start from nothing |
| `panic: engine bug: …` | A calculation failed. After a restart, the same command fails again | It is the command after the last one in the events. Read it with `message`, write a test, and fix it |

**The worker is stuck.** It never skips a record, because a gap in the ledger is worse than a delay. One record that can't be saved therefore stops all later ones. The error names the command. Fix the cause and restart the worker: it continues exactly there. Never change `event_progress` by hand.

## What the log messages mean

| Service | Message | Level | Meaning |
|---|---|---|---|
| all | `stopped cleanly` | INFO | A normal stop |
| all | `stopped` | ERROR | Ended because of `error` |
| api | `request` | INFO | One finished request |
| api | `request failed` | ERROR | The cause of a `500` |
| api | `… unavailable` | ERROR | The cause of a `503` |
| api | `panic` | ERROR | A bug in a handler, with its `stack`. The API goes on |
| api | `database not ready` | WARN | `/readyz` found no PostgreSQL |
| api | `couldn't refresh the live feed` | WARN | The engine didn't answer. It tries again in 100 ms |
| api | `unreadable events` | ERROR | The live feed skipped a broken message |
| api | `bot request failed` | ERROR | Like `… unavailable`, for a bot |
| engine | `engine recovered` | INFO | `snapshot` is where it began, and `replay_until` where it was up to date again |
| engine | `no new snapshot` | ERROR | The disk is full or can't be written. Trading goes on, but a restart takes longer |
| engine | `unreadable command` | ERROR | Refused as `invalid_command` |
| worker | `save events, will retry` | ERROR | Nothing is lost, but nothing is saved either |
| worker | `ledger mismatch` | ERROR | [A bug with money](#5-ask-who-is-right) |
| worker | `couldn't check the ledger` | WARN | The engine didn't answer, or the worker is more than 20 seconds behind |
| worker | `email not sent` | WARN | `job` is the id in `email_jobs` |
| simulator | `couldn't quote`, `couldn't trade` | WARN | The API refused a bot or is away |
| simulator | `lost the account stream, will reconnect` | WARN | Normal once for each bot when the API restarts |
| simulator | `the engine isn't ready, will retry` | WARN | Normal for a moment at the start |

A few warnings while everything starts are normal. The same warning every second is not.
