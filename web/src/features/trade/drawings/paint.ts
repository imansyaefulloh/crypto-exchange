import type { Pixel, Shape } from './types'
import { BLUE } from './colors'

type Label = Extract<Shape, { type: 'label' }>

interface Pane {
  width: number
  height: number
  /** In pixels. */
  fontSize: number
  fontFamily: string
}

function trace(ctx: CanvasRenderingContext2D, points: Pixel[]) {
  ctx.beginPath()
  points.forEach((p, i) => {
    if (i === 0) ctx.moveTo(p.x, p.y)
    else ctx.lineTo(p.x, p.y)
  })
}

/** Curves from middle to middle, with the points themselves pulling at them. */
function traceSmooth(ctx: CanvasRenderingContext2D, points: Pixel[]) {
  const [first] = points
  const last = points.at(-1)
  if (!first || !last) return
  ctx.beginPath()
  ctx.moveTo(first.x, first.y)
  points.slice(1, -1).forEach((p, i) => {
    const next = points[i + 2] ?? last
    ctx.quadraticCurveTo(p.x, p.y, (p.x + next.x) / 2, (p.y + next.y) / 2)
  })
  ctx.lineTo(last.x, last.y)
}

function paintArrow(ctx: CanvasRenderingContext2D, from: Pixel, to: Pixel, width: number) {
  const angle = Math.atan2(to.y - from.y, to.x - from.x)
  const size = 4 + 2 * width
  ctx.setLineDash([])
  trace(ctx, [-1, 1].map((side) => ({ x: to.x - size * Math.cos(angle + side * 0.6), y: to.y - size * Math.sin(angle + side * 0.6) })).toSpliced(1, 0, to))
  ctx.stroke()
}

function paintLabel(ctx: CanvasRenderingContext2D, label: Label, pane: Pane) {
  const { fontSize } = pane
  ctx.font = `${String(fontSize)}px ${pane.fontFamily}`
  ctx.textBaseline = 'middle'
  const padding = label.background ? fontSize * 0.5 : 0
  const gap = label.side && label.side !== 'middle' ? fontSize * 0.5 : 0
  const lineHeight = fontSize * 1.35
  const width = Math.max(...label.lines.map((l) => ctx.measureText(l).width)) + 2 * padding
  const height = label.lines.length * lineHeight + padding
  let left = label.at.x - (label.align === 'left' ? 0 : label.align === 'right' ? width : width / 2)
  let top = label.at.y - (label.side === 'above' ? height + gap : label.side === 'below' ? -gap : height / 2)
  if (label.keepInside) {
    left = Math.max(2, Math.min(pane.width - width - 2, left))
    top = Math.max(2, Math.min(pane.height - height - 2, top))
  }
  if (label.background) {
    ctx.fillStyle = label.background
    ctx.beginPath()
    ctx.roundRect(left, top, width, height, 4)
    ctx.fill()
  }
  ctx.fillStyle = label.color
  ctx.textAlign = 'center'
  label.lines.forEach((line, i) => {
    ctx.fillText(line, left + width / 2, top + padding / 2 + (i + 0.5) * lineHeight)
  })
}

export function paint(ctx: CanvasRenderingContext2D, shapes: Shape[], pane: Pane) {
  for (const s of shapes) {
    ctx.save()
    ctx.lineCap = 'round'
    ctx.lineJoin = 'round'
    if (s.type === 'label') paintLabel(ctx, s, pane)
    else if (s.type === 'line') {
      ctx.strokeStyle = s.color
      ctx.lineWidth = s.width ?? 2
      if (s.dashed) {
        ctx.lineCap = 'butt'
        ctx.setLineDash([6, 6])
      }
      trace(ctx, [s.from, s.to])
      ctx.stroke()
      if (s.arrow) paintArrow(ctx, s.from, s.to, ctx.lineWidth)
    } else if (s.type === 'path') {
      ctx.strokeStyle = s.color
      ctx.lineWidth = s.width
      traceSmooth(ctx, s.points)
      ctx.stroke()
    } else {
      trace(ctx, s.points)
      ctx.closePath()
      if (s.fill) {
        ctx.fillStyle = s.fill
        ctx.fill()
      }
      if (s.stroke) {
        ctx.strokeStyle = s.stroke
        ctx.lineWidth = s.width ?? 2
        ctx.stroke()
      }
    }
    ctx.restore()
  }
}

export const HANDLE = 5

export function paintHandles(ctx: CanvasRenderingContext2D, handles: Pixel[], locked: boolean) {
  ctx.save()
  ctx.lineWidth = 2
  ctx.fillStyle = '#181a20'
  ctx.strokeStyle = locked ? '#929aa5' : BLUE
  for (const { x, y } of handles) {
    ctx.beginPath()
    ctx.arc(x, y, HANDLE, 0, 2 * Math.PI)
    ctx.fill()
    ctx.stroke()
  }
  ctx.restore()
}
