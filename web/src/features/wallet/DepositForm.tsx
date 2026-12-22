import { useState } from 'react'
import { Button, ErrorMessage, TextField } from '../../components/form'
import { formatUsdt } from '../../lib/format'
import { useDeposit } from './api'

export function DepositForm() {
  const [amount, setAmount] = useState('')
  // The key stays the same until the deposit is accepted or the amount
  // changes. Pressing the button again can then never deposit twice.
  const [key, setKey] = useState(() => crypto.randomUUID())
  const deposit = useDeposit()

  return (
    <form
      noValidate
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault()
        deposit.mutate(
          { amount: amount.trim(), key },
          {
            onSuccess: () => {
              setAmount('')
              setKey(crypto.randomUUID())
            },
          },
        )
      }}
    >
      <ErrorMessage error={deposit.error?.message} />
      <TextField
        label="Amount in USDT"
        inputMode="decimal"
        autoComplete="off"
        hint="Fake money: up to 10,000 at once and 50,000 per day"
        value={amount}
        onChange={(e) => {
          setAmount(e.target.value)
          setKey(crypto.randomUUID())
        }}
      />
      <Button busy={deposit.isPending}>Deposit</Button>
      {deposit.isSuccess && (
        <p role="status" className="text-sm text-muted">
          Your deposit of {formatUsdt(deposit.data.amount)} is on its way.
        </p>
      )}
    </form>
  )
}
