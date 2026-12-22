import { useQuery } from '@tanstack/react-query'
import { PageTitle } from './components/PageTitle'
import { fetchReadiness } from './lib/api'

export function HomePage() {
  return (
    <section className="mx-auto mt-10 max-w-2xl">
      <PageTitle className="text-2xl font-semibold">Practice futures trading without risk</PageTitle>
      <ApiStatus />
    </section>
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
