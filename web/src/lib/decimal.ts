// Exact calculations with money. The API sends decimals as text. Here they
// become whole numbers of the smallest unit, the same way the engine does it.

/** Returns null for anything that isn't a multiple of the smallest unit. */
export function parseUnits(text: string, decimals: number): bigint | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(text.trim())
  if (!match) return null
  const fraction = (match[2] ?? '').replace(/0+$/, '')
  if (fraction.length > decimals) return null
  return BigInt((match[1] ?? '') + fraction.padEnd(decimals, '0'))
}

export function toDecimal(units: bigint, decimals: number): string {
  const sign = units < 0n ? '-' : ''
  const digits = (units < 0n ? -units : units).toString().padStart(decimals + 1, '0')
  if (decimals === 0) return sign + digits
  return `${sign}${digits.slice(0, -decimals)}.${digits.slice(-decimals)}`
}

const divideUp = (a: bigint, b: bigint) => (a + b - 1n) / b

/**
 * What an order reserves, in millionths of a USDT. One price step times one
 * quantity step is always 100 of them. rate is a fraction, such as "0.000500".
 */
export function orderCost(price: bigint, quantity: bigint, leverage: number, rate: string) {
  const value = price * quantity * 100n
  return {
    margin: divideUp(value, BigInt(leverage)),
    fee: divideUp(value * (parseUnits(rate, 6) ?? 0n), 1_000_000n),
  }
}

/** Adds decimals of any length and sign without rounding. */
export function sumDecimals(values: string[]): string {
  const decimals = Math.max(0, ...values.map((v) => v.split('.')[1]?.length ?? 0))
  const units = values.map((v) => {
    const [whole = '0', fraction = ''] = v.replace('-', '').split('.')
    const n = BigInt(whole + fraction.padEnd(decimals, '0'))
    return v.startsWith('-') ? -n : n
  })
  return toDecimal(units.reduce((sum, n) => sum + n, 0n), decimals)
}
