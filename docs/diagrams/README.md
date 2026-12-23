# Diagrams

The [flowchart in the README](../../README.md#how-it-works) shows the services. These pages go deeper. GitHub draws them from text, so a change to a diagram can be reviewed like code.

| Your question | Diagram |
|---|---|
| What happens step by step, and where can it end? | [Activity diagrams](activities.md), one for each of 17 processes |
| Which service talks to which, and who waits? | [Sequence diagrams](sequences.md): an order, the trade page, a crash |
| What can happen to an order or position next? | [State diagrams](states.md): order, position, TP/SL, deposit |
| What runs where? | [Deployment](structure.md#what-runs-on-the-server) |
| Which tables exist? | [Entity-relationship](structure.md#tables-in-the-database) |
| Where does the money go? | [Ledger flow](structure.md#how-money-moves-in-the-ledger) |
| What is inside the engine? | [Class diagram](structure.md#what-the-engine-keeps-in-memory) |

## New here? Read in this order

1. [What runs on the server](structure.md#what-runs-on-the-server): the parts.
2. [An order from click to result](sequences.md#an-order-from-click-to-result): how the parts work together.
3. [Deposit fake money](activities.md#deposit-fake-money): the simplest process through every service. Follow it in the code.
4. [What the engine keeps in memory](structure.md#what-the-engine-keeps-in-memory) and [Place an order: the engine](activities.md#place-an-order-the-engine): the heart.
5. [Start the engine after a crash](activities.md#start-the-engine-after-a-crash): why nothing gets lost.

## Keep them true

When a change adds a step, a state, a table, or a connection, change its diagram in the same commit. The code is right when both disagree.
