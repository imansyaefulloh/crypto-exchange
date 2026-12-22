export type Readiness = 'ready' | 'database-unavailable'

/** Asks whether the API is ready. Throws when the API itself can't be reached. */
export async function fetchReadiness(signal: AbortSignal): Promise<Readiness> {
  const response = await fetch('/readyz', { signal })
  // A proxy in front of the API can also answer with an error status, so only
  // the API's own JSON counts as an answer.
  const body = (await response.json()) as { status?: unknown }
  if (response.ok && body.status === 'ok') return 'ready'
  if (response.status === 503 && body.status === 'unavailable') return 'database-unavailable'
  throw new Error(`unexpected readiness response: ${String(response.status)}`)
}
