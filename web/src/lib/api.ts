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

/** An error with a message that can be shown to the user. */
export class ApiError extends Error {
  readonly code: string
  readonly status: number

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  body?: unknown
  headers?: Record<string, string>
  signal?: AbortSignal
}

/** Calls the API and returns its JSON. Every failure becomes an ApiError. */
export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, headers, signal } = options
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      method,
      signal,
      headers: { ...headers, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (error) {
    if (signal?.aborted) throw error
    throw new ApiError(0, 'network', "We couldn't reach the exchange. Check your connection and try again.")
  }
  if (response.status === 204) return undefined as T

  const data: unknown = await response.json().catch(() => undefined)
  if (response.ok) return data as T
  const problem = (data as { error?: { code?: string; message?: string } } | undefined)?.error
  throw new ApiError(
    response.status,
    problem?.code ?? 'unknown',
    problem?.message ?? 'The exchange is not available right now. Try again in a moment.',
  )
}
