import { useRef, useState } from 'react'
import { Link } from 'react-router'
import { Button, ErrorMessage, TextField } from '../../components/form'
import { parseUnits, toDecimal } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { useDeposit, useDepositedToday } from './api'

// In millionths of a USDT. The exchange has the same limits and always decides.
const USDT = 1_000_000n
const MAX_ONCE = 10_000n * USDT
const MAX_DAY = 50_000n * USDT

const min = (a: bigint, b: bigint) => (a < b ? a : b)
/** As a person would type it: "4000", not "4000.000000". */
const asInput = (units: bigint) => toDecimal(units, 6).replace(/\.?0+$/, '')

export function DepositForm() {
  const [amount, setAmount] = useState('')
  const [refused, setRefused] = useState(false)
  // The key stays the same until the deposit is accepted or the amount
  // changes. Pressing the button again can then never deposit twice.
  const [key, setKey] = useState(() => crypto.randomUUID())
  const field = useRef<HTMLInputElement>(null)
  const deposit = useDeposit()
  const left = useLeftToday()

  function change(value: string) {
    setAmount(value)
    setKey(crypto.randomUUID())
    setRefused(false)
    deposit.reset()
  }

  function submit() {
    const units = parseUnits(amount, 6)
    if (units === null || units === 0n || units > MAX_ONCE) {
      setRefused(true)
      deposit.reset()
      field.current?.focus()
      return
    }
    deposit.mutate(
      { amount: amount.trim(), key },
      {
        onSuccess: () => {
          setAmount('')
          setKey(crypto.randomUUID())
        },
      },
    )
  }

  const most = min(MAX_ONCE, left ?? MAX_DAY)
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      <ErrorMessage error={refused ? 'Enter an amount from 0.000001 to 10,000 USDT.' : deposit.error?.message} />
      <TextField
        ref={field}
        label="Amount in USDT"
        inputMode="decimal"
        autoComplete="off"
        placeholder="0.00"
        hint="Fake money: up to 10,000 USDT at once"
        aria-invalid={refused}
        // A change now would hide what happens to the deposit on its way.
        readOnly={deposit.isPending}
        value={amount}
        onChange={(e) => {
          change(e.target.value)
        }}
      />
      <div role="group" aria-label="Quick amounts" className="grid grid-cols-3 gap-2">
        {[
          { name: '1,000', units: 1_000n * USDT },
          { name: '5,000', units: 5_000n * USDT },
          { name: 'Max', units: most },
        ].map(({ name, units }) => (
          <button
            key={name}
            type="button"
            className="rounded-md bg-line py-1.5 text-sm font-medium tabular-nums hover:bg-slate-600 disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-line"
            disabled={deposit.isPending || units > most || units <= 0n}
            onClick={() => {
              change(asInput(units))
            }}
          >
            {name}
          </button>
        ))}
      </div>
      <Button busy={deposit.isPending} className="w-full hover:brightness-110">
        {deposit.isPending ? 'Sending…' : 'Deposit'}
      </Button>
      <p role="status" className="text-sm empty:hidden">
        {deposit.isSuccess && <>Your deposit of {formatUsdt(deposit.data.amount)} is on its way.</>}
      </p>
      {deposit.isSuccess && (
        <Link to="/trade" className="block text-sm text-accent underline">
          Start trading
        </Link>
      )}
      <DailyLimit left={left} />
    </form>
  )
}

/** Null as long as we don't know it. */
function useLeftToday(): bigint | null {
  const deposited = useDepositedToday().data
  if (deposited === undefined || deposited === null) return null
  const units = parseUnits(deposited, 6)
  if (units === null) return null
  return units > MAX_DAY ? 0n : MAX_DAY - units
}

/** Looks the same before the number is known, so that nothing jumps. */
function DailyLimit({ left }: { left: bigint | null }) {
  const share = left === null ? 0 : Number((left * 100n) / MAX_DAY)
  return (
    <div className="space-y-2 border-t border-line pt-4 text-xs text-muted">
      <div aria-hidden="true" className="h-1 overflow-hidden rounded-full bg-line">
        <div className="h-full bg-accent" style={{ width: `${String(share)}%` }} />
      </div>
      <div className="flex flex-wrap justify-between gap-x-4 tabular-nums">
        <p>{left === null ? 'Up to 50,000 USDT per day' : `${formatDecimal(toDecimal(left, 6), 2)} of 50,000 USDT left today`}</p>
        <p>Resets at 00:00 UTC</p>
      </div>
    </div>
  )
}
