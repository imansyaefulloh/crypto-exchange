# Operate

Everyday work on your own computer. The [runbook](../runbook.md) covers the public server. All commands start in the folder of the repository.

- [Start and stop](#start-and-stop)
- [Make someone an admin](#make-someone-an-admin)
- [Is it healthy?](#is-it-healthy)
- [Read the logs](#read-the-logs)
- [Look into each service](#look-into-each-service)
- [Run one part outside Docker](#run-one-part-outside-docker)
- [Settings](#settings)

## Start and stop

You need Docker with Compose, `make`, and 3 GB of free memory. The helpers also need `jq`, and changing code needs Go and Node.

| Command | What it does |
|---|---|
| `make dev` | Builds and starts everything, and waits until it is healthy |
| `make dev-obs` | The same, with Grafana, Prometheus, Loki, and Tempo. Needs 1 GB more |
| `make down` | Stops everything and keeps the data |
| `make admin EMAIL=you@example.com` | [Makes a verified user an admin](#make-someone-an-admin) |

| Address | What is there |
|---|---|
| http://localhost:3000 | The site |
| http://localhost:8080/readyz | The API without Nginx |
| http://localhost:8025 | Every email that was sent |
| http://localhost:3001 | Grafana, user `admin`, password `local-only` |

Three things surprise most people:

- **Repeat your options every time.** Docker Compose compares the settings on each start. If you started with `make dev API_PORT=18080`, a later plain `make dev` moves the API back to 8080.
- **`make dev` turns traces off again.** Only `make dev-obs` tells the services where to send them. Grafana keeps running after a plain `make dev`, but gets no new traces.
- **A stopped service stays down.** The local setup has no automatic restart, unlike the server. `dc ps -a` shows it as `Exited`, and `make dev` starts it again.

After a change in one service, this is faster than `make dev`. It rebuilds only the worker and leaves its neighbours alone:

```bash
docker compose -f deploy/compose.yml up -d --build --wait --no-deps worker
```

For the API, add the same ports as before, such as `API_PORT=18080` in front of the command. Add `TRACE_URL=http://alloy:4318/v1/traces` too if you use Grafana.

**To start from nothing**, delete all data. This removes every local user, order, and balance. Never delete only one of the volumes, because the engine, Kafka, and the database belong together.

```bash
docker compose -f deploy/compose.yml --profile observability down -v
```

## Make someone an admin

Every verified user can pump, dump, or calm the market on the trade page. An admin also sees under **Admin** what the bots do and who started what. Only this command can grant the role. The website and the API can't, because their database role may not write that column.

1. Start the exchange with `make dev`, and register at http://localhost:3000/register.
2. Open the link in the email at http://localhost:8025. An account without a verified email can't become an admin.
3. Grant the role. It answers `Done. The user is an admin now.`

   ```bash
   make admin EMAIL=you@example.com
   ```

4. Reload the page and open http://localhost:3000/admin. You don't have to log in again.

| Problem | Cause |
|---|---|
| `no verified user has this email` | The address is misspelled, or the link in the email wasn't opened |
| `/admin` says that the page doesn't exist | You aren't logged in as an admin. Everybody else sees the same page as for a wrong address |
| `403 not_an_admin` from the API | The same, for a direct request |

See who is an admin, and who moved the market. The table is called `admin_actions` because only admins could do that at first:

```bash
sql "select id, email from users where is_admin"
sql "select a.created_at, u.email, a.action from admin_actions a join users u on u.id = a.admin_id order by a.id desc limit 10"
```

No command takes the role away. Do it in the database, which works at once:

```bash
dc exec postgres psql -U exchange -c "update users set is_admin = false where email = 'you@example.com'"
```

`sql` and `dc` come from the helpers in the next section. On the public server, use [the command in the runbook](../runbook.md#make-someone-an-admin).

## Is it healthy?

Load the helpers once per terminal. They work in bash and zsh, and [the file](../../scripts/debug.sh) explains each one.

```bash
. scripts/debug.sh
```

Then check from the outside to the inside, and stop at the first thing that is wrong:

| Step | Command | Good |
|---|---|---|
| 1. Do all containers run? | `dc ps -a` | All `healthy`. Only `migrate` is `Exited (0)` |
| 2. Does the API reach its database? | `curl -s localhost:8080/readyz` | `{"status":"ok"}` |
| 3. Does the API reach the engine? | `curl -s localhost:8080/api/v1/markets` | Prices. Run it twice: they change |
| 4. Does the engine work? | `metrics engine \| grep kafka_position` | A time close to `date +%s` |
| 5. Does the worker keep up? | `metrics worker \| grep -E 'kafka_position\|failed'` | Also close to now, and the failures don't grow |
| 6. Is the money right? | `metrics worker \| grep ledger` | `ledger_mismatches_total 0`, and a check in the last two minutes |

`healthy` says less than it seems. For the engine, worker, and simulator it only means that the process answers. A worker that fails to save every record is still `healthy`, so do steps 4 to 6 too. And `/readyz` asks only PostgreSQL, not Redis, Kafka, or the engine.

## Read the logs

Our four Go services write one JSON object per line. `logs` follows them in a short form:

```bash
logs                 # all four services
logs api worker      # only these
```

For everything else, use Docker and `jq` directly:

```bash
# Only problems of all services, from the last hour
dc logs --no-log-prefix --since 1h api engine worker simulator | jq -Rc 'fromjson? | select(.level != "INFO")'

# Failed and slow requests
dc logs --no-log-prefix api | jq -Rc 'fromjson? | select(.msg == "request" and (.status >= 500 or .duration_ms > 500))'

# Everything about one request
dc logs --no-log-prefix api | grep 4607922203c7481088bad61563b68a2b

# The others don't write JSON
dc logs --tail 50 postgres
```

`fromjson?` skips lines that aren't JSON. The most important of those is the text of a Go crash, so if a service has stopped, also read its last lines without `jq`: `dc logs --tail 100 engine`.

| Field | Meaning |
|---|---|
| `time` | UTC, so it differs from the clock on your wall |
| `level` | `INFO`, `WARN` (it tries again or can go on), `ERROR` (look at it) |
| `service`, `msg` | Who, and what. `msg` is always the same text, so you can search for it in the code |
| `error` | The cause, from the outer to the inner step |
| `trace_id` | The request. Only lines written while handling a request have one |
| `route`, `status`, `duration_ms` | Only in the API's `request` lines |

What is **not** in the logs, on purpose or because it would be too much:

- Emails, addresses, tokens, request bodies, and full paths. Look for the `route`, not for the path.
- The reason for a `4xx` answer. The line has only the status.
- Orders that the engine refused. That is a normal result and no error, so it is [in the database](debug.md#2-find-the-command).
- WebSocket connections and successful health checks.

Docker keeps about 30 MB per container and **deletes the logs when a container is replaced**, which every rebuild does. With `make dev-obs`, Loki keeps them for 3 days.

A quiet log is normal. The engine writes three lines at the start and then nothing until something goes wrong.

## Look into each service

The metrics have no public port, so the helper asks from inside the container.

### API

```bash
metrics api | grep http_requests_total | grep 'status="5'    # failed requests by route
metrics api | grep ws_                                        # open connections
```

### Engine

It keeps everything in memory. Ask it with gRPC, or read the snapshot, which is up to a minute old:

```bash
ask_engine GetBook '{"symbol":"BTCUSDT-PERP","depth":5}'
ask_engine GetAccount '{"user_id":"<id>"}'
dc exec -T engine cat /var/lib/exchange/snapshot.json | jq '.state | {last_command, house, orders: (.orders | length)}'
dc logs --no-log-prefix engine | grep "engine recovered"      # where it started
```

Numbers are whole: prices in ticks, quantities in lots, and money in millionths of a USDT. For BTC, `484033` is 48,403.3 and `75` is 0.075 BTC. [markets.json](../../internal/markets/markets.json) has the decimals of each market.

### Worker

```bash
sql "select * from event_progress"                                      # the last saved command
sql "select id, kind, attempts, next_attempt_at from email_jobs where sent_at is null"   # waiting emails
```

### Simulator

`logs simulator` shows bots that can't trade. The admin page shows the running scenario, and `admin_actions` who started it. The `simulation` line has the seed of the prices: start with the same `SIMULATION_SEED` to repeat the same random moves.

### PostgreSQL

`sql "..."` can only read. For an open session with full rights, be careful with `dc exec postgres psql -U exchange`.

```bash
sql "\d orders"
sql "select id, email, verified_at, is_admin from users where not is_bot order by id desc limit 5"
sql "select pid, state, now() - query_start as age, left(query, 80) as query from pg_stat_activity where state <> 'idle' and datname = 'exchange'"
sql "select max(version_id) from goose_db_version"                      # the last migration
```

Two jobs inside the database keep it small: `clean_up_bot_records` deletes what bots did more than 24 hours ago, and `policy_compression` compresses old trades. Check that both work:

```bash
sql "select j.proc_name, s.last_run_status, s.last_successful_finish, s.total_failures
     from timescaledb_information.jobs j join timescaledb_information.job_stats s using (job_id)
     where j.proc_name in ('clean_up_bot_records', 'policy_compression')"
```

Deleted rows leave free space inside the files, which new rows use. So the files stop growing, but don't become smaller.

### Kafka

```bash
offset_at commands "10 seconds ago"      # the number of a command at this time
headers commands 379705 10               # ten messages with their traces
message commands 379710                  # one message as JSON
message events 379710                    # what the engine made of it
```

Always limit how much you read. The bots write about five commands per second, so a Kafka tool that waits for silence never ends. The helpers stop by themselves.

`kafka-consumer-groups` shows nothing, because our services don't use groups. The engine keeps its position in the snapshot, the worker in `event_progress`, and the live feed starts where the worker is.

### Redis

```bash
dc exec redis redis-cli --scan --pattern 'limit:*' | cut -d: -f1,2 | sort | uniq -c
```

The keys are `session:`, `user-sessions:`, `limit:`, and `order-key:`.

## Run one part outside Docker

**The website**, with changes visible at once. The rest stays in Docker:

```bash
npm --prefix web ci          # once
npm --prefix web run dev     # http://localhost:5173
```

With another API port, put `API_URL=http://127.0.0.1:18080` in front of the second command.

**The API**, for example in a debugger. `make run` alone isn't enough: it expects the engine on port 9000 and the simulator on 9002 of your computer, and the containers don't publish these ports. On Linux, use the addresses of the containers instead:

```bash
ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "crypto-exchange-$1-1"; }
HTTP_ADDR=127.0.0.1:18081 GRPC_ADDR=127.0.0.1:19001 METRICS_ADDR=127.0.0.1:19100 \
PUBLIC_URL=http://localhost:5173 REDIS_ADDR=127.0.0.1:6379 KAFKA_BROKERS=localhost:9094 \
ENGINE_ADDR=$(ip engine):9000 SIMULATOR_ADDR=$(ip simulator):9000 SERVICE_TOKEN=local-only \
DATABASE_URL='postgres://exchange_app:local-only@127.0.0.1:5432/exchange?sslmode=disable' \
go run ./cmd/api
```

It can run next to the API in Docker. Point the website at it with `API_URL=http://127.0.0.1:18081`.

**The engine: never run a second one** with the same Kafka. Both would publish results. Debug it with a test instead, which is easier anyway: [turn a bug into a test](debug.md#6-turn-it-into-a-test).

## Settings

Every setting is an environment variable. The first lines of each `cmd/*/main.go` read them all, and [compose.yml](../../deploy/compose.yml) sets them. A service with a missing or wrong setting stops at once, and one log line lists every problem.

| Setting | Use it to |
|---|---|
| `API_PORT`, `WEB_PORT`, `POSTGRES_PORT`, `REDIS_PORT`, `MAILPIT_PORT`, `GRAFANA_PORT` | Avoid a port that is taken |
| `FUNDING_MINUTES=2` | See funding payments without waiting 8 hours. Stop the engine normally first |
| `SIMULATION_SEED=7` | Repeat the same random prices |
| `TRACE_PERCENT` | Choose the share of requests that are traced: 100 locally, 10 on the server |

For example: `make dev FUNDING_MINUTES=2`.
