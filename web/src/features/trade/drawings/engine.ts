import type { IPrimitivePaneView, ISeriesPrimitive, ISeriesPrimitiveAxisView, PrimitiveHoveredItem, SeriesAttachedParameter, Time, UTCTimestamp } from 'lightweight-charts'
import { WHITE } from './colors'
import { isHit } from './hit'
import { pull } from './magnet'
import { HANDLE, paint, paintHandles } from './paint'
import { TOOLS } from './tools'
import type { Bar, Drawing, Magnet, Pixel, Point, Tool, ToolKind } from './types'
import { viewOf, type ChartParts, type ChartView } from './view'

/** What the page decides. */
export interface Settings {
  drawings: Drawing[]
  tool: ToolKind | null
  magnet: Magnet
  locked: boolean
  hidden: boolean
}

/** What the page wants to hear about. */
export interface Listener {
  onDrawings: (drawings: Drawing[]) => void
  onTool: (tool: ToolKind | null) => void
  onSelect: (id: string | null) => void
}

type Action =
  | { type: 'draw' }
  | { type: 'handle'; index: number; original: Drawing }
  | { type: 'move'; from: Pixel; original: Drawing }

/** A press that moves further than this many pixels is a drag, not a click. */
const DRAG = 6
/** More would make a brush slow, and it's simplified at the end anyway. */
const MAX_FREEHAND = 5000

const distance = (a: Pixel, b: Pixel) => Math.hypot(a.x - b.x, a.y - b.y)

/**
 * Draws on one chart. The chart asks it what to paint, and it listens to the
 * pointer and the keyboard. It isn't a React component, because the pointer
 * moves far more often than the page should render.
 */
export class DrawingEngine implements ISeriesPrimitive<Time> {
  private bars: Bar[] = []
  private settings: Settings = { drawings: [], tool: null, magnet: 'off', locked: false, hidden: false }
  private selected: string | null = null
  /** The points that the user has placed so far, and the place of the pointer. */
  private draft: { tool: Tool; placed: Point[]; pointer: Point | null } | null = null
  /** The last quick measurement. It stays until the next click. */
  private measured: Point[] | null = null
  /** The drawing under the pointer while it moves. It's saved at the end. */
  private moving: Drawing | null = null
  private action: Action | null = null
  private pressed: Pixel | null = null
  private repaint: () => void = () => undefined
  private readonly views: IPrimitivePaneView[]
  private readonly stop = new AbortController()

  constructor(
    private readonly parts: ChartParts,
    private readonly box: HTMLElement,
    private readonly listener: Listener,
  ) {
    this.views = [{ zOrder: () => 'top', renderer: () => ({ draw: (target) => { target.useMediaCoordinateSpace(({ context }) => { this.paint(context) }) } }) }]
    const { signal } = this.stop
    // The chart listens to the same box. We must decide first whether it may move.
    box.addEventListener('pointerdown', (e) => { this.down(e) }, { signal, capture: true })
    window.addEventListener('pointermove', (e) => { this.move(e) }, { signal })
    // The chart moves its crosshair with this event, and we come after it.
    window.addEventListener('mousemove', (e) => { this.showPull(e) }, { signal })
    window.addEventListener('pointerup', (e) => { this.up(e) }, { signal })
    window.addEventListener('pointercancel', () => { this.cancelAction() }, { signal })
    window.addEventListener('keydown', (e) => { this.key(e) }, { signal })
  }

  destroy() {
    this.stop.abort()
  }

  setBars(bars: Bar[]) {
    this.bars = bars
    this.repaint()
  }

  update(settings: Settings) {
    if (settings.tool !== this.settings.tool) {
      this.draft = settings.tool ? { tool: TOOLS[settings.tool], placed: [], pointer: null } : null
      this.action = null
      if (settings.tool) {
        this.measured = null
        this.select(null)
      }
    }
    this.settings = settings
    if (settings.hidden || !settings.drawings.some((d) => d.id === this.selected)) this.select(null)
    this.holdChart()
    this.repaint()
  }

