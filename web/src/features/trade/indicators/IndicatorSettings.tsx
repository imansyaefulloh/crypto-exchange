import { useId, useState } from 'react'
import { Dialog } from '../../../components/Dialog'
import { Button } from '../../../components/form'
import { INDICATORS, initialInputs, problemOf, type Indicator } from './catalog'

interface Props {
  indicator: Indicator
  onSave: (indicator: Indicator) => void
  onClose: () => void
}

const toText = (inputs: Indicator['inputs']) => Object.fromEntries(Object.entries(inputs).map(([key, value]) => [key, String(value)]))

/** All values and colors of one indicator. Nothing changes before "Save". */
export function IndicatorSettings({ indicator, onSave, onClose }: Props) {
  const id = useId()
  const definition = INDICATORS[indicator.kind]
  const [texts, setTexts] = useState(() => toText(indicator.inputs))
  const [colors, setColors] = useState(indicator.colors)
  const inputs = Object.fromEntries(
    definition.inputs.map(({ key, type }) => {
      const text = texts[key]?.trim() ?? ''
      // Number('') would be 0.
      return [key, type === 'choice' ? text : text === '' ? NaN : Number(text)]
    }),
  )
  const problem = problemOf(definition, inputs)
  const field = 'w-40 rounded-md border border-line bg-surface px-3 py-1.5'

  return (
    <Dialog title={definition.name} onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          if (!problem) onSave({ ...indicator, inputs, colors })
        }}
      >
        <div className="space-y-2">
          {definition.inputs.map((input, i) => {
            const common = {
              id: `${id}-${input.key}`,
              className: field,
              value: texts[input.key] ?? '',
              onChange: (e: { target: { value: string } }) => { setTexts({ ...texts, [input.key]: e.target.value }) },
              ...(i === 0 && { 'data-autofocus': true }),
            }
            return (
              <div key={input.key} className="flex items-center justify-between gap-3">
                <label htmlFor={common.id}>{input.label}</label>
                {input.type === 'choice' ? (
                  <select {...common}>
                    {Object.entries(input.options).map(([value, name]) => (
                      <option key={value} value={value}>
                        {name}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input {...common} inputMode={input.whole ? 'numeric' : 'decimal'} autoComplete="off" aria-describedby={`${id}-problem`} />
                )}
              </div>
            )
          })}
        </div>
        <div className="space-y-2 border-t border-line pt-4">
          {definition.lines.map((line, i) =>
            // The columns are green and red, so that they tell more.
            line.columns ? null : (
              <div key={line.name} className="flex items-center justify-between gap-3">
                <label htmlFor={`${id}-color-${String(i)}`}>
                  <span className="sr-only">Color of </span>
                  {line.name}
                </label>
                <input
                  id={`${id}-color-${String(i)}`}
                  type="color"
                  className="h-8 w-40 cursor-pointer rounded-md border border-line bg-surface px-1"
                  value={colors[i]}
                  onChange={(e) => { setColors(colors.with(i, e.target.value)) }}
                />
              </div>
            ),
          )}
        </div>
        <p id={`${id}-problem`} role="status" className="min-h-4 text-xs text-sell">
          {problem}
        </p>
        <div className="grid grid-cols-3 gap-2">
          <button
            type="button"
            className="rounded-md bg-line px-4 py-2 font-medium hover:bg-slate-600"
            onClick={() => {
              setTexts(toText(initialInputs(definition)))
              setColors(definition.lines.map((l) => l.color))
            }}
          >
            Reset
          </button>
          <button type="button" className="rounded-md bg-line px-4 py-2 font-medium hover:bg-slate-600" onClick={onClose}>
            Cancel
          </button>
          <Button disabled={problem !== ''}>Save</Button>
        </div>
      </form>
    </Dialog>
  )
}
