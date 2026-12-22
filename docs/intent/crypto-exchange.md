# Intent: Crypto Futures Exchange Simulation

Status: confirmed on 2026-12-22, then extended the same day with email verification, take-profit, and stop-loss. The detailed requirements are in [SPEC.md](../SPEC.md).

- **Outcome:** a futures-only crypto exchange simulation with USDT-margined perpetuals, isolated margin, automatic liquidation, a simple insurance fund, and funding every 8 hours.
- **User journey:** register, verify email, log in, reset password by email, make a fake deposit, place limit and market orders, cancel orders, set take-profit and stop-loss, watch a live book and candlestick chart, and see order history and trading fees.
- **Market:** self-generated BTC and ETH prices, a market maker bot, and crashes on demand. No outside price feed.
- **Users:** the owner, learning Go from the commits, and recruiters who open the demo or the repository.
- **Why now:** to learn Go and build a portfolio piece. No deadline was mentioned.
- **Success:** it is live on the owner's VPS, a visitor can go from registration to a liquidated position, and the owner can explain each slice from its commits.
- **How we work:** Claude writes everything in small, explained vertical slices.
- **Constraints:** a shared VPS with 2 vCPUs and about 7 GB of free RAM, and code that someone learning Go can follow.
- **Out of scope:** spot, real money, blockchain, KYC, cross margin, hedge mode, auto-deleveraging, tiered margin limits, mobile app, and Kubernetes.

## Agreed technology

- **Backend:** four Go services (API, engine, worker, simulator), PostgreSQL with TimescaleDB, Redis, Kafka, and gRPC for internal calls.
- **Backend features requested by name:** rate limiter and transactional ledger.
- **Frontend:** React, TypeScript, Vite, Tailwind CSS, and TradingView Lightweight Charts.
- **Observability:** metrics, logs, and traces with OpenTelemetry, Prometheus, Loki, Tempo, Alloy, and Grafana.
- **Running it:** Docker Compose, behind the Nginx already on the VPS. Mailpit is for local development only.