  // What the chart asks for.

  attached(param: SeriesAttachedParameter<Time>) {
    this.repaint = param.requestUpdate
  }

  detached() {
    this.repaint = () => undefined
  }

  paneViews() {
    return this.views
  }

  priceAxisViews(): ISeriesPrimitiveAxisView[] {
    const view = this.view()
    if (!view) return []
    return this.visible().flatMap(({ tool, points, state }) =>
      (tool.priceLabels?.(points, state) ?? [])
        .filter((l) => l.always ?? (state.selected || state.drafting))
        .map((l) => ({
          coordinate: () => view.y(l.price),
          text: () => this.parts.series.priceFormatter().format(l.price),
          textColor: () => WHITE,
          backColor: () => l.color,
        })),
    )
  }

  hitTest(x: number, y: number): PrimitiveHoveredItem | null {
    const view = this.view()
    if (!view) return null
    const item = (externalId: string, cursorStyle: string) => ({ externalId, cursorStyle, zOrder: 'top' as const })
    if (this.draft) return item('draft', 'crosshair')
    const found = this.find(view, { x, y })
    if (!found) return null
    return item(found.drawing.id, this.isLocked(found.drawing) ? 'default' : found.handle === null ? 'move' : 'pointer')
  }

  // Painting.

  private view(): ChartView | null {
    return viewOf(this.parts, this.bars)
  }

  private drawings(): Drawing[] {
    if (this.settings.hidden) return []
    return this.settings.drawings.map((d) => (d.id === this.moving?.id ? this.moving : d))
  }

  private visible() {
    const all = this.drawings().map((d) => ({ tool: TOOLS[d.kind], points: d.points, locked: this.isLocked(d), state: { selected: d.id === this.selected, drafting: false } }))
    const drafting = { selected: false, drafting: true }
    if (this.measured) all.push({ tool: TOOLS.measure, points: this.measured, locked: false, state: { selected: false, drafting: false } })
    if (this.draft) {
      const { tool, placed, pointer } = this.draft
      const points = tool.clicks !== 'freehand' && pointer ? [...placed, pointer] : placed
      if (points.length > 0) all.push({ tool, points, locked: false, state: drafting })
    }
    return all
  }

  private paint(ctx: CanvasRenderingContext2D) {
    const view = this.view()
    if (!view) return
    const { fontSize, fontFamily } = this.parts.chart.options().layout
    for (const { tool, points, locked, state } of this.visible()) {
      paint(ctx, tool.shapes(points, view, state), { width: view.width, height: view.height, fontSize, fontFamily })
      // Small circles show where the next click will put a point.
      if (state.drafting && tool.clicks !== 'freehand') paintHandles(ctx, points.map((q) => ({ x: view.x(q.time), y: view.y(q.price) })), false)
      if (state.selected) paintHandles(ctx, this.handles(tool, points, view), locked)
    }
  }

  private handles(tool: Tool, points: Point[], view: ChartView): Pixel[] {
    if (tool.handles) return tool.handles(points, view)
    return tool.clicks === 'freehand' ? [] : points.map((p) => ({ x: view.x(p.time), y: view.y(p.price) }))
  }

  // The pointer.

  private isLocked(d: Drawing) {
    return this.settings.locked || d.locked === true
  }

  /** The drawing at this place. The handles of the selected one come first, then the newest drawing. */
  private find(view: ChartView, p: Pixel): { drawing: Drawing; handle: number | null } | null {
    const drawings = this.drawings()
    const selected = drawings.find((d) => d.id === this.selected)
    if (selected) {
      const handle = this.handles(TOOLS[selected.kind], selected.points, view).findIndex((h) => distance(h, p) <= HANDLE + 4)
      if (handle >= 0) return { drawing: selected, handle }
    }
    const drawing = drawings.findLast((d) => isHit(TOOLS[d.kind].shapes(d.points, view, { selected: d.id === this.selected, drafting: false }), p))
    return drawing ? { drawing, handle: null } : null
  }

