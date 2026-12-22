import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { vi } from 'vitest'
import { AppRoutes } from '../router'

/** Shows the whole app at one address, as a visitor would see it. */
export function renderAt(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <AppRoutes />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

type Reply = [status: number, body: unknown]

/**
 * Replaces the API. Keys look like "POST /api/v1/auth/login". A list of replies
 * is used up one by one, and the last one repeats. Unlisted calls fail.
 */
export function fakeApi(routes: Record<string, Reply | Reply[]>) {
  const calls: { route: string; body: unknown; headers: Headers }[] = []
  const queues = new Map(
    Object.entries(routes).map(([route, r]) => [route, Array.isArray(r[0]) ? [...(r as Reply[])] : [r as Reply]]),
  )
  vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
    const route = `${init?.method ?? 'GET'} ${url}`
    calls.push({
      route,
      body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
      headers: new Headers(init?.headers),
    })
    const queue = queues.get(route)
    const reply = queue && queue.length > 1 ? queue.shift() : queue?.[0]
    if (!reply) return Promise.reject(new TypeError(`no fake reply for ${route}`))
    const body = reply[0] === 204 ? null : JSON.stringify(reply[1])
    return Promise.resolve(new Response(body, { status: reply[0] }))
  })
  return calls
}

export const apiError = (code: string, message: string) => ({ error: { code, message, trace_id: 'abc123' } })
