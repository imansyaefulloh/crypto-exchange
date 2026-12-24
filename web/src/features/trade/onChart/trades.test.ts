import { expect, test } from 'vitest'
import type { Fill } from '../../history/api'
import type { Position } from '../../wallet/api'
import type { Market, Order } from '../api'
import { fillMarks, flipPlan, parseShown, spread, tradeLines, type Shown } from './trades'

const market: Market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: null, funding_rate: '0', next_funding_at: null,
}
const long: Position = {
  symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '59000.00', mark_price: '60000.0', margin: '590.000000', unrealized_pnl: '100.000000',
  liquidation_price: '53366.9', leverage: 10, take_profit: '62000.0', stop_loss: '58000.0', closing: false,
}
const order: Order = {
  id: 'o1', symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '58500.0', quantity: '0.100', filled: '0.040', status: 'partially_filled', reason: '',
  reduce_only: false, take_profit: null, stop_loss: null, version: 1, created_at: '',
}
const all: Shown = { orders: true, positions: true, history: true, liquidation: true }

test('everything is shown until somebody unchecks it', () => {
  expect(parseShown(null)).toEqual(all)
  expect(parseShown('{"orders":false}')).toEqual({ ...all, orders: false })
  expect(parseShown('nonsense')).toEqual(all)
  expect(parseShown('null')).toEqual(all)
})

test('each line has its price', () => {
  const lines = tradeLines(all, market, long, [order])
  expect(lines.map((l) => [l.id, l.price])).toEqual([
    ['position', 59000], ['liquidation', 53366.9], ['take_profit', 62000], ['stop_loss', 58000], ['o1', 58500],
  ])
})

test('each checkbox has its own lines', () => {
  const ids = (shown: Partial<Shown>) => tradeLines({ orders: false, positions: false, history: false, liquidation: false, ...shown }, market, long, [order]).map((l) => l.id)
  expect(ids({ positions: true })).toEqual(['position'])
  expect(ids({ liquidation: true })).toEqual(['liquidation'])
  // Take-profit and stop-loss are orders that wait for a price.
  expect(ids({ orders: true })).toEqual(['take_profit', 'stop_loss', 'o1'])
  expect(ids({ history: true })).toEqual([])
})

test('there is nothing to show without a position, or without a liquidation price', () => {
  expect(tradeLines(all, market, undefined, [])).toEqual([])
  expect(tradeLines(all, market, { ...long, liquidation_price: null, take_profit: null, stop_loss: null }, []).map((l) => l.id)).toEqual(['position'])
})

test('the order of a liquidation is not an order of the user', () => {
  expect(tradeLines(all, market, undefined, [{ ...order, reason: 'liquidation' }])).toEqual([])
})

const fill = (id: string, side: 'buy' | 'sell', price: string, quantity: string, created_at: string): Fill => ({
  id, order_id: id, symbol: 'BTCUSDT-PERP', side, price, quantity, fee: '0', realized_pnl: '0', role: 'taker', created_at,
})
const at = (minute: number, second = 0) => new Date(Date.UTC(2026, 0, 2, 12, minute, second)).toISOString()
const bars = [0, 1, 2].map((m) => ({ time: Date.parse(at(m)) / 1000 }))

test('trades of one side within a candle become one mark with their average price', () => {
  const marks = fillMarks([fill('3', 'sell', '61000.0', '0.050', at(1, 50)), fill('2', 'buy', '60100.0', '0.300', at(1, 20)), fill('1', 'buy', '60000.0', '0.100', at(1, 10))], bars, market)
  expect(marks).toEqual([
    { bar: 1, side: 'buy', quantity: '0.400', price: '60075.0' },
    { bar: 1, side: 'sell', quantity: '0.050', price: '61000.0' },
  ])
})

test('a trade older than the chart has no mark, and one in the newest candle has', () => {
  expect(fillMarks([fill('1', 'buy', '1.0', '0.100', '2026-01-02T11:59:59Z')], bars, market)).toEqual([])
  expect(fillMarks([fill('1', 'buy', '1.0', '0.100', at(2, 59))], bars, market)[0]?.bar).toBe(2)
  expect(fillMarks([fill('1', 'buy', '1.0', '0.100', at(2, 59))], [], market)).toEqual([])
})

test('labels at almost the same price move apart, and stay in the chart', () => {
  expect(spread([100, 200], 20, 400)).toEqual([100, 200])
  expect(spread([100, 105, 90], 20, 400)).toEqual([110, 130, 90])
  expect(spread([395, 398], 20, 400)).toEqual([370, 390])
  // Too many for the chart: they overlap, but none is outside.
  expect(spread([10, 20, 30], 20, 40).every((y) => y >= 10 && y <= 30)).toBe(true)
})

test('labels stay below the names in the corner', () => {
  expect(spread([5, 100], 20, 400, 50)).toEqual([60, 100])
  expect(spread([395, 398], 20, 400, 50)).toEqual([370, 390])
  // Even when there is no room for both.
  expect(spread([5, 10], 20, 60, 50).every((y) => y >= 10 && y <= 50)).toBe(true)
})

test('a flip closes everything, and opens the same size on the other side', () => {
  expect(flipPlan(long, market, '1000.000000', '59990.0')).toEqual({
    close: { symbol: 'BTCUSDT-PERP', side: 'sell', type: 'market', quantity: '0.100', reduce_only: true },
    open: { symbol: 'BTCUSDT-PERP', side: 'sell', type: 'market', quantity: '0.100', reduce_only: false },
  })
  expect(flipPlan({ ...long, side: 'short' }, market, '1000.000000', '59990.0').open?.side).toBe('buy')
})

test('the margin that the old position frees is enough for a flip', () => {
  // A new position needs about 600. There are 590 of margin and 100 of profit, and nothing else.
  expect(flipPlan(long, market, '0.000000', '59990.0').open?.quantity).toBe('0.100')
})

test('after a loss, the new position is as large as the money allows', () => {
  const plan = flipPlan({ ...long, unrealized_pnl: '-290.000000' }, market, '0.000000', '59990.0')
  // 590 - 290 - 3 of fees leave 297, which is about half of the 600.
  expect(plan.open?.quantity).toBe('0.049')
  expect(flipPlan({ ...long, unrealized_pnl: '-589.000000' }, market, '0.000000', '59990.0').open).toBeNull()
  expect(flipPlan({ ...long, unrealized_pnl: '-600.000000' }, market, '0.000000', '59990.0').open).toBeNull()
})
