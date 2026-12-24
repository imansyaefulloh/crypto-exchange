import type { ReactNode } from 'react'

/** A place on the chart that stays right when the chart moves or its interval changes. */
export interface Point {
  /** Seconds since 1970, in UTC. */
  time: number
  price: number
}

/** A place on the screen, in pixels from the top left corner of the chart's pane. */
export interface Pixel {
  x: number
  y: number
}

export type ToolKind =
  | 'trendline' | 'horizontalLine' | 'horizontalRay' | 'verticalLine' | 'parallelChannel'
  | 'fibRetracement' | 'fibExtension'
  | 'longPosition' | 'shortPosition'
  | 'priceRange' | 'dateRange' | 'datePriceRange' | 'measure'
  | 'brush' | 'highlighter' | 'arrowMarker' | 'rectangle'

/** What we save. */
export interface Drawing {
  id: string
  kind: ToolKind
  points: Point[]
  locked?: boolean
}

export interface Bar {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}

/** What a tool needs to know about the chart at this moment. */
export interface View {
  /** The size of the pane in pixels, without the axes. */
  width: number
  height: number
  /** Works for any time and price, also outside of the pane and in the future. */
  x: (time: number) => number
  y: (price: number) => number
  timeAt: (x: number) => number
  priceAt: (y: number) => number
  /** Oldest first. */
  bars: Bar[]
  /** How many bars lie between two times. Negative when "to" is earlier. */
  barsBetween: (from: number, to: number) => number
  /** With the decimals of this market and separators, such as 49,502.5. */
  formatPrice: (price: number) => string
  /** The smallest step of the price, such as 0.1. */
  tick: number
}

interface ShapeBase {
  /** False: a click on it doesn't select the drawing. Labels never do. */
  hit?: boolean
}

/** Everything a tool can draw. The painter and the hit test understand only these. */
export type Shape =
  | (ShapeBase & {
      type: 'line'
      from: Pixel
      to: Pixel
      color: string
      width?: number // 2 by default
      dashed?: boolean
      /** A small arrow head at "to". */
      arrow?: boolean
    })
  /** An open line through many points, drawn smoothly. */
  | (ShapeBase & { type: 'path'; points: Pixel[]; color: string; width: number })
  /** A closed area. A click inside selects it when it has a fill, else only its edge does. */
  | (ShapeBase & { type: 'polygon'; points: Pixel[]; fill?: string; stroke?: string; width?: number })
  | {
      type: 'label'
      at: Pixel
      lines: string[]
      color: string
      /** Without one, it's only text. */
      background?: string
      /** Which side of the label lies at "at". Center by default. */
      align?: 'left' | 'center' | 'right'
      /** Whether the label is above, below, or in the middle of "at". Middle by default. */
      side?: 'above' | 'middle' | 'below'
      /** Moves the label into the pane when it would be cut off. */
      keepInside?: boolean
    }

export interface State {
  selected: boolean
  /** The user is still placing points. The last one follows the pointer. */
  drafting: boolean
}

export interface Tool {
  kind: ToolKind
  /** Shown in the menu, and read aloud by screen readers. */
  name: string
  /** The inside of an svg with viewBox "0 0 28 28", drawn with strokes in the current color. */
  icon: ReactNode
  /** How many places the user clicks. "freehand" is a line that follows the pressed pointer. */
  clicks: number | 'freehand'
  /** With Alt, such as "T". */
  shortcut?: string
  /**
   * Turns the clicked points into those that we save. Leave it out when they
   * are the same. A tool may save more points than the user clicks.
   */
  complete?: (points: Point[], view: View) => Point[]
  /**
   * What to draw. While drafting, there can be fewer points than "clicks", but
   * always at least one.
   */
  shapes: (points: Point[], view: View, state: State) => Shape[]
  /** Where the round handles are. By default at every point, and none for freehand. */
  handles?: (points: Point[], view: View) => Pixel[]
  /** The points after handle number "index" was dragged to "to". By default, that point moves. */
  drag?: (points: Point[], index: number, to: Point, view: View) => Point[]
  /** Prices to mark on the price axis. Always: also when it isn't selected. */
  priceLabels?: (points: Point[], state: State) => { price: number; color: string; always?: boolean }[]
}

export type Magnet = 'off' | 'weak' | 'strong'
