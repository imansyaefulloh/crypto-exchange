# Developer guide

For everyone who is new to this code and has to run it, find a bug in it, or change it. The other documents say what the exchange is. This guide says how to work with it.

| You want to | Read |
|---|---|
| Start it, look into a service, read logs, change a setting | [Operate](operate.md) |
| Find out why something is wrong, from a log line to the trace, Kafka, and the database | [Debug](debug.md) |
| Add a feature, write tests, deploy safely, keep things up to date | [Develop](develop.md) |
| Run or repair the public server | [Runbook](../runbook.md) |
| Know the exact trading rules | [Specification](../SPEC.md) |
| See a process step by step | [Diagrams](../diagrams/README.md) |

## Five facts that explain most of the code

1. **Only the engine decides.** It alone knows who owns what. The API checks and passes on, the worker writes down, the simulator invents a market.
2. **Every change is a command in Kafka.** Nothing else can change a balance or an order. gRPC only asks questions, takes orders from the bots, and starts scenarios.
3. **A `202` means "received", not "done".** The API answers before the engine has decided. A refused order therefore has a successful HTTP request.
4. **Every command has a number: its offset in `exchange.commands`.** The database calls it `command_offset`. It connects a request, the engine's decision, and the saved rows, so it is the most useful number when you debug.
5. **The live page and the database are filled separately.** The API sends live results from Kafka, and the worker saves the same results. One can work while the other is broken.

```mermaid
flowchart LR
  api -->|"command N"| commands[(exchange.commands)]
  simulator -->|prices| commands
  commands --> engine
  engine -->|"events of command N"| events[(exchange.events)]
  events --> worker --> postgres[("PostgreSQL: command_offset = N")]
  events --> feed["api: live feed"] --> browser([Browser])
```

## The services

| Service | Its job | Starts in | Read first | When it is down |
|---|---|---|---|---|
| **api** | HTTP, WebSocket, login, limits, orders of the bots | [cmd/api](../../cmd/api/main.go) | [server.go](../../internal/api/server.go) lists every address | The site doesn't work. Open orders stay, and the engine goes on |
| **engine** | Books, balances, positions, liquidation, funding | [cmd/engine](../../cmd/engine/main.go) | [engine.go](../../internal/engine/engine.go), then [runner.go](../../internal/engine/runner/runner.go) | Orders wait in Kafka. Balances and books can't be read |
| **worker** | Saves results, sends emails, checks the ledger | [cmd/worker](../../cmd/worker/main.go) | [events.go](../../internal/worker/events.go) | Trading works. History, candles after a reload, and emails are late |
| **simulator** | Prices, a market maker, a noise trader, scenarios | [cmd/simulator](../../cmd/simulator/main.go) | [publisher.go](../../internal/simulator/publisher.go), [maker.go](../../internal/simulator/maker.go) | Prices stand still, and with them liquidations, triggers, and funding |
| **web** | The React app. Its Nginx passes `/api` and `/ws` to the API | [main.tsx](../../web/src/main.tsx) | [router.tsx](../../web/src/router.tsx), [live.ts](../../web/src/lib/live.ts) | No page |

| Storage | Holds | If the data is lost |
|---|---|---|
| Kafka | All commands and results of the last 48 hours, at most 2 GB each | The engine may refuse to start |
| `engine-data` | `snapshot.json`, the engine's memory, saved every minute | The engine must repeat every command, which works only if Kafka still has all of them |
| PostgreSQL | Users, history, ledger, candles | Gone. It belongs together with the two above |
| Redis | Sessions, rate limits, repeated-request keys | Users log in again. Nothing else |

All services share one start: [`platform.Main`](../../internal/platform/service.go) reads the settings, prepares logs, metrics, and traces, and stops everything when one part fails.

## Your first hour

1. Start everything and create an account, as in [Operate](operate.md#start-and-stop).
2. Load the helpers with `. scripts/debug.sh` and run `logs api` in a second terminal. Place an order and find its line.
3. Do [the worked example](debug.md#a-worked-example) with your own order. You then know the whole path.
4. Read [an order from click to result](../diagrams/sequences.md#an-order-from-click-to-result) and [the three decisions](../../README.md#how-it-works) behind the design.
5. Run `go test ./internal/engine -run Cancel -v`, and read [cancel.go](../../internal/engine/cancel.go) with [its test](../../internal/engine/cancel_test.go). It is the smallest complete command.
