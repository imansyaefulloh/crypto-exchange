import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from 'react'
import { Dialog } from '../../../components/Dialog'
import { useStored } from '../../../lib/useStored'
import { GROUPS, TOOLS } from './tools'
import type { Magnet, Tool, ToolKind } from './types'

export interface ToolbarProps {
  /** The tool in use, or null for the normal pointer. */
  tool: ToolKind | null
  onTool: (tool: ToolKind | null) => void
  magnet: Magnet
  onMagnet: (magnet: Magnet) => void
  /** All drawings are locked: they can't be moved or changed. */
  locked: boolean
  onLocked: (locked: boolean) => void
  drawingsHidden: boolean
  onDrawingsHidden: (hidden: boolean) => void
  indicatorsHidden: boolean
  onIndicatorsHidden: (hidden: boolean) => void
  /** How many drawings there are. */
  count: number
  onDeleteAll: () => void
}

type Group = (typeof GROUPS)[number]
const toolsOf = (group: Group) => group.sections.flatMap((s) => s.tools)
const groupOf = (kind: ToolKind | null) => GROUPS.find((g) => toolsOf(g).some((t) => t.kind === kind))
/** The tool of a group that was used last. At first, it's the first one. */
const lastOf = (group: Group, used: ToolKind[]) => toolsOf(group).find((t) => used.includes(t.kind)) ?? toolsOf(group)[0]

// One name for each group, in any order.
const parseUsed = (text: string | null) => {
  const names = text?.split(',') ?? []
  return GROUPS.flatMap((g) => toolsOf(g).find((t) => names.includes(t.kind))?.kind ?? [])
}
const writeUsed = (used: ToolKind[]) => used.join(',')

type MagnetMode = Exclude<Magnet, 'off'>
// People who turn it on expect that it always pulls.
const parseMode = (text: string | null): MagnetMode => (text === 'weak' ? 'weak' : 'strong')
const writeMode = (mode: MagnetMode) => mode

