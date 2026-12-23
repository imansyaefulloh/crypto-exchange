import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useStored } from '../../lib/useStored'
import { CustomIntervalDialog } from './CustomIntervalDialog'
import { INTERVALS, isInterval, minutesOf, title, type Interval } from './intervals'

const PINNED: Interval[] = ['1m', '5m', '15m', '1h', '4h', '1d']

const parseNames = (text: string | null) => [...new Set(text?.split(','))].filter(isInterval)
const parsePinned = (text: string | null) => (text === null ? PINNED : parseNames(text))
const parseCustom = (text: string | null) => parseNames(text).filter((i) => !INTERVALS.includes(i))
const write = (names: Interval[]) => names.join(',')

interface Props {
  value: Interval
  onChange: (interval: Interval) => void
}

/** The pinned timeframes, and a popup with all of them. There, people choose what to pin. */
export function Timeframes({ value, onChange }: Props) {
  const [custom, setCustom] = useStored('customTimeframes', parseCustom, write)
  const [saved, setPinned] = useStored('timeframes', parsePinned, write)
  const all = [...INTERVALS, ...custom].sort((a, b) => minutesOf(a) - minutesOf(b))
  const pinned = all.filter((i) => saved.includes(i))
  const [adding, setAdding] = useState(false)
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
          all={all}
          pinned={pinned}
          onAdd={() => {
            close() // The dialog returns the focus to the arrow.
            setAdding(true)
          }}
          onDelete={(name) => {
            setCustom(custom.filter((i) => i !== name))
            setPinned(pinned.filter((i) => i !== name))
          }}
          onChoose={(name) => {
            onChange(name)
            close()
          }}
          onSave={(names) => {
            setPinned(names)
            close()
          }}
        />
      )}
      {adding && (
        <CustomIntervalDialog
          known={all}
          onClose={() => {
            setAdding(false)
          }}
          onAdd={(name) => {
            setCustom([...custom, name])
            onChange(name)
            setAdding(false)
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
  all: Interval[]
  pinned: Interval[]
  onAdd: () => void
  onDelete: (interval: Interval) => void
  onChoose: (interval: Interval) => void
  onSave: (pinned: Interval[]) => void
}

function Popup({ left, value, all, pinned, onAdd, onDelete, onChoose, onSave }: PopupProps) {
  // While editing, this is the new selection.
  const [draft, setDraft] = useState<Interval[] | null>(null)
  // While deleting, every custom interval has a small cross.
  const [deleting, setDeleting] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const moved = useRef<Interval | null>(null)
  const shown = draft ?? pinned
  const others = all.filter((i) => !shown.includes(i))
  const isCustom = (name: Interval) => !INTERVALS.includes(name)
  const hasCustom = all.some(isCustom)

  // A button that changes its group is a new one, so it needs the focus again.
  useEffect(() => {
    if (moved.current) box.current?.querySelector<HTMLElement>(`[data-name="${moved.current}"]`)?.focus()
    moved.current = null
  }, [draft])

  const group = (label: string, names: Interval[], isPinned: boolean, more?: ReactNode) => (
    <div role="group" aria-label={label} className="grid min-h-7 grid-cols-4 gap-2">
      {names.map((name) => {
        const canDelete = deleting && isCustom(name)
        const action = canDelete ? 'Delete' : !draft ? null : isPinned ? 'Unpin' : 'Pin'
        return (
          <button
            key={name}
            type="button"
            data-name={name}
            aria-label={action ? `${action} ${title(name)}` : undefined}
            aria-pressed={action ? undefined : name === value}
            onClick={() => {
              if (canDelete) {
                // Its button disappears, but the keyboard must stay in the popup.
                box.current?.querySelector<HTMLElement>('[data-name="add"]')?.focus()
                if (all.filter(isCustom).length === 1) setDeleting(false)
                onDelete(name)
                return
              }
              if (!draft) {
                onChoose(name)
                return
              }
              moved.current = name
              setDraft(all.filter((i) => (i === name ? !isPinned : draft.includes(i))))
            }}
            className={`relative h-7 rounded font-medium ${name === value ? 'bg-slate-500 text-white' : 'bg-line hover:bg-slate-600'}`}
          >
            {title(name)}
            {action && (
              <svg aria-hidden="true" viewBox="0 0 14 14" className="absolute -top-1.5 -right-1.5 size-3.5 rounded-full bg-slate-400 stroke-panel" strokeWidth="1.6">
                <path d={canDelete ? 'm5 5 4 4m0-4-4 4' : isPinned ? 'M4 7h6' : 'M4 7h6M7 4v6'} />
              </svg>
            )}
          </button>
        )
      })}
      {more}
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
            setDeleting(false)
            if (draft) onSave(draft)
            else setDraft(pinned)
          }}
        >
          {draft ? 'Save' : 'Edit'}
        </button>
      </div>
      {group('Pinned', shown, true)}
      <p className="mt-5 mb-3">Available</p>
      {group('Available', others.filter((i) => !isCustom(i)), false)}
      <div className="mt-5 mb-3 flex items-center justify-between">
        <p>Custom intervals</p>
        {hasCustom && (
          <button
            type="button"
            aria-label="Delete custom intervals"
            aria-pressed={deleting}
            disabled={draft !== null}
            className={`-my-1 grid size-6 place-items-center rounded hover:text-slate-100 disabled:opacity-40 ${deleting ? 'text-accent' : 'text-muted'}`}
            onClick={() => {
              setDeleting(!deleting)
            }}
          >
            <svg aria-hidden="true" viewBox="0 0 16 16" className="size-4 fill-none stroke-current" strokeWidth="1.3">
              <path d="M2.5 4h11M6 4V2.5h4V4M4 4l.6 9.5h6.8L12 4M6.7 6.5v4.5M9.3 6.5v4.5" />
            </svg>
          </button>
        )}
      </div>
      {group(
        'Custom intervals',
        others.filter(isCustom),
        false,
        <button
          type="button"
          data-name="add"
          aria-label="Add a custom interval"
          aria-haspopup="dialog"
          disabled={draft !== null}
          className="h-7 rounded bg-line text-base leading-none text-muted hover:bg-slate-600 hover:text-slate-100 disabled:opacity-40"
          onClick={onAdd}
        >
          +
        </button>,
      )}
    </div>
  )
}
