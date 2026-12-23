# Results on the live server

Measured at https://exchange.imans.dev on 23 December 2026 with version `301de14`. The server has 2 virtual processors and 8 GB of memory, which it shares with a few other websites.

| Target (spec, section 16) | Result |
|---|---|
| At 100 orders per second, 99% finish in under 150 ms | **Missed:** 99% finished in 1,546 ms |
| Every container stays within its memory limit for 24 hours | Still being measured |

## Load test

15 users sent 100 market orders per second for 5 minutes from a home connection. The network alone needs about 55 ms.

| Milliseconds until | Median | 95% | 99% | Slowest |
|---|---|---|---|---|
| the API answers | 85.3 | 287.2 | 1,487.6 | 2,490.9 |
| the result arrives | 91.5 | 375.4 | 1,545.8 | 2,492.0 |

All 30,000 orders were accepted and saved. None was lost, repeated, or had wrong fills. The ledger check found no difference, no container came near its memory limit because of the test, and another website on the server kept answering in about 0.3 seconds.

### Why the target was missed

- **The processors were full.** They were about 95% busy during the whole test, and about 40% without it. The hosting provider also gave between 2% and 19% of their time to other customers.
- **The delays came in bursts.** In a typical 20 seconds, the server answered half of the orders in about 8 ms. In the worst 20 seconds, 1% took more than 2.4 seconds.
- **The engine isn't the reason.** It needed at most about 3 ms for 99% of its commands. The time is lost before a command reaches it.

Which part causes the bursts isn't known yet. On the development computer with 16 threads, the same test finished 99% in 5.2 ms.

An admin started a pump during the test, and the price rose by 15%. The worst burst came before that, but the test should be repeated without one.

## An earlier try

The first test sent no orders. It needed 20 live connections, which is the most that one address may have, and one was already taken. It then waited for an hour with raised rate limits. Now the load test gives up after 30 seconds, and the server restores its limits by itself.