/** The bar at the left of the chart. */
export function DrawingToolbar(props: ToolbarProps) {
  const { tool, onTool, magnet, onMagnet, locked, onLocked, drawingsHidden, onDrawingsHidden, indicatorsHidden, onIndicatorsHidden, count, onDeleteAll } = props
  const [used, setUsed] = useStored('drawingTools', parseUsed, writeUsed)
  const [lastMode, setLastMode] = useStored('magnetMode', parseMode, writeMode)
  // The name of the open menu. There is at most one.
  const [menu, setMenu] = useState<string | null>(null)
  const [asking, setAsking] = useState(false)
  const pointer = useRef<HTMLButtonElement>(null)
  const deleted = useRef(false)

  // The page can change these too, for example with a shortcut.
  useEffect(() => {
    const group = groupOf(tool)
    if (group && tool && lastOf(group, used)?.kind !== tool) {
      setUsed([...used.filter((kind) => groupOf(kind) !== group), tool])
    }
    if (magnet !== 'off' && magnet !== lastMode) setLastMode(magnet)
  })

  // The trash is disabled now, so it can't get the focus back.
  useEffect(() => {
    if (!asking && deleted.current) pointer.current?.focus()
    deleted.current = false
  }, [asking])

  const menuProps = (name: string) => ({
    name,
    open: menu === name,
    onOpen: (open: boolean) => {
      setMenu(open ? name : null)
    },
  })

  const allHidden = drawingsHidden && indicatorsHidden
  const hidden = allHidden ? ', everything is hidden' : drawingsHidden ? ', drawings are hidden' : indicatorsHidden ? ', indicators are hidden' : ''
  const measuring = tool === 'measure'

  return (
    <>
      {/* Each row has two targets of at least 24 pixels: the tool, and the arrow of its menu. */}
      <div
        role="toolbar"
        aria-orientation="vertical"
        aria-label="Drawing tools"
        className="hidden min-h-0 w-[calc(3.25rem+1px)] shrink-0 flex-col overflow-x-hidden overflow-y-auto border-r border-line py-1 text-xs text-slate-300 [scrollbar-width:none] md:flex [&::-webkit-scrollbar]:hidden"
      >
        <Row
          ref={pointer}
          label="Pointer"
          icon={<path d="M14 4v8m0 4v8M4 14h8m4 0h8" />}
          active={tool === null}
          pressed={tool === null}
          onClick={() => {
            onTool(null)
          }}
        />
        {GROUPS.map((group) => {
          const inUse = groupOf(tool) === group
          const shown = toolsOf(group).find((t) => t.kind === tool) ?? lastOf(group, used)
          if (!shown) return null
          return (
            <Row
              key={group.name}
              label={shown.name}
              title={shown.shortcut && `${shown.name} (Alt + ${shown.shortcut})`}
              icon={shown.icon}
              active={inUse}
              pressed={inUse}
              onClick={() => {
                onTool(inUse ? null : shown.kind)
              }}
              menu={{
                ...menuProps(group.name),
                content: group.sections.map((section) => (
                  <div key={section.name} role="group" aria-label={section.name}>
                    <p aria-hidden="true" className="px-3 pt-2 pb-1 text-[0.6875rem] text-muted uppercase">
                      {section.name}
                    </p>
                    {section.tools.map((t: Tool) => (
                      <MenuItem
                        key={t.kind}
                        label={t.name}
                        icon={t.icon}
                        shortcut={t.shortcut}
                        pressed={t.kind === tool}
                        onClick={() => {
                          onTool(t.kind)
                        }}
                      />
                    ))}
                  </div>
                )),
              }}
            />
          )
        })}
        <Separator />
        <Row
          label="Measure (Shift + click on the chart)"
          icon={TOOLS.measure.icon}
          active={measuring}
          pressed={measuring}
          onClick={() => {
            onTool(measuring ? null : 'measure')
          }}
        />
        <Separator />
        <Row
          label="Magnet"
          title={magnet === 'off' ? 'Magnet' : `Magnet (${magnet})`}
          icon={<MagnetIcon mode={magnet === 'off' ? lastMode : magnet} />}
          active={magnet !== 'off'}
          pressed={magnet !== 'off'}
          onClick={() => {
            onMagnet(magnet === 'off' ? lastMode : 'off')
          }}
          menu={{
            ...menuProps('Magnet modes'),
            content: (['weak', 'strong'] as const).map((mode) => (
              <MenuItem
                key={mode}
                label={mode === 'weak' ? 'Weak magnet' : 'Strong magnet'}
                icon={<MagnetIcon mode={mode} />}
                pressed={magnet === mode}
                onClick={() => {
                  onMagnet(mode)
                }}
              />
            )),
          }}
        />
        <Row
          label={locked ? 'Unlock all drawings' : 'Lock all drawings'}
          icon={<PadlockIcon locked={locked} />}
          active={locked}
          onClick={() => {
            onLocked(!locked)
          }}
        />
        <Row
          label={`Show or hide${hidden}`}
          icon={<EyeIcon crossed={hidden !== ''} />}
          active={hidden !== ''}
          menu={{
            ...menuProps('Show or hide'),
            content: (
              <>
                <MenuItem
                  label={drawingsHidden ? 'Show drawings' : 'Hide drawings'}
                  onClick={() => {
                    onDrawingsHidden(!drawingsHidden)
                  }}
                />
                <MenuItem
                  label={indicatorsHidden ? 'Show indicators' : 'Hide indicators'}
                  onClick={() => {
                    onIndicatorsHidden(!indicatorsHidden)
                  }}
                />
                <MenuItem
                  label={allHidden ? 'Show all' : 'Hide all'}
                  onClick={() => {
                    onDrawingsHidden(!allHidden)
                    onIndicatorsHidden(!allHidden)
                  }}
                />
              </>
            ),
          }}
        />
        <Separator />
        <Row
          label={`Delete all drawings (${String(count)})`}
          icon={TRASH}
          disabled={count === 0}
          onClick={() => {
            setAsking(true)
          }}
        />
      </div>
      {asking && (
        <Dialog
          title="Delete all drawings?"
          onClose={() => {
            setAsking(false)
          }}
        >
          <p>{`This deletes ${count === 1 ? '1 drawing' : `all ${String(count)} drawings`} in this market. You can't undo it.`}</p>
          <div className="grid grid-cols-2 gap-2">
            <button
              type="button"
              data-autofocus
              className="rounded-md bg-line px-4 py-2 font-medium hover:bg-slate-600"
              onClick={() => {
                setAsking(false)
              }}
            >
              Cancel
            </button>
            <button
              type="button"
              className="rounded-md bg-sell px-4 py-2 font-medium text-black hover:brightness-110"
              onClick={() => {
                deleted.current = true
                setAsking(false)
                onDeleteAll()
              }}
            >
              Delete
            </button>
          </div>
        </Dialog>
      )}
    </>
  )
}

