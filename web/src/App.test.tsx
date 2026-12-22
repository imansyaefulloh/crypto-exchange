import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { App } from './App'

function renderApp() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <App />
    </QueryClientProvider>,
  )
}

function respondWith(status: number, body: string) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(body, { status }))))
}

test('says the exchange is running when the API is ready', async () => {
  respondWith(200, '{"status":"ok"}')
  renderApp()
  expect(await screen.findByText('The exchange is running')).toBeInTheDocument()
})

test('says the database is unavailable when the API is not ready', async () => {
  respondWith(503, '{"status":"unavailable"}')
  renderApp()
  expect(await screen.findByText('The API is up, but its database is not')).toBeInTheDocument()
})

test.each([
  ['the network fails', () => vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('failed'))))],
  // The proxy answers for an API that is down, and its answer is not JSON.
  ['the proxy reports a bad gateway', () => respondWith(502, '<html>Bad Gateway</html>')],
  ['the proxy itself returns 503', () => respondWith(503, '<html>Busy</html>')],
])('says the API is unreachable when %s', async (_, arrange) => {
  arrange()
  renderApp()
  expect(await screen.findByText('The API cannot be reached')).toBeInTheDocument()
})

test('always says that prices and money are simulated', () => {
  respondWith(200, '{"status":"ok"}')
  renderApp()
  expect(screen.getByRole('note')).toHaveTextContent('Prices and money here are simulated')
})
