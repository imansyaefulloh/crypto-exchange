# 2. Kafka holds every command

Status: accepted

## The problem

The engine keeps everything in memory, and memory is empty after a crash. No accepted order may disappear, and none may count twice.

## The decision

The API writes every command to one Kafka topic with one partition, and only then answers "received". The engine reads this log and writes its results to a second topic. It saves a snapshot of its memory every 60 seconds, together with its position in the log. After a crash, it loads the snapshot and applies the later commands again.

## What else we considered

- **Calling the engine with gRPC.** This is simpler and a little faster, but we would have to write our own log to survive a crash.
- **A table in PostgreSQL as a queue.** One system less to run. But reading in a strict order, several independent readers, and a fast stream are exactly what Kafka is made for, and learning Kafka was a goal of this project.
- **NATS or Redis Streams.** Both are smaller and would fit too. Kafka is used far more often by companies with this kind of problem.

## What follows

- A killed engine loses nothing. Tests kill it at random moments and compare the result with a run that nobody disturbed.
- Messages can arrive twice, so every reader must notice repeated ones. The worker saves its position in the same transaction as the data, and the engine skips results that it has already published.
- An answer from the API means "received", not "filled". The website shows an order as pending until its result arrives.
- One partition keeps the order of all commands, and limits us to one engine. That matches [the first decision](0001-single-writer-engine.md).
- A release that changes the rules must start from a fresh snapshot, or old commands would be replayed with new rules. A normal shutdown writes one.
- Kafka takes the most memory of all our programs: about 400 MB. One broker is enough for a demo, but it isn't highly available.
