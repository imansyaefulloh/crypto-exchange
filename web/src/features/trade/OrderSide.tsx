import { useState, type ReactNode } from 'react'
import { ErrorMessage, InlineField } from '../../components/form'
import { Slider } from '../../components/Slider'
import { Pnl } from '../../components/table'
import { orderCost, parseUnits, toDecimal } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'
import { affordable } from './risk'
import { NO_TRIGGERS, StopLossWarning } from './TriggerFields'
import { fits, liquidationPrice, profitAt, stopIsTooLate, type Plan } from './triggers'
import { useBook, usePlaceOrder, type Market, type NewOrder, type PlacedOrder, type Side } from './api'

interface Props {
  side: Side
  market: Market
  type: NewOrder['type']
  reduceOnly: boolean
  leverage: number
  price: string
  onPrice: (price: string) => void
  onPlaced: (order: PlacedOrder) => void
}

const LABELS = { buy: 'Buy / Long', sell: 'Sell / Short' }

/** One half of the order form. Each side has its own size and prices. */
export function OrderSide({ side, market, type, reduceOnly, leverage, price, onPrice, onPlaced }: Props) {
  const [quantity, setQuantity] = useState('')
  // Where the slider is. Typing a size moves it back to the start.
  const [share, setShare] = useState(0)
  const [wantsTriggers, setWantsTriggers] = useState(false)
  const [triggers, setTriggers] = useState(NO_TRIGGERS)
  const account = useBalance().data
  const book = useBook(market.symbol).data
  const { place, isPending, error } = usePlaceOrder((order) => {
    setQuantity('')
    setShare(0)
    setTriggers(NO_TRIGGERS)
    onPlaced(order)
  })
  const label = LABELS[side]
  const coin = market.symbol.replace('USDT-PERP', '')
  const position = account?.positions.find((p) => p.symbol === market.symbol)

  const units = (text: string | undefined) => parseUnits(text ?? '0', market.price_decimals) ?? 0n
  const ticks = units(price)
  const mark = units(market.mark_price)
  const lots = parseUnits(quantity, market.quantity_decimals)
  const hasTriggers = wantsTriggers && !reduceOnly
  const [take, stop] = [triggers.take_profit, triggers.stop_loss].map((t) =>
    hasTriggers && t ? parseUnits(t, market.price_decimals) : 0n,
  )
  const badTrigger = take == null || stop == null
  const badPrice = type === 'limit' && price !== '' && !ticks
  const problem =
    ((badPrice || badTrigger) && `Use a price with up to ${String(market.price_decimals)} decimals.`) ||
    (quantity && !lots && `Use a size with up to ${String(market.quantity_decimals)} decimals.`) ||
    null
  const ready = !badTrigger && lots && (type === 'market' || ticks)

  // The worst price at which the order can fill. A market order can fill up to
  // 1% away from the mark price.
  const limit = type === 'limit' ? ticks : side === 'buy' ? (mark * 101n) / 100n : (mark * 99n + 99n) / 100n
  // A sell order can also fill at the best buy price, which needs more margin.
  const bestBid = units(book?.bids[0]?.[0])
  const worst = side === 'sell' && bestBid > limit ? bestBid : limit

  /** The largest size, in the smallest steps. Null when we can't know it yet. */
  function largest(): bigint | null {
    if (!account) return null
    // Only an order against the position can reduce it.
    if (reduceOnly) {
      const against = position?.side === (side === 'buy' ? 'short' : 'long')
      return against ? (parseUnits(position.quantity, market.quantity_decimals) ?? 0n) : 0n
    }
    if (worst === 0n) return null
    const money = parseUnits(account.available, 6) ?? 0n
    // The mark price moves until a market order arrives, so we keep a little.
    const safe = type === 'market' ? (money * 995n) / 1000n : money
    const most = affordable(safe, worst, leverage, market.taker_fee)
    const allowed = parseUnits(market.max_quantity, market.quantity_decimals) ?? 0n
    return most < allowed ? most : allowed
  }
  const max = largest()

  /** Fills in a size that is this part of the maximum. */
  function choose(percent: number) {
    const chosen = ((max ?? 0n) * BigInt(percent)) / 100n
    setShare(percent)
    setQuantity(chosen > 0n ? toDecimal(chosen, market.quantity_decimals) : '')
  }

  const entry = type === 'limit' ? ticks : mark
  const direction = side === 'buy' ? 'long' : 'short'
  const liquidation = liquidationPrice(direction, entry, leverage, parseUnits(market.maintenance_rate, 6) ?? 0n)
  // What the triggers mean for this order.
  const plan: Plan | null =
    (take || stop) && ready
      ? { side: direction, entry, now: entry, quantity: lots, take: take ?? 0n, stop: stop ?? 0n, liquidation }
      : null
  const cost = ready && !reduceOnly ? orderCost(worst, lots, leverage, market.taker_fee) : { margin: 0n, fee: 0n }
  const wrongSide = plan !== null && !fits(plan)

  function submit() {
    const order: NewOrder = { symbol: market.symbol, side, type, quantity: quantity.trim(), reduce_only: reduceOnly }
    if (hasTriggers && triggers.take_profit) order.take_profit = triggers.take_profit.trim()
    if (hasTriggers && triggers.stop_loss) order.stop_loss = triggers.stop_loss.trim()
    place(type === 'limit' ? { ...order, price: price.trim() } : order)
  }

  const best = (side === 'buy' ? book?.bids : book?.asks)?.[0]?.[0]
  const priceText = (value: bigint) => formatDecimal(toDecimal(value, market.price_decimals), market.price_decimals)
  const triggerField = (name: keyof typeof triggers, text: string, fullName: string) => (
    <InlineField
      small
      label={text}
      aria-label={fullName}
      value={triggers[name]}
      onChange={(e) => {
        setTriggers({ ...triggers, [name]: e.target.value })
      }}
    />
  )

  return (
    <div role="group" aria-label={side === 'buy' ? 'Buy order' : 'Sell order'} className="space-y-2 xl:space-y-1.5 roomy:space-y-2">
      {type === 'limit' && (
        <div className="flex gap-2">
          <div className="min-w-0 flex-1">
            <InlineField
              label="Price"
              unit="USDT"
              aria-label="Price in USDT"
              value={price}
              onChange={(e) => {
                onPrice(e.target.value)
              }}
            />
          </div>
          <button
            type="button"
            title="Best price on this side of the book"
            aria-label={`BBO, use the best ${side} price`}
            disabled={!best}
            className="rounded bg-line px-3 text-xs font-semibold hover:bg-slate-600 disabled:opacity-40"
            onClick={() => {
              if (best) onPrice(best)
            }}
          >
            BBO
          </button>
        </div>
      )}
      <InlineField
        label="Size"
        unit={coin}
        aria-label={`Size in ${coin}`}
        value={quantity}
        onChange={(e) => {
          setQuantity(e.target.value)
          setShare(0)
        }}
      />
      <Slider
        aria-label="Part of the maximum size"
        min={0}
        max={100}
        step={5}
        marks={[0, 25, 50, 75, 100]}
        unit="%"
        value={share}
        disabled={!max}
        onChange={choose}
      />
      {type === 'market' && <p className="text-xs text-muted">Slippage: at most 1% from the mark price</p>}
      {/* The fields appear next to the box, so nothing below them moves. */}
      <div className="flex min-h-6.5 items-center gap-2">
        <label
          title="Take-profit and stop-loss: they close the whole position when the mark price gets there."
          className={`flex min-h-6 shrink-0 items-center text-xs ${reduceOnly ? 'text-muted' : ''}`}
        >
          <input
            type="checkbox"
            className="mr-2 size-4 accent-accent disabled:opacity-40"
            checked={hasTriggers}
            disabled={reduceOnly}
            onChange={(e) => {
              setWantsTriggers(e.target.checked)
            }}
          />
          TP/SL
        </label>
        {hasTriggers && (
          <>
            {triggerField('take_profit', 'TP', 'Take-profit price')}
            {triggerField('stop_loss', 'SL', 'Stop-loss price')}
          </>
        )}
      </div>
      {/* Warnings come before the button. Below it, a low window could hide them. */}
      <div className="text-xs empty:hidden">
        {wrongSide && <p className="text-sell">These prices are on the wrong side for a {direction} position.</p>}
        {plan && !wrongSide && <StopLossWarning liquidation={stopIsTooLate(plan) ? priceText(liquidation) : null} />}
      </div>
      <ErrorMessage error={problem ?? error?.message} />
      <button
        type="button"
        disabled={isPending || !ready || wrongSide}
        className={`w-full rounded-md px-4 py-2.5 font-semibold text-black xl:py-1.5 roomy:py-2 disabled:cursor-not-allowed disabled:opacity-60 ${side === 'buy' ? 'bg-buy' : 'bg-sell'}`}
        onClick={submit}
      >
        {label}
      </button>
      <div role="group" aria-label={`Cost of ${label}`} className="text-xs">
        <dl className="grid gap-1 roomy:gap-y-1.5 xl:grid-cols-[auto_auto] xl:justify-between xl:gap-x-3">
          {/* Together with an open position, the liquidation price depends on both. */}
          <Row label="Liq. price">
            {!ready || reduceOnly || position ? '–' : liquidation === 0n ? 'None' : priceText(liquidation)}
          </Row>
          <Row label="Cost">{roundedUp(cost.margin + cost.fee)}</Row>
          {/* A reduce-only order pays its fee from the position. */}
          {!reduceOnly && <Row label="Fees up to">{roundedUp(cost.fee)}</Row>}
          <Row label="Max">{max === null ? '–' : `${formatDecimal(toDecimal(max, market.quantity_decimals), 0)} ${coin}`}</Row>
          {plan && !wrongSide && (
            <>
              <ProfitRow label="At TP" price={plan.take} plan={plan} />
              <ProfitRow label="At SL" price={plan.stop} plan={plan} />
            </>
          )}
        </dl>
      </div>
    </div>
  )
}

/** Shows millionths of a USDT with two decimals, never less than the real cost. */
const roundedUp = (value: bigint) => formatUsdt(toDecimal((value + 9_999n) / 10_000n, 2))

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap justify-between gap-x-2">
      <dt className="text-muted">{label}</dt>
      <dd className="tabular-nums">{children}</dd>
    </div>
  )
}

function ProfitRow({ label, price, plan }: { label: string; price: bigint; plan: Plan }) {
  if (price === 0n) return null
  const value = toDecimal(profitAt(price, plan), 6)
  return (
    <Row label={label}>
      <Pnl value={value}>{formatUsdt(value)}</Pnl>
    </Row>
  )
}
