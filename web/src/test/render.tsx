import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { vi } from 'vitest'
import { AppRoutes } from '../router'

/** Shows the whole app at one address, as a visitor would see it. */
export function renderAt(path: string) {
  return renderWithProviders(<AppRoutes />, path)
}

/** Shows one part of the app, with everything it needs around it. */
export function renderWithProviders(children: ReactNode, path = '/') {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        {children}
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const ME = 'GET /api/v1/me'

type Reply = [status: number, body: unknown]

/**
 * Replaces the API. Keys look like "POST /api/v1/auth/login". A list of replies
 * is used up one by one, and the last one repeats. Unlisted calls fail, except
 * that nobody is logged in. Returns the changes that were sent, without reads.
 */
export function fakeApi(routes: Record<string, Reply | Reply[]>) {
  const calls: { route: string; body: unknown; headers: Headers }[] = []
  const loggedOut: Reply = [401, apiError('not_logged_in', 'Log in to continue.')]
  const queues = new Map(
    Object.entries({ [ME]: loggedOut, ...routes }).map(([route, r]) => [
      route,
      Array.isArray(r[0]) ? [...(r as Reply[])] : [r as Reply],
    ]),
  )
  vi.stubGlobal('fetch', (url: string, init?: RequestInit) => {
    const route = `${init?.method ?? 'GET'} ${url}`
    if (!route.startsWith('GET ')) {
      calls.push({
        route,
        body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
        headers: new Headers(init?.headers),
      })
    }
    const queue = queues.get(route)
    const reply = queue && queue.length > 1 ? queue.shift() : queue?.[0]
    if (!reply) return Promise.reject(new TypeError(`no fake reply for ${route}`))
    const body = reply[0] === 204 ? null : JSON.stringify(reply[1])
    return Promise.resolve(new Response(body, { status: reply[0] }))
  })
  return calls
}

export const apiError = (code: string, message: string) => ({ error: { code, message, trace_id: 'abc123' } })
