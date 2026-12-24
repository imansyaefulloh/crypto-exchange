import { useId, type ComponentProps, type ReactNode } from 'react'
import { Link } from 'react-router'
import { PageTitle } from './PageTitle'

export function TextField({ label, hint, ...input }: { label: string; hint?: string } & ComponentProps<'input'>) {
  const id = useId()
  return (
    <div>
      <label htmlFor={id} className="mb-1.5 block text-sm text-muted">
        {label}
      </label>
      <input
        {...input}
        id={id}
        aria-describedby={hint ? `${id}-hint` : undefined}
        className="h-11 w-full rounded-md border border-line bg-surface px-3 transition-colors hover:border-muted"
      />
      {hint && (
        <p id={`${id}-hint`} className="mt-1.5 text-xs text-muted">
          {hint}
        </p>
      )}
    </div>
  )
}

/** A number field for narrow places, with its label inside the frame. */
export function InlineField({ label, unit, small = false, ...input }: { label: string; unit?: string; small?: boolean } & ComponentProps<'input'>) {
  return (
    <label className={`flex min-w-0 items-center rounded border border-transparent bg-line hover:border-muted focus-within:border-accent ${small ? 'px-2 text-xs' : 'px-3'}`}>
      <span className="shrink-0 text-muted">{label}</span>
      <input
        inputMode="decimal"
        autoComplete="off"
        {...input}
        className={`w-full min-w-0 bg-transparent text-right -outline-offset-2 font-medium tabular-nums ${small ? 'p-1' : 'py-2 pl-3 xl:py-1.5 roomy:py-2'}`}
      />
      {unit && <span className="shrink-0 pl-1.5 font-medium">{unit}</span>}
    </label>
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

/** Looks like a button, because it is the next step, but goes to another page. */
export function ButtonLink(link: ComponentProps<typeof Link>) {
  return <Link {...link} className="flex h-11 items-center justify-center rounded-md bg-accent px-4 font-medium text-black transition hover:brightness-110" />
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

const ICONS = {
  mail: 'M3.500 6.500h17v11h-17zM4 7l8 6.500L20 7',
  key: 'M14.500 13a4.500 4.500 0 1 0-4.300-3.200L4 16v4h4v-2.500h2.500V15l1.700-1.700c.7-.2 1.500-.3 2.300-.3zM15.500 8.500v.01',
  done: 'm5.500 12.500 4.500 4.500 8.500-9.500',
  broken: 'M10 14.500 8 16.500a3 3 0 0 1-4.200-4.200L7 9M14 9.500l2-2a3 3 0 0 1 4.200 4.200L17 15M9 4.500V6M4.500 7.500 6 8M15 19.500V18M19.500 16.500 18 16',
}
const TONES = { mail: 'bg-accent/10 text-accent', key: 'bg-accent/10 text-accent', done: 'bg-buy/10 text-buy', broken: 'bg-sell/10 text-sell' }

interface FormPageProps {
  title: string
  /** With an icon, the heading is in the middle. */
  icon?: keyof typeof ICONS
  /** One or two sentences below the heading. */
  intro?: ReactNode
  children?: ReactNode
}

export function FormPage({ title, icon, intro, children }: FormPageProps) {
  return (
    <section className="mx-auto mt-6 max-w-md rounded-xl border border-line bg-panel p-6 shadow-xl shadow-black/20 sm:mt-14 sm:p-8">
      <div className={icon ? 'text-center' : ''}>
        {icon && (
          <span className={`mx-auto mb-5 grid size-14 place-items-center rounded-full ${TONES[icon]}`}>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-7 fill-none stroke-current" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <path d={ICONS[icon]} />
            </svg>
          </span>
        )}
        <PageTitle className="text-2xl font-semibold text-balance">{title}</PageTitle>
        {intro && <p className="mt-2 text-pretty wrap-anywhere text-muted">{intro}</p>}
      </div>
      <div className="mt-6 space-y-4 empty:hidden">{children}</div>
    </section>
  )
}
