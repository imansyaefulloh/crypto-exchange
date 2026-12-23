import type { ComponentProps } from 'react'

interface Props extends Omit<ComponentProps<'input'>, 'onChange' | 'value'> {
  'aria-label': string
  value: number
  min: number
  max: number
  /** Where to draw a diamond. */
  marks: number[]
  /** The unit behind every number, such as "%". */
  unit: string
  /** Writes the numbers under their diamonds. */
  numbered?: boolean
  onChange: (value: number) => void
}

/** A slider with diamonds on its line. While it moves, a bubble shows the value. */
export function Slider({ value, min, max, marks, unit, numbered = false, onChange, className = '', ...input }: Props) {
  // The middle of the handle stops 8 pixels before each end.
  const at = (n: number) => {
    const part = (n - min) / (max - min)
    return `calc(8px + (100% - 16px) * ${part.toFixed(4)})`
  }
  return (
    <div className={`group relative ${input.disabled ? 'opacity-40' : ''} ${className}`}>
      <div className="relative flex h-6 items-center">
        <span aria-hidden="true" className="absolute inset-x-2 h-0.5 bg-line" />
        <span aria-hidden="true" className="absolute left-2 h-0.5 bg-slate-300" style={{ width: `calc(${at(value)} - 8px)` }} />
        {marks.map((m) => (
          <span
            key={m}
            aria-hidden="true"
            className={`absolute size-2 -translate-x-1/2 rotate-45 border ${m <= value && value > min ? 'border-slate-300 bg-slate-300' : 'border-muted bg-panel'}`}
            style={{ left: at(m) }}
          />
        ))}
        <input
          {...input}
          type="range"
          min={min}
          max={max}
          value={value}
          aria-valuetext={`${String(value)}${unit}`}
          className="slider"
          onChange={(e) => {
            onChange(Number(e.target.value))
          }}
        />
        {!input.disabled && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute bottom-full -translate-x-1/2 rounded bg-slate-200 px-1.5 py-0.5 text-xs font-medium text-black opacity-0 group-focus-within:opacity-100 group-hover:opacity-100"
            style={{ left: at(value) }}
          >
            {value}
            {unit}
          </span>
        )}
      </div>
      {numbered && (
        <div aria-hidden="true" className="relative h-5 text-xs text-muted">
          {marks.map((m) => (
            <span key={m} className="absolute -translate-x-1/2" style={{ left: at(m) }}>
              {m}
              {unit}
            </span>
          ))}
        </div>
      )}
    </div>
  )
}
