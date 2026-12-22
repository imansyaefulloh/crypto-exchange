import { useEffect } from 'react'

interface Props {
  children: string
  /** The name of the browser tab, when it should say more than the heading. */
  tab?: string
  className?: string
}

/**
 * The main heading of a page, and the name of its browser tab. A screen reader
 * reads that name first, so it tells the pages apart.
 */
export function PageTitle({ children, tab = children, className = 'text-xl font-semibold' }: Props) {
  useEffect(() => {
    document.title = `${tab} – Crypto Exchange Simulation`
  }, [tab])
  return <h1 className={className}>{children}</h1>
}
