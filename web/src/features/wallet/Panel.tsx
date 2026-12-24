import type { ReactNode } from 'react'
import { ErrorMessage } from '../../components/form'

export function Panel({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="min-w-0 rounded-lg border border-line bg-panel p-4 sm:p-6">
      <h2 className="mb-4 font-semibold">{title}</h2>
      {children}
    </section>
  )
}

/** Says what went wrong, and offers a way out of it. */
export function LoadError({ query }: { query: { error: Error | null; isFetching: boolean; refetch: () => Promise<unknown> } }) {
  if (!query.error) return null
  return (
    <div className="mb-4 space-y-3">
      <ErrorMessage error={query.error.message} />
      <button
        type="button"
        className="rounded-md bg-line px-4 py-1.5 text-sm font-medium hover:bg-slate-600 disabled:opacity-60"
        disabled={query.isFetching}
        onClick={() => void query.refetch()}
      >
        Try again
      </button>
    </div>
  )
}

/** Keeps the place of a text that is still loading, so that nothing jumps. */
export function Placeholder({ className }: { className: string }) {
  return <span aria-hidden="true" className={`block rounded bg-line motion-safe:animate-pulse ${className}`} />
}