const Separator = () => <div role="separator" className="mx-1.5 my-1 shrink-0 border-t border-line" />

interface RowProps {
  ref?: Ref<HTMLButtonElement>
  label: string
  /** The tooltip, when it says more than the label. */
  title?: string
  icon: ReactNode
  /** Accented. */
  active?: boolean
  /** Only for buttons that are on or off, and whose label stays the same. */
  pressed?: boolean
  disabled?: boolean
  /** Without one, the button itself opens the menu. */
  onClick?: () => void
  menu?: { name: string; open: boolean; onOpen: (open: boolean) => void; content: ReactNode }
}

/** A button of the bar. When it has a menu, a small arrow next to it opens that. */
function Row({ ref, label, title, icon, active = false, pressed, disabled, onClick, menu }: RowProps) {
  const row = useRef<HTMLDivElement>(null)
  const opener = useRef<HTMLButtonElement>(null)
  const open = menu?.open ?? false
  const opens = {
    'aria-haspopup': 'dialog',
    'aria-expanded': open,
    onClick: () => menu?.onOpen(!open),
  } as const

  return (
    <div
      ref={row}
      className={`group/row flex h-7 [@media(min-height:50rem)]:h-9 shrink-0 hover:bg-line ${active ? 'bg-line text-accent' : open ? 'bg-line' : ''} ${disabled ? 'opacity-40' : ''}`}
      onKeyDown={(event) => {
        if (!open || event.key !== 'Escape') return
        // The page would also drop the drawing that isn't finished.
        event.stopPropagation()
        menu?.onOpen(false)
        opener.current?.focus()
      }}
    >
      <button
        ref={onClick ? ref : opener}
        type="button"
        data-main
        aria-label={label}
        aria-pressed={pressed}
        title={title ?? label}
        disabled={disabled}
        className="flex min-w-0 flex-1 items-center pl-0.5 -outline-offset-2 disabled:cursor-not-allowed"
        {...(onClick ? { onClick } : opens)}
      >
        <Icon>{icon}</Icon>
      </button>
      {menu && onClick && (
        <button
          ref={opener}
          type="button"
          aria-label={menu.name}
          title={menu.name}
          className={`grid w-6 shrink-0 place-items-center -outline-offset-2 hover:text-slate-100 ${open ? 'text-slate-100' : 'text-muted'}`}
          {...opens}
        >
          <svg aria-hidden="true" viewBox="0 0 5 8" className="h-2 fill-current">
            <path d="M0 0v8l5-4z" />
          </svg>
        </button>
      )}
      {menu && open && (
        <Popup
          name={menu.name}
          row={row}
          opener={opener}
          onClose={() => {
            menu.onOpen(false)
          }}
        >
          {menu.content}
        </Popup>
      )}
    </div>
  )
}

interface PopupProps {
  name: string
  row: { current: HTMLElement | null }
  opener: { current: HTMLElement | null }
  onClose: () => void
  children: ReactNode
}

