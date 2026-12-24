/** How the prices at the right side of the chart behave. */
export interface ScaleSettings {
  locked: boolean
  priceOnly: boolean
  inverted: boolean
  countdown: boolean
}

export function parseScale(text: string | null): ScaleSettings {
  let saved: Partial<Record<keyof ScaleSettings, unknown>> | null = null
  try {
    saved = JSON.parse(text ?? '{}') as typeof saved
  } catch {
    // Then it is as if nothing was saved.
  }
  const isOn = (name: keyof ScaleSettings) => saved?.[name] === true
  return { locked: isOn('locked'), priceOnly: isOn('priceOnly'), inverted: isOn('inverted'), countdown: isOn('countdown') }
}

/** Such as 00:12, 01:30:00, or 2d 05h. */
export function remaining(ms: number): string {
  const seconds = Math.ceil(ms / 1000)
  const two = (n: number) => String(Math.floor(n)).padStart(2, '0')
  const hours = Math.floor(seconds / 3600)
  if (hours >= 24) return `${String(Math.floor(hours / 24))}d ${two(hours % 24)}h`
  const clock = `${two((seconds / 60) % 60)}:${two(seconds % 60)}`
  return hours > 0 ? `${two(hours)}:${clock}` : clock
}
