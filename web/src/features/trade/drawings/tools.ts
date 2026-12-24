import { fibExtension, fibRetracement } from './fib'
import { horizontalLine, horizontalRay, parallelChannel, trendline, verticalLine } from './lines'
import { datePriceRange, dateRange, measure, priceRange } from './measure'
import { longPosition, shortPosition } from './position'
import { arrowMarker, brush, highlighter, rectangle } from './shapes'
import type { Tool, ToolKind } from './types'

/** The buttons of the toolbar. Each opens a menu with sections of tools. */
export const GROUPS: { name: string; sections: { name: string; tools: Tool[] }[] }[] = [
  {
    name: 'Trend tools',
    sections: [
      { name: 'Lines', tools: [trendline, horizontalLine, horizontalRay, verticalLine] },
      { name: 'Channels', tools: [parallelChannel] },
    ],
  },
  { name: 'Fibonacci tools', sections: [{ name: 'Fibonacci', tools: [fibRetracement, fibExtension] }] },
  {
    name: 'Forecasting and measurement tools',
    sections: [
      { name: 'Forecasting', tools: [longPosition, shortPosition] },
      { name: 'Measurers', tools: [priceRange, dateRange, datePriceRange] },
    ],
  },
  {
    name: 'Brushes, arrows, and shapes',
    sections: [
      { name: 'Brushes', tools: [brush, highlighter] },
      { name: 'Arrows', tools: [arrowMarker] },
      { name: 'Shapes', tools: [rectangle] },
    ],
  },
]

/** Measure isn't in a menu. It has its own button and is never saved. */
export const TOOLS = Object.fromEntries(
  [...GROUPS.flatMap((g) => g.sections.flatMap((s) => s.tools)), measure].map((t) => [t.kind, t]),
) as Record<ToolKind, Tool>
