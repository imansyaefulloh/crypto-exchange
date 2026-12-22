import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type ReactNode } from 'react'
import { useSession } from '../features/auth/useSession'
import { LiveAccount } from '../features/trade/useLive'
import { LiveConnection } from './live'
import { LiveContext } from './liveContext'

/** Keeps one connection for the whole app. */
export function LiveProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [live] = useState(() => new LiveConnection())
  const session = useSession()
  const user = session.data?.id

  // The server decides who we are when we connect. After a login or logout we
  // therefore need a new connection.
  useEffect(() => {
    if (session.isPending) return
    live.start()
    return () => {
      live.stop()
    }
  }, [live, session.isPending, user])

  // Load everything on the page again. It could be old.
  useEffect(() => live.onReconnect(() => void queryClient.invalidateQueries()), [live, queryClient])

  return (
    <LiveContext value={live}>
      {user && <LiveAccount />}
      {children}
    </LiveContext>
  )
}
