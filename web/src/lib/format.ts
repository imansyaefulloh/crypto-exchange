/**
 * Formats a decimal string from the API. It works on the text, because
 * converting money to a JavaScript number could change its last digits.
 */
export function formatDecimal(value: string, minDecimals: number): string {
  const negative = value.startsWith('-')
  const [whole = '0', fraction = ''] = (negative ? value.slice(1) : value).split('.')
  const decimals = fraction.replace(/0+$/, '').padEnd(minDecimals, '0')
  const grouped = whole.replace(/\B(?=(\d{3})+$)/g, ',')
  return (negative ? '-' : '') + grouped + (decimals ? `.${decimals}` : '')
}

export const formatUsdt = (value: string) => `${formatDecimal(value, 2)} USDT`

export const formatTime = (iso: string) =>
  new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' })

/** Cuts a decimal after the cents, for places where a short number matters more. */
export function toCents(value: string): string {
  const short = value.replace(/(\.\d\d)\d+$/, '$1')
  return /[1-9]/.test(short) ? short : short.replace('-', '')
}
