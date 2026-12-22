# 1. One goroutine owns the whole market

Status: accepted

## The problem

Two orders can arrive at the same moment and want the same offer, or the same money of one user. The exchange must decide who is first, and never spend anything twice.

## The decision

One goroutine applies all commands, one after the other. It keeps order books, balances, and positions in memory. The core of the engine is a plain function: state and a command go in, events come out. It never reads the clock, the network, a file, or a random number.

## What else we considered

- **Transactions in PostgreSQL.** Every order would lock rows, and busy prices would make all orders wait for each other. A round trip to the disk for each order is also much slower.
- **Locks in memory.** This allows several goroutines, but a forgotten lock loses money, and the results depend on luck. Such mistakes are hard to find and hard to repeat.
- **One goroutine per market.** Both markets share the available balance of a user, so they would need to agree on it for every order.

## What follows

- The same commands always give the same result. This makes replay, crash tests, and tests with a million random commands possible.
- The code has no locks and is fast: about 380,000 orders per second on one core, which is thousands of times more than this project needs.
- The time must come from outside. We use the time that Kafka writes on each command.
- Go visits the keys of a map in a random order, so every loop that affects a result must sort them first. A test with random restarts found one such mistake: orders from one command came back in another order after a restart.
- The engine can't be spread over several computers. If it ever became too slow, we would have to give each market its own balances.
