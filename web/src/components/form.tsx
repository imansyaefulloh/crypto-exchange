import { useId, type ComponentProps, type ReactNode } from 'react'
import { PageTitle } from './PageTitle'

export function TextField({ label, hint, ...input }: { label: string; hint?: string } & ComponentProps<'input'>) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="mb-1 block text-sm text-muted">
        {label}
      </label>
      <input
        {...input}
        id={id}
        aria-describedby={hint ? `${id}-hint` : undefined}
        className="w-full rounded-md border border-line bg-surface px-3 py-2"
      />
      {hint && (
        <p id={`${id}-hint`} className="mt-1 text-xs text-muted">
          {hint}
        </p>
      )}
    </div>
  )
}

export function Button({ busy = false, className = '', ...button }: { busy?: boolean } & ComponentProps<'button'>) {
  return (
    <button
      type="submit"
      {...button}
      disabled={busy || button.disabled}
      className={`rounded-md bg-accent px-4 py-2 font-medium text-black disabled:cursor-not-allowed disabled:opacity-60 ${className}`}
    />
  )
}

/** Screen readers announce this as soon as it appears. */
export function ErrorMessage({ error }: { error: string | null | undefined }) {
  if (!error) return null
  return (
    <p role="alert" className="rounded-md border border-sell p-3 text-sm">
      {error}
    </p>
  )
}

export function FormPage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mx-auto mt-10 max-w-sm rounded-lg border border-line bg-panel p-6">
      <PageTitle className="mb-4 text-xl font-semibold">{title}</PageTitle>
      <div className="space-y-4">{children}</div>
    </section>
  )
}
