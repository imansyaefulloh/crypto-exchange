import { useState, type ReactNode } from 'react'
import { Dialog } from '../../components/Dialog'
import { Button } from '../../components/form'
import { parseUnits, toDecimal } from '../../lib/decimal'
import { formatUsdt } from '../../lib/format'
import type { Market } from './api'
import { percent, whoPays } from './funding'

/** A button that explains funding in a popup, so the page behind it stays as it is. */
export function FundingInfo({ market, countdown }: { market: Market; countdown: ReactNode }) {
  const [open, setOpen] = useState(false)
  const close = () => {
    setOpen(false)
  }
  const rate = market.funding_rate
  const payer = rate.startsWith('-') ? 'short' : 'long'
  // The rate has six decimals, so for 1,000 USDT its units are thousandths.
  const example = parseUnits(rate.replace('-', ''), 6) ?? 0n

  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        className="text-muted underline decoration-dotted underline-offset-4 hover:text-slate-100"
        onClick={() => {
          setOpen(true)
        }}
      >
        What is funding?
      </button>
      {open && (
        <Dialog title="What is funding?" onClose={close}>
          <dl className="grid grid-cols-2 gap-3">
            <Fact label="Expected funding" note={whoPays(rate)}>
              {percent(rate)}
            </Fact>
            <Fact label="Next funding in">{countdown}</Fact>
          </dl>
          <div className="space-y-3 leading-relaxed">
            <p>
              Funding is a payment between traders. It keeps the price here close to the index price. The exchange
              charges no fee for it.
            </p>
            <ul className="list-disc space-y-1 pl-5">
              <li>When the price here is above the index, longs usually pay shorts.</li>
              <li>When it is below the index, shorts pay longs.</li>
            </ul>
            <p>Only positions that are open at that moment pay or receive it.</p>
            <p className="rounded-md bg-line p-3">
              At this rate,{' '}
              {example === 0n
                ? 'nobody pays anything.'
                : `a ${payer} position worth 1,000 USDT pays about ${formatUsdt(toDecimal(example, 3))}.`}
            </p>
            <p className="text-xs text-muted">The payment changes the margin of your position, and with it the liquidation price.</p>
          </div>
          <Button type="button" data-autofocus className="w-full" onClick={close}>
            Got it
          </Button>
        </Dialog>
      )}
    </>
  )
}

function Fact({ label, note, children }: { label: string; note?: string; children: ReactNode }) {
  return (
    <div className="rounded-md bg-surface p-3">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="text-base font-semibold tabular-nums">{children}</dd>
      {note && <dd className="text-xs text-muted">{note}</dd>}
    </div>
  )
}
