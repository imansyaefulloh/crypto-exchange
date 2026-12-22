/** Writes a fraction as a percentage. It moves the point in the text, so no digit changes. */
export function percent(fraction: string): string {
  const negative = fraction.startsWith('-')
  const [whole = '0', digits = ''] = fraction.replace('-', '').split('.')
  const padded = digits.padEnd(6, '0')
  const before = (whole + padded.slice(0, 2)).replace(/^0+(?=\d)/, '')
  return `${negative ? '-' : ''}${before}.${padded.slice(2)}%`
}

/** Writes milliseconds as hours, minutes, and seconds. */
export function countdown(ms: number): string {
  const seconds = Math.max(0, Math.ceil(ms / 1000))
  const two = (n: number) => String(n).padStart(2, '0')
  return `${String(Math.floor(seconds / 3600))}:${two(Math.floor(seconds / 60) % 60)}:${two(seconds % 60)}`
}

export function whoPays(rate: string): string {
  if (!/[1-9]/.test(rate)) return 'Nobody pays'
  return rate.startsWith('-') ? 'Shorts pay longs' : 'Longs pay shorts'
}
