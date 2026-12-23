import { useEffect, useRef, useState } from 'react'
import { useStored } from '../../lib/useStored'
import { INTERVALS, type Interval } from './candles'

const PINNED: Interval[] = ['1m', '5m', '15m', '1h', '4h', '1d']

/** As traders write it: 5m, but 4H and 1D. */
const title = (interval: Interval) => (interval.endsWith('m') ? interval : interval.toUpperCase())

function parsePinned(text: string | null): Interval[] {
  if (text === null) return PINNED
  const names = text.split(',')
  return INTERVALS.filter((i) => names.includes(i))
}

interface Props {
  value: Interval
  onChange: (interval: Interval) => void
}

/** The pinned timeframes, and a popup with all of them. There, people choose what to pin. */
export function Timeframes({ value, onChange }: Props) {
  const [pinned, setPinned] = useStored('timeframes', parsePinned, (all) => all.join(','))
  // How far the popup is from the left. Null when it's closed.
  const [left, setLeft] = useState<number | null>(null)
  const bar = useRef<HTMLDivElement>(null)
  const arrow = useRef<HTMLButtonElement>(null)
  const extra = pinned.includes(value) ? '' : title(value)
  const open = left !== null

  function close() {
    setLeft(null)
    arrow.current?.focus()
  }

  function toggle() {
    if (open) {
      close()
      return
    }
    // It begins below the arrow, but never leaves the chart.
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
    const room = (bar.current?.clientWidth ?? 0) - (WIDTH + 0.5) * rem
    setLeft(Math.max(0.5 * rem, Math.min(arrow.current?.offsetLeft ?? 0, room)))
  }

  useEffect(() => {
    if (!open) return
    const outside = (event: Event) => {
      if (!bar.current?.contains(event.target as Node)) setLeft(null)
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
      ref={bar}
      className="relative border-b border-line px-3 py-1.5 text-xs"
      onKeyDown={(event) => {
        if (open && event.key === 'Escape') close()
      }}
    >
      <div role="group" aria-label="Timeframe" className="flex flex-wrap gap-1">
        {pinned.map((name) => (
          <button
            key={name}
            type="button"
            aria-pressed={name === value}
            onClick={() => {
              onChange(name)
              setLeft(null)
            }}
            className={`rounded px-2 py-1 hover:text-slate-100 ${name === value ? 'font-semibold text-slate-100' : 'text-muted'}`}
          >
            {title(name)}
          </button>
        ))}
        <button
          ref={arrow}
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-label={extra ? `${extra}, more timeframes` : 'More timeframes'}
          onClick={toggle}
          className={`flex items-center justify-center gap-1.5 rounded px-2 py-1 hover:text-slate-100 ${extra || open ? 'font-semibold text-slate-100' : 'text-muted'}`}
        >
          {extra}
          <svg aria-hidden="true" viewBox="0 0 8 5" className={`w-2 fill-current ${open ? 'rotate-180' : ''}`}>
            <path d="M0 0h8L4 5z" />
          </svg>
        </button>
      </div>
      {open && (
        <Popup
          left={left}
          value={value}
          pinned={pinned}
          onChoose={(name) => {
            onChange(name)
            close()
          }}
          onSave={(all) => {
            setPinned(all)
            close()
          }}
        />
      )}
    </div>
  )
}

/** The width of the popup in rem. */
const WIDTH = 18

interface PopupProps {
  left: number
  value: Interval
  pinned: Interval[]
  onChoose: (interval: Interval) => void
  onSave: (pinned: Interval[]) => void
}

function Popup({ left, value, pinned, onChoose, onSave }: PopupProps) {
  // While editing, this is the new selection.
  const [draft, setDraft] = useState<Interval[] | null>(null)
  const box = useRef<HTMLDivElement>(null)
  const moved = useRef<Interval | null>(null)
  const shown = draft ?? pinned

  // A button that changes its group is a new one, so it needs the focus again.
  useEffect(() => {
    if (moved.current) box.current?.querySelector<HTMLElement>(`[data-name="${moved.current}"]`)?.focus()
    moved.current = null
  }, [draft])

  const group = (label: string, names: Interval[], isPinned: boolean) => (
    <div role="group" aria-label={label} className="grid min-h-7 grid-cols-4 gap-2">
      {names.map((name) => (
        <button
          key={name}
          type="button"
          data-name={name}
          aria-label={draft ? `${isPinned ? 'Unpin' : 'Pin'} ${title(name)}` : undefined}
          aria-pressed={draft ? undefined : name === value}
          onClick={() => {
            if (!draft) {
              onChoose(name)
              return
            }
            moved.current = name
            setDraft(INTERVALS.filter((i) => (i === name ? !isPinned : draft.includes(i))))
          }}
          className={`relative h-7 rounded font-medium ${name === value ? 'bg-slate-500 text-white' : 'bg-line hover:bg-slate-600'}`}
        >
          {title(name)}
          {draft && (
            <svg aria-hidden="true" viewBox="0 0 14 14" className="absolute -top-1.5 -right-1.5 size-3.5 rounded-full bg-slate-400 stroke-panel" strokeWidth="1.6">
              <path d={isPinned ? 'M4 7h6' : 'M4 7h6M7 4v6'} />
            </svg>
          )}
        </button>
      ))}
    </div>
  )

  return (
    <div
      ref={box}
      role="dialog"
      aria-label="Timeframes"
      className="absolute top-full z-20 -mt-1 rounded-lg border border-line bg-panel p-4 shadow-xl shadow-black/50"
      style={{ left, width: `${String(WIDTH)}rem` }}
    >
      <div className="mb-3 flex items-center justify-between">
        <p>Pinned</p>
        <button
          type="button"
          className="font-semibold text-accent hover:underline"
          onClick={() => {
            if (draft) onSave(draft)
            else setDraft(pinned)
          }}
        >
          {draft ? 'Save' : 'Edit'}
        </button>
      </div>
      {group('Pinned', shown, true)}
      <p className="mt-5 mb-3">Available</p>
      {group('Available', INTERVALS.filter((i) => !shown.includes(i)), false)}
    </div>
  )
}
