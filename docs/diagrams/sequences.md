# Sequence diagrams

An activity diagram shows the steps of one process. A sequence diagram shows the conversation between the services: who calls whom, who waits, and what happens at the same time. Solid arrows are requests and messages, dashed ones are answers.

- [An order from click to result](#an-order-from-click-to-result)
- [Loading the trade page](#loading-the-trade-page)
- [The engine crashes and returns](#the-engine-crashes-and-returns)

## An order from click to result

The API answers before the engine has decided. That is why the browser first shows the order as "pending". To see one real order with its times, open its trace in Grafana.

```mermaid
%%{init: {"sequence": {"width": 100, "actorMargin": 20}}}%%
sequenceDiagram
  autonumber
  actor B as Browser
  participant A as API
  participant R as Redis
  participant P as PostgreSQL
  participant K as Kafka
  participant E as Engine
  participant W as Worker

  B->>A: POST /api/v1/orders
  A->>R: find the session
  A->>P: load the user
  A->>R: check the rate limit
  A->>A: check price and quantity
  A->>R: keep the Idempotency-Key
  A->>K: PlaceOrder command
  K-->>A: stored
  A-->>B: 202, "pending"

  K->>E: next command
  E->>E: check margin, match, move money
  E->>K: one record with all events
  par Live result
    K->>A: events
    A->>B: WebSocket: order, fills
    A->>E: gRPC: book and account, at most every 100 ms
    E-->>A: current state
    A->>B: WebSocket: book, balance, position
  and Permanent record
    K->>W: events
    W->>P: one transaction with all rows
  end
```

## Loading the trade page

The first data comes over HTTP, and all changes after that over one WebSocket. After 15 seconds of silence, the browser connects again and loads everything once more.

```mermaid
sequenceDiagram
  autonumber
  actor B as Browser
  participant A as API
  participant E as Engine
  participant P as PostgreSQL

  par First data
    B->>A: GET markets, account
    A->>E: gRPC: GetMarkets, GetAccount
    E-->>A: current state
    A-->>B: prices, balance, positions
  and
    B->>A: GET candles, orders, history
    A->>P: read
    P-->>A: rows
    A-->>B: chart and lists
  and Changes
    B->>A: open the WebSocket /ws
    B->>A: subscribe to ticker, book, trades, candles, account
    loop While the page is open
      A->>B: news, and a heartbeat every 5 seconds
    end
  end
```

## The engine crashes and returns

Nobody has to do anything. Orders that arrive in the meantime wait in Kafka.

```mermaid
sequenceDiagram
  autonumber
  participant A as API
  participant K as Kafka
  participant E as Engine
  participant D as Snapshot on disk

  E->>D: snapshot after command 100
  K->>E: commands 101 to 120
  E->>K: events of 101 to 118
  Note over E: Crash. The memory is gone.
  A->>K: command 121
  Note over E: Docker starts the engine again.
  E->>D: load the snapshot
  D-->>E: state after command 100
  E->>K: which events came last?
  K-->>E: those of command 118
  K->>E: commands 101 to 121
  E->>E: repeat 101 to 118, publish nothing
  E->>K: events of 119, 120, and 121
```
