import { useState } from 'react'
import { Button, ErrorMessage, TextField } from '../../components/form'
import { useSetLeverage, type Market } from './api'

export function LeverageControl({ market, leverage }: { market: Market; leverage: number }) {
  const [value, setValue] = useState('')
  const change = useSetLeverage(market.symbol)
  const max = market.max_leverage
  const valid = /^\d+$/.test(value) && Number(value) >= 1 && Number(value) <= max

  return (
    <details className="rounded bg-line px-3 py-1 text-xs open:basis-full open:py-2">
      <summary className="cursor-pointer leading-6 font-medium">Leverage {leverage}x</summary>
      <form
        noValidate
        className="mt-3 space-y-3"
        onSubmit={(event) => {
          event.preventDefault()
          change.mutate(Number(value), {
            onSuccess: () => {
              setValue('')
            },
          })
        }}
      >
        <ErrorMessage error={change.error?.message} />
        <TextField
          label="New leverage"
          inputMode="numeric"
          autoComplete="off"
          hint={`From 1 to ${String(max)}. More leverage needs less margin, but a smaller price move liquidates the position.`}
          value={value}
          onChange={(e) => {
            setValue(e.target.value)
          }}
        />
        <Button busy={change.isPending} disabled={!valid}>
          Change leverage
        </Button>
      </form>
    </details>
  )
}
