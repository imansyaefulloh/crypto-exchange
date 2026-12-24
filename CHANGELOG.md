# Changelog

What changed for people who use or run the exchange, newest first. One line per feature. The commits explain why and how, and [the specification](docs/SPEC.md) has the exact rules.

## Unreleased

On the `development` branch, not on the live site yet.

### Changed

- **Emails:** designed, with a button, instead of plain text. They contain no pictures that a mail program could block.
- **Email verification and password reset:** every page says what happens next, how long a link works, and what to do when no email arrives.
- **New password:** you type it twice when you reset it, so a typing mistake can't lock you out.

### Fixed

- The wallet shows a new deposit at once, instead of after some seconds. Its history no longer gets slower while the bots trade.

## 2026-12-24

### Added

- **Drawing tools:** lines, channels, Fibonacci levels, long and short forecasts, measuring tools, brushes, and shapes. A magnet snaps them to the candles.
- **Chart types:** eleven of them, such as Heikin Ashi, Renko, and Point & Figure.
- **Indicators:** MA, EMA, Bollinger Bands, SuperTrend, RSI, MACD, ATR, and Cumulative Volume Delta, with your own values and colors.
- **Trades on the chart:** your position with its profit, open orders, old trades, and the liquidation price. Close, flip, or cancel right there, and choose with checkboxes what is shown.
- **Price scale menu:** a right click on the prices of the chart can lock their ratio to the time, ignore indicators, turn them upside down, or count down to the next candle.
- **Move the market:** every user can pump, dump, or calm the prices on the trade page. Before, only admins could.
- **Timeframes:** seven more, custom ones such as 7 minutes, and a popup to pin your favorites.
- **"Would you have survived today?":** replays the last 24 hours on the homepage with any leverage.
- **Account menu:** in a navigation bar that stays at the top.
- **Developer guide:** how to [operate, debug, and extend](docs/guide/README.md) the exchange, with [diagrams](docs/diagrams/README.md) of every process.

### Changed

- **Homepage:** shows the live market with candles and the order book.
- **Trade page:** fills the screen up to 4K, gives the chart more room, and can hide the account panel.
- **Order form:** buying and selling are side by side, each with its own size and triggers.
- **Leverage:** a slider in a popup shows the largest position and the price move that would liquidate it.
- **Funding:** explained in a popup.
- **Smaller database:** orders, fills, and ledger entries of bots are deleted after 24 hours, and old trades are compressed. Everything of users stays.
- **Livelier market:** the bots trade about once per second instead of every 5 seconds, in bursts, and more often when prices move a lot.
- **Order book:** the market maker offers 19 prices on each side instead of 5.
- **Wallet:** shows where your money is, your open positions, and what is left of the daily deposit limit.
- **History:** grouped by day, filtered by market, with totals.
- **Speed:** the worker saves records in groups, which leaves more processor time for orders.

### Fixed

- The crosshair follows the pointer instead of jumping to closing prices.
- The keyboard keeps its place in the order book when prices change.
- The focus outline no longer covers the labels of take-profit and stop-loss.

## 1.0.0 – 2026-12-23

The first version on [exchange.imans.dev](https://exchange.imans.dev). It was built in 19 steps, and [each has a tag](README.md#learn-from-the-history).

- **Accounts:** registration with email verification, password reset, and fake deposits.
- **Trading:** BTC and ETH futures with limit, market, and reduce-only orders, take-profit and stop-loss, and up to 50x leverage.
- **Risk:** isolated margin, liquidation with an insurance fund, and funding every 8 hours.
- **Live market:** order book, trades, and candles, with prices and bots that never sleep.
- **Admin page:** can crash the market.
- **Operations:** metrics, logs, traces, dashboards, and alerts.
