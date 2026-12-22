import { useState } from 'react'
import { Link } from 'react-router'
import { ErrorMessage, TextField } from '../../components/form'
import { Pnl } from '../../components/table'
import { orderCost, parseUnits, toDecimal } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useBalance } from '../wallet/api'
import { LeverageControl } from './LeverageControl'
import { NO_TRIGGERS, StopLossWarning, TriggerFields } from './TriggerFields'
import { fits, liquidationPrice, profitAt, stopIsTooLate, type Plan } from './triggers'
import { useBook, usePlaceOrder, type Market, type NewOrder, type PlacedOrder, type Side } from './api'

interface Props {
  market: Market
  price: string
  onPrice: (price: string) => void
  onPlaced: (order: PlacedOrder) => void
}

export function OrderForm(props: Props) {
  const session = useSession()
  if (!session.data) {
    return (
      <section aria-label="New order" className="rounded-lg border border-line bg-panel p-4">
        <Link to="/login" className="text-accent underline">
          Log in
        </Link>{' '}
        to trade.
      </section>
    )
  }
  return <Form {...props} />
}

function Form({ market, price, onPrice, onPlaced }: Props) {
  const [type, setType] = useState<'limit' | 'market'>('limit')
  const [reduceOnly, setReduceOnly] = useState(false)
  const [quantity, setQuantity] = useState('')
  const [triggers, setTriggers] = useState(NO_TRIGGERS)
  const account = useBalance()
  const book = useBook(market.symbol)
  const { place, isPending, error } = usePlaceOrder((order) => {
    setQuantity('')
    setTriggers(NO_TRIGGERS)
    onPlaced(order)
  })
  const leverage = account.data?.leverage[market.symbol] ?? market.default_leverage

  const units = (text: string | undefined) => parseUnits(text ?? '0', market.price_decimals) ?? 0n
  const ticks = units(price)
  const lots = parseUnits(quantity, market.quantity_decimals)
  const [take, stop] = [triggers.take_profit, triggers.stop_loss].map((t) =>
    t ? parseUnits(t, market.price_decimals) : 0n,
  )
  const badTrigger = !reduceOnly && (take == null || stop == null)
  const badPrice = type === 'limit' && price !== '' && !ticks
  const problem =
    ((badPrice || badTrigger) && `Use a price with up to ${String(market.price_decimals)} decimals.`) ||
    (quantity && !lots && `Use a quantity with up to ${String(market.quantity_decimals)} decimals.`) ||
    null
  const ready = !badTrigger && lots && (type === 'market' || ticks)

  function cost(side: Side) {
    if (!lots || !ready) return null
    if (reduceOnly) return { margin: 0n, fee: null }
    // A market order can fill up to 1% away from the mark price.
    const mark = units(market.mark_price)
    const limit = type === 'limit' ? ticks : side === 'buy' ? (mark * 101n) / 100n : (mark * 99n + 99n) / 100n
    // A sell order can also fill at the best buy price, which needs more margin.
    const bestBid = units(book.data?.bids[0]?.[0])
    const worst = side === 'sell' && bestBid > limit ? bestBid : limit
    return orderCost(worst, lots, leverage, market.taker_fee)
  }

  /** What the triggers mean for an order on this side, or null without any. */
  function plan(side: Side): Plan | null {
    if (reduceOnly || (!take && !stop) || !ready) return null
    const entry = type === 'limit' ? ticks : units(market.mark_price)
    const position = side === 'buy' ? 'long' : 'short'
    const maintenance = parseUnits(market.maintenance_rate, 6) ?? 0n
    return {
      side: position,
      entry,
      now: entry,
      quantity: lots ?? 0n,
      take: take ?? 0n,
      stop: stop ?? 0n,
      liquidation: liquidationPrice(position, entry, leverage, maintenance),
    }
  }

  function submit(side: Side) {
    const order: NewOrder = { symbol: market.symbol, side, type, quantity: quantity.trim(), reduce_only: reduceOnly }
    if (!reduceOnly && triggers.take_profit) order.take_profit = triggers.take_profit.trim()
    if (!reduceOnly && triggers.stop_loss) order.stop_loss = triggers.stop_loss.trim()
    place(type === 'limit' ? { ...order, price: price.trim() } : order)
  }

  const button = (side: Side, label: string, color: string) => {
    const p = plan(side)
    return (
      <div className="flex-1">
        <button
          type="button"
          disabled={isPending || !ready || (p !== null && !fits(p))}
          className={`w-full rounded-md px-4 py-2 font-medium text-black disabled:cursor-not-allowed disabled:opacity-60 ${color}`}
          onClick={() => {
            submit(side)
          }}
        >
          {label}
        </button>
        <Cost label={label} cost={cost(side)} plan={p} priceDecimals={market.price_decimals} />
      </div>
    )
  }

  return (
    <section aria-label="New order" className="space-y-3 rounded-lg border border-line bg-panel p-4">
      <h2 className="sr-only">New order</h2>
      <fieldset className="flex gap-4">
        <legend className="sr-only">Order type</legend>
        {(['limit', 'market'] as const).map((t) => (
          <label key={t} className={type === t ? 'font-semibold' : 'text-muted'}>
            <input
              type="radio"
              name="type"
              className="mr-1 accent-accent"
              checked={type === t}
              onChange={() => {
                setType(t)
              }}
            />
            {t === 'limit' ? 'Limit' : 'Market'}
          </label>
        ))}
      </fieldset>
      <LeverageControl market={market} leverage={leverage} />
      <p className="text-sm text-muted">Available: {account.data ? formatUsdt(account.data.available) : '–'}</p>
      <ErrorMessage error={problem ?? error?.message} />
      {type === 'limit' ? (
        <TextField
          label="Price in USDT"
          inputMode="decimal"
          autoComplete="off"
          value={price}
          onChange={(e) => {
            onPrice(e.target.value)
          }}
        />
      ) : (
        <p className="text-sm text-muted">Fills now at the best prices, at most 1% away from the mark price.</p>
      )}
      <TextField
        label={`Quantity in ${market.symbol.replace('USDT-PERP', '')}`}
        inputMode="decimal"
        autoComplete="off"
        value={quantity}
        onChange={(e) => {
          setQuantity(e.target.value)
        }}
      />
      <label className="block text-sm">
        <input
          type="checkbox"
          className="mr-2 accent-accent"
          checked={reduceOnly}
          onChange={(e) => {
            setReduceOnly(e.target.checked)
          }}
        />
        Reduce only: never open or increase a position
      </label>
      {!reduceOnly && (
        <details className="rounded-md border border-line px-3 py-2 text-sm">
          <summary className="cursor-pointer">Take-profit and stop-loss</summary>
          <div className="mt-3 space-y-2">
            <TriggerFields value={triggers} onChange={setTriggers} />
            <p className="text-xs text-muted">
              They close the whole position when the mark price reaches them. The price you get isn't guaranteed.
            </p>
          </div>
        </details>
      )}
      <div className="flex gap-3">
        {button('buy', 'Buy / Long', 'bg-buy')}
        {button('sell', 'Sell / Short', 'bg-sell')}
      </div>
    </section>
  )
}

