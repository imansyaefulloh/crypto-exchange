import { useInfiniteQuery } from '@tanstack/react-query'
import { request } from '../../lib/api'
import type { Order, Side } from '../trade/api'
import type { Page } from '../wallet/api'

export interface Fill {
  id: string
  order_id: string
  symbol: string
  side: Side
  price: string
  quantity: string
  fee: string
  realized_pnl: string
  role: 'maker' | 'taker'
  created_at: string
}

function usePages<T>(name: string) {
  return useInfiniteQuery({
    queryKey: ['history', name],
    queryFn: ({ pageParam, signal }) =>
      request<Page<T>>(pageParam ? `/${name}?before=${pageParam}` : `/${name}`, { signal }),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
  })
}

export const useOrderHistory = () => usePages<Order>('orders')
export const useFillHistory = () => usePages<Fill>('fills')
