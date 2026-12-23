import { formatDecimal } from '../../lib/format'
import { useTrades, type Market } from './api'

export function RecentTrades({ market }: { market: Market }) {
  const trades = useTrades(market.symbol)
  return (
    <section aria-label="Recent trades" className="flex min-h-0 flex-col rounded bg-panel py-2 pl-4 text-xs">
      <h2 className="mb-1 text-sm font-semibold">Trades</h2>
      {trades.length === 0 && <p className="text-muted">No trades yet.</p>}
      {trades.length > 0 && (
        // Next to the book, the list is as tall as the book and scrolls.
        // "relative" keeps the hidden words for screen readers inside it.
        <div className="relative h-80 overflow-y-auto pr-4 [scrollbar-width:thin] md:h-0 md:grow">
          <table className="w-full tabular-nums">
            <thead className="sticky top-0 bg-panel text-muted">
              <tr>
                <th className="pb-1 text-left font-normal">Price (USDT)</th>
                <th className="pb-1 text-right font-normal">Amount ({market.symbol.replace('USDT-PERP', '')})</th>
                <th className="pb-1 text-right font-normal">Time</th>
              </tr>
            </thead>
            <tbody>
              {trades.map((t) => (
                <tr key={t.id} className="h-5">
                  <td className={t.side === 'buy' ? 'text-buy' : 'text-sell'}>
                    <span aria-hidden="true">{t.side === 'buy' ? '▲ ' : '▼ '}</span>
                    {formatDecimal(t.price, market.price_decimals)}
                    <span className="sr-only">{t.side === 'buy' ? ' bought' : ' sold'}</span>
                  </td>
                  <td className="text-right">{formatDecimal(t.quantity, market.quantity_decimals)}</td>
                  <td className="text-right">{new Date(t.time).toLocaleTimeString(undefined, { hourCycle: 'h23' })}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
