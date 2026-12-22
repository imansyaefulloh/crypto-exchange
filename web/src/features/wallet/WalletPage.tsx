import { ErrorMessage } from '../../components/form'
import { PageTitle } from '../../components/PageTitle'
import { formatTime, formatUsdt } from '../../lib/format'
import { useBalance, useLedger } from './api'
import { DepositForm } from './DepositForm'

const REASONS: Record<string, string> = { deposit: 'Deposit', trade: 'Trade', liquidation: 'Liquidation' }

export function WalletPage() {
  const balance = useBalance()
  return (
    <div className="mx-auto mt-6 max-w-3xl space-y-6">
      <PageTitle>Wallet</PageTitle>
      <div className="grid gap-6 md:grid-cols-2">
        <section aria-label="Balance" className="rounded-lg border border-line bg-panel p-4">
          <ErrorMessage error={balance.error?.message} />
          <dl className="space-y-3">
            <Amount label="Available" value={balance.data?.available} />
            <Amount label="Reserved for orders" value={balance.data?.in_orders} />
            <Amount label="Margin in positions" value={balance.data?.in_positions} />
          </dl>
        </section>
        <section aria-label="Deposit" className="rounded-lg border border-line bg-panel p-4">
          <DepositForm />
        </section>
      </div>
      <History />
    </div>
  )
}

function Amount({ label, value }: { label: string; value: string | undefined }) {
  return (
    <div>
      <dt className="text-sm text-muted">{label}</dt>
      <dd className="text-lg tabular-nums">{value === undefined ? '–' : formatUsdt(value)}</dd>
    </div>
  )
}

function History() {
  const ledger = useLedger()
  const entries = ledger.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <section aria-label="History" className="rounded-lg border border-line bg-panel p-4">
      <h2 className="mb-3 font-semibold">History</h2>
      <ErrorMessage error={ledger.error?.message} />
      {ledger.isSuccess && entries.length === 0 && <p className="text-muted">No activity yet.</p>}
      {entries.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="text-left text-muted">
              <tr>
                <th className="pb-2 font-normal">Time</th>
                <th className="pb-2 font-normal">Type</th>
                <th className="pb-2 text-right font-normal">Amount</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((entry) => (
                <tr key={entry.id} className="border-t border-line">
                  <td className="py-2">{formatTime(entry.created_at)}</td>
                  <td className="py-2">{REASONS[entry.reason] ?? entry.reason}</td>
                  <td className="py-2 text-right tabular-nums">
                    {entry.amount.startsWith('-') ? '' : '+'}
                    {formatUsdt(entry.amount)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {ledger.hasNextPage && (
        <button
          type="button"
          className="mt-3 text-accent underline"
          disabled={ledger.isFetchingNextPage}
          onClick={() => void ledger.fetchNextPage()}
        >
          Show older
        </button>
      )}
    </section>
  )
}
