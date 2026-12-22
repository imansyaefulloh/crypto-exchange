import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { FakeSocket } from '../test/socket'
import { LiveConnection } from './live'

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(Math, 'random').mockReturnValue(1)
})
afterEach(() => {
  vi.useRealTimers()
})

function connect() {
  const live = new LiveConnection()
  live.start()
  const socket = FakeSocket.last()
  socket.open()
  return { live, socket }
}

test('messages reach only the listeners of their channel', () => {
  const { live, socket } = connect()
  const book = vi.fn()
  const trades = vi.fn()
  live.subscribe('book:BTC', book)
  const stop = live.subscribe('trades:BTC', trades)
  expect(socket.sent).toEqual([
    { op: 'subscribe', channel: 'book:BTC' },
    { op: 'subscribe', channel: 'trades:BTC' },
  ])
  socket.receive({ type: 'data', channel: 'book:BTC', data: 1 })
  expect(book).toHaveBeenCalledExactlyOnceWith(1)
  expect(trades).not.toHaveBeenCalled()

  stop()
  expect(socket.sent.at(-1)).toEqual({ op: 'unsubscribe', channel: 'trades:BTC' })
})

test('two listeners share one subscription', () => {
  const { live, socket } = connect()
  const stop = live.subscribe('book:BTC', vi.fn())
  live.subscribe('book:BTC', vi.fn())
  stop()
  expect(socket.sent).toHaveLength(1)
})

test('it reconnects with growing delays and subscribes again', () => {
  const { live, socket } = connect()
  live.subscribe('book:BTC', vi.fn())
  const reconnected = vi.fn()
  live.onReconnect(reconnected)

  socket.close()
  expect(live.isLive()).toBe(false)
  let count = FakeSocket.all.length
  for (const delay of [500, 1000, 2000, 4000]) {
    vi.advanceTimersByTime(delay - 1)
    expect(FakeSocket.all).toHaveLength(count)
    vi.advanceTimersByTime(1)
    expect(FakeSocket.all).toHaveLength(++count)
    if (delay < 4000) FakeSocket.last().close()
  }
  expect(reconnected).not.toHaveBeenCalled()

  FakeSocket.last().open()
  expect(live.isLive()).toBe(true)
  expect(reconnected).toHaveBeenCalledOnce()
  expect(FakeSocket.last().sent).toEqual([{ op: 'subscribe', channel: 'book:BTC' }])

  // After a success, the delays start from the beginning.
  FakeSocket.last().close()
  vi.advanceTimersByTime(500)
  expect(FakeSocket.all).toHaveLength(count + 1)
})

test('a silent connection counts as lost', () => {
  const { live, socket } = connect()
  vi.advanceTimersByTime(10_000)
  socket.receive({ type: 'heartbeat' })
  vi.advanceTimersByTime(10_000)
  expect(live.isLive()).toBe(true)
  vi.advanceTimersByTime(5_000)
  expect(live.isLive()).toBe(false)
  expect(socket.closed).toBe(true)
})

test('stop closes the connection for good', () => {
  const { live, socket } = connect()
  live.stop()
  expect(socket.closed).toBe(true)
  const count = FakeSocket.all.length
  vi.advanceTimersByTime(60_000)
  expect(FakeSocket.all).toHaveLength(count)
})
