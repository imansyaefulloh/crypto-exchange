import { useEffect, useRef, useState } from 'react'
import { SHOWN, type Shown } from './trades'

/** A button with checkboxes for what is on the chart. It stays open, so the chart shows each change. */
export function ShownMenu({ shown, onChange }: { shown: Shown; onChange: (shown: Shown) => void }) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const opener = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!open) return
    box.current?.querySelector('input')?.focus()
    const outside = (event: Event) => {
      if (!box.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
    }
  }, [open])

  return (
    <div
      ref={box}
      className="relative"
      onKeyDown={(event) => {
        if (!open || event.key !== 'Escape') return
        setOpen(false)
        opener.current?.focus()
      }}
    >
      <button
        ref={opener}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label="Trades on the chart"
        title="Trades on the chart"
        className={`flex h-6 items-center gap-1 rounded px-1 hover:text-slate-100 ${open ? 'bg-line text-slate-100' : 'text-muted'}`}
        onClick={() => { setOpen(!open) }}
      >
        <svg aria-hidden="true" viewBox="0 0 20 20" className="size-5 shrink-0 fill-none stroke-current" strokeWidth="1.2">
          <path d="M3 6h6M15 6h2M3 14h2M11 14h6M9 4h6v4H9zM5 12h6v4H5z" />
        </svg>
        <span className="max-sm:hidden">Trades</span>
      </button>
      {open && (
        <div role="dialog" aria-label="Trades on the chart" className="absolute top-full right-0 z-20 mt-1 w-44 rounded-lg border border-line bg-panel py-1 shadow-xl shadow-black/50 sm:right-auto sm:left-0">
          {(Object.keys(SHOWN) as (keyof Shown)[]).map((name) => (
            <label key={name} className="flex h-8 cursor-pointer items-center gap-2 px-3 text-slate-300 hover:bg-line">
              <input type="checkbox" className="size-3.5 accent-accent" checked={shown[name]} onChange={(event) => { onChange({ ...shown, [name]: event.target.checked }) }} />
              {SHOWN[name]}
            </label>
          ))}
        </div>
      )}
    </div>
  )
}
