import { formatDecimal } from '../../../lib/format'
import type { PriceBar } from '../priceBars'
import { combine, deviation, ema, pricesOf, rma, rsi, sma, SOURCES, superTrend, trueRanges, volumeDelta, type Values } from './math'

export type IndicatorKind = 'ma' | 'ema' | 'bollinger' | 'supertrend' | 'rsi' | 'macd' | 'atr' | 'cvd'

type Input = { key: string; label: string } & (
  | { type: 'number'; initial: number; min: number; max: number; whole: boolean }
  | { type: 'choice'; initial: string; options: Record<string, string>; /** Whether the title leaves out the usual choice. */ quiet?: boolean }
)
type Inputs = Record<string, number | string>

interface Line {
  name: string
  color: string
  /** Bars from zero. They are green above it and red below. */
  columns?: boolean
}

/** What we save. */
export interface Indicator {
  id: string
  kind: IndicatorKind
  inputs: Inputs
  /** One for each line. */
  colors: string[]
  hidden?: boolean
}

export interface Definition {
  /** As in the settings, and as on the chart. */
  name: string
  short: string
  about: string
  /** Prices lie on the candles. Everything else needs a chart of its own. */
  scale: 'price' | 'price of its own' | 'percent' | 'quantity'
  inputs: Input[]
  lines: Line[]
  /** The names of inputs that are drawn as dashed lines. */
  levels?: string[]
  /** Whether a line can end and begin again. */
  gaps?: boolean
  check?: (get: (key: string) => number) => string
  /** The values of every line. */
  calculate: (bars: PriceBar[], number: (key: string) => number, text: (key: string) => string) => Values[]
}

export const MAX_INDICATORS = 12
const GREEN = '#2ebd85'
const RED = '#f6637a'
const COLORS = ['#f0b90b', '#e05cf0', '#5ac8fa', '#ff8a3d', '#8f9bff', '#b5e853'] as const
/** The usual lengths of the first, second, and third average. */
const LENGTHS = [7, 25, 99]

const length = (initial: number, key = 'length', label = 'Length'): Input => ({ key, label, type: 'number', initial, min: 1, max: 500, whole: true })
const factor = (initial: number, label: string): Input => ({ key: 'factor', label, type: 'number', initial, min: 0.1, max: 50, whole: false })
const level = (initial: number, key: string, label: string): Input => ({ key, label, type: 'number', initial, min: 0, max: 100, whole: false })
const source: Input = { key: 'source', label: 'Source', type: 'choice', initial: 'close', options: SOURCES }

