// A canvas can't read colors from index.css.
export const BLUE = '#2962ff'
export const GREEN = '#089981'
export const RED = '#f23645'
export const GRAY = '#929aa5'
export const WHITE = '#ffffff'

/** The color with an opacity from 0 to 1. */
export const fade = (color: string, opacity: number) =>
  color + Math.round(opacity * 255).toString(16).padStart(2, '0')
