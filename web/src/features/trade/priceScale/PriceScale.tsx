import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import type { Interval } from '../intervals'
import type { Surface } from '../onChart/TradesOnChart'
import { Countdown } from './countdown'
import { lockRatio } from './lockRatio'
import type { ScaleSettings } from './scale'

interface Props {
  surface: Surface
  /** The element of the chart. */
  box: RefObject<HTMLElement | null>
  interval: Interval
  lastPrice: number
  settings: ScaleSettings
  onChange: (settings: ScaleSettings) => void
}

interface Opened {
  x: number
  y: number
  /** The library also changes it, when somebody drags the prices. */
  auto: boolean
}

/** A menu for the prices at the right side, and what it turns on. */
export function PriceScale({ surface, box, interval, lastPrice, settings, onChange }: Props) {
  const [opened, setOpened] = useState<Opened | null>(null)
  const opener = useRef<HTMLButtonElement>(null)
  const last = useRef(lastPrice)
  const { locked, inverted, countdown } = settings

  useLayoutEffect(() => {
    last.current = lastPrice
  })

  useEffect(() => {
    if (!surface.removed) surface.series.priceScale().applyOptions({ invertScale: inverted })
  }, [surface, inverted])

  useEffect(() => {
    if (locked && !surface.removed) return lockRatio(surface)
  }, [surface, locked])

  useEffect(() => {
    if (!countdown || surface.removed) return
    const label = new Countdown(surface.series, interval, () => last.current)
    surface.series.attachPrimitive(label)
    return () => {
      if (surface.removed) label.detached()
      else surface.series.detachPrimitive(label)
    }
  }, [surface, countdown, interval])

  const open = (x: number, y: number) => { setOpened({ x, y, auto: surface.series.priceScale().options().autoScale }) }
  useEffect(() => {
    const element = box.current
    if (!element) return
    const rightClick = (event: MouseEvent) => {
      if (surface.removed || event.clientX - element.getBoundingClientRect().left <= surface.chart.paneSize().width) return
      event.preventDefault()
      setOpened({ x: event.clientX, y: event.clientY, auto: surface.series.priceScale().options().autoScale })
    }
    element.addEventListener('contextmenu', rightClick)
    return () => { element.removeEventListener('contextmenu', rightClick) }
  }, [surface, box])

  const toggle = (name: keyof ScaleSettings) => () => { onChange({ ...settings, [name]: !settings[name] }) }
  const setAuto = (on: boolean) => {
    surface.series.priceScale().setAutoScale(on)
    if (locked) onChange({ ...settings, locked: false })
  }
  return (
    <>
      <button
        ref={opener}
        type="button"
        title="Price scale"
        aria-label="Price scale"
        aria-haspopup="menu"
        aria-expanded={opened !== null}
        className="absolute right-3 bottom-0.5 z-10 grid place-items-center rounded text-muted -outline-offset-2 hover:bg-line hover:text-slate-100"
        onClick={(event) => {
          const { right, top } = event.currentTarget.getBoundingClientRect()
          open(right, top)
        }}
      >
        <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5 fill-none stroke-current" strokeWidth="1.3">
          <path d="M8 1.5 13.6 4.75v6.5L8 14.5l-5.6-3.25v-6.5zM8 5.7a2.3 2.3 0 1 0 0 4.6 2.3 2.3 0 0 0 0-4.6z" />
        </svg>
      </button>
      {opened && (
        <Menu
          at={opened}
          items={[
            { name: 'Auto (fits data to screen)', on: opened.auto && !locked, choose: () => { setAuto(locked || !opened.auto) } },
            { name: 'Lock price to bar ratio', on: locked, choose: toggle('locked') },
            { name: 'Scale price chart only', on: settings.priceOnly, choose: toggle('priceOnly') },
            { name: 'Invert scale', on: inverted, choose: toggle('inverted') },
            { name: 'Countdown to bar close', on: countdown, choose: toggle('countdown') },
          ]}
          onClose={(focus) => {
            setOpened(null)
            if (focus) opener.current?.focus()
          }}
        />
      )}
    </>
  )
}

interface MenuProps {
  at: { x: number; y: number }
  items: { name: string; on: boolean; choose: () => void }[]
  onClose: (focusOpener: boolean) => void
}

function Menu({ at, items, onClose }: MenuProps) {
  const menu = useRef<HTMLDivElement>(null)
  const close = useRef(onClose)
  useEffect(() => { close.current = onClose })

  useLayoutEffect(() => {
    const element = menu.current
    if (!element) return
    // The pointer is at the right side of the page, so there is often no room for it there.
    const { width, height } = element.getBoundingClientRect()
    element.style.left = `${String(Math.max(8, Math.min(at.x, window.innerWidth - width - 8)))}px`
    element.style.top = `${String(Math.max(8, Math.min(at.y, window.innerHeight - height - 8)))}px`
    element.querySelector('button')?.focus()
  }, [at])

  useEffect(() => {
    const outside = (event: Event) => {
      if (!menu.current?.contains(event.target as Node)) close.current(false)
    }
    const scroll = () => { close.current(false) }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    window.addEventListener('scroll', scroll)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      window.removeEventListener('scroll', scroll)
    }
  }, [])

  function press(event: KeyboardEvent) {
    if (event.key === 'Escape') onClose(true)
    const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0
    if (step === 0) return
    event.preventDefault()
    const all = [...(menu.current?.querySelectorAll('button') ?? [])]
    const now = all.findIndex((b) => b === document.activeElement)
    all[(now + step + all.length) % all.length]?.focus()
  }

  return (
    <div ref={menu} role="menu" aria-label="Price scale" className="fixed z-30 w-60 rounded-lg border border-line bg-panel py-1 text-xs shadow-xl shadow-black/50" onKeyDown={press}>
      {items.map(({ name, on, choose }) => (
        <button
          key={name}
          type="button"
          role="menuitemcheckbox"
          aria-checked={on}
          className="flex h-8 w-full items-center gap-2 px-3 text-left text-slate-300 -outline-offset-2 hover:bg-line"
          onClick={() => {
            choose()
            onClose(true)
          }}
        >
          <svg aria-hidden="true" viewBox="0 0 16 16" className={`size-4 fill-none stroke-current ${on ? '' : 'invisible'}`} strokeWidth="1.8">
            <path d="m3 8.5 3.5 3.5L13 4.5" />
          </svg>
          {name}
        </button>
      ))}
    </div>
  )
}
