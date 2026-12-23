import { useState } from 'react'
import { Link } from 'react-router'
import { ErrorMessage, InlineField } from '../../components/form'
import { Pnl } from '../../components/table'
import { orderCost, parseUnits, toDecimal } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useBalance } from '../wallet/api'
import { affordable } from './risk'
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
      <section aria-label="New order" className="rounded bg-panel p-4 text-sm">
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
  // Where the slider is. Typing a quantity moves it back to the start.
  const [share, setShare] = useState(0)
  const [triggers, setTriggers] = useState(NO_TRIGGERS)
  const account = useBalance()
  const book = useBook(market.symbol)
  const { place, isPending, error } = usePlaceOrder((order) => {
    setQuantity('')
    setShare(0)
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

  /** The worst price at which an order can fill. */
  function worstPrice(side: Side) {
    // A market order can fill up to 1% away from the mark price.
    const mark = units(market.mark_price)
    const limit = type === 'limit' ? ticks : side === 'buy' ? (mark * 101n) / 100n : (mark * 99n + 99n) / 100n
    // A sell order can also fill at the best buy price, which needs more margin.
    const bestBid = units(book.data?.bids[0]?.[0])
    return side === 'sell' && bestBid > limit ? bestBid : limit
  }

  function cost(side: Side) {
    if (!lots || !ready) return null
    if (reduceOnly) return { margin: 0n, fee: null }
    return orderCost(worstPrice(side), lots, leverage, market.taker_fee)
  }

  /** Fills in a quantity that costs this part of the available money, on either side. */
  function choose(percent: number) {
    const [buy, sell] = [worstPrice('buy'), worstPrice('sell')]
    const money = ((parseUnits(account.data?.available ?? '0', 6) ?? 0n) * BigInt(percent)) / 100n
    // The mark price moves until a market order arrives, so we keep a little.
    const safe = type === 'market' ? (money * 995n) / 1000n : money
    const most = affordable(safe, buy > sell ? buy : sell, leverage, market.taker_fee)
    const max = parseUnits(market.max_quantity, market.quantity_decimals) ?? 0n
    const chosen = most < max ? most : max
    setShare(percent)
    setQuantity(chosen > 0n ? toDecimal(chosen, market.quantity_decimals) : '')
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

  /** Null when we can't know it: together with an open position, it depends on both. */
  function liquidation(side: Side): bigint | null {
    if (!lots || !ready || reduceOnly || account.data?.positions.some((p) => p.symbol === market.symbol)) return null
    const entry = type === 'limit' ? ticks : units(market.mark_price)
    return liquidationPrice(side === 'buy' ? 'long' : 'short', entry, leverage, parseUnits(market.maintenance_rate, 6) ?? 0n)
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
          className={`w-full rounded px-4 py-2 font-semibold text-black disabled:cursor-not-allowed disabled:opacity-60 ${color}`}
          onClick={() => {
            submit(side)
          }}
        >
          {label}
        </button>
        <Cost label={label} cost={cost(side)} liquidation={liquidation(side)} plan={p} priceDecimals={market.price_decimals} />
      </div>
    )
  }

  return (
    <section aria-label="New order" className="space-y-3 rounded bg-panel p-4 text-sm">
      <h2 className="sr-only">New order</h2>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <fieldset className="flex gap-5">
          <legend className="sr-only">Order type</legend>
          {(['limit', 'market'] as const).map((t) => (
            <label
              key={t}
              className={`relative border-b-2 py-1 outline-offset-2 outline-accent has-focus-visible:outline-2 ${type === t ? 'border-accent font-semibold' : 'border-transparent text-muted'}`}
            >
              {/* It covers the word invisibly, so a click and the arrow keys work as usual. */}
              <input
                type="radio"
                name="type"
                className="absolute inset-0 cursor-pointer opacity-0"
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
      </div>
      <p className="text-xs text-muted">Available: {account.data ? formatUsdt(account.data.available) : '–'}</p>
      <ErrorMessage error={problem ?? error?.message} />
      {type === 'limit' ? (
        <InlineField
          label="Price in USDT"
          value={price}
          onChange={(e) => {
            onPrice(e.target.value)
          }}
        />
      ) : (
        <p className="text-xs text-muted">Fills now at the best prices, at most 1% away from the mark price.</p>
      )}
      <InlineField
        label={`Quantity in ${market.symbol.replace('USDT-PERP', '')}`}
        value={quantity}
        onChange={(e) => {
          setQuantity(e.target.value)
          setShare(0)
        }}
      />
      {!reduceOnly && (
        <div className="flex items-center gap-3 text-xs text-muted">
          <input
            type="range"
            aria-label="Part of your available money"
            aria-valuetext={`${String(share)}%`}
            min={0}
            max={100}
            step={5}
            value={share}
            disabled={!account.data || (type === 'limit' && !ticks)}
            className="h-6 flex-1 accent-accent disabled:opacity-40"
            onChange={(e) => {
              choose(Number(e.target.value))
            }}
          />
          <span className="w-9 text-right tabular-nums">{share}%</span>
        </div>
      )}
      <label className="block text-xs">
        <input
          type="checkbox"
          className="mr-2 align-middle accent-accent"
          checked={reduceOnly}
          onChange={(e) => {
            setReduceOnly(e.target.checked)
            setShare(0)
          }}
        />
        Reduce only: never open or increase a position
      </label>
      {!reduceOnly && (
        <details className="text-xs">
          <summary className="cursor-pointer leading-6">Take-profit and stop-loss</summary>
          <div className="mt-2 space-y-2">
            <TriggerFields value={triggers} onChange={setTriggers} />
            <p className="text-muted">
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
  /** Zero means that no price can liquidate the position. */
  liquidation: bigint | null
  plan: Plan | null
  priceDecimals: number
}

/** Shows millionths of a USDT with two decimals, never less than the real cost. */
const roundedUp = (value: bigint) => formatUsdt(toDecimal((value + 9_999n) / 10_000n, 2))

function Cost({ label, cost, liquidation, plan, priceDecimals }: CostProps) {
  return (
    <div role="group" aria-label={`Cost of ${label}`} className="mt-2 text-xs text-muted">
      <dl>
        <div className="flex flex-wrap justify-between gap-x-2">
          <dt>Margin</dt>
          <dd className="tabular-nums">{cost ? roundedUp(cost.margin) : '–'}</dd>
        </div>
        <div className="flex flex-wrap justify-between gap-x-2">
          <dt>Fee, at most</dt>
          <dd className="tabular-nums">{cost?.fee == null ? '–' : roundedUp(cost.fee)}</dd>
        </div>
        <div className="flex flex-wrap justify-between gap-x-2">
          <dt>Liquidation price</dt>
          <dd className="tabular-nums">
            {liquidation === null ? '–' : liquidation === 0n ? 'None' : formatDecimal(toDecimal(liquidation, priceDecimals), priceDecimals)}
          </dd>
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
    <div className="flex flex-wrap justify-between gap-x-2">
      <dt>{label}</dt>
      <dd className="tabular-nums">
        <Pnl value={value}>{formatUsdt(value)}</Pnl>
      </dd>
    </div>
  )
}
