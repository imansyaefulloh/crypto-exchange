import { formatDecimal } from '../../lib/format'
import { useTrades, type Market } from './api'

export function RecentTrades({ market }: { market: Market }) {
  const trades = useTrades(market.symbol)
  return (
    <section aria-label="Recent trades" className="rounded-lg border border-line bg-panel p-4 text-sm">
      <h2 className="mb-2 font-semibold">Recent trades</h2>
      {trades.length === 0 && <p className="text-muted">No trades yet.</p>}
      {trades.length > 0 && (
        <div className="max-h-80 overflow-y-auto">
          <table className="w-full tabular-nums">
            <thead className="text-muted">
              <tr>
                <th className="text-left font-normal">Price</th>
                <th className="text-right font-normal">Quantity</th>
                <th className="text-right font-normal">Time</th>
              </tr>
            </thead>
            <tbody>
              {trades.map((t) => (
                <tr key={t.id}>
                  <td className={t.side === 'buy' ? 'text-buy' : 'text-sell'}>
                    <span aria-hidden="true">{t.side === 'buy' ? '▲ ' : '▼ '}</span>
                    {formatDecimal(t.price, market.price_decimals)}
                    <span className="sr-only">{t.side === 'buy' ? ' bought' : ' sold'}</span>
                  </td>
                  <td className="text-right">{formatDecimal(t.quantity, market.quantity_decimals)}</td>
                  <td className="text-right text-muted">{new Date(t.time).toLocaleTimeString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
