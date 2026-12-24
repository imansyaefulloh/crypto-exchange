import { useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { request } from '../../../lib/api'
import type { Page } from '../../wallet/api'
import { sendOrder, type LiveOrders, type NewOrder, type Order, type PlacedOrder } from '../api'
import type { FlipPlan } from './trades'

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))
const isDecided = (o: Order | undefined) => o?.status === 'filled' || o?.status === 'cancelled' || o?.status === 'rejected'

/** Waits for the engine's answer to a market order. Live messages usually bring it within milliseconds. */
async function answerTo(queryClient: QueryClient, { id, symbol }: PlacedOrder): Promise<Order | undefined> {
  for (let i = 1; i <= 200; i++) {
    const live = queryClient.getQueryData<LiveOrders>(['orders', 'live'])?.[id]
    if (isDecided(live)) return live
    await wait(50)
    if (i % 20 > 0) continue
    // Every second, we also ask, in case a message got lost.
    const recent = await request<Page<Order>>(`/orders?symbol=${symbol}`).catch(() => null)
    const saved = recent?.items.find((o) => o.id === id)
    if (isDecided(saved)) return saved
  }
  return undefined
}

/** Closes a position, and opens the other side as soon as that is done. */
export function useFlip(onPlaced: (order: PlacedOrder) => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async ({ close, open }: FlipPlan) => {
      const send = async (order: NewOrder) => {
        const placed = { ...order, ...(await sendOrder(order, crypto.randomUUID())) }
        onPlaced(placed)
        return placed
      }
      const answer = await answerTo(queryClient, await send(close))
      if (!answer) throw new Error('The exchange has not answered yet, so nothing new was opened. Check your position.')
      // The page explains why the order was not filled.
      if (answer.status !== 'filled' || !open) return
      try {
        await send(open)
      } catch (error) {
        const why = error instanceof Error ? error.message : ''
        throw new Error(`Your position is closed, but the new one wasn't opened. ${why}`, { cause: error })
      }
    },
  })
}
