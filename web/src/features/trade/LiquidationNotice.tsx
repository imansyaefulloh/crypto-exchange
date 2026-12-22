import { skipToken, useQuery, useQueryClient } from '@tanstack/react-query'
import { formatDecimal, formatUsdt } from '../../lib/format'
import type { Liquidation } from '../history/api'

const KEY = ['liquidation', 'latest']

/** The latest liquidation that happened while this page was open. */
export function LiquidationNotice() {
  const queryClient = useQueryClient()
  // Live messages put it here; there is nothing to load.
  const { data: l } = useQuery<Liquidation | null>({ queryKey: KEY, queryFn: skipToken, staleTime: Infinity })
  if (!l) return null
  return (
    <div role="alert" className="mx-auto mt-4 max-w-3xl rounded-md border border-sell bg-panel p-4 text-sm">
      {l.finished ? <Finished liquidation={l} /> : <p>Your {l.side} position in {l.symbol} is being liquidated…</p>}
      {l.finished && (
        <button
          type="button"
          className="mt-3 text-accent underline"
          onClick={() => {
            queryClient.setQueryData(KEY, null)
          }}
        >
          Close this notice
        </button>
      )}
    </div>
  )
}

function Finished({ liquidation: l }: { liquidation: Liquidation }) {
  return (
    <>
      <p className="font-semibold">
        Your {l.side} position of {formatDecimal(l.quantity, 0)} in {l.symbol} was liquidated
      </p>
      <p className="mt-1">
        The mark price reached {formatDecimal(l.mark_price, 1)}, so your margin could no longer cover the risk. The exchange closed the
        position at {l.close_price && formatDecimal(l.close_price, 1)} on average.
      </p>
      <dl className="mt-2 flex flex-wrap gap-6">
        <Amount label="Margin" value={l.margin} />
        <Amount label="Loss" value={l.realized_pnl} />
        <Amount label="Liquidation fee" value={l.fee} />
        <Amount label="Back in your wallet" value={l.returned} />
      </dl>
    </>
  )
}

function Amount({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="tabular-nums">{formatUsdt(value)}</dd>
    </div>
  )
}
