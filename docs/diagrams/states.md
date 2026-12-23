# State diagrams

A state diagram follows one thing through its life. It is the quickest answer to "can this still happen now?".

- [Order](#order)
- [Position](#position)
- [Take-profit and stop-loss](#take-profit-and-stop-loss)
- [Deposit](#deposit)

## Order

"Pending" exists only until the engine answers. It isn't saved in the database.

```mermaid
stateDiagram-v2
  state "partially filled" as partial
  [*] --> pending: the API sends it to Kafka
  pending --> rejected: not allowed, or too little money
  pending --> open: waits in the book
  pending --> partial: a part traded, the rest waits
  pending --> filled: traded completely
  pending --> cancelled: a market order finds nobody, or it meets an own order
  open --> partial: a part is traded
  open --> filled: traded completely
  open --> cancelled: by the user, a liquidation, or reduce-only
  partial --> filled: the rest is traded
  partial --> cancelled: by the user, a liquidation, or reduce-only
  rejected --> [*]
  filled --> [*]
  cancelled --> [*]
```

Code: [place.go](../../internal/engine/place.go), [match.go](../../internal/engine/match.go), [reduce_only.go](../../internal/engine/reduce_only.go)

## Position

A user has at most one position per market. An order can make an open position larger, smaller, or turn it around, and it stays "open". A liquidation always wins, also while a stop-loss is closing the position.

```mermaid
stateDiagram-v2
  state "no position" as none
  state "closing by TP/SL" as closing
  state "being liquidated" as liquidating
  [*] --> none
  none --> open: an order is filled
  open --> none: closed by an order
  open --> closing: the mark price reaches a trigger
  closing --> none: closed completely
  closing --> closing: not completely, next tick
  open --> liquidating: too little margin
  closing --> liquidating: too little margin
  liquidating --> liquidating: not completely, next tick
  liquidating --> none: closed, the rest of the margin is paid back
```

Code: [position.go](../../internal/engine/position.go), [liquidation.go](../../internal/engine/liquidation.go), [triggers.go](../../internal/engine/triggers.go)

## Take-profit and stop-loss

```mermaid
stateDiagram-v2
  [*] --> active: set on a position, or by the first fill of an order
  active --> triggered: the mark price reaches it
  active --> cancelled: removed, replaced, the other one triggered, or the position is gone
  triggered --> [*]
  cancelled --> [*]
```

Code: [triggers.go](../../internal/engine/triggers.go), [order_triggers.go](../../internal/engine/order_triggers.go)

## Deposit

```mermaid
stateDiagram-v2
  [*] --> pending: saved by the API
  pending --> completed: the engine adds the money
  pending --> rejected: the engine refuses it
  completed --> [*]
  rejected --> [*]
```

Code: [accounts/deposit.go](../../internal/accounts/deposit.go), [worker/deposits.go](../../internal/worker/deposits.go)
