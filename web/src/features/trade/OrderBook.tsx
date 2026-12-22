import { ErrorMessage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import { useBook, type Market } from './api'

const ROWS = 10

export function OrderBook({ market, onPick }: { market: Market; onPick: (price: string) => void }) {
  const book = useBook(market.symbol)
  const asks = (book.data?.asks ?? []).slice(0, ROWS).reverse()
  const bids = (book.data?.bids ?? []).slice(0, ROWS)

  const rows = (levels: [string, string][], label: string, color: string) =>
    levels.map(([price, quantity]) => (
      <tr key={price}>
        <td>
          <button
            type="button"
            className={`${color} tabular-nums`}
            aria-label={`${label} ${price}, use this price`}
            onClick={() => {
              onPick(price)
            }}
          >
            {formatDecimal(price, market.price_decimals)}
          </button>
        </td>
        <td className="text-right tabular-nums">{formatDecimal(quantity, market.quantity_decimals)}</td>
      </tr>
    ))

  return (
    <section aria-label="Order book" className="rounded-lg border border-line bg-panel p-4 text-sm">
      <h2 className="mb-2 font-semibold">Order book</h2>
      <ErrorMessage error={book.error?.message} />
      <table className="w-full">
        <thead className="text-muted">
          <tr>
            <th className="text-left font-normal">Price</th>
            <th className="text-right font-normal">Quantity</th>
          </tr>
        </thead>
        <tbody aria-label="Sell orders">{rows(asks, 'Sell orders at', 'text-sell')}</tbody>
        <tbody>
          <tr className="border-y border-line">
            <td colSpan={2} className="py-1 text-center text-muted">
              {book.isSuccess && asks.length + bids.length === 0 ? 'No orders yet' : `Mark ${formatDecimal(market.mark_price, market.price_decimals)}`}
            </td>
          </tr>
        </tbody>
        <tbody aria-label="Buy orders">{rows(bids, 'Buy orders at', 'text-buy')}</tbody>
      </table>
    </section>
  )
}