  /** Moves the crosshair to where the magnet pulls, so that everybody sees it before the click. */
  private showPull(e: MouseEvent) {
    // While the chart or a whole drawing moves, nothing is pulled.
    if (this.settings.magnet === 'off' || this.draft?.tool.clicks === 'freehand') return
    if (e.buttons !== 0 && this.action?.type !== 'handle' && this.action?.type !== 'draw') return
    const view = this.view()
    const p = this.pixel(e)
    if (!view || !(e.target instanceof Node && this.box.contains(e.target)) || !this.isInside(view, p)) return
    const point = pull(this.settings.magnet, view, p)
    if (point) this.parts.chart.setCrosshairPosition(point.price, point.time as UTCTimestamp, this.parts.series)
  }

  private isInside(view: ChartView, p: Pixel) {
    return p.x >= 0 && p.y >= 0 && p.x <= view.width && p.y <= view.height
  }

  private pixel(e: MouseEvent): Pixel {
    const { left, top } = this.box.getBoundingClientRect()
    return { x: e.clientX - left, y: e.clientY - top }
  }

  /** Points lie on bars and on possible prices. A freehand line doesn't. */
  private point(view: ChartView, p: Pixel, free = false): Point {
    if (free) return { time: view.timeAt(p.x), price: view.priceAt(p.y) }
    return (
      pull(this.settings.magnet, view, p) ?? {
        time: view.timeOf(Math.round(view.indexAt(p.x))),
        price: Math.max(view.tick, Math.round(view.priceAt(p.y) / view.tick) * view.tick),
      }
    )
  }

  /** Two points at the same place would draw nothing. A double click or the magnet could do that. */
  private place(view: ChartView, placed: Point[], point: Point) {
    const last = placed.at(-1)
    if (!last || distance({ x: view.x(last.time), y: view.y(last.price) }, { x: view.x(point.time), y: view.y(point.price) }) > 2) placed.push(point)
  }

  private down(e: PointerEvent) {
    if (e.button !== 0 || !e.isPrimary) return
    const view = this.view()
    const p = this.pixel(e)
    if (!view || !this.isInside(view, p)) return
    this.measured = null
    if (!this.draft && e.shiftKey) this.draft = { tool: TOOLS.measure, placed: [], pointer: null }
    if (this.draft) {
      const { tool, placed } = this.draft
      const free = tool.clicks === 'freehand'
      this.place(view, placed, this.point(view, p, free))
      this.draft.pointer = null
      this.action = { type: 'draw' }
      this.pressed = p
    } else {
      const found = this.find(view, p)
      this.select(found?.drawing.id ?? null)
      if (found && !this.isLocked(found.drawing)) {
        this.pressed = p
        this.action = found.handle === null ? { type: 'move', from: p, original: found.drawing } : { type: 'handle', index: found.handle, original: found.drawing }
      }
    }
    this.holdChart()
    this.repaint()
  }

  private move(e: PointerEvent) {
    if (!this.draft && !this.action) return
    const view = this.view()
    if (!view) return
    const p = this.pixel(e)
    if (this.draft) {
      const { tool, placed } = this.draft
      if (tool.clicks !== 'freehand') {
        this.draft.pointer = this.isInside(view, p) || placed.length > 0 ? this.point(view, p) : null
      } else if (this.action && placed.length < MAX_FREEHAND) {
        placed.push(this.point(view, p, true))
      }
    } else if (this.action?.type === 'handle') {
      const { original, index } = this.action
      const to = this.point(view, p)
      const tool = TOOLS[original.kind]
      this.moving = { ...original, points: tool.drag ? tool.drag(original.points, index, to, view) : original.points.with(index, to) }
    } else if (this.action?.type === 'move' && (this.moving || distance(this.action.from, p) > 2)) {
      const { original, from } = this.action
      const bars = Math.round(view.indexAt(p.x) - view.indexAt(from.x))
      const change = Math.round((view.priceAt(p.y) - view.priceAt(from.y)) / view.tick) * view.tick
      const points = original.points.map((q) => ({ time: view.timeOf(view.indexOf(q.time) + bars), price: q.price + change }))
      if (points.every((q) => q.price > 0)) this.moving = { ...original, points }
    }
    this.repaint()
  }

