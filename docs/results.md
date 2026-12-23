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

So the server had no processor time to spare. One in ten orders is traced, and most of the slow ones fall into two bursts:

- **At 03:49:50, for about 15 seconds.** The hosting provider gave up to 19% of the processor time to other customers. Requests queued up, and saving to the database fell 8 seconds behind.
- **At 03:52:35, for about 5 seconds.** 29 programs were waiting for 2 processors.

### What was improved

The same system was then measured on a development computer, limited to one processor core with two threads. PostgreSQL needed the most time there. With the worker paused at 300 orders per second, a typical answer took 3 ms instead of 23 ms.

The worker saved nearly every order in a transaction of its own, and waited for each of about ten statements. Now it collects records for up to 100 ms and sends their statements together. At 100 orders per second:

| | Before | After |
|---|---|---|
| Processor time of all containers, in % of one thread | 109 to 114 | 87 to 97 |
| Waits for the disk per order | 1.05 | 0.11 |

At 300 orders per second, when the processor is full, this makes no clear difference. The live server doesn't have the change yet, so whether it now reaches the target isn't known.

An admin started a pump during the test, and the price rose by 15%. The worst burst came before that, but the test should be repeated without one.

## An earlier try

The first test sent no orders. It needed 20 live connections, which is the most that one address may have, and one was already taken. It then waited for an hour with raised rate limits. Now the load test gives up after 30 seconds, and the server restores its limits by itself.
