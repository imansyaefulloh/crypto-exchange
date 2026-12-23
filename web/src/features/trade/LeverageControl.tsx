import { useState } from 'react'
import { Button, ErrorMessage } from '../../components/form'
import { Dialog } from '../../components/Dialog'
import { Slider } from '../../components/Slider'
import { parseUnits, toDecimal } from '../../lib/decimal'
import { formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'
import { useOpenOrders, useSetLeverage, type Market } from './api'
import { largestValue, liquidationDistance } from './risk'

/** Shows the leverage. A click opens a popup to change it. */
export function LeverageControl({ market, leverage }: { market: Market; leverage: number }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        aria-label={`Leverage ${String(leverage)}x`}
        className="rounded bg-line px-3 py-1 text-xs font-semibold hover:bg-slate-600"
        onClick={() => {
          setOpen(true)
        }}
      >
        {leverage}x
      </button>
      {open && (
        <LeverageDialog
          market={market}
          leverage={leverage}
          onClose={() => {
            setOpen(false)
          }}
        />
      )}
    </>
  )
}

function LeverageDialog({ market, leverage, onClose }: { market: Market; leverage: number; onClose: () => void }) {
  const [text, setText] = useState(String(leverage))
  const change = useSetLeverage(market.symbol)
  const account = useBalance().data
  const openOrders = useOpenOrders(market.symbol).orders.length
  const max = market.max_leverage
  const typed = /^\d+$/.test(text) ? Number(text) : 0
  const value = typed >= 1 && typed <= max ? typed : null
  // The engine refuses a change while the old leverage is in use.
  const inUse = openOrders > 0 || account?.positions.some((p) => p.symbol === market.symbol)
  const fifth = max / 5
  const step = (by: number) => {
    setText(String(Math.min(max, Math.max(1, typed + by))))
  }

  return (
    <Dialog title="Adjust leverage" onClose={onClose}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          if (value !== null) change.mutate(value, { onSuccess: onClose })
        }}
      >
        <div className="flex items-center rounded-lg bg-line px-2 focus-within:outline-2 focus-within:outline-accent">
          <StepButton label="Less leverage" sign="−" disabled={typed <= 1} onClick={() => { step(-1) }} />
          <div className="flex flex-1 items-baseline justify-center text-xl font-semibold tabular-nums">
            <input
              aria-label="Leverage in x"
              inputMode="numeric"
              autoComplete="off"
              className="w-10 bg-transparent py-2.5 text-right outline-none"
              value={text}
              onChange={(e) => {
                setText(e.target.value)
              }}
            />
            <span aria-hidden="true">x</span>
          </div>
          <StepButton label="More leverage" sign="+" disabled={typed >= max} onClick={() => { step(1) }} />
        </div>
        <Slider
          data-autofocus
          aria-label="Leverage"
          min={1}
          max={max}
          marks={[1, fifth, 2 * fifth, 3 * fifth, 4 * fifth, max].map(Math.round)}
          unit="x"
          numbered
          value={value ?? Math.min(max, Math.max(1, typed))}
          onChange={(v) => {
            setText(String(v))
          }}
        />
        <dl className="space-y-2 text-xs">
          <div className="flex justify-between gap-2">
            <dt className="text-muted">Largest position with your money</dt>
            <dd className="font-medium tabular-nums">
              {value && account
                ? formatUsdt(toDecimal(largestValue(parseUnits(account.available, 6) ?? 0n, value, market.taker_fee) / 10_000n, 2))
                : '–'}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted">Price move that liquidates it, about</dt>
            <dd className={`font-medium tabular-nums ${value && value > 20 ? 'text-sell' : ''}`}>
              {value ? `${liquidationDistance(value, market.maintenance_rate)}%` : '–'}
            </dd>
          </div>
        </dl>
        {inUse ? (
          <p className="rounded-md bg-line p-3 text-xs">
            Close your position and cancel your orders in {market.symbol} first. They depend on the current leverage.
          </p>
        ) : (
          <p className="text-xs text-muted">
            More leverage needs less margin, but a smaller price move takes all of it. This applies only to {market.symbol}.
          </p>
        )}
        <ErrorMessage error={value === null && text ? `Choose a whole number from 1 to ${String(max)}.` : change.error?.message} />
        <div className="grid grid-cols-2 gap-3">
          <button type="button" className="rounded-md bg-line px-4 py-2 font-medium" onClick={onClose}>
            Cancel
          </button>
          <Button busy={change.isPending} disabled={value === null || value === leverage || inUse}>
            Confirm
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

function StepButton({ label, sign, disabled, onClick }: { label: string; sign: string; disabled: boolean; onClick: () => void }) {
  return (
    <button type="button" aria-label={label} disabled={disabled} className="size-9 text-xl disabled:opacity-40" onClick={onClick}>
      {sign}
    </button>
  )
}
