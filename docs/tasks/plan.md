# Implementation Plan: Crypto Futures Exchange Simulation — V1

Status: **approved on 2026-12-22** · Source spec: [SPEC.md](../SPEC.md) · Task details: [todo.md](todo.md)

## Overview

The work is split into 20 vertical slices containing 87 tasks. Each slice ends with something that works and gets its own Git tag, so the history can be read as a course. [todo.md](todo.md) is the checklist to work from; this file explains the order and the reasons behind it.

## Slices

| # | Slice | Module | Tasks | What works at the end |
|---|---|---|---|---|
| 01 | `skeleton` | `platform` | T01–T05 | The browser shows a page that reads the API's health status, all started by one command |
| 02 | `register` | `identity` | T06–T09 | A visitor registers, opens the email in Mailpit, and becomes verified |
| 03 | `login` | `identity` | T10–T13 | A user can log in and out, and repeated attempts are blocked |
| 04 | `reset` | `identity` | T14–T15 | A user resets a password from an email, and old sessions stop working |
| **CP1** | | | | **Identity works** |
| 05 | `deposit` | `accounts` | T16–T24 | A deposit travels through every backend service and appears in the wallet with its ledger entry |
| 06 | `recovery` | `accounts` | T25–T28 | A command shows that killing the engine or worker loses and repeats nothing |
| **CP2** | | | | **Money is safe** |
| 07 | `limit-orders` | `trading` | T29–T35 | A user places a limit order, sees it in the book, and cancels it |
| 08 | `positions` | `trading` | T36–T39 | Two users trade with each other and see their positions, fees, and fills |
| 09 | `market-orders` | `trading` | T40–T45 | A user picks leverage, opens with a market order, and closes with one click |
| **CP3** | | | | **Trading works** |
| 10 | `live` | `market-data` | T46–T49 | Two browsers see book, trade, order, and balance changes without polling |
| 11 | `chart` | `market-data` | T50–T52 | The chart shows past candles, and the current one moves with each trade |
| **CP4** | | | | **The market is live** |
| 12 | `index` | `simulation` | T53–T54 | Index prices move on their own and appear on the trading screen |
| 13 | `bots` | `simulation` | T55–T59 | A visitor's market order fills at once, and the chart moves without any visitors |
| 14 | `scenarios` | `simulation` | T60–T62 | An admin starts a crash and everyone sees the price fall |
| **CP5** | | | | **The market runs itself** |
| 15 | `liquidation` | `risk` | T63–T66 | A crash liquidates a 10x long, and the user sees exactly what happened |
| 16 | `tpsl` | `risk` | T67–T71 | A stop-loss closes a position while the user is away |
| **CP6** | | | | **Risk works** |
| 17 | `funding` | `funding` | T72–T75 | Longs and shorts pay each other on schedule, with a visible countdown |
| 18 | `observability` | `observability` | T76–T79 | One order can be followed through every service in Grafana |
| **CP7** | | | | **You can see everything** |
| 19 | `hardening` | `delivery` | T80–T82 | Repeatable tests show that the correctness and speed targets are met |
| 20 | `launch` | `delivery` | T83–T87 | The exchange runs on the VPS, and its README explains it |
| **CP8** | | | | **V1 is complete** |

**CP** marks a checkpoint, where the checks listed in `todo.md` must pass. The owner asked for work to continue without waiting for a review at each one. Pushing to GitHub and any change on the VPS still need approval.

## Dependencies

```
skeleton ─> register ─> login ─> reset
                          │
                          v
                       deposit ─> recovery
                          │
                          v
      limit-orders ─> positions ─> market-orders
                          │
             ┌────────────┴───────────┐
             v                        v
           live ─> chart            index ─> bots ─> scenarios
             └────────────┬───────────┘
                          v
                     liquidation ─> tpsl ─> funding
                                              │
                                              v
                      observability ─> hardening ─> launch
```

This shows the main path. Exact dependencies are listed on each task.

## Architecture decisions

