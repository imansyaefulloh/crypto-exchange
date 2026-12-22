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
