import { useState } from 'react'
import { Link } from 'react-router'
import { ErrorMessage, TextField } from '../../components/form'
import { orderCost, parseUnits, toDecimal } from '../../lib/decimal'
import { formatUsdt } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useBalance } from '../wallet/api'
import { useBook, usePlaceOrder, type Market, type NewOrder, type Side } from './api'

interface Props {
  market: Market
  price: string
  onPrice: (price: string) => void
  onPlaced: (order: NewOrder & { id: string }) => void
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
  const [quantity, setQuantity] = useState('')
  const [attempt, setAttempt] = useState({ order: '', key: '' })
  const balance = useBalance()
  const book = useBook(market.symbol)
  const place = usePlaceOrder()

  const ticks = parseUnits(price, market.price_decimals)
  const lots = parseUnits(quantity, market.quantity_decimals)
  const problem =
    (price && !ticks && `Use a price with up to ${String(market.price_decimals)} decimals.`) ||
    (quantity && !lots && `Use a quantity with up to ${String(market.quantity_decimals)} decimals.`) ||
    null

  function cost(side: Side) {
    if (!ticks || !lots) return null
    // A sell order can fill at the best buy price, which needs more margin.
    const bestBid = parseUnits(book.data?.bids[0]?.[0] ?? '0', market.price_decimals) ?? 0n
    const worst = side === 'sell' && bestBid > ticks ? bestBid : ticks
    return orderCost(worst, lots, market.default_leverage, market.taker_fee)
  }

  function submit(side: Side) {
    const order: NewOrder = { symbol: market.symbol, side, type: 'limit', price: price.trim(), quantity: quantity.trim() }
    // Trying the same order again after an error must not place it twice.
    const text = JSON.stringify(order)
    const key = attempt.order === text ? attempt.key : crypto.randomUUID()
    setAttempt({ order: text, key })
    place.mutate(
      { order, key },
      {
        onSuccess: ({ id }) => {
          setAttempt({ order: '', key: '' })
          setQuantity('')
          onPlaced({ ...order, id })
        },
      },
    )
  }

  const button = (side: Side, label: string, color: string) => (
    <div className="flex-1">
      <button
        type="button"
        disabled={place.isPending || !ticks || !lots}
        className={`w-full rounded-md px-4 py-2 font-medium text-black disabled:cursor-not-allowed disabled:opacity-60 ${color}`}
        onClick={() => {
          submit(side)
        }}
      >
        {label}
      </button>
      <Cost label={label} cost={cost(side)} />
    </div>
  )

  return (
    <section aria-label="New order" className="space-y-3 rounded-lg border border-line bg-panel p-4">
      <h2 className="font-semibold">Limit order</h2>
      <p className="text-sm text-muted">Available: {balance.data ? formatUsdt(balance.data.available) : '–'}</p>
      <ErrorMessage error={problem ?? place.error?.message} />
      <TextField
        label="Price in USDT"
        inputMode="decimal"
        autoComplete="off"
        value={price}
        onChange={(e) => {
          onPrice(e.target.value)
        }}
      />
      <TextField
        label={`Quantity in ${market.symbol.replace('USDT-PERP', '')}`}
        inputMode="decimal"
        autoComplete="off"
        value={quantity}
        onChange={(e) => {
          setQuantity(e.target.value)
        }}
      />
      <div className="flex gap-3">
        {button('buy', 'Buy / Long', 'bg-buy')}
        {button('sell', 'Sell / Short', 'bg-sell')}
      </div>
    </section>
  )
}

function Cost({ label, cost }: { label: string; cost: { margin: bigint; fee: bigint } | null }) {
  return (
    <dl aria-label={`Cost of ${label}`} className="mt-2 text-xs text-muted">
      <div className="flex justify-between">
        <dt>Margin</dt>
        <dd className="tabular-nums">{cost ? formatUsdt(toDecimal(cost.margin, 6)) : '–'}</dd>
      </div>
      <div className="flex justify-between">
        <dt>Fee, at most</dt>
        <dd className="tabular-nums">{cost ? formatUsdt(toDecimal(cost.fee, 6)) : '–'}</dd>
      </div>
    </dl>
  )
}