| Decision | Reason |
|---|---|
| Build the full Kafka path with deposits, before trading | A deposit is the simplest command that touches every service. Problems show up while there is little code to change. |
| Test crash recovery before adding orders | Every later feature depends on replay being correct. |
| Build engine rules before their screens, within the same slice | The rules are the hardest part, and the screen then proves they work. |
| Use the starting index price as the mark price until the simulator exists | Price bands need a mark price, but trading comes before simulation. |
| Let the API ask the engine for the book once per interval, instead of rebuilding it from events | It avoids a second order book that could disagree with the first. |
| Fund bots through normal deposit commands sent by the simulator | Bot money appears in the ledger like everyone else's. |
| Poll in the first trading screens, then switch to WebSockets | Each slice works in the browser without waiting for the next one. |
| Extend the random engine test with every new engine feature | Money errors are found in the task that causes them. |

## How each task is done

1. Read the task and the spec sections it names.
2. For engine, ledger, and identity code, write the failing test first.
3. Make the smallest change that meets the acceptance criteria.
4. Run the task's checks, plus `make lint` and `make test`.
5. Commit using the lesson format in spec section 13. A task may take several commits.
6. Check off the task in `todo.md`. After a slice's last task, add its tag.

**File lists are estimates.** They leave out generated code, lockfiles, and some test files. If a task needs many more files than listed, split it before continuing.

**Make targets added along the way:** `test-crash`, `test-million`, and `load` are not in spec section 11. The tasks that create them also add them there.

## Working in parallel

Do the tasks in order by default, because the commit history is meant to be read that way. Database migrations and engine changes must never run in parallel. If speed matters more later, `live` and `chart` can run beside `index`, and `readme` beside `images`.

## Risks

| Risk | Impact | What we do about it |
|---|---|---|
| Replay gives a different result from the first run | High | Pure engine core, sorted loops, and replay tests from slice 6 onward |
| Rounding creates or loses money | High | Exact number types, database balance checks, and random tests |
| The market maker runs out of margin in a crash | High | 1x leverage, inventory control, top-ups, and a crash test at the checkpoint |
| The stack is too heavy for 2 vCPUs | Medium | Memory limits, trace sampling, builds in CI, and a load test before launch |
| Bot activity fills the disk | Medium | Unfilled bot orders aren't saved, Kafka and trades have limits, and disk use has an alert |
| The amount of new material is too much to learn at once | Medium | Small commits and 8 checkpoints where the owner can ask questions |
| Verification emails land in spam | Medium | Test the real email provider before launch, with the domain's email records set up |

## What the owner needs to provide

| Item | Needed by | Until then |
|---|---|---|
| GitHub repository path, and approval to push | T05 | A placeholder Go module name, with checks run locally |
| Domain or subdomain | T86 | Test settings on localhost |
| SMTP provider and its credentials, entered by the owner on the VPS | T86 | Mailpit |
| How Nginx runs on the VPS | T83 | Assume it runs directly on the VPS |
| Approval for each change on the VPS | T86 | Nothing on the VPS is touched |

## Spec coverage

| Spec success criteria | Proved by |
|---|---|
| Register to position within 3 minutes | T71, T86 |
| Orders work in both markets with live updates | T43, T49 |
| Unverified users can't deposit or trade | T08, T20, T32 |
| Password reset ends old sessions | T14, T15 |
| Crash liquidates a 10x long, with full history | T66, T71 |
| Take-profit and stop-loss | T67, T71 |
| Funding balances to zero | T73, T74 |
| Ledger checks after 1,000,000 commands | T80 |
| No loss or repeats after a crash | T27, T81 |
| Worked examples pass as tests | T64, T73 |
| 100,000 orders per second in the engine | T44 |
| Under 150 ms on the VPS, within memory limits | T87 |
| `make dev` works on a clean machine | T02, T85 |
| One trace follows an order | T77 |
| Public site over HTTPS, nothing else exposed | T86 |
| Every slice is tagged and explained | Every slice, with a final check in T85 |

## Open questions

None blocks slice 1. The items the owner needs to provide are listed above.
