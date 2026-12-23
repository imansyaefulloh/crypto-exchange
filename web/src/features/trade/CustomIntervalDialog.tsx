import { useId, useState } from 'react'
import { Dialog } from '../../components/Dialog'
import { Button } from '../../components/form'
import { isInterval, minutesOf, title, UNITS, type Interval, type Unit } from './intervals'

interface Props {
  /** The intervals that exist already. */
  known: Interval[]
  onAdd: (interval: Interval) => void
  onClose: () => void
}

export function CustomIntervalDialog({ known, onAdd, onClose }: Props) {
  const id = useId()
  const [unit, setUnit] = useState<Unit>('m')
  const [count, setCount] = useState('')
  const name = `${String(Number(count))}${unit}`
  const isValid = /^\d+$/.test(count) && isInterval(name)
  const same = isValid ? known.find((i) => minutesOf(i) === minutesOf(name)) : undefined
  let problem = ''
  if (count && !isValid) problem = `Choose a whole number from 1 to ${String(UNITS[unit].max)}.`
  if (same) problem = `You already have ${title(same)}. Choose another one.`
  const field = 'w-full rounded-md border border-line bg-surface px-3 py-2'

  return (
    <Dialog title="Add custom interval" onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          if (isValid && !same) onAdd(name)
        }}
      >
        <div>
          <label htmlFor={`${id}-type`} className="mb-1 block">
            Type
          </label>
          <select
            id={`${id}-type`}
            className={field}
            value={unit}
            onChange={(e) => {
              setUnit(e.target.value as Unit)
            }}
          >
            {Object.entries(UNITS).map(([key, u]) => (
              <option key={key} value={key}>
                {u.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor={`${id}-count`} className="mb-1 block">
            Interval
          </label>
          <input
            data-autofocus
            id={`${id}-count`}
            inputMode="numeric"
            autoComplete="off"
            placeholder={`1 to ${String(UNITS[unit].max)}`}
            aria-invalid={problem !== ''}
            aria-describedby={`${id}-problem`}
            className={field}
            value={count}
            onChange={(e) => {
              setCount(e.target.value.trim())
            }}
          />
          <p id={`${id}-problem`} role="status" className="mt-1 min-h-4 text-xs text-sell">
            {problem}
          </p>
        </div>
        <div className="grid grid-cols-2 gap-2">
          <button type="button" className="rounded-md bg-line px-4 py-2 font-medium hover:bg-slate-600" onClick={onClose}>
            Cancel
          </button>
          <Button disabled={!isValid || same !== undefined}>Add</Button>
        </div>
      </form>
    </Dialog>
  )
}