  private up(e: PointerEvent) {
    if (!this.action) return
    const view = this.view()
    if (this.draft && view) {
      const { tool, placed } = this.draft
      const p = this.pixel(e)
      const dragged = this.pressed !== null && distance(this.pressed, p) > DRAG
      if (tool.clicks !== 'freehand' && dragged && placed.length < tool.clicks) this.place(view, placed, this.point(view, p))
      if (tool.clicks === 'freehand' || placed.length >= tool.clicks) this.finish(this.draft.tool, placed, view)
    } else if (this.moving) {
      const { moving } = this
      this.save(this.settings.drawings.map((d) => (d.id === moving.id ? moving : d)))
    }
    this.cancelAction()
  }

  private cancelAction() {
    this.action = null
    this.moving = null
    this.pressed = null
    this.holdChart()
    this.repaint()
  }

  private finish(tool: Tool, placed: Point[], view: ChartView) {
    const points = tool.complete ? tool.complete(placed, view) : placed
    if (tool.kind === 'measure') {
      this.measured = points
      this.draft = null
      this.listener.onTool(null)
      return
    }
    const drawing: Drawing = { id: crypto.randomUUID(), kind: tool.kind, points }
    this.save([...this.settings.drawings, drawing])
    if (tool.clicks === 'freehand') {
      // People usually draw several lines with a brush.
      this.draft = { tool, placed: [], pointer: null }
      return
    }
    this.draft = null
    this.select(drawing.id)
    this.listener.onTool(null)
  }

  private save(drawings: Drawing[]) {
    // The page answers later, and until then we must not show the old ones.
    this.settings = { ...this.settings, drawings }
    this.listener.onDrawings(drawings)
  }

  private select(id: string | null) {
    if (id === this.selected) return
    this.selected = id
    this.listener.onSelect(id)
  }

  /** While somebody draws or moves a drawing, the chart itself must stay. The wheel still works. */
  private holdChart() {
    const busy = this.draft !== null || this.action !== null
    this.parts.chart.applyOptions({ handleScroll: { pressedMouseMove: !busy, horzTouchDrag: !busy, vertTouchDrag: !busy } })
    this.box.style.touchAction = busy ? 'none' : ''
  }

  // The keyboard.

  private key(e: KeyboardEvent) {
    if (e.defaultPrevented || (e.target instanceof Element && e.target.closest('input, textarea, select, dialog, [role=dialog], [role=menu]'))) return
    if (e.key === 'Escape') {
      if (this.draft && this.draft.placed.length > 0) this.draft = { ...this.draft, placed: [], pointer: null }
      else if (this.draft) {
        this.draft = null
        this.listener.onTool(null)
      } else {
        this.measured = null
        this.select(null)
      }
      this.cancelAction()
    } else if ((e.key === 'Delete' || e.key === 'Backspace') && this.selected && !this.action) {
      const drawing = this.settings.drawings.find((d) => d.id === this.selected)
      if (!drawing || this.isLocked(drawing)) return
      e.preventDefault()
      this.save(this.settings.drawings.filter((d) => d !== drawing))
      this.select(null)
      this.repaint()
    } else if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
      // With Alt, some keyboards write another letter, so the key itself counts.
      const tool = Object.values(TOOLS).find((t) => t.shortcut && e.code === `Key${t.shortcut}`)
      if (!tool) return
      e.preventDefault()
      this.listener.onTool(tool.kind)
    }
  }
}