/** A menu at the right of its row. Every button in it closes it. */
function Popup({ name, row, opener, onClose, children }: PopupProps) {
  const box = useRef<HTMLDivElement>(null)

  // The bar scrolls, and would cut off anything that isn't fixed to the window.
  useLayoutEffect(() => {
    const menu = box.current
    const place = row.current?.getBoundingClientRect()
    if (!menu || !place) return
    const gap = 8
    menu.style.left = `${String(Math.max(gap, Math.min(place.right + 4, window.innerWidth - menu.offsetWidth - gap)))}px`
    menu.style.top = `${String(Math.max(gap, Math.min(place.top, window.innerHeight - menu.offsetHeight - gap)))}px`
    const first = menu.querySelector<HTMLElement>('[aria-pressed="true"]') ?? menu.querySelector('button')
    first?.focus()
  }, [row])

  useEffect(() => {
    const outside = (event: Event) => {
      const target = event.target as Node
      // The opener closes the menu itself.
      if (!box.current?.contains(target) && !opener.current?.contains(target)) onClose()
    }
    const scrolled = (event: Event) => {
      // Only when the row moves. The order book scrolls by itself, for example.
      if ((event.target as Node).contains(row.current)) onClose()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('scroll', scrolled, true)
    window.addEventListener('resize', onClose)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('scroll', scrolled, true)
      window.removeEventListener('resize', onClose)
    }
  }, [row, opener, onClose])

  function move(event: KeyboardEvent) {
    const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0
    if (step === 0) return
    event.preventDefault()
    const items = [...(box.current?.querySelectorAll('button') ?? [])]
    const now = items.findIndex((item) => item === document.activeElement)
    // Without a focused item, down goes to the first one and up to the last one.
    const next = now < 0 && step < 0 ? items.length - 1 : (now + step + items.length) % items.length
    items[next]?.focus()
  }

  return (
    <div
      ref={box}
      role="dialog"
      aria-label={name}
      // A click between the items keeps the focus here, so that Escape still works.
      tabIndex={-1}
      className="fixed z-30 max-h-[calc(100dvh-1rem)] w-max max-w-[calc(100vw-1rem)] overflow-y-auto overscroll-contain rounded-lg border border-line bg-panel py-1 text-xs text-slate-100 shadow-xl shadow-black/50 outline-none"
      onKeyDown={move}
      onClick={(event) => {
        if (!(event.target as Element).closest('button')) return
        onClose()
        row.current?.querySelector<HTMLElement>('[data-main]')?.focus()
      }}
    >
      {children}
    </div>
  )
}

interface MenuItemProps {
  label: string
  icon?: ReactNode
  /** With Alt. */
  shortcut?: string
  pressed?: boolean
  onClick: () => void
}

function MenuItem({ label, icon, shortcut, pressed, onClick }: MenuItemProps) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      aria-keyshortcuts={shortcut && `Alt+${shortcut}`}
      onClick={onClick}
      className={`flex h-8 w-full items-center gap-2 px-3 text-left -outline-offset-2 hover:bg-line ${pressed ? 'bg-line text-accent' : ''}`}
    >
      {icon && <Icon>{icon}</Icon>}
      <span className="flex-1">{label}</span>
      {shortcut && (
        <span aria-hidden="true" className="pl-6 text-muted">
          {`Alt + ${shortcut}`}
        </span>
      )}
    </button>
  )
}

export function Icon({ children }: { children: ReactNode }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 28 28" className="size-7 shrink-0 fill-none stroke-current" strokeWidth="1.2">
      {children}
    </svg>
  )
}

export function PadlockIcon({ locked }: { locked: boolean }) {
  return <path d={`M7.5 12.5h13v9h-13zM14 16v2.5M10 12.5V9.5a4 4 0 0 1 ${locked ? '8 0v3' : '7.7-1.5'}`} />
}

export const TRASH = <path d="M6 9h16M11 9V6h6v3M8 9l1 13h10l1-13M12 12.5v6M16 12.5v6" />

/** The strong one has sparks. */
function MagnetIcon({ mode }: { mode: MagnetMode }) {
  return <path d={`M7 8v7a7 7 0 0 0 14 0V8h-4.5v7a2.5 2.5 0 0 1-5 0V8zM7 12h4.5M16.5 12H21${mode === 'strong' ? 'M9.2 5.5v-2M18.8 5.5v-2M14 6V3.5' : ''}`} />
}

function EyeIcon({ crossed }: { crossed: boolean }) {
  return (
    <>
      <path d="M4 14s3.6-6 10-6 10 6 10 6-3.6 6-10 6-10-6-10-6z" />
      <circle cx="14" cy="14" r="3" />
      {crossed && <path d="M6 22 22 6" />}
    </>
  )
}