export const INDICATORS: Record<IndicatorKind, Definition> = {
  ma: {
    name: 'Moving Average', short: 'MA', about: 'The average of the last prices', scale: 'price',
    inputs: [length(7), source],
    lines: [{ name: 'MA', color: COLORS[0] }],
    calculate: (bars, number, text) => [sma(pricesOf(bars, text('source')), number('length'))],
  },
  ema: {
    name: 'Exponential Moving Average', short: 'EMA', about: 'An average where new prices count more', scale: 'price',
    inputs: [length(7), source],
    lines: [{ name: 'EMA', color: COLORS[0] }],
    calculate: (bars, number, text) => [ema(pricesOf(bars, text('source')), number('length'))],
  },
  bollinger: {
    name: 'Bollinger Bands', short: 'BOLL', about: 'How far prices usually stray from their average', scale: 'price',
    inputs: [length(20), source, factor(2, 'Standard deviations')],
    lines: [{ name: 'Middle', color: COLORS[0] }, { name: 'Upper', color: COLORS[2] }, { name: 'Lower', color: COLORS[2] }],
    calculate: (bars, number, text) => {
      const prices = pricesOf(bars, text('source'))
      const middle = sma(prices, number('length'))
      const width = deviation(prices, number('length'))
      return [middle, combine(middle, width, (m, w) => m + number('factor') * w), combine(middle, width, (m, w) => m - number('factor') * w)]
    },
  },
  supertrend: {
    name: 'SuperTrend', short: 'SuperTrend', about: 'Whether the price rises or falls, and where that ends', scale: 'price',
    inputs: [length(10, 'length', 'ATR length'), factor(3, 'Factor')],
    lines: [{ name: 'Rising', color: GREEN }, { name: 'Falling', color: RED }],
    gaps: true,
    calculate: (bars, number) => {
      const { up, down } = superTrend(bars, number('length'), number('factor'))
      return [up, down]
    },
  },
  rsi: {
    name: 'Relative Strength Index', short: 'RSI', about: 'Whether the price rose or fell too fast, from 0 to 100', scale: 'percent',
    inputs: [length(14), source, level(70, 'upper', 'Upper line'), level(30, 'lower', 'Lower line')],
    lines: [{ name: 'RSI', color: COLORS[1] }],
    levels: ['upper', 'lower'],
    check: (get) => (get('upper') > get('lower') ? '' : 'The upper line must be above the lower one.'),
    calculate: (bars, number, text) => [rsi(pricesOf(bars, text('source')), number('length'))],
  },
  macd: {
    name: 'MACD', short: 'MACD', about: 'Compares a fast and a slow average', scale: 'price of its own',
    inputs: [length(12, 'fast', 'Fast length'), length(26, 'slow', 'Slow length'), length(9, 'signal', 'Signal length'), source],
    lines: [{ name: 'Histogram', color: GREEN, columns: true }, { name: 'MACD', color: COLORS[0] }, { name: 'Signal', color: COLORS[1] }],
    check: (get) => (get('fast') < get('slow') ? '' : 'The fast length must be shorter than the slow one.'),
    calculate: (bars, number, text) => {
      const prices = pricesOf(bars, text('source'))
      const macd = combine(ema(prices, number('fast')), ema(prices, number('slow')), (fast, slow) => fast - slow)
      const signal = ema(macd, number('signal'))
      return [combine(macd, signal, (m, s) => m - s), macd, signal]
    },
  },
  atr: {
    name: 'Average True Range', short: 'ATR', about: 'How much the price moves within a candle', scale: 'price of its own',
    inputs: [length(14), { key: 'smoothing', label: 'Smoothing', type: 'choice', initial: 'rma', quiet: true, options: { rma: "Wilder's (RMA)", sma: 'Simple (SMA)', ema: 'Exponential (EMA)' } }],
    lines: [{ name: 'ATR', color: COLORS[3] }],
    calculate: (bars, number, text) => {
      const average = { sma, ema }[text('smoothing')] ?? rma
      return [average(trueRanges(bars), number('length'))]
    },
  },
  cvd: {
    name: 'Cumulative Volume Delta', short: 'CVD', about: 'What was bought minus what was sold, added up', scale: 'quantity',
    inputs: [{ key: 'reset', label: 'Start again at zero', type: 'choice', initial: 'never', quiet: true, options: { never: 'Never', day: 'Every day (UTC)', week: 'Every week (UTC)' } }],
    lines: [{ name: 'CVD', color: COLORS[2] }],
    calculate: (bars, _, text) => [volumeDelta(bars, text('reset'))],
  },
}

export function calculate({ kind, inputs }: Indicator, bars: PriceBar[]): Values[] {
  return INDICATORS[kind].calculate(bars, (key) => Number(inputs[key]), (key) => String(inputs[key]))
}

/** How many digits after the point a market has. */
export interface Decimals {
  price: number
  quantity: number
}

export function decimalsOf({ kind }: Indicator, { price, quantity }: Decimals): number {
  switch (INDICATORS[kind].scale) {
    case 'price':
      return price
    case 'price of its own':
      return price + 1
    case 'percent':
      return 2
    case 'quantity':
      return quantity
  }
}

