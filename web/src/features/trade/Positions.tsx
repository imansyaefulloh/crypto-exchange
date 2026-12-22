import { useState } from 'react'
import { ErrorMessage } from '../../components/form'
import { Pnl, Table } from '../../components/table'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'
import { useMarkets, usePlaceOrder, type PlacedOrder } from './api'
import { marginRatio } from './risk'
import { TriggerForm } from './TriggerForm'

export function Positions({ onPlaced }: { onPlaced: (order: PlacedOrder) => void }) {
  const { place, isPending, error } = usePlaceOrder(onPlaced)
  const account = useBalance()
  const markets = useMarkets()
  const positions = account.data?.positions ?? []
  const [editing, setEditing] = useState<string | null>(null)
  const edited = positions.find((p) => p.symbol === editing && !p.closing)
  const editedMarket = markets.data?.find((m) => m.symbol === editing)
  return (
    <section aria-label="Positions" className="rounded-lg border border-line bg-panel p-4 text-sm">
      <h2 className="mb-2 font-semibold">Positions</h2>
      <ErrorMessage error={(account.error ?? error)?.message} />
      {account.isSuccess && positions.length === 0 && <p className="text-muted">You have no open positions.</p>}
      {positions.length > 0 && (
        <Table
          columns={[
            'Market',
            'Side',
            'Quantity',
            'Entry price',
            'Mark price',
            'Liquidation price',
            'Margin',
            'Margin ratio',
            'Unrealized PnL',
            'Take-profit / stop-loss',
            '',
          ]}
        >
          {positions.map((p) => (
            <tr key={p.symbol}>
              <td>{p.symbol}</td>
              <td className={p.side === 'long' ? 'text-buy' : 'text-sell'}>
                {p.side === 'long' ? 'Long' : 'Short'} {p.leverage}x
              </td>
              <td>{formatDecimal(p.quantity, 0)}</td>
              <td>{formatDecimal(p.entry_price, 1)}</td>
              <td>{formatDecimal(p.mark_price, 1)}</td>
              <td>{p.liquidation_price ? formatDecimal(p.liquidation_price, 1) : 'None'}</td>
              <td>{formatUsdt(p.margin)}</td>
              <td>
                <Risk
                  ratio={marginRatio(p, markets.data?.find((m) => m.symbol === p.symbol)?.maintenance_rate ?? '0')}
                />
              </td>
              <td>
                <Pnl value={p.unrealized_pnl}>{formatUsdt(p.unrealized_pnl)}</Pnl>
              </td>
              <td>
                {p.take_profit || p.stop_loss
                  ? `${p.take_profit ? formatDecimal(p.take_profit, 1) : '–'} / ${p.stop_loss ? formatDecimal(p.stop_loss, 1) : '–'}`
                  : 'None'}
                {!p.closing && (
                  <button
                    type="button"
                    className="ml-2 text-accent underline"
                    aria-label={`Set take-profit and stop-loss for ${p.symbol}`}
                    onClick={() => {
                      setEditing(p.symbol)
                    }}
                  >
                    Set
                  </button>
                )}
              </td>
              <td className="text-right">
                {p.closing ? (
                  <span className="text-muted">Closing…</span>
                ) : (
                  <button
                    type="button"
                    className="text-accent underline"
                    aria-label={`Close ${p.symbol}`}
                    disabled={isPending}
                    onClick={() => {
                      const side = p.side === 'long' ? 'sell' : 'buy'
                      place({ symbol: p.symbol, side, type: 'market', quantity: p.quantity, reduce_only: true })
                    }}
                  >
                    Close
                  </button>
                )}
              </td>
            </tr>
          ))}
        </Table>
      )}
      {edited && editedMarket && (
        <TriggerForm
          key={edited.symbol + edited.side}
          position={edited}
          market={editedMarket}
          onDone={() => {
            setEditing(null)
          }}
        />
      )}
    </section>
  )
}

/** At 100%, the position is liquidated. */
function Risk({ ratio }: { ratio: number }) {
  const danger = ratio >= 50
  return (
    <span className={danger ? 'font-semibold text-sell' : ''}>
      {Math.floor(ratio)}%{danger && ' · Close to liquidation'}
    </span>
  )
}
