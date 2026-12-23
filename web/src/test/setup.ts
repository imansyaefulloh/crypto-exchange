import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, beforeEach, vi } from 'vitest'
import { FakeSocket } from './socket'

beforeEach(() => {
  FakeSocket.all = []
  localStorage.clear()
  vi.stubGlobal('WebSocket', FakeSocket)
})

afterEach(cleanup)

// jsdom has no popups yet. This is enough to find out whether one is open.
HTMLDialogElement.prototype.showModal = function () {
  this.open = true
}
HTMLDialogElement.prototype.close = function () {
  this.open = false
}
