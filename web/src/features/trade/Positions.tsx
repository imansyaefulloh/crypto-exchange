import { ErrorMessage } from '../../components/form'
import { Pnl, Table } from '../../components/table'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'

export function Positions() {
  const account = useBalance()
  const positions = account.data?.positions ?? []
  return (
    <section aria-label="Positions" className="rounded-lg border border-line bg-panel p-4 text-sm">
      <h2 className="mb-2 font-semibold">Positions</h2>
      <ErrorMessage error={account.error?.message} />
      {account.isSuccess && positions.length === 0 && <p className="text-muted">You have no open positions.</p>}
      {positions.length > 0 && (
        <Table columns={['Market', 'Side', 'Quantity', 'Entry price', 'Mark price', 'Liquidation price', 'Margin', 'Unrealized PnL']}>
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
                <Pnl value={p.unrealized_pnl}>{formatUsdt(p.unrealized_pnl)}</Pnl>
              </td>
            </tr>
          ))}
        </Table>
      )}
    </section>
  )
}
