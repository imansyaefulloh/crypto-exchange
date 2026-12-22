import { ErrorMessage } from '../../components/form'
import { formatDecimal, formatTime } from '../../lib/format'
import { useCancelAll, useCancelOrder, useOpenOrders, type Market, type Order, type PlacedOrder } from './api'

type Row = Pick<Order, 'id' | 'side' | 'price' | 'quantity' | 'filled' | 'status' | 'reason' | 'reduce_only' | 'created_at'>

/** The exchange itself sent this order, so the user can't cancel it. */
const isLiquidation = (o: Pick<Order, 'reason'>) => o.reason === 'liquidation'

const STATUS: Partial<Record<Order['status'], string>> = {
  pending: 'Pending',
  open: 'Open',
  partially_filled: 'Partly filled',
}

export function OpenOrders({ market, pending }: { market: Market; pending: PlacedOrder | null }) {
  const orders = useOpenOrders(market.symbol)
  const cancel = useCancelOrder()
  const cancelAll = useCancelAll(market.symbol)

  const open = orders.orders
  const rows: Row[] =
    pending && !open.some((o) => o.id === pending.id)
      ? [{ ...pending, price: pending.price ?? '', filled: '0', status: 'pending', reason: '', created_at: '' }, ...open]
      : open

  return (
    <section aria-label="Open orders" className="rounded-lg border border-line bg-panel p-4 text-sm">
      <div className="mb-2 flex items-center justify-between">
        <h2 className="font-semibold">Open orders</h2>
        {open.some((o) => o.reason !== 'liquidation') && (
          <button
            type="button"
            className="text-accent underline"
            disabled={cancelAll.isPending}
            onClick={() => {
              cancelAll.mutate()
            }}
          >
            Cancel all
          </button>
        )}
      </div>
      <ErrorMessage error={(orders.error ?? cancel.error ?? cancelAll.error)?.message} />
      {orders.isSuccess && rows.length === 0 && <p className="text-muted">You have no open orders.</p>}
      {rows.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full whitespace-nowrap">
            <thead className="text-left text-muted">
              <tr>
                {['Time', 'Side', 'Price', 'Quantity', 'Filled', 'Status', ''].map((title) => (
                  <th key={title} className="pr-4 pb-1 font-normal">
                    {title}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((o) => (
                <tr key={o.id} className="border-t border-line tabular-nums">
                  <td className="py-2 pr-4">{o.created_at ? formatTime(o.created_at) : '–'}</td>
                  <td className={`pr-4 ${o.side === 'buy' ? 'text-buy' : 'text-sell'}`}>{o.side === 'buy' ? 'Buy' : 'Sell'}</td>
                  <td className="pr-4">{o.price && !isLiquidation(o) ? formatDecimal(o.price, market.price_decimals) : 'Market'}</td>
                  <td className="pr-4">{formatDecimal(o.quantity, market.quantity_decimals)}</td>
                  <td className="pr-4">{formatDecimal(o.filled, market.quantity_decimals)}</td>
                  <td className="pr-4">{STATUS[o.status] ?? o.status}
                    {o.reduce_only && <span className="text-muted"> · {isLiquidation(o) ? 'Liquidation' : 'Reduce only'}</span>}</td>
                  <td className="text-right">
                    {o.status !== 'pending' && !isLiquidation(o) && (
                      <button
                        type="button"
                        className="text-accent underline"
                        disabled={cancel.isPending}
                        onClick={() => {
                          cancel.mutate(o.id)
                        }}
                      >
                        Cancel
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
