# Activity diagrams

Each diagram shows one process: what happens, in which order, and where it can end early. [The overview](README.md) lists the other kinds of diagram.

How to read them: a dark circle is the start, a double circle the end, and a diamond a question. The first word of a box says who does the work, and the colors repeat it: yellow for people and their browser, blue for the API, red for the engine, green for the worker, and purple for the simulator. Boxes without a name belong to the only service in that diagram.

| Topic | Processes |
|---|---|
| Accounts | [Register and verify the email](#register-and-verify-the-email), [Send an email](#send-an-email), [Log in](#log-in), [Reset a password](#reset-a-password) |
| Money and orders | [Deposit fake money](#deposit-fake-money), [Place an order: the API](#place-an-order-the-api), [Place an order: the engine](#place-an-order-the-engine), [Cancel an order](#cancel-an-order) |
| Prices and risk | [Handle a price tick](#handle-a-price-tick), [Liquidate a position](#liquidate-a-position), [Trigger a take-profit or stop-loss](#trigger-a-take-profit-or-stop-loss), [Settle funding](#settle-funding) |
| Behind the scenes | [Save the results](#save-the-results), [Show live updates](#show-live-updates), [Start the engine after a crash](#start-the-engine-after-a-crash), [Check the ledger](#check-the-ledger), [Run the bots and scenarios](#run-the-bots-and-scenarios) |

## Register and verify the email

The answer is the same for a new and for a known address. Otherwise anybody could find out who has an account.

```mermaid
flowchart TD
  s((Start)) --> u1["User: send email and password"]
  u1 --> a1{"API: too many tries<br/>from this address?"}
  a1 -->|yes| x1["API: refuse, try later"] --> e1(((End)))
  a1 -->|no| a2{"API: email and<br/>password valid?"}
  a2 -->|no| x2["API: say what is wrong"] --> e1
  a2 -->|yes| a3["API: hash the password"]
  a3 --> a4{"API: email already<br/>registered?"}
  a4 -->|no| a5["API: save the user and a 'verify' email job"]
  a4 -->|yes| a6["API: save an 'already registered' email job"]
  a5 --> a7["API: answer 'check your email'"]
  a6 --> a7
  a7 --> w1["Worker: send the email"]
  w1 --> u2["User: open the link"]
  u2 --> a8{"API: link unused and<br/>younger than 24 hours?"}
  a8 -->|no| x3["API: link is not valid, ask for a new one"] --> e2(((End)))
  a8 -->|yes| a9["API: mark the link as used and the email as verified"] --> e2
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class u1,u2 user
  class a1,a2,a3,a4,a5,a6,a7,a8,a9,x1,x2,x3 api
  class w1 worker
```

Code: [register.go](../../internal/identity/register.go), [verify.go](../../internal/identity/verify.go)

## Send an email

The jobs wait in a PostgreSQL table. A job stays locked while its email is sent, so a crash can cause a second copy but never a lost email.

```mermaid
flowchart TD
  s((Every second)) --> w1{"Worker: is an<br/>email job due?"}
  w1 -->|no| e(((Wait)))
  w1 -->|yes| w2["Worker: lock the job"]
  w2 --> w3{"Does the email<br/>need a link?"}
  w3 -->|yes| w4["Worker: delete older unused links, save the hash of a new one"]
  w3 -->|no| w5["Worker: send with SMTP"]
  w4 --> w5
  w5 --> w6{"Accepted by the<br/>mail server?"}
  w6 -->|yes| w7["Worker: mark the job as sent"]
  w6 -->|no| w8["Worker: undo the new link, plan the next try after 5 s, 10 s, 20 s, up to 1 hour"]
  w7 --> w1
  w8 --> w1
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class w1,w2,w3,w4,w5,w6,w7,w8 worker
```

Code: [email.go](../../internal/worker/email.go)

## Log in

The password check also runs for an unknown email. A quick answer would reveal that nobody has this address.

```mermaid
flowchart TD
  s((Start)) --> u1["User: send email and password"]
  u1 --> a1{"API: too many tries for this address or this email?"}
  a1 -->|yes| x1["API: refuse, try later"] --> e(((End)))
  a1 -->|no| a2["API: load the user, or take a pretend password hash"]
  a2 --> a3{"API: user exists and<br/>password is right?"}
  a3 -->|no| x2["API: 'wrong email or password'"] --> e
  a3 -->|yes| a4["API: save a session in Redis for 7 days"]
  a4 --> a5["API: send the session cookie, which JavaScript can't read"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  class s start
  class u1 user
  class a1,a2,a3,a4,a5,x1,x2 api
```

Code: [login.go](../../internal/identity/login.go), [session.go](../../internal/identity/session.go)

## Reset a password

Setting the password and ending the sessions succeed or fail together.

```mermaid
flowchart TD
  s((Start)) --> u1["User: ask for a reset"]
  u1 --> a1{"API: does the<br/>user exist?"}
  a1 -->|yes| a2["API: save a 'reset' email job"]
  a1 -->|no| a3["API: answer 'check your email'"]
  a2 --> a3
  a3 -. only if the user exists .-> w1["Worker: send the email"]
  w1 --> u2["User: open the link, choose a new password"]
  u2 --> a4{"API: password valid, link unused and younger than 30 minutes?"}
  a4 -->|no| x1["API: say what is wrong"] --> e(((End)))
  a4 -->|yes| a5["API: save the new password, mark the email as verified"]
  a5 --> a6["API: end all sessions of this user in Redis"]
  a6 --> a7{"Did Redis<br/>answer?"}
  a7 -->|no| x2["API: undo everything, the link still works"] --> e
  a7 -->|yes| a8["API: done, log in again"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class u1,u2 user
  class a1,a2,a3,a4,a5,a6,a7,a8,x1,x2 api
  class w1 worker
```

Code: [reset.go](../../internal/identity/reset.go)

## Deposit fake money

This is the simplest process that passes through every service, so it is a good first one to follow in the code.

```mermaid
flowchart TD
  s((Start)) --> u1["User: send an amount with an Idempotency-Key"]
  u1 --> a1{"API: at most<br/>10,000 USDT?"}
  a1 -->|no| x1["API: refuse"] --> e1(((End)))
  a1 -->|yes| a2["API: lock the user's row"]
  a2 --> a3{"API: key already used?"}
  a3 -->|"yes, other amount"| x1
  a3 -->|"yes, same amount"| a6{"API: still pending?"}
  a3 -->|no| a4{"API: at most 50,000<br/>USDT today?"}
  a4 -->|no| x1
  a4 -->|yes| a5["API: save the deposit as 'pending'"]
  a5 --> a7["API: send a Deposit command to Kafka"]
  a6 -->|yes| a7
  a6 -->|no| a8["API: answer with the deposit"]
  a7 --> a8
  a8 --> e1
  a7 -.-> n["Engine: see below"]
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class u1 user
  class a1,a2,a3,a4,a5,a6,a7,a8,x1 api
  class n engine
```

What happens to the command:

```mermaid
flowchart TD
  s((Deposit<br/>command)) --> g1{"Engine: amount allowed?"}
  g1 -->|no| g3["Engine: publish 'rejected'"]
  g1 -->|yes| g4{"Engine: deposit<br/>id seen before?"}
  g4 -->|yes| g5["Engine: change nothing"] --> e2(((End)))
  g4 -->|no| g2["Engine: add the money, publish 'completed'"]
  g2 --> w1["Worker: save the ledger entries and the new status"]
  g3 --> w1
  g2 --> a9["API: show the new balance in the browser"]
  w1 --> e2
  a9 --> e2
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class a9 api
  class g1,g2,g3,g4,g5 engine
  class w1 worker
```

Code: [accounts/deposit.go](../../internal/accounts/deposit.go), [engine/deposit.go](../../internal/engine/deposit.go), [worker/deposits.go](../../internal/worker/deposits.go)

## Place an order: the API

The API finds simple mistakes at once. It doesn't decide whether the user has enough money, because only the engine knows that.

```mermaid
flowchart TD
  s((Start)) --> u1["User: press Buy or Sell"]
  u1 --> a1{"API: logged in and<br/>email verified?"}
  a1 -->|no| x1["API: refuse"] --> e(((End)))
  a1 -->|yes| a2{"API: below the<br/>limit of orders?"}
  a2 -->|no| x1
  a2 -->|yes| a3{"API: price, quantity, and<br/>TP/SL make sense?"}
  a3 -->|no| x1
  a3 -->|yes| a4{"API: Idempotency-Key used in the last 10 minutes?"}
  a4 -->|"yes, other order"| x1
  a4 -->|"yes, same order"| a5["API: take the first order id"]
  a4 -->|no| a6["API: make a new order id and keep it in Redis"]
  a5 --> a7["API: send a PlaceOrder command to Kafka"]
  a6 --> a7
  a7 --> a8{"Stored by Kafka?"}
  a8 -->|no| x2["API: 'try again', safe with the same key"] --> e
  a8 -->|yes| a9["API: answer 202 'pending'"] --> n["Continue with the engine below"]
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class u1 user
  class a1,a2,a3,a4,a5,a6,a7,a8,a9,x1,x2 api
  class n engine
```

Code: [api/orders.go](../../internal/api/orders.go), [trading/orders.go](../../internal/trading/orders.go)

## Place an order: the engine

One goroutine does all of this in memory, for one command after the other. The [trading rules](../SPEC.md#4-trading-rules) explain the limits.

```mermaid
flowchart TD
  s((PlaceOrder)) --> g1{"Order id<br/>seen before?"}
  g1 -->|yes| e(((End)))
  g1 -->|no| g2{"Market, quantity, price,<br/>and TP/SL allowed, and<br/>no liquidation running?"}
  g2 -->|no| r["Order is rejected"] --> z
  g2 -->|yes| g3{"Reduce-only?"}
  g3 -->|yes| g4["Cut the quantity to the position"]
  g3 -->|no| g5{"Enough money for<br/>margin and fee?"}
  g5 -->|no| r
  g5 -->|yes| g6["Reserve that money"]
  g4 --> m1{"Does the best order on the<br/>other side fit the price?"}
  g6 --> m1
  m1 -->|"yes, somebody else's"| m2["Trade at its price: move money, change both positions, charge fees, start TP/SL"]
  m2 --> m3{"Anything left?"}
  m3 -->|yes| m1
  m3 -->|no| f1["Order is filled"] --> z
  m1 -->|"yes, but it is the user's own"| c["Cancel the rest, release its money"] --> z
  m1 -->|no| t{"Market order?"}
  t -->|yes| c
  t -->|no| f2["The rest waits in the book"] --> z
  z["Liquidate positions that became unsafe"] --> z2["Publish one record with all events"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class g1,g2,g3,g4,g5,g6,m1,m2,m3,f1,f2,c,t,r,z,z2 engine
```

Code: [place.go](../../internal/engine/place.go), [match.go](../../internal/engine/match.go), [position.go](../../internal/engine/position.go)

## Cancel an order

A cancellation can arrive too late. Then the order is already filled, and the user sees that instead.

```mermaid
flowchart TD
  s((Start)) --> u1["User: press Cancel"]
  u1 --> a1["API: check the login and the limit, send CancelOrder to Kafka"]
  a1 --> g1{"Engine: does this order wait in the book, and is it the user's?"}
  g1 -->|no| g2["Engine: publish 'order not found', also for orders of others"] --> e(((End)))
  g1 -->|yes| g3["Engine: take it out of the book, release the reserved money"]
  g3 --> g4["Engine: publish 'cancelled'"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class u1 user
  class a1 api
  class g1,g2,g3,g4 engine
```

Code: [cancel.go](../../internal/engine/cancel.go)

## Handle a price tick

The simulator sends new index prices twice per second. Everything that depends on the price or the time happens here, always in this order.

```mermaid
flowchart TD
  s((Every 500 ms)) --> p1["Simulator: next index price of each market, send IndexTick to Kafka"]
  p1 --> g1
  subgraph each["Engine: for each market"]
  g1["Set the index price, calculate the mark price"] --> g2["Sample the premium for the funding rate"]
  g2 --> g3{"Funding due?"}
  g3 -->|yes| g4["Settle funding"]
  g3 -->|no| g5["Note the positions whose margin is too small"]
  g4 --> g5
  end
  g5 --> g6["Engine: liquidate the noted positions"]
  g6 --> g7["Engine: close positions whose take-profit or stop-loss was reached"]
  g7 --> g8["Engine: publish one record with all events"] --> e(((End)))
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  classDef sim fill:#e9d5ff,color:#111827,stroke:#7e22ce
  class s start
  class p1 sim
  class g1,g2,g3,g4,g5,g6,g7,g8 engine
```

Code: [tick.go](../../internal/engine/tick.go), [mark.go](../../internal/engine/mark.go)

## Liquidate a position

This is checked for all positions on every tick, and for both traders after every trade.

```mermaid
flowchart TD
  s((Check a position)) --> g1{"Already being<br/>liquidated?"}
  g1 -->|yes| g5
  g1 -->|no| g2{"Margin + unrealized profit or loss ≤ maintenance margin?"}
  g2 -->|no| e(((End)))
  g2 -->|yes| g3["Cancel the user's orders and TP/SL in this market"]
  g3 --> g4["Start the liquidation, block new orders"]
  g4 --> g5["Send a market order for the whole position, at most 5% away from the mark price"]
  g5 --> g6["For each trade: take losses from the margin, then from the insurance fund"]
  g6 --> g7{"Position closed<br/>completely?"}
  g7 -->|no| g8["Try again on the next tick"] --> e
  g7 -->|yes| g9["Pay the liquidation fee from what is left"]
  g9 --> g10["Return the rest to the user"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class g1,g2,g3,g4,g5,g6,g7,g8,g9,g10 engine
```

Code: [liquidation.go](../../internal/engine/liquidation.go)

## Trigger a take-profit or stop-loss

The liquidations of the same tick are already done, so a liquidation wins against a stop-loss.

```mermaid
flowchart TD
  s((After the liquidations<br/>of a tick)) --> g1{"Was a position not<br/>closed completely before?"}
  g1 -->|yes| g5
  g1 -->|no| g2{"Has the mark price<br/>reached a trigger?"}
  g2 -->|no| e(((End)))
  g2 -->|yes| g3["Mark it as triggered"]
  g3 --> g4["Cancel the other one"]
  g4 --> g5["Send a market order for the whole position, at most 1% away from the mark price"]
  g5 --> g6{"Is the user's own<br/>order in the way?"}
  g6 -->|yes| g7["Cancel that order"] --> g5
  g6 -->|no| g8{"Position closed<br/>completely?"}
  g8 -->|yes| e
  g8 -->|no| g9["Try again on the next tick"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class g1,g2,g3,g4,g5,g6,g7,g8,g9 engine
```

Code: [triggers.go](../../internal/engine/triggers.go)

## Settle funding

This happens at 00:00, 08:00, and 16:00 UTC. A settlement that was missed is made up for once, on the next tick.

```mermaid
flowchart TD
  s((Funding is due)) --> g1["Calculate the rate from the average premium, at most 0.5%"]
  g1 --> g2["Publish the rate, plan the next time, start a new average"]
  g2 --> g3{"Rate is zero?"}
  g3 -->|yes| e(((End)))
  g3 -->|no| g4{"Another open<br/>position?"}
  g4 -->|no| e
  g4 -->|yes| g5{"Does its side pay? Longs pay when the rate is positive"}
  g5 -->|yes| g6["Take the payment from its margin, rounded up, never more than the margin"]
  g5 -->|no| g7["Add the payment to its margin, rounded down"]
  g6 --> g8["The insurance fund is the other side: it keeps or pays the difference"]
  g7 --> g8
  g8 --> g4
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class g1,g2,g3,g4,g5,g6,g7,g8 engine
```

Code: [funding.go](../../internal/engine/funding.go), [funding_rate.go](../../internal/engine/funding_rate.go)

## Save the results

Kafka may deliver a record twice. Saving the position together with the data makes the second copy harmless.

```mermaid
flowchart TD
  s((Worker starts)) --> w1["Read the saved position from PostgreSQL"]
  w1 --> w2["Collect records from Kafka for up to 100 ms"]
  w2 --> w3["Begin a transaction for up to 200 records"]
  w3 --> w4{"Next record:<br/>already saved?"}
  w4 -->|yes| w7{"More records?"}
  w4 -->|no| w5{"Is a command<br/>missing in between?"}
  w5 -->|yes| w10
  w5 -->|no| w6["Prepare the rows: orders, trades, fills, ledger entries, liquidations, and others"]
  w6 --> w7
  w7 -->|yes| w4
  w7 -->|no| w8["Write the rows and the new position"]
  w8 --> w9{"Saved?"}
  w9 -->|yes| w2
  w9 -->|no| w10["Undo everything, count the failure, wait a second"]
  w10 --> w3
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class w1,w2,w3,w4,w5,w6,w7,w8,w9,w10 worker
```

Code: [worker/events.go](../../internal/worker/events.go), [writes.go](../../internal/worker/writes.go)

## Show live updates

Trades and orders are sent at once. Books, prices, and balances can change hundreds of times per second, so they are sent at most ten times per second.

```mermaid
flowchart TD
  s((New record in<br/>exchange.events)) --> a1{"API: what<br/>happened?"}
  a1 -->|"trade, order, liquidation,<br/>TP/SL, funding"| a2["API: make a message"]
  a1 -->|"book, price, account,<br/>or position changed"| a3["API: only make a note"]
  a3 --> a4["API: every 100 ms, ask the engine with gRPC for the state of what has a note"]
  a4 --> a5{"Did the engine<br/>answer?"}
  a5 -->|no| a6["API: keep the note"] --> a4
  a5 -->|yes| a2
  a2 --> a7{"API: is the queue of a browser full (128 messages)?"}
  a7 -->|yes| a8["API: disconnect it, so that it can't slow down others"]
  a7 -->|no| b1["Browser: update the page"] --> e(((End)))
  a8 --> b2["Browser: connect again, load everything new"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  class s start
  class b1,b2 user
  class a1,a2,a3,a4,a5,a6,a7,a8 api
```

Code: [api/feed.go](../../internal/api/feed.go), [ws/hub.go](../../internal/api/ws/hub.go), [live.ts](../../web/src/lib/live.ts)

## Start the engine after a crash

The same commands always give the same results. So the engine can repeat them, and must only avoid publishing a result twice. [Decision 2](../decisions/0002-kafka-command-log.md) explains why.

```mermaid
flowchart TD
  s((Engine starts)) --> g1{"Is there a<br/>snapshot?"}
  g1 -->|yes| g2["Load it, with the number of its last command"]
  g1 -->|no| g3["Begin empty"]
  g2 --> g4["Read the last record of exchange.events: which command was published last?"]
  g3 --> g4
  g4 --> g5{"Does Kafka still have<br/>all commands after<br/>the snapshot?"}
  g5 -->|no| x["Stop with an error. Wrong balances would be worse"] --> e(((End)))
  g5 -->|yes| g6["Apply the next command"]
  g6 --> g7{"Already<br/>published?"}
  g7 -->|no| g8["Publish its events"]
  g7 -->|yes| g9{"Caught up?"}
  g8 --> g9
  g9 -->|no| g6
  g9 -->|yes| g10["Answer gRPC questions and work normally"]
  g10 --> g11["Save a snapshot every 60 s and before stopping"]
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  class s start
  class g1,g2,g3,g4,g5,g6,g7,g8,g9,g10,g11,x engine
```

Code: [recovery.go](../../internal/engine/runner/recovery.go), [runner.go](../../internal/engine/runner/runner.go)

## Check the ledger

The engine and the ledger calculate the same balances in different ways. A bug in one of them shows up here.

```mermaid
flowchart TD
  s((Every minute)) --> w1["Worker: ask the engine for all balances and the number of its last command"]
  w1 --> w2{"Worker: has the ledger<br/>reached this command<br/>within 20 seconds?"}
  w2 -->|no| x["Worker: log a warning, try again in a minute"] --> e(((End)))
  w2 -->|yes| w3["Worker: compare every account at exactly this command"]
  w3 --> w4["Worker: check that everything adds up to zero, longs equal shorts, and unpaid profits match the clearing account"]
  w4 --> w5{"Any difference?"}
  w5 -->|yes| w6["Worker: log it and raise the metric that sets off an alert"] --> e
  w5 -->|no| w7["Worker: note the time of the last good check"] --> e
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef worker fill:#bbf7d0,color:#111827,stroke:#15803d
  class s start
  class w1,w2,w3,w4,w5,w6,w7,x worker
```

Code: [worker/reconcile.go](../../internal/worker/reconcile.go), [ledger/reconcile.go](../../internal/ledger/reconcile.go)

## Run the bots and scenarios

The bots have no special power. They use the same engine and the same rules as everybody, only through gRPC instead of HTTP.

```mermaid
flowchart TD
  s((Simulator starts)) --> p1["Give the bots fake money and a leverage of 1"]
  p1 --> f1["Price: a random walk that returns to its start"]
  p1 --> f2["Market maker: twice per second, replace 19 bids and 19 asks around the index price"]
  p1 --> f3["Noise trader: about once per second, a market order of random size, more often in a wild market"]
  f1 --> k["Kafka: IndexTick"]
  f2 --> g["API: check that it is a bot, send the command to Kafka"]
  f3 --> g
  g --> n["Engine: treat them like the commands of everybody else"]
  k --> n
  n -. "new position" .-> f2
  n -. "new position" .-> f3
  u["User: start a crash, a pump, or a calm phase"] --> a["API: check that the email is verified, write down who did it"]
  a --> q{"Simulator: is one already<br/>running, or the<br/>price too far away?"}
  q -->|yes| r["API: refuse, remove the note"]
  q -->|no| f4["Push the price by -15% or +15% in one minute, or calm it for five"]
  f4 --> f1
  classDef start fill:#1f2937,color:#ffffff,stroke:#9ca3af
  classDef user fill:#fde68a,color:#111827,stroke:#b45309
  classDef api fill:#bfdbfe,color:#111827,stroke:#1d4ed8
  classDef engine fill:#fecaca,color:#111827,stroke:#b91c1c
  classDef sim fill:#e9d5ff,color:#111827,stroke:#7e22ce
  classDef store fill:#e5e7eb,color:#111827,stroke:#4b5563
  class s start
  class u user
  class g,a,r api
  class p1,f1,f2,f3,f4,q sim
  class n engine
  class k store
```

Code: [maker.go](../../internal/simulator/maker.go), [noise.go](../../internal/simulator/noise.go), [scenario.go](../../internal/simulator/scenario.go)
