import { useState } from 'react'
import { Button, ErrorMessage } from '../../components/form'
import { Pnl } from '../../components/table'
import { parseUnits, toDecimal } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import type { Position } from '../wallet/api'
import { useSetTriggers, type Market } from './api'
import { StopLossWarning, TriggerFields } from './TriggerFields'
import { profitAt, stopIsTooLate, type Plan } from './triggers'

/** Changes the take-profit and stop-loss of an open position. */
export function TriggerForm({
  position: p,
  market,
  onDone,
}: {
  position: Position
  market: Market
  onDone: () => void
}) {
  const [value, setValue] = useState({ take_profit: p.take_profit ?? '', stop_loss: p.stop_loss ?? '' })
  const save = useSetTriggers(p.symbol)
  const ticks = (text: string | null) => (text ? parseUnits(text, market.price_decimals) : 0n)
  const [take, stop] = [ticks(value.take_profit), ticks(value.stop_loss)]
  const plan: Plan = {
    side: p.side,
    entry: ticks(p.entry_price) ?? 0n,
    now: ticks(p.mark_price) ?? 0n,
    quantity: parseUnits(p.quantity, market.quantity_decimals) ?? 0n,
    take: take ?? 0n,
    stop: stop ?? 0n,
    liquidation: ticks(p.liquidation_price) ?? 0n,
  }
  const send = (triggers: typeof value | null) => {
    save.mutate(triggers, { onSuccess: onDone })
  }

  return (
    <form
      noValidate
      aria-label={`Take-profit and stop-loss for ${p.symbol}`}
      className="mt-4 max-w-md space-y-3 border-t border-line pt-4"
      onSubmit={(event) => {
        event.preventDefault()
        send({ take_profit: value.take_profit.trim(), stop_loss: value.stop_loss.trim() })
      }}
    >
      <p>
        When the mark price reaches one of these prices, the exchange closes your whole {p.side} position in {p.symbol}{' '}
        at the best available price.
      </p>
      <ErrorMessage
        error={
          take === null || stop === null
            ? `Use prices with up to ${String(market.price_decimals)} decimals.`
            : save.error?.message
        }
      />
      <TriggerFields value={value} onChange={setValue} />
      <Profit label="At take-profit" price={plan.take} plan={plan} />
      <Profit label="At stop-loss" price={plan.stop} plan={plan} />
      <StopLossWarning
        liquidation={stopIsTooLate(plan) && p.liquidation_price ? formatDecimal(p.liquidation_price, 1) : null}
      />
      <div className="flex items-center gap-4">
        <Button busy={save.isPending} disabled={take === null || stop === null}>
          Save
        </Button>
        {(p.take_profit ?? p.stop_loss) && (
          <button
            type="button"
            className="text-accent underline"
            disabled={save.isPending}
            onClick={() => {
              send(null)
            }}
          >
            Remove both
          </button>
        )}
        <button type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  )
}

function Profit({ label, price, plan }: { label: string; price: bigint; plan: Plan }) {
  if (price === 0n) return null
  const value = toDecimal(profitAt(price, plan), 6)
  return (
    <p className="flex justify-between">
      <span className="text-muted">{label}, before fees</span>
      <Pnl value={value}>{formatUsdt(value)}</Pnl>
    </p>
  )
}
