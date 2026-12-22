import { useQuery } from '@tanstack/react-query'
import { fetchReadiness } from './lib/api'

export function App() {
  return (
    <>
      <p role="note" className="bg-accent px-4 py-1 text-center text-sm font-medium text-black">
        Prices and money here are simulated. Nothing on this site is real.
      </p>
      <main className="mx-auto max-w-2xl p-6">
        <h1 className="text-2xl font-semibold">Crypto Exchange Simulation</h1>
        <ApiStatus />
      </main>
    </>
  )
}

function ApiStatus() {
  const { data, isPending, isError } = useQuery({
    queryKey: ['readiness'],
    queryFn: ({ signal }) => fetchReadiness(signal),
    refetchInterval: 5000,
    retry: false,
  })

  let text = 'The exchange is running'
  let color = 'bg-buy'
  if (isPending) {
    text = 'Checking the exchange…'
    color = 'bg-muted'
  } else if (isError) {
    text = 'The API cannot be reached'
    color = 'bg-sell'
  } else if (data === 'database-unavailable') {
    text = 'The API is up, but its database is not'
    color = 'bg-accent'
  }

  return (
    <p role="status" className="mt-6 flex items-center gap-3 rounded-lg border border-line bg-panel p-4">
      <span aria-hidden="true" className={`size-3 rounded-full ${color}`} />
      {text}
    </p>
  )
}
