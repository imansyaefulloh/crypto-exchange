import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { CHART_TYPES, type ChartType } from './chartTypes'

/** Inside a square of 20. Closed bodies are drawn twice: once filled, and once as a line. */
const ICONS: Record<ChartType, { lines: string; filled?: string }> = {
  bars: { lines: 'M6 4v12M3.5 13H6M6 7h2.5M14 3v12M11.5 6H14M14 12h2.5' },
  candles: { lines: 'M6 3v3M6 14v3M14 3v2M14 12v4M4 6h4v8H4zM12 5h4v7h-4z' },
  hollow: { lines: 'M6 3v3M6 14v3M14 3v2M14 12v4M4 6h4v8H4zM12 5h4v7h-4z', filled: 'M4 6h4v8H4z' },
  heikinAshi: { lines: 'M5.5 7v2M5.5 15v2M14 3v2M14 11v3M3.5 9h4v6h-4zM12 5h4v6h-4zM7.5 10H12' },
  line: { lines: 'M3 14l4-5 4 3 6-7' },
  area: { lines: 'M3 11l4-4 4 3 6-6M3 16l4-4 4 3 6-6' },
  baseline: { lines: 'M3 13l4-6 5 7 5-9M3 10h1.5M7.5 10H9M12 10h1.5M16 10h1' },
  renko: { lines: 'M3 12h4v4H3zM7 8h4v4H7zM11 4h4v4h-4z' },
  lineBreak: { lines: 'M3 9h4v7H3zM7 4h4v5H7zM11 9h4v7h-4z' },
  kagi: { lines: 'M4 16V7h4v7h4V4h4v8' },
  pointFigure: { lines: 'M3.5 3.5l5 5M8.5 3.5l-5 5M11.5 11.5l5 5M16.5 11.5l-5 5M14 3.5a2.5 2.5 0 100 5 2.5 2.5 0 000-5zM6 11.5a2.5 2.5 0 100 5 2.5 2.5 0 000-5z' },
}

function Icon({ type }: { type: ChartType }) {
  const { lines, filled } = ICONS[type]
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20" className="size-5 shrink-0 fill-none stroke-current" strokeWidth="1.2">
      {filled && <path d={filled} className="fill-current" />}
      <path d={lines} />
    </svg>
  )
}

/** The width of the menu in rem. */
const WIDTH = 12

/** A button with the current chart type, and a menu with all of them. */
export function ChartTypes({ value, onChange }: { value: ChartType; onChange: (type: ChartType) => void }) {
  // How far the menu is from the button's left side. Null when it's closed.
  const [left, setLeft] = useState<number | null>(null)
  const box = useRef<HTMLDivElement>(null)
  const opener = useRef<HTMLButtonElement>(null)
  const open = left !== null

  function close() {
    setLeft(null)
    opener.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    box.current?.querySelector<HTMLElement>('[role=dialog] [aria-pressed=true]')?.focus()
    const outside = (event: Event) => {
      if (!box.current?.contains(event.target as Node)) setLeft(null)
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
    }
  }, [open])

  function press(event: KeyboardEvent) {
    if (!open) return
    if (event.key === 'Escape') close()
    const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0
    if (step === 0) return
    event.preventDefault()
    const items = [...(box.current?.querySelectorAll<HTMLElement>('[role=dialog] button') ?? [])]
    const now = items.findIndex((item) => item === document.activeElement)
    items[(now + step + items.length) % items.length]?.focus()
  }

  return (
    <div ref={box} className="relative" onKeyDown={press}>
      <button
        ref={opener}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={`Chart type: ${CHART_TYPES[value]}`}
        title="Chart type"
        className={`grid size-6 place-items-center rounded hover:text-slate-100 ${open ? 'bg-line text-slate-100' : 'text-muted'}`}
        onClick={() => {
          if (open) {
            close()
            return
          }
          // A phone has no room for it at the right.
          const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
          const start = opener.current?.getBoundingClientRect().left ?? 0
          setLeft(Math.min(0, window.innerWidth - start - (WIDTH + 0.5) * rem))
        }}
      >
        <Icon type={value} />
      </button>
      {open && (
        <div
          role="dialog"
          aria-label="Chart type"
          className="absolute top-full z-20 mt-1 rounded-lg border border-line bg-panel py-1 shadow-xl shadow-black/50"
          style={{ left, width: `${String(WIDTH)}rem` }}
        >
          {(Object.keys(CHART_TYPES) as ChartType[]).map((type) => (
            <button
              key={type}
              type="button"
              aria-pressed={type === value}
              className={`flex h-8 w-full items-center gap-2 px-3 text-left -outline-offset-2 hover:bg-line ${type === value ? 'font-semibold text-slate-100' : 'text-slate-300'}`}
              onClick={() => {
                onChange(type)
                close()
              }}
            >
              <Icon type={type} />
              <span className="flex-1">{CHART_TYPES[type]}</span>
              {type === value && (
                <svg aria-hidden="true" viewBox="0 0 16 16" className="size-4 fill-none stroke-current" strokeWidth="1.8">
                  <path d="m3 8.5 3.5 3.5L13 4.5" />
                </svg>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
