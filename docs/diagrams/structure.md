# Structure diagrams

These diagrams show what exists, not what happens.

- [What runs on the server](#what-runs-on-the-server)
- [Tables in the database](#tables-in-the-database)
- [How money moves in the ledger](#how-money-moves-in-the-ledger)
- [What the engine keeps in memory](#what-the-engine-keeps-in-memory)

## What runs on the server

A deployment diagram. Only the Nginx of the server can be reached from the internet. Everything else talks inside a Docker network. The arrows show who opens the connection.

```mermaid
flowchart TD
  user([Browser]) -->|HTTPS, WebSocket| nginx
  subgraph vps["Linux server"]
    nginx["Nginx of the server"]
    subgraph docker["Docker Compose"]
      web["web: Nginx + React files"]
      api
      engine
      worker
      simulator
      kafka[(Kafka)]
      redis[(Redis)]
      postgres[(PostgreSQL + TimescaleDB)]
      disk[("engine-data: snapshots")]
      obs["Observability, see below"]
    end
  end
  nginx -->|"127.0.0.1:3000"| web
  web --> api
  api --> redis
  api --> postgres
  api --> kafka
  api -.->|gRPC| engine
  api -.->|gRPC| simulator
  simulator -.->|gRPC| api
  simulator -.->|gRPC| engine
  simulator --> kafka
  engine --> kafka
  engine --> disk
  worker --> kafka
  worker --> postgres
  worker -.->|gRPC| engine
  worker -->|SMTP| mail([Email provider])
```

A one-time `migrate` container updates the tables before the others start. Metrics, logs, and traces take different ways to Grafana. Here the arrows show where the data goes:

```mermaid
flowchart LR
  services["api, engine, worker, simulator"]
  files["Log files of Docker"]
  server["CPU, memory, disk of the server"]
  services -->|"metrics, every 15 s"| prometheus[(Prometheus)]
  services -->|traces| alloy[Alloy]
  files -->|logs| alloy
  server -->|metrics| alloy
  alloy --> prometheus
  alloy --> loki[(Loki)]
  alloy --> tempo[(Tempo)]
  prometheus --> grafana[Grafana]
  loki --> grafana
  tempo --> grafana
  grafana -->|SSH tunnel| admin([You])
```

Settings: [compose.yml](../../deploy/compose.yml), [compose.prod.yml](../../deploy/compose.prod.yml), [observability](../../deploy/observability)

## Tables in the database

Entity-relationship diagrams with the most important columns. Money is a whole number of millionths of a USDT, prices are in ticks, and quantities in lots.

**People, email, and deposits**

```mermaid
erDiagram
  users ||--o{ email_jobs : "gets"
  users ||--o{ email_tokens : "gets"
  users ||--o{ deposits : "makes"

  users {
    uuid id PK
    text email UK
    text password_hash
    timestamptz verified_at
    boolean is_admin
    boolean is_bot
  }
  email_jobs {
    bigint id PK
    uuid user_id FK
    text kind "verify, already_registered, reset"
    int attempts
    timestamptz next_attempt_at
    timestamptz sent_at
  }
  email_tokens {
    bytea token_hash PK
    uuid user_id FK
    text kind "verify, reset"
    timestamptz expires_at
    timestamptz used_at
  }
  deposits {
    uuid id PK
    uuid user_id FK
    text idempotency_key UK "together with user_id"
    bigint amount
    text status "pending, completed, rejected"
  }
```

**Trading**

```mermaid
erDiagram
  users ||--o{ orders : "places"
  users ||--o{ fills : "has"
  users ||--o{ triggers : "sets"
  orders ||..o{ fills : "is filled by"
  trades ||..|{ fills : "has a maker and a taker"

  orders {
    uuid id PK
    uuid user_id FK
    text symbol
    text side "buy, sell"
    text type "limit, market"
    bigint price
    bigint qty
    bigint filled
    text status
    bigint command_offset
  }
  fills {
    bigint id PK
    uuid order_id
    uuid user_id FK
    text symbol
    bigint trade_id
    text role "maker, taker"
    bigint fee
    bigint realized_pnl
  }
  trades {
    text symbol PK
    bigint trade_id PK
    timestamptz created_at PK
    bigint price
    bigint qty
    text taker_side
  }
  triggers {
    uuid id PK
    uuid user_id FK
    text symbol
    text kind "take_profit, stop_loss"
    bigint price
    text status "active, triggered, cancelled"
  }
```

**Risk, funding payments, and admins**

```mermaid
erDiagram
  users ||--o{ liquidations : "suffers"
  users ||--o{ funding_payments : "pays or gets"
  users ||--o{ admin_actions : "does"

  liquidations {
    uuid id PK
    uuid user_id FK
    text symbol
    bigint margin
    bigint realized_pnl
    bigint insured
    bigint fee
    bigint returned
    boolean finished
  }
  funding_payments {
    bigint id PK
    uuid user_id FK
    text symbol
    bigint amount "negative when paid"
    bigint rate
  }
  admin_actions {
    bigint id PK
    uuid admin_id FK
    text action
  }
```

**Ledger, funding rates, and progress**

```mermaid
erDiagram
  ledger_transactions ||--|{ ledger_entries : "adds up to zero"
  ledger_accounts ||--o{ ledger_entries : "is changed by"

  ledger_accounts {
    bigint id PK
    text name UK "for example user:ID:wallet"
    bigint balance
  }
  ledger_entries {
    bigint id PK
    bigint transaction_id FK
    bigint account_id FK
    bigint amount
  }
  ledger_transactions {
    bigint id PK
    bigint command_offset UK "together with event_index"
    int event_index
    text reason
  }
  funding_rates {
    text symbol PK
    timestamptz settled_at PK
    bigint rate
  }
  event_progress {
    text consumer PK
    bigint record_offset
    bigint command_offset
  }
```

- Dotted lines are connections that the database doesn't enforce with a foreign key.
- `event_progress` remembers what the worker has saved. TimescaleDB calculates the candles from `trades`.
- There is no table for positions. The engine owns them, and the API asks it with gRPC.

Migrations: [db/migrations](../../db/migrations)

## How money moves in the ledger

Each arrow is a transaction or a part of one. What leaves one account arrives in another, so all accounts together are always zero.

```mermaid
flowchart TD
  faucet["house:faucet"]
  wallet["user:ID:wallet"]
  margin["user:ID:margin:MARKET"]
  fees["house:fees"]
  insurance["house:insurance"]
  clearing["house:pnl_clearing"]
  faucet -->|deposit| wallet
  faucet -->|"1,000,000 USDT at the start"| insurance
  wallet -->|open a position| margin
  wallet -->|trading fee when opening| fees
  margin -->|"close a position: margin back"| wallet
  margin -->|trading fee when closing| fees
  clearing -->|profit| wallet
  margin -->|loss| clearing
  margin -->|liquidation fee| insurance
  insurance -->|"loss beyond the margin"| clearing
```

[Decision 3](../decisions/0003-double-entry-ledger.md) explains why. Two things are missing in the picture. Funding moves money between the margins and `house:insurance`, in both directions. And the reserved money of open orders stays in the wallet, so it isn't a movement.

Code: [position.go](../../internal/engine/position.go), [ledger.go](../../internal/ledger/ledger.go)

## What the engine keeps in memory

A class diagram of the state that a snapshot contains. Read it before the code in `internal/engine`.

```mermaid
classDiagram
  direction LR
  class Engine {
    Apply(command, offset, time) Events
    Snapshot() bytes
  }
  class state {
    LastCommand
    Now
    House balances
    recent order and deposit ids
  }
  class account {
    Available
    InOrders
  }
  class holding {
    Leverage
    Closing
  }
  class position {
    Size
    EntryCost
    Margin
  }
  class trigger {
    ID
    Price
  }
  class liquidation {
    Start
    PnL
    Insured
  }
  class market {
    Index
    Mark
    Last
    FundingAt
  }
  class bookSide {
    best()
    add(order)
    remove(order)
  }
  class order {
    Price
    Remaining
    Reserved
  }
  Engine *-- state
  state "1" *-- "*" account : per user
  state "1" *-- "*" market : per symbol
  account "1" *-- "*" holding : per market
  holding *-- position
  holding o-- "0..2" trigger : take-profit, stop-loss
  holding o-- "0..1" liquidation
  holding o-- "*" order : own open orders
  market *-- "2" bookSide : bids, asks
  bookSide o-- "*" order : best price first
```

Code: [state.go](../../internal/engine/state.go), [markets.go](../../internal/engine/markets.go), [book.go](../../internal/engine/book.go)
