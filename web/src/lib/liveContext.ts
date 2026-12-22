import { createContext, use, useEffect, useEffectEvent, useSyncExternalStore } from 'react'
import { LiveConnection } from './live'

export const LiveContext = createContext(new LiveConnection())

/** True while live updates arrive. */
export function useIsLive(): boolean {
  const live = use(LiveContext)
  return useSyncExternalStore(live.watch, live.isLive)
}

/** Listens to a channel while the component is on the page. */
export function useChannel(channel: string, onMessage: (data: unknown) => void) {
  const live = use(LiveContext)
  const listener = useEffectEvent(onMessage)
  useEffect(
    () =>
      live.subscribe(channel, (data) => {
        listener(data)
      }),
    [live, channel],
  )
}
