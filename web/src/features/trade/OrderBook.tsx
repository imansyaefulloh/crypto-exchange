import { useEffect, useRef, useState } from 'react'
import { ErrorMessage } from '../../components/form'
import { sumDecimals } from '../../lib/decimal'
import { formatDecimal } from '../../lib/format'
import { useBook, useTrades, type Market } from './api'

const ROWS = 9
/** The title row and the row with the last price, and then one row, all in rem. */
const FIXED = 3.25
const ROW = 1.5

/** How many rows of each side fit. Below a wide screen, the book is as tall as its rows instead. */
function useRows() {
  const box = useRef<HTMLDivElement>(null)
  const [rows, setRows] = useState(ROWS)
  useEffect(() => {
    const element = box.current
    if (!element || !('ResizeObserver' in window)) return
    const wide = window.matchMedia('(width >= 80rem)')
    const observer = new ResizeObserver(() => {
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
      setRows(wide.matches ? Math.max(1, Math.floor((element.clientHeight / rem - FIXED) / ROW / 2)) : ROWS)
    })
    observer.observe(element)
    return () => {
      observer.disconnect()
    }
  }, [])
  return { box, rows }
}

/** Adds up the quantities from the best price to each level. */
function withSums(levels: [price: string, quantity: string][], rows: number) {
  const shown = levels.slice(0, rows)
  return shown.map(([price, quantity], i) => ({ price, quantity, sum: sumDecimals(shown.slice(0, i + 1).map(([, q]) => q)) }))
}

export function OrderBook({ market, onPick }: { market: Market; onPick: (price: string) => void }) {
  const book = useBook(market.symbol)
  const { box, rows: count } = useRows()
  const [lastTrade] = useTrades(market.symbol)
  const asks = withSums(book.data?.asks ?? [], count)
  const bids = withSums(book.data?.bids ?? [], count)
  const [sell, buy] = [Number(asks.at(-1)?.sum ?? 0), Number(bids.at(-1)?.sum ?? 0)]
  const coin = market.symbol.replace('USDT-PERP', '')
  const price = (value: string) => formatDecimal(value, market.price_decimals)
  const size = (value: string) => formatDecimal(value, market.quantity_decimals)

  const rows = (levels: typeof asks, label: string, color: 'buy' | 'sell') =>
    levels.map((level, i) => {
      // The bar behind a row shows how much is offered up to this price.
      const share = `${((100 * Number(level.sum)) / Math.max(sell, buy)).toFixed(1)}%`
      const shade = `color-mix(in srgb, var(--color-${color}) 14%, transparent)`
      return (
        // The place is the key, not the price. Otherwise, a new price would be a new
        // button, and the keyboard would lose its place several times per second.
        <tr key={i} className="xl:h-6" style={{ backgroundImage: `linear-gradient(to left, ${shade} ${share}, transparent ${share})` }}>
          <td className="p-0">
            <button
              type="button"
              className={`w-full text-left -outline-offset-2 ${color === 'buy' ? 'text-buy' : 'text-sell'}`}
              aria-label={`${label} ${level.price}, use this price`}
              onClick={() => {
                onPick(level.price)
              }}
            >
              {price(level.price)}
            </button>
          </td>
          <td className="p-0 text-right">{size(level.quantity)}</td>
          <td className="p-0 text-right">{size(level.sum)}</td>
        </tr>
      )
    })

  return (
    <section aria-label="Order book" className="flex flex-col rounded bg-panel px-4 py-2 text-xs">
      <h2 className="mb-1 text-sm font-semibold">Order book</h2>
      <ErrorMessage error={book.error?.message} />
      <div ref={box} className="relative xl:h-0 xl:grow xl:overflow-y-auto xl:[scrollbar-width:thin]">
      <table className="w-full tabular-nums">
        <thead className="text-muted">
          <tr>
            <th className="pb-1 text-left font-normal">Price (USDT)</th>
            <th className="pb-1 text-right font-normal">Size ({coin})</th>
            <th className="pb-1 text-right font-normal">Sum ({coin})</th>
          </tr>
        </thead>
        <tbody aria-label="Sell orders">{rows(asks.toReversed(), 'Sell orders at', 'sell')}</tbody>
        <tbody>
          <tr>
            <td colSpan={3} className="py-1">
              {book.isSuccess && asks.length + bids.length === 0 ? (
                <span className="text-muted">No orders yet</span>
              ) : (
                <>
                  {lastTrade && (
                    <span className={`mr-2 text-base font-semibold ${lastTrade.side === 'buy' ? 'text-buy' : 'text-sell'}`}>
                      <span className="sr-only">Last price </span>
                      {price(lastTrade.price)} <span aria-hidden="true">{lastTrade.side === 'buy' ? '↑' : '↓'}</span>
                    </span>
                  )}
                  <span className="text-muted">Mark {price(market.mark_price)}</span>
                </>
              )}
            </td>
          </tr>
        </tbody>
        <tbody aria-label="Buy orders">{rows(bids, 'Buy orders at', 'buy')}</tbody>
      </table>
      </div>
      {sell + buy > 0 && <Balance buy={(100 * buy) / (sell + buy)} />}
    </section>
  )
}

/** Which side offers more, among the rows that are shown. */
function Balance({ buy }: { buy: number }) {
  return (
    <div className="mt-auto flex items-center gap-2 pt-2 whitespace-nowrap tabular-nums">
      <span className="text-buy">Buy {buy.toFixed(1)}%</span>
      <span aria-hidden="true" className="h-1 flex-1 rounded bg-sell">
        <span className="block h-1 rounded-l bg-buy" style={{ width: `${buy.toFixed(1)}%` }} />
      </span>
      <span className="text-sell">{(100 - buy).toFixed(1)}% Sell</span>
    </div>
  )
}
