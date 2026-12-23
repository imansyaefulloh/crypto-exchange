import { useState } from 'react'
import { Link } from 'react-router'
import { formatUsdt } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useBalance } from '../wallet/api'
import { LeverageControl } from './LeverageControl'
import { OrderSide } from './OrderSide'
import type { Market, NewOrder, PlacedOrder, Side } from './api'

export type Prices = Record<Side, string>

interface Props {
  market: Market
  prices: Prices
  onPrices: (prices: Prices) => void
  onPlaced: (order: PlacedOrder) => void
}

export function OrderForm(props: Props) {
  const session = useSession()
  if (!session.data) {
    return (
      <section aria-label="New order" className="grow rounded bg-panel p-4 text-sm">
        <Link to="/login" className="text-accent underline">
          Log in
        </Link>{' '}
        to trade.
      </section>
    )
  }
  return <Form {...props} />
}

function Form({ market, prices, onPrices, onPlaced }: Props) {
  const [type, setType] = useState<NewOrder['type']>('limit')
  const [reduceOnly, setReduceOnly] = useState(false)
  // A phone has room for only one side.
  const [shown, setShown] = useState<Side>('buy')
  const account = useBalance().data
  const leverage = account?.leverage[market.symbol] ?? market.default_leverage

  return (
    <section aria-label="New order" className="grow rounded bg-panel text-sm xl:h-0 xl:overflow-y-auto xl:[scrollbar-width:thin]">
      <h2 className="sr-only">New order</h2>
      <div className="flex flex-wrap items-center justify-between gap-x-5 border-line px-4 xl:border-b">
        <fieldset className="flex gap-5">
          <legend className="sr-only">Order type</legend>
          {(['limit', 'market'] as const).map((t) => (
            <label
              key={t}
              className={`relative border-b-2 py-2.5 xl:py-2 -outline-offset-2 outline-accent has-focus-visible:outline-2 ${type === t ? 'border-accent font-semibold' : 'border-transparent text-muted'}`}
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
        <div className="flex items-center gap-3 text-xs xl:border-l xl:border-line xl:pl-5">
          <span className="text-muted" title="Every position has its own margin, so a loss can't reach the rest of your money.">
            Isolated
          </span>
          <LeverageControl market={market} leverage={leverage} />
        </div>
        {/* A line of its own, unless the form is wide and low. */}
        <div className="-mx-4 flex basis-[calc(100%+2rem)] items-center justify-between gap-2 border-t border-line px-4 pt-3 text-xs xl:m-0 xl:grow xl:basis-0 xl:border-0 xl:p-0">
          <label className="flex min-h-6 items-center" title="Never open or increase a position.">
            <input
              type="checkbox"
              className="mr-2 size-4 accent-accent"
              checked={reduceOnly}
              onChange={(e) => {
                setReduceOnly(e.target.checked)
              }}
            />
            Reduce-only
          </label>
          <p>
            <span className="text-muted">Available </span>
            <span className="font-medium tabular-nums">{account ? formatUsdt(account.available) : '–'}</span>
          </p>
        </div>
      </div>

      <div className="space-y-3 px-4 pt-3 pb-4 xl:py-2 roomy:py-3">
        <fieldset className="grid grid-cols-2 gap-1 rounded bg-surface p-1 text-center font-semibold sm:hidden">
          <legend className="sr-only">Side</legend>
          {(['buy', 'sell'] as const).map((s) => (
            <label
              key={s}
              className={`relative rounded py-1.5 outline-accent has-focus-visible:outline-2 ${shown !== s ? 'text-muted' : s === 'buy' ? 'bg-buy text-black' : 'bg-sell text-black'}`}
            >
              <input
                type="radio"
                name="side"
                className="absolute inset-0 cursor-pointer opacity-0"
                checked={shown === s}
                onChange={() => {
                  setShown(s)
                }}
              />
              {s === 'buy' ? 'Buy' : 'Sell'}
            </label>
          ))}
        </fieldset>

        <div className="grid gap-4 sm:grid-cols-2">
          {(['buy', 'sell'] as const).map((side) => (
            <div key={side} className={shown === side ? '' : 'max-sm:hidden'}>
              <OrderSide
                side={side}
                market={market}
                type={type}
                reduceOnly={reduceOnly}
                leverage={leverage}
                price={prices[side]}
                onPrice={(price) => {
                  onPrices({ ...prices, [side]: price })
                }}
                onPlaced={onPlaced}
              />
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