interface CostProps {
  label: string
  cost: { margin: bigint; fee: bigint | null } | null
  plan: Plan | null
  priceDecimals: number
}

function Cost({ label, cost, plan, priceDecimals }: CostProps) {
  return (
    <div role="group" aria-label={`Cost of ${label}`} className="mt-2 text-xs text-muted">
      <dl>
        <div className="flex justify-between">
          <dt>Margin</dt>
          <dd className="tabular-nums">{cost ? formatUsdt(toDecimal(cost.margin, 6)) : '–'}</dd>
        </div>
        <div className="flex justify-between">
          <dt>Fee, at most</dt>
          <dd className="tabular-nums">{cost?.fee == null ? '–' : formatUsdt(toDecimal(cost.fee, 6))}</dd>
        </div>
        {plan && fits(plan) && (
          <>
            <ProfitRow label="At take-profit" price={plan.take} plan={plan} />
            <ProfitRow label="At stop-loss" price={plan.stop} plan={plan} />
          </>
        )}
      </dl>
      {plan && !fits(plan) && (
        <p className="text-sell">These prices are on the wrong side for a {plan.side} position.</p>
      )}
      {plan && fits(plan) && (
        <StopLossWarning
          liquidation={stopIsTooLate(plan) ? formatDecimal(toDecimal(plan.liquidation, priceDecimals), 1) : null}
        />
      )}
    </div>
  )
}

function ProfitRow({ label, price, plan }: { label: string; price: bigint; plan: Plan }) {
  if (price === 0n) return null
  const value = toDecimal(profitAt(price, plan), 6)
  return (
    <div className="flex justify-between">
      <dt>{label}</dt>
      <dd className="tabular-nums">
        <Pnl value={value}>{formatUsdt(value)}</Pnl>
      </dd>
    </div>
  )
}