/** Rounded, because a sum of fractions can miss zero by a tiny bit. */
export function textOf(indicator: Indicator, value: number, decimals: Decimals) {
  const precision = decimalsOf(indicator, decimals)
  return formatDecimal((Number(value.toFixed(precision)) || 0).toFixed(precision), precision)
}

export const isOwnChart = ({ kind }: Indicator) => INDICATORS[kind].scale !== 'price'

export const initialInputs = ({ inputs }: Definition): Inputs => Object.fromEntries(inputs.map((i) => [i.key, i.initial]))

/** A new indicator. Another average gets a length and a color that aren't used yet. */
export function create(kind: IndicatorKind, existing: Indicator[]): Indicator {
  const definition = INDICATORS[kind]
  const indicator: Indicator = { id: crypto.randomUUID(), kind, inputs: initialInputs(definition), colors: definition.lines.map((l) => l.color) }
  if (kind !== 'ma' && kind !== 'ema') return indicator
  const used = existing.filter((i) => i.kind === kind).map((i) => i.inputs.length)
  const colors = existing.flatMap((i) => i.colors)
  indicator.inputs.length = LENGTHS.find((n) => !used.includes(n)) ?? 7
  indicator.colors = [COLORS.find((c) => !colors.includes(c)) ?? COLORS[0]]
  return indicator
}

/** Such as "MA 7 close". */
export const titleOf = ({ kind, inputs }: Indicator) => {
  const { short, inputs: all } = INDICATORS[kind]
  return [short, ...all.filter((i) => !(i.type === 'choice' && i.quiet && inputs[i.key] === i.initial)).map((i) => inputs[i.key])].join(' ')
}

function problemOfInput(input: Input, value: unknown): string {
  if (input.type === 'choice') return typeof value === 'string' && Object.hasOwn(input.options, value) ? '' : `${input.label} is unknown.`
  const { label, min, max, whole } = input
  if (typeof value === 'number' && value >= min && value <= max && (!whole || Number.isInteger(value))) return ''
  return `${label} must be a ${whole ? 'whole ' : ''}number from ${String(min)} to ${String(max)}.`
}

/** What is wrong with these values. Empty when they are fine. */
export function problemOf(definition: Definition, inputs: Record<string, unknown>): string {
  for (const input of definition.inputs) {
    const problem = problemOfInput(input, inputs[input.key])
    if (problem) return problem
  }
  return definition.check?.((key) => Number(inputs[key])) ?? ''
}

export const isColor = (text: unknown): text is string => typeof text === 'string' && /^#[0-9a-f]{6}$/i.test(text)

/** Anybody can change what a browser saves, so nothing in it is certain. */
export function parseIndicators(text: string | null): Indicator[] {
  let saved: unknown
  try {
    saved = JSON.parse(text ?? '[]')
  } catch {
    return []
  }
  if (!Array.isArray(saved)) return []
  const ids = new Set<string>()
  return saved
    .flatMap((item: Partial<Record<keyof Indicator, unknown>> | null): Indicator[] => {
      if (typeof item?.id !== 'string' || ids.has(item.id) || typeof item.kind !== 'string' || !Object.hasOwn(INDICATORS, item.kind)) return []
      ids.add(item.id)
      const kind = item.kind as IndicatorKind
      const definition = INDICATORS[kind]
      const given = (item.inputs ?? {}) as Record<string, unknown>
      let inputs = Object.fromEntries(definition.inputs.map((i) => [i.key, problemOfInput(i, given[i.key]) ? i.initial : (given[i.key] as number | string)]))
      if (problemOf(definition, inputs)) inputs = initialInputs(definition)
      const colors = Array.isArray(item.colors) ? (item.colors as unknown[]) : []
      return [{ id: item.id, kind, inputs, colors: definition.lines.map((l, i) => (isColor(colors[i]) ? colors[i] : l.color)), ...(item.hidden === true && { hidden: true }) }]
    })
    .slice(0, MAX_INDICATORS)
}

export const writeIndicators = (indicators: Indicator[]) => JSON.stringify(indicators)
